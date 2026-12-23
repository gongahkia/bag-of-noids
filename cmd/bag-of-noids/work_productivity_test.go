package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gongahkia/bag-of-noids/internal/action"
	"github.com/gongahkia/bag-of-noids/internal/inbox"
	"github.com/gongahkia/bag-of-noids/internal/jobs"
	"github.com/gongahkia/bag-of-noids/internal/knowledge"
	"github.com/gongahkia/bag-of-noids/internal/workrun"
)

func TestReplyDeadlineIgnoresOldDraftAndOtherSender(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	watch := &jobs.AccountTrigger{Kind: "reply_by", Connection: "google", Resource: "thread-1", Sender: "person@example.test", Since: now.Add(-time.Hour), Deadline: now}
	message := func(from string, at time.Time, label string) string {
		return fmt.Sprintf(`{"internalDate":%q,"labelIds":[%q],"payload":{"headers":[{"name":"From","value":%q}]}}`, fmt.Sprint(at.UnixMilli()), label, from)
	}
	base := strings.Join([]string{
		message("person@example.test", now.Add(-2*time.Hour), "INBOX"),
		message("person@example.test", now, "DRAFT"),
		message("Other <other@example.test>", now, "INBOX"),
	}, ",")
	read := func(data string) func(map[string]any) (json.RawMessage, error) {
		return func(args map[string]any) (json.RawMessage, error) {
			if args["resource_id"] != watch.Resource {
				t.Fatal("poll did not use the reviewed thread")
			}
			return json.RawMessage(`{"messages":[` + data + `]}`), nil
		}
	}
	before, err := observeAccountTrigger(watch, watch.Since, now.Add(-time.Minute), nil, read(base))
	if err != nil || before.finished || before.payload != "" {
		t.Fatalf("should wait until the deadline: %+v, %v", before, err)
	}
	missing, err := observeAccountTrigger(watch, watch.Since, now, nil, read(base))
	if err != nil || missing.finished || !strings.Contains(missing.payload, "Draft a follow-up") {
		t.Fatalf("should request a reviewable draft: %+v, %v", missing, err)
	}
	reply, err := observeAccountTrigger(watch, watch.Since, now, nil, read(base+","+message("Person <Person@example.test>", now, "INBOX")))
	if err != nil || !reply.finished || reply.payload != "" {
		t.Fatalf("matching reply must stop the watch quietly: %+v, %v", reply, err)
	}
	if _, err := observeAccountTrigger(watch, watch.Since, now, nil, func(map[string]any) (json.RawMessage, error) {
		return nil, errors.New("account offline")
	}); err == nil {
		t.Fatal("a failed read must never imply there was no reply")
	}
}

func TestAccountEventsUseExactScopeAndDoNotRepeat(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	calendar := &jobs.AccountTrigger{Kind: "before_meeting", Connection: "google", Resource: "selected-calendar", Minutes: 30}
	start := now.Add(20 * time.Minute)
	readEvent := func(args map[string]any) (json.RawMessage, error) {
		if args["calendar_id"] != calendar.Resource || args["time_min"] != now.Format(time.RFC3339) || args["time_max"] != now.Add(30*time.Minute).Format(time.RFC3339) {
			t.Fatalf("unexpected calendar scope: %v", args)
		}
		return json.RawMessage(fmt.Sprintf(`{"items":[{"id":"meeting","summary":"Lantern roadmap","start":{"dateTime":%q}},{"id":"cancelled","summary":"Cancelled project","status":"cancelled","start":{"dateTime":%q}},{"id":"all-day","start":{"date":"2026-12-01"}}]}`, start.Format(time.RFC3339), start.Format(time.RFC3339))), nil
	}
	first, err := observeAccountTrigger(calendar, now, now, nil, readEvent)
	if err != nil || !strings.Contains(first.payload, `"ids":["meeting"]`) || len(first.ids) != 1 || first.recallTerms != "Lantern roadmap" {
		t.Fatalf("event missed or wrong event included: %+v, %v", first, err)
	}
	prior := &jobs.Attempt{StartedAt: now, AccountTriggerIDs: first.ids}
	next, err := observeAccountTrigger(calendar, now, now, prior, readEvent)
	if err != nil || next.payload != "" {
		t.Fatalf("repeat prep: %+v, %v", next, err)
	}
	eventStart := start
	start = eventStart.Add(time.Minute)
	next, err = observeAccountTrigger(calendar, now, now, prior, readEvent)
	if err != nil || next.payload == "" {
		t.Fatalf("rescheduled occurrence missed: %+v, %v", next, err)
	}

	todo := &jobs.AccountTrigger{Kind: "new_task", Connection: "todoist", Resource: "one-project"}
	readTasks := func(tasks string) func(map[string]any) (json.RawMessage, error) {
		return func(args map[string]any) (json.RawMessage, error) {
			if args["resource_id"] != todo.Resource {
				t.Fatalf("wrong project: %v", args)
			}
			return json.RawMessage(`{"results":[` + tasks + `],"next_cursor":null}`), nil
		}
	}
	base, err := observeAccountTrigger(todo, now, now, nil, readTasks(`{"id":"existing"}`))
	if err != nil || base.payload != "" || len(base.ids) != 1 {
		t.Fatalf("first project check should establish a baseline: %+v %v", base, err)
	}
	update, err := observeAccountTrigger(todo, now, now, &jobs.Attempt{StartedAt: now, AccountTriggerIDs: base.ids}, readTasks(`{"id":"existing"},{"id":"new","content":"Lantern review"}`))
	if err != nil || !strings.Contains(update.payload, `"ids":["new"]`) || update.recallTerms != "Lantern review" {
		t.Fatalf("new task missed: %+v, %v", update, err)
	}
}

func TestAttentionSnoozeAndDigestUseLocalReceipts(t *testing.T) {
	c := followupControllerForTest(t)
	ctx := context.Background()
	now := time.Now().UTC()
	store, _ := inbox.Open(c.stateDir)
	entry, err := store.Add(inbox.Entry{ID: "needs-me", Kind: "job", Status: "completed", Title: "Review garden appointment", Summary: "Confirm the time.", OriginConversationID: c.request.ConversationID, CreatedAt: now})
	if err != nil {
		t.Fatal(err)
	}
	// The test moves the clock forward about an hour; schedule the digest
	// twelve hours away so its own slot never falls due inside that window.
	cron := fmt.Sprintf("0 %d * * *", (time.Now().Hour()+12)%24)
	value := map[string]any{"action": "create", "title": "Daily digest", "prompt": "Summarize attention.", "cron": cron, "attention_digest": true}
	definition := requireSchedule(t, c, value, "once")
	attempt := jobs.Attempt{ID: "digest-attempt", StartedAt: now}
	executed := executeJobContextWith(ctx, definition, attempt, c.stateDir, false, func(context.Context, jobs.Definition, string, ...string) (jobResult, error) {
		t.Fatal("local digest unexpectedly requested a reasoning model")
		return jobResult{}, nil
	})
	if executed.Status != "completed" || !strings.Contains(executed.Summary, entry.Title) {
		t.Fatalf("expected attention digest: %+v", executed)
	}
	if _, err := recordJobInbox(c.stateDir, definition, executed); err != nil {
		t.Fatal(err)
	}
	until := now.Add(time.Hour)
	valueJSON, _ := json.Marshal(map[string]any{"id": entry.ID, "expected_version": entry.ResolutionVersion, "until": until})
	snooze, err := c.Prepare(ctx, workrun.AppChange{ConversationID: c.request.ConversationID, Setting: "snooze_update", Value: valueJSON})
	if err != nil || !snooze.Review {
		t.Fatalf("snooze needs the exact review: %v", err)
	}
	if _, err := snooze.Apply(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := store.SnoozeReviewed(entry.ID, entry.ResolutionVersion, until.Add(time.Hour), now); err == nil {
		t.Fatal("stale review was accepted")
	}
	if digest := executeAttentionDigest(ctx, c.stateDir, attempt, now.Add(time.Minute)); digest.Status != "unchanged" {
		t.Fatalf("snoozed item or earlier digest recirculated: %+v", digest)
	}
	if digest := executeAttentionDigest(ctx, c.stateDir, attempt, until); digest.Status != "completed" || !strings.Contains(digest.Summary, entry.Title) {
		t.Fatalf("item did not resurface: %+v", digest)
	}
	if err := store.MarkRead(entry.ID, until.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if digest := executeAttentionDigest(ctx, c.stateDir, attempt, until.Add(time.Minute)); digest.Status != "unchanged" {
		t.Fatalf("read item kept resurfacing: %+v", digest)
	}
}

func TestChatRoutinePreviewAndEditKeepScheduledRevisionPinned(t *testing.T) {
	c := followupControllerForTest(t)
	ctx := context.Background()
	store, _ := knowledge.Open(c.stateDir)
	skill, err := store.AddSkillWithRoutine("prep", "Meeting prep", "Read {{topic}}.", &knowledge.Routine{
		Parameters: []knowledge.RoutineParameter{{Name: "topic", Description: "Subject"}},
		Effects:    []string{"read"}, MaxRequests: 3, MaxTokens: 4000,
	})
	if err != nil {
		t.Fatal(err)
	}
	schedule := createScheduleValue()
	schedule["routine"] = workrun.RoutineReference{Name: skill.ID, Revision: skill.Revision(), Parameters: map[string]string{"topic": "Q4"}}
	definition := requireSchedule(t, c, schedule, "once")
	query := workrun.AppQuery{Topic: "routines", ID: skill.ID, Examples: []map[string]string{{"topic": "Q4"}, {"topic": "{{raw}} evidence"}}}
	view, err := c.Inspect(ctx, query)
	if err != nil {
		t.Fatal(err)
	}
	previews := view.(map[string]any)["example_previews"].([]string)
	if len(previews) != 2 || previews[0] != "Read Q4." || previews[1] != "Read {{raw}} evidence." {
		t.Fatal("unexpected dry-run output", previews)
	}
	value, _ := json.Marshal(map[string]any{"id": skill.ID, "expected_revision": skill.Revision(), "body": "Read {{topic}} and list questions."})
	change := workrun.AppChange{ConversationID: c.request.ConversationID, Setting: "routine", Value: value}
	update, err := c.Prepare(ctx, change)
	if err != nil || !update.Review {
		t.Fatalf("routine edit was not reviewed: %v", err)
	}
	saved, _ := store.LoadSkill(skill.ID)
	if saved.Revision() != skill.Revision() {
		t.Fatal("preview changed the saved routine")
	}
	if _, err := update.Apply(ctx); err != nil {
		t.Fatal(err)
	}
	if _, _, err := workrun.ResolveScheduledRoutine(store, *definition.Routine, action.Inspect); err == nil {
		t.Fatal("scheduled work should need a new review after the routine changes")
	}
	if _, err := update.Apply(ctx); err == nil {
		t.Fatal("stale routine edit was accepted")
	}
}

func TestPhoneAlertHandoffKeepsPrivateContentOnHost(t *testing.T) {
	state := t.TempDir()
	secret := filepath.Join(state, "phone.token")
	if err := os.WriteFile(secret, []byte("ntfy_test_token\n"), 0600); err != nil {
		t.Fatal(err)
	}
	received := make(chan string, 2)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		received <- strings.Join([]string{r.Method, r.URL.Path, string(body), r.Header.Get("X-Click"), r.Header.Get("Authorization")}, "\n")
	}))
	defer server.Close()
	t.Setenv("BAG_OF_NOIDS_NTFY_URL", server.URL+"/private-topic")
	t.Setenv("BAG_OF_NOIDS_NTFY_TOKEN_FILE", secret)
	t.Setenv("BAG_OF_NOIDS_COMPANION_ORIGIN", "https://companion.example")
	config, err := loadPhoneNotifications()
	if err != nil {
		t.Fatal(err)
	}
	store, _ := inbox.Open(state)
	now := time.Now()
	entry, err := store.Add(inbox.Entry{Kind: "job", Status: "completed", Title: "Private project", Summary: "Private update body.", OriginConversationID: "work-owned-chat", CreatedAt: now})
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := config.deliver(context.Background(), server.Client(), store, now); err != nil {
			t.Fatal(err)
		}
	}
	if len(received) != 1 {
		t.Fatalf("expected one recorded phone handoff, received %d", len(received))
	}
	data := <-received
	for _, expected := range []string{"POST\n/private-topic", "https://companion.example/#chat=work-owned-chat", "Bearer ntfy_test_token"} {
		if !strings.Contains(data, expected) {
			t.Fatal("phone handoff lost required fields")
		}
	}
	if strings.Contains(data, entry.Title) || strings.Contains(data, entry.Summary) {
		t.Fatal("private content went to the push service")
	}
	result, _ := store.Load(entry.ID)
	if result.PhoneNotifiedAt.IsZero() || !result.ReadAt.IsZero() || !result.ResolvedAt.IsZero() {
		t.Fatal("handoff should be tracked separately from read and resolved receipts")
	}
}

func TestRecordedReplyStopsFurtherSchedulerClaims(t *testing.T) {
	c := followupControllerForTest(t)
	store, err := jobs.Open(c.stateDir)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Minute)
	storeSettings, err := c.settings.Load()
	if err != nil {
		t.Fatal(err)
	}
	contract, err := workContract(action.Draft, action.Forbid, artifactFlags{"follow-up.md"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	definition := jobs.Definition{
		Name: "Track reply", Objective: "Draft a missing reply follow-up", Enabled: true,
		SourcePath: c.request.SourcePath, Schedule: "* * * * *", Missed: "run_once", Timezone: storeSettings.JobDefaults.Timezone,
		Mode: action.Draft, Contract: contract,
		ConnectorIDs: []string{"gmail"}, ReadOperations: map[string][]string{"gmail": {"gmail_thread_get"}},
		AccountTrigger: &jobs.AccountTrigger{Kind: "reply_by", Connection: "gmail", Resource: "thread", Sender: "person@example.test", Since: now.Add(-time.Hour), Deadline: now.Add(time.Hour)},
	}
	definition, err = store.Save(definition)
	if err != nil {
		t.Fatal(err)
	}
	_, attempt, claimed, err := store.ClaimBegin(definition.ID, now)
	if err != nil || !claimed {
		t.Fatalf("first poll did not claim: %v", err)
	}
	attempt.Status, attempt.FinishedAt = "unchanged", time.Now().UTC()
	attempt.AccountTriggerDone = true
	attempt.NotificationPolicySHA256, _ = definition.CheckPolicyDigest()
	if err := store.Record(attempt); err != nil {
		t.Fatal(err)
	}
	if _, _, claimed, err := store.ClaimBegin(definition.ID, now.Add(time.Minute)); err != nil || claimed {
		t.Fatalf("a recorded matching reply must end future polling: claimed=%t err=%v", claimed, err)
	}
}
