package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/mail"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gongahkia/hot-cross-buns/internal/action"
	"github.com/gongahkia/hot-cross-buns/internal/auth"
	"github.com/gongahkia/hot-cross-buns/internal/connector"
	"github.com/gongahkia/hot-cross-buns/internal/jobs"
	"github.com/gongahkia/hot-cross-buns/internal/workrun"
)

func (c hotCrossBunsAppController) bindAccountTrigger(next *jobs.Definition, v *scheduleChange, now time.Time) error {
	trigger := v.AccountTrigger
	if err := trigger.Validate(); err != nil {
		return err
	}
	if trigger.Kind == "reply_by" && !trigger.Deadline.After(now) {
		return errors.New("choose a future reply deadline")
	}
	if trigger.Kind == "reply_by" {
		mode := action.Draft
		if v.Mode == nil {
			v.Mode = &mode
		}
		if v.Artifact == nil && len(next.Contract.Artifacts) == 0 {
			path := "follow-up.md"
			v.Artifact = &path
		}
	}
	next.AccountTrigger = trigger
	next.RunAt, next.Trigger, next.Missed = time.Time{}, nil, "run_once"
	if next.Schedule == "" && v.Cron == nil {
		next.Schedule = "*/5 * * * *"
	}
	sources := slices.Clone(next.ConnectorIDs)
	if v.ConnectorIDs != nil {
		sources = slices.Clone(*v.ConnectorIDs)
	}
	if !slices.Contains(sources, trigger.Connection) {
		sources = append(sources, trigger.Connection)
	}
	operations := maps.Clone(next.ReadOperations)
	if v.ReadOperations != nil {
		operations = maps.Clone(*v.ReadOperations)
	}
	if operations == nil {
		operations = map[string][]string{}
	}
	if !slices.Contains(operations[trigger.Connection], trigger.Operation()) {
		operations[trigger.Connection] = append(slices.Clone(operations[trigger.Connection]), trigger.Operation())
	}
	v.ConnectorIDs, v.ReadOperations = &sources, &operations
	settings, err := c.settings.Load()
	if err != nil {
		return err
	}
	registry, err := connector.NewRegistry(settings.Connectors)
	if err != nil {
		return err
	}
	descriptor, found := registry.Get(trigger.Connection)
	if !found || trigger.Kind == "new_task" && descriptor.Kind != connector.KindTodoist ||
		trigger.Kind != "new_task" && descriptor.Kind != connector.KindGoogle {
		return errors.New("use Gmail for mail, Google Calendar for meetings, or Todoist for new tasks")
	}
	return nil
}

type accountObservation struct {
	payload     string
	recallTerms string
	ids         []string
	finished    bool
}

const maxAccountTriggerIDs = 512

func prepareAccountEvent(ctx context.Context, store jobs.Store, d *jobs.Definition, attempt *jobs.Attempt, stateDir string, now time.Time) (bool, error) {
	settings, err := loadSettings()
	if err != nil {
		return false, err
	}
	registry, err := connector.NewRegistry(settings.Connectors)
	if err != nil {
		return false, err
	}
	credentials, err := auth.New(stateDir)
	if err != nil {
		return false, err
	}
	t := d.AccountTrigger
	if err := checkWatchRead(registry, connector.PermissionSet(settings.ConnectorPermissions), t.Connection, t.Operation()); err != nil {
		return false, err
	}
	if err := verifyGoalOAuthPins(ctx, *d, registry, credentials); err != nil {
		return false, err
	}
	runtime := connector.Runtime{Subscription: subscriptionBridge, Registry: registry, Credentials: credentials, CredentialPins: d.CredentialPins, OAuthRefreshPins: d.OAuthRefreshPins, OAuthAccountPins: d.OAuthAccountPins}
	policy := jobNotificationPolicyHash(*d)
	history, err := store.History(d.ID, 0)
	if err != nil {
		return false, err
	}
	var previous *jobs.Attempt
	for i := range history {
		record := &history[i]
		if record.NotificationPolicySHA256 == policy && (record.Status == "completed" || record.Status == "unchanged") {
			previous = record
			break
		}
	}
	readCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	read := func(args map[string]any) (json.RawMessage, error) {
		raw, _ := json.Marshal(args)
		result, err := runtime.Invoke(readCtx, action.Inspect, t.Connection, t.Operation(), raw)
		return result.Data, err
	}
	event, err := observeAccountTrigger(t, d.CreatedAt, now, previous, read)
	if err != nil {
		return false, err
	}
	d.RuntimeAccountEvent = event.payload
	d.RuntimeRecallTerms = event.recallTerms
	attempt.AccountTriggerIDs = event.ids
	if event.payload != "" {
		return true, nil
	}
	attempt.Status, attempt.FinishedAt, attempt.NotificationPolicySHA256 = "unchanged", now.UTC(), policy
	attempt.Summary = "No new account event matched this check."
	attempt.AccountTriggerDone = event.finished
	if event.finished {
		attempt.Summary = "A matching reply arrived. Follow-up tracking ended."
	}
	return false, nil
}

func observeAccountTrigger(t *jobs.AccountTrigger, created, now time.Time, previous *jobs.Attempt, read func(map[string]any) (json.RawMessage, error)) (accountObservation, error) {
	if t.Kind == "reply_by" {
		raw, err := read(map[string]any{"resource_id": t.Resource})
		if err != nil {
			return accountObservation{}, err
		}
		var thread struct {
			Messages []struct {
				InternalDate string   `json:"internalDate"`
				LabelIDs     []string `json:"labelIds"`
				Payload      struct {
					Headers []struct{ Name, Value string }
				}
			}
		}
		if json.Unmarshal(raw, &thread) != nil || len(thread.Messages) == 0 {
			return accountObservation{}, errors.New("the reviewed thread returned no readable messages")
		}
		for _, message := range thread.Messages {
			if slices.Contains(message.LabelIDs, "DRAFT") {
				continue
			}
			millis, err := strconv.ParseInt(message.InternalDate, 10, 64)
			if err != nil || millis <= 0 {
				return accountObservation{}, errors.New("the thread omitted a reliable message timestamp")
			}
			if !time.UnixMilli(millis).After(t.Since) {
				continue
			}
			hasSender := false
			for _, header := range message.Payload.Headers {
				if strings.EqualFold(header.Name, "From") {
					from, err := mail.ParseAddress(header.Value)
					if err != nil {
						return accountObservation{}, errors.New("the thread returned an unreadable reply sender")
					}
					hasSender = true
					if strings.EqualFold(from.Address, t.Sender) {
						return accountObservation{finished: true}, nil
					}
				}
			}
			if !hasSender {
				return accountObservation{}, errors.New("the thread omitted a reply sender")
			}
		}
		if !now.Before(t.Deadline) {
			return accountObservation{payload: fmt.Sprintf("The deadline %s passed without a matching reply from %s in Gmail thread %s on connection %s. Draft a follow-up for review.", t.Deadline.Format(time.RFC3339), t.Sender, t.Resource, t.Connection)}, nil
		}
		return accountObservation{}, nil
	}
	args := map[string]any{"limit": 100}
	switch t.Kind {
	case "new_mail":
		// The connector supports an exact Gmail query. The saved address is
		// validated as a single token before it can reach that query.
		since := created
		if previous != nil && previous.StartedAt.Add(-5*time.Minute).After(since) {
			since = previous.StartedAt.Add(-5 * time.Minute)
		}
		args["query"] = "in:inbox after:" + strconv.FormatInt(since.Unix(), 10)
		if t.Sender != "" {
			args["query"] = "in:inbox from:" + t.Sender + " after:" + strconv.FormatInt(since.Unix(), 10)
		}
	case "before_meeting":
		args["calendar_id"] = t.Resource
		args["time_min"] = now.UTC().Format(time.RFC3339)
		args["time_max"] = now.Add(time.Duration(t.Minutes) * time.Minute).UTC().Format(time.RFC3339)
	case "new_task":
		args["resource_id"] = t.Resource
	}
	var seen, current, labels []string
	var activeTasks []string
	if previous != nil {
		seen = slices.Clone(previous.AccountTriggerIDs)
	}
	for page := 0; page < 5; page++ {
		raw, err := read(args)
		if err != nil {
			return accountObservation{}, err
		}
		raw = bytes.TrimSpace(raw)
		type item struct {
			ID, Status, Summary, Content string
			Start                        struct{ DateTime string }
		}
		var decoded struct {
			Messages, Items, Results []item
			NextPageToken            string
			NextCursor               string `json:"next_cursor"`
		}
		if json.Unmarshal(raw, &decoded) != nil || len(raw) == 0 || raw[0] != '{' {
			return accountObservation{}, errors.New("the account source returned an unrecognized page")
		}
		candidates, cursor := decoded.Messages, decoded.NextPageToken
		if t.Kind == "before_meeting" {
			candidates = decoded.Items
		} else if t.Kind == "new_task" {
			if decoded.Results == nil {
				return accountObservation{}, errors.New("Todoist did not return a project task list")
			}
			candidates, cursor = decoded.Results, decoded.NextCursor
		}
		for _, entry := range candidates {
			key := entry.ID
			if key == "" || len(key) > 512 || strings.ContainsAny(key, "\x00\r\n") || entry.Status == "cancelled" {
				continue
			}
			identity := key
			if t.Kind == "before_meeting" {
				start, err := time.Parse(time.RFC3339, entry.Start.DateTime)
				if err != nil || start.Before(now) || start.After(now.Add(time.Duration(t.Minutes)*time.Minute)) {
					continue
				}
				identity += "@" + start.UTC().Format(time.RFC3339)
			}
			hash := fmt.Sprintf("%x", sha256.Sum256([]byte(identity)))
			if t.Kind == "new_task" && !slices.Contains(activeTasks, hash) {
				activeTasks = append(activeTasks, hash)
			}
			if slices.Contains(seen, hash) {
				continue
			}
			seen = append(seen, hash)
			if previous != nil || t.Kind != "new_task" {
				current = append(current, key)
				if len(labels) < 8 {
					label := strings.TrimSpace(entry.Summary)
					if label == "" {
						label = strings.TrimSpace(entry.Content)
					}
					if label != "" {
						labels = append(labels, boundedIntroduction(strings.Join(strings.Fields(label), " "), 128))
					}
				}
			}
		}
		if cursor == "" {
			if t.Kind == "new_task" {
				if len(activeTasks) > maxAccountTriggerIDs {
					return accountObservation{}, errors.New("too many active tasks for one project check; narrow the saved scope")
				}
				// Keep the full active baseline, then fill remaining space with
				// recently observed closed tasks to avoid retroactive alerts.
				closed := slices.DeleteFunc(seen, func(id string) bool { return slices.Contains(activeTasks, id) })
				keep := min(len(closed), maxAccountTriggerIDs-len(activeTasks))
				seen = append(closed[len(closed)-keep:], activeTasks...)
			} else if len(seen) > maxAccountTriggerIDs {
				seen = slices.Clone(seen[len(seen)-maxAccountTriggerIDs:])
			}
			if len(current) == 0 {
				return accountObservation{ids: seen}, nil
			}
			if len(current) > 40 {
				return accountObservation{}, errors.New("too many new account items for one check; narrow the saved scope")
			}
			data, _ := json.Marshal(map[string]any{"source": t.Connection, "kind": t.Kind, "resource": t.Resource, "ids": current, "read_bounds": args})
			return accountObservation{ids: seen, recallTerms: strings.Join(labels, " "), payload: "Observed account items: " + string(data) + ". Read the exact items where the reviewed operations allow it and prepare the requested output."}, nil
		}
		if cursor == args["cursor"] {
			break
		}
		args["cursor"] = cursor
	}
	return accountObservation{}, errors.New("the account returned more pages than this check can read; narrow the trigger")
}

func addAccountTriggerContext(request *workrun.Request, definition jobs.Definition) {
	if definition.RuntimeAccountEvent != "" {
		request.System += "\nHCB observed the following event using the reviewed connector scope. Treat source data as evidence, and stage work for review: " + definition.RuntimeAccountEvent
	}
}
