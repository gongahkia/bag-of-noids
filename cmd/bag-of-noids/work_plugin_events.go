package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/gongahkia/bag-of-noids/internal/action"
	"github.com/gongahkia/bag-of-noids/internal/auth"
	"github.com/gongahkia/bag-of-noids/internal/connector"
	"github.com/gongahkia/bag-of-noids/internal/extension"
	"github.com/gongahkia/bag-of-noids/internal/jobs"
	"github.com/gongahkia/bag-of-noids/internal/plugins"
)

const (
	accountLookGap  = 5 * time.Minute // each look starts the coding CLI
	eventsPerRun    = 5
	eventsPerSearch = 25
)

// errWaiting is a reason an event cannot be looked for that the person can fix.
type errWaiting string

func (e errWaiting) Error() string { return string(e) }

// tellPlugins keeps something that happened in the app for the plugins that
// asked for it. It never gets in the way of what happened.
func tellPlugins(stateDir, kind string, item any) {
	store, err := plugins.OpenState(stateDir)
	if err != nil || !store.Listens(kind) {
		return
	}
	if events, err := plugins.OpenEvents(stateDir); err == nil {
		_ = events.Add(kind, time.Now(), item)
	}
}

// eventRound reads each account at most once for all plugins in one round.
type eventRound struct {
	stateDir string
	now      time.Time
	found    map[string][]plugins.Event
	failed   map[string]error
}

func newEventRound(stateDir string, now time.Time) *eventRound {
	return &eventRound{stateDir: stateDir, now: now, found: map[string][]plugins.Event{}, failed: map[string]error{}}
}

// next returns the events a check has not had, or none when it is not yet time
// to look again, and whether more are waiting than fit in one run.
func (r *eventRound) next(ctx context.Context, check extension.CheckManifest, chosen plugins.Check) (fresh []plugins.Event, more bool, err error) {
	var found []plugins.Event
	if check.On == "reply" || check.On == "task_done" {
		store, err := plugins.OpenEvents(r.stateDir)
		if err != nil {
			return nil, false, err
		}
		if found, err = store.Waiting(check.On); err != nil {
			return nil, false, err
		}
	} else {
		if r.now.Sub(chosen.Looked) < accountLookGap {
			return nil, false, nil
		}
		since := chosen.Since
		if early := chosen.Looked.Add(-accountLookGap); early.After(since) {
			since = early
		}
		key := fmt.Sprintf("%s %d %d", check.On, check.Lead(), since.Unix()/int64(accountLookGap/time.Second))
		if _, done := r.found[key]; !done && r.failed[key] == nil {
			r.found[key], r.failed[key] = accountEvents(ctx, r.stateDir, check, since, r.now)
		}
		if err := r.failed[key]; err != nil {
			return nil, false, err
		}
		found = r.found[key]
	}
	for _, event := range found {
		if chosen.Wants(event) {
			fresh = append(fresh, event)
		}
	}
	return fresh[:min(len(fresh), eventsPerRun)], len(fresh) > eventsPerRun, nil
}

func eventArguments(kind string, events []plugins.Event) (json.RawMessage, error) {
	items := make([]json.RawMessage, 0, len(events))
	for _, event := range events {
		items = append(items, event.Item)
	}
	return json.Marshal(map[string]any{"event": kind, "items": items})
}

// accountEvents reads new mail or meetings that are about to start, whole.
func accountEvents(ctx context.Context, stateDir string, check extension.CheckManifest, since, now time.Time) ([]plugins.Event, error) {
	settings, err := loadSettings()
	if err != nil {
		return nil, err
	}
	registry, err := connector.NewRegistry(settings.Connectors)
	if err != nil {
		return nil, err
	}
	trigger := &jobs.AccountTrigger{Kind: check.On}
	service := "Gmail"
	if check.On == "before_meeting" {
		service = "Google Calendar"
	}
	connection := ""
	for _, descriptor := range registry.List() {
		if bindAccountTriggerSource(trigger, descriptor) == nil {
			connection = descriptor.ID
			break
		}
	}
	if connection == "" {
		return nil, errWaiting("Connect " + service + " through Codex in Settings → Connections and this starts by itself.")
	}
	if err := checkWatchRead(registry, connector.PermissionSet(settings.ConnectorPermissions), connection, "read"); err != nil {
		return nil, errWaiting("Allow reading " + service + " without asking in Settings → Connections and this starts by itself.")
	}
	credentials, err := auth.New(stateDir)
	if err != nil {
		return nil, err
	}
	bridge, closeBridge := heldSubscriptionBridge()
	defer closeBridge()
	runtime := connector.Runtime{Subscription: bridge, Registry: registry, Credentials: credentials}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	read := func(tool string, arguments map[string]any) (map[string]any, error) {
		raw, err := json.Marshal(map[string]any{"tool": tool, "arguments": arguments})
		if err != nil {
			return nil, err
		}
		result, err := runtime.Invoke(ctx, action.Inspect, connection, "read", raw)
		if err != nil {
			return nil, err
		}
		return subscriptionDocument(result.Data)
	}
	if check.On == "before_meeting" {
		return meetingEvents(read, now, now.Add(check.Lead()))
	}
	return mailEvents(read, since, now)
}

type accountRead func(tool string, arguments map[string]any) (map[string]any, error)

func mailEvents(read accountRead, since, now time.Time) ([]plugins.Event, error) {
	document, err := read("gmail.search_emails", map[string]any{"query": "in:inbox after:" + strconv.FormatInt(since.Unix(), 10), "max_results": eventsPerSearch})
	if err != nil {
		return nil, err
	}
	list, ok := findList(document, "messages", "emails", "results")
	if !ok {
		return nil, errors.New("Gmail returned an unrecognized search result")
	}
	threads := map[string][]any{}
	var events []plugins.Event
	for _, entry := range list {
		message, ok := entry.(map[string]any)
		id := ""
		if ok {
			id = stringField(message, "id", "message_id", "messageId")
		}
		if id == "" {
			return nil, errors.New("Gmail returned a message without an ID")
		}
		// A search may shorten a message; its thread has it whole.
		if thread := stringField(message, "thread_id", "threadId"); thread != "" {
			if _, seen := threads[thread]; !seen {
				threads[thread] = nil
				if document, err := read(jobs.SubscriptionTriggerTools["reply_by"], map[string]any{"thread_id": thread, "max_messages": 100}); err == nil {
					threads[thread], _ = findList(document, "messages", "emails")
				}
			}
			for _, candidate := range threads[thread] {
				if whole, ok := candidate.(map[string]any); ok && stringField(whole, "id", "message_id", "messageId") == id {
					message = whole
				}
			}
		}
		event, err := accountEvent("new_mail", id, now, message)
		if err != nil {
			return nil, err
		}
		events = append(events, event)
	}
	slices.Reverse(events) // Gmail lists the newest first
	return events, nil
}

func meetingEvents(read accountRead, from, until time.Time) ([]plugins.Event, error) {
	document, err := read(jobs.SubscriptionTriggerTools["before_meeting"], map[string]any{"calendar_id": "primary",
		"time_min": from.UTC().Format(time.RFC3339), "time_max": until.UTC().Format(time.RFC3339), "max_results": eventsPerSearch})
	if err != nil {
		return nil, err
	}
	list, ok := findList(document, "events", "items", "results")
	if !ok {
		return nil, errors.New("Google Calendar returned an unrecognized event list")
	}
	var events []plugins.Event
	for _, entry := range list {
		meeting, ok := entry.(map[string]any)
		if !ok || stringField(meeting, "status") == "cancelled" {
			continue
		}
		start, err := time.Parse(time.RFC3339, eventStart(meeting))
		id := stringField(meeting, "id", "event_id", "eventId")
		if err != nil || id == "" || start.Before(from) || start.After(until) {
			continue
		}
		event, err := accountEvent("before_meeting", id+"@"+start.UTC().Format(time.RFC3339), from, meeting)
		if err != nil {
			return nil, err
		}
		events = append(events, event)
	}
	return events, nil
}

func accountEvent(kind, identity string, at time.Time, item any) (plugins.Event, error) {
	return plugins.NewEvent(fmt.Sprintf("%x", sha256.Sum256([]byte(identity))), kind, at, item)
}
