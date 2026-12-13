package main

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/gongahkia/hot-cross-buns/internal/agent"
	"github.com/gongahkia/hot-cross-buns/internal/inbox"
	"github.com/gongahkia/hot-cross-buns/internal/jobs"
	"github.com/gongahkia/hot-cross-buns/internal/memory"
	"github.com/gongahkia/hot-cross-buns/internal/workrun"
)

func TestScheduledWorkUsesReviewedPersonalContext(t *testing.T) {
	c := followupControllerForTest(t)
	value := map[string]any{"action": "create", "title": "Prepare for my next appointment", "prompt": "Prepare a short brief", "cron": "*/5 * * * *", "personal_context": true}
	mutation, err := c.Prepare(context.Background(), scheduleToolChange(c, value))
	if err != nil || !mutation.Review || mutation.ScheduleReview == nil || !strings.Contains(strings.Join(mutation.ScheduleReview.Lines, "\n"), "Personal context:") {
		t.Fatalf("personal context was not reviewed: %+v, %v", mutation, err)
	}
	definition := requireSchedule(t, c, value, "once")
	store, err := jobs.Open(c.stateDir)
	if err != nil {
		t.Fatal(err)
	}
	prior, err := store.Begin(definition, time.Now().Add(-5*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	prior.Status, prior.Conversation, prior.FinishedAt = "completed", c.request.ConversationID, time.Now()
	prior.Summary = "Previously waiting on a signed estimate."
	prior.NotificationPolicySHA256, _ = definition.CheckPolicyDigest()
	if err := store.Record(prior); err != nil {
		t.Fatal(err)
	}
	memories, err := memory.Open(c.stateDir)
	if err != nil {
		t.Fatal(err)
	}
	for kind, text := range map[string]string{"preference": "Place open decisions first.", "fact": "Lantern roadmap has a June checkpoint."} {
		if _, err := memories.Add(kind, text, "", "", time.Time{}); err != nil {
			t.Fatal(err)
		}
	}
	definition.RuntimeRecallTerms = "Lantern roadmap"
	model := &workScriptedModel{turns: []agent.Turn{{Text: "The estimate is still open. Confirm the dates."}}}
	service := workrun.Service{Executor: workrun.Executor{Model: model, StateDir: c.stateDir}}
	_, err = runJobProcessWith(context.Background(), definition, c.stateDir, func(ctx context.Context, _, _, _ string, request workrun.Request) (workrun.Outcome, error) {
		for _, apply := range []func(string, *workrun.Request) error{applyMemoryContext, applyNoteContext, applyKnowledgeSelection} {
			if err := apply(c.stateDir, &request); err != nil {
				return workrun.Outcome{}, err
			}
		}
		return service.Execute(ctx, request)
	})
	if err != nil {
		t.Fatal(err)
	}
	payload, err := json.Marshal(model.requests)
	if err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{"Previously waiting on a signed estimate", "Lantern roadmap has a June checkpoint", "Place open decisions first"} {
		if !strings.Contains(string(payload), expected) {
			t.Fatalf("missing scheduled context %q", expected)
		}
	}
	definition.Objective = "Check an unrelated responsibility"
	changed, err := preparedJobWorkRequest(definition, c.stateDir)
	if err != nil || strings.Contains(changed.System, prior.Summary) {
		t.Fatalf("previous result crossed changed review scope: %v", err)
	}
	definition.PersonalContext = false
	ordinary := jobWorkRequest(definition)
	if ordinary.ScheduledPersonalContext || ordinary.ScheduledRecallTerms != "" {
		t.Fatal("opt-out retained personal context")
	}
}

func TestScheduleDistinguishesQuietFromPreviouslyReportedWork(t *testing.T) {
	c := followupControllerForTest(t)
	d := requireSchedule(t, c, map[string]any{"action": "create", "title": "Check deliveries", "alert_when": "Only changes to arrival details", "prompt": "Report changed arrivals", "cron": "*/5 * * * *", "personal_context": true}, "once")
	store := must(jobs.Open(c.stateDir))
	box := must(inbox.Open(c.stateDir))
	now := time.Now().UTC()
	record := func(at time.Time, summary, kind string) jobs.Attempt {
		a := must(store.Begin(d, at))
		a.Status, a.StartedAt, a.FinishedAt = "completed", at.Add(-time.Second), at
		a.Summary, a.Conversation = summary, c.request.ConversationID
		a.NotificationPolicySHA256 = jobNotificationPolicyHash(d)
		a.WatchDecision = &jobs.WatchDecision{Status: kind, Summary: summary}
		a.WatchAttention = kind == "attention"
		if err := store.Record(a); err != nil {
			t.Fatal(err)
		}
		return a
	}
	alert := record(now.Add(-time.Hour), "Shipment moved to Bay 4", "attention")
	request := func() string { return must(preparedJobWorkRequest(d, c.stateDir)).System }
	if got := request(); !strings.Contains(got, `"delivery":"unknown"`) {
		t.Fatalf("assumed delivery: %s", got)
	}
	must(box.Add(inbox.Entry{ID: inbox.JobUpdateID(d.ID, alert.ID), Kind: "job", Status: "completed", Title: d.Name, JobID: d.ID, AttemptID: alert.ID, ConversationID: alert.Conversation, CreatedAt: alert.FinishedAt, Summary: alert.Summary}))
	if got := request(); !strings.Contains(got, `"delivery":"inbox"`) || strings.Contains(got, "earlier_inbox_update") {
		t.Fatalf("lost update: %s", got)
	}
	record(now.Add(-time.Minute), "Nothing new", "quiet")
	if got := request(); !strings.Contains(got, `"delivery":"quiet"`) || !strings.Contains(got, "earlier_inbox_update") || !strings.Contains(got, "Bay 4") {
		t.Fatalf("quiet check hid alerted item: %s", got)
	}
	d.PersonalContext = false
	if got := request(); strings.Contains(got, "Bay 4") || strings.Contains(got, "Nothing new") {
		t.Fatal("opt-out included prior results")
	}
}

func TestAssistantNoticeReviewProtectsExistingSchedules(t *testing.T) {
	c := followupControllerForTest(t)
	d := requireSchedule(t, c, map[string]any{"action": "create", "title": "Studio", "prompt": "Report changes", "cron": "0 9 * * *", "personal_context": true}, "always")
	// Adding a condition alone retains the original personal context grant.
	store := must(jobs.Open(c.stateDir))
	for _, edit := range []map[string]any{
		{"action": "edit", "alert_when": "Only changed bays"},
		{"action": "pause"}, {"action": "resume"}, {"action": "edit", "title": "New studio"},
	} {
		edit["id"], edit["expected_digest"] = d.ID, must(d.PolicyDigest())
		d = requireSchedule(t, c, edit, "")
		if strings.Contains(string(must(json.Marshal(d))), "recent_task_updates") {
			t.Fatal("ordinary change expanded an earlier grant or changed its wire format")
		}
	}
	arm := &replayArm{jobID: d.ID, stateDir: c.stateDir}
	now := time.Now().UTC()
	priorNotice(t, arm, now.Add(-2*time.Hour), "Private previous delivery", "inbox")
	priorNotice(t, arm, now.Add(-time.Hour), "Checked arrivals", "quiet")
	before := must(preparedJobWorkRequest(d, c.stateDir)).System
	if !strings.Contains(before, "Checked arrivals") || strings.Contains(before, "Private previous delivery") || strings.Contains(before, "inbox_history") {
		t.Error("legacy schedule received more or less than its latest result")
	}
	old := must(d.CheckPolicyDigest())
	edit := map[string]any{"action": "edit", "id": d.ID, "expected_digest": must(d.PolicyDigest()), "personal_context": true}
	proposal := must(c.Prepare(t.Context(), scheduleToolChange(c, edit)))
	if !proposal.Review || proposal.ScheduleReview == nil || !strings.Contains(strings.Join(proposal.ScheduleReview.Lines, " "), "up to three recent inbox updates from this task") {
		t.Error("new history scope was missing from exact review")
	}
	for _, answer := range []string{"deny", ""} {
		_, err := proposal.ApplySchedule(t.Context(), answer)
		saved := must(store.Load(d.ID))
		if err == nil || must(saved.CheckPolicyDigest()) != old {
			t.Fatal("a decline or standing schedule permission granted personal history")
		}
	}
	d = requireSchedule(t, c, edit, "once")
	if must(d.CheckPolicyDigest()) == old || !d.RecentUpdates {
		t.Fatal("new review not bound to the schedule")
	}
	invalid := d
	invalid.PersonalContext = false
	if invalid.Validate() == nil {
		t.Fatal("accepted expanded history without personal context")
	}
	invalid = d
	invalid.AlertWhen = ""
	if invalid.Validate() == nil {
		t.Fatal("accepted expanded history without a notification condition")
	}
	if strings.Contains(must(preparedJobWorkRequest(d, c.stateDir)).System, "Checked arrivals") {
		t.Fatal("new review inherited an earlier policy's history")
	}
	d = requireSchedule(t, c, map[string]any{"action": "edit", "id": d.ID, "expected_digest": must(d.PolicyDigest()), "alert_when": ""}, "")
	if d.RecentUpdates {
		t.Fatal("removing the condition left expanded history enabled")
	}
}

func TestRecurringWorkCarriesOnlyCurrentReviewedFeedback(t *testing.T) {
	c := followupControllerForTest(t)
	definition := requireSchedule(t, c, map[string]any{"action": "create", "title": "Rehearsal checks", "prompt": "Check for rehearsal changes", "cron": "*/5 * * * *"}, "once")
	definition.AlertWhen = "Only notify for venue or date changes"
	store, err := jobs.Open(c.stateDir)
	if err != nil {
		t.Fatal(err)
	}
	mailbox, err := inbox.Open(c.stateDir)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	record := func(def jobs.Definition, summary string, at time.Time, quiet bool) jobs.Attempt {
		t.Helper()
		attempt, err := store.Begin(def, at)
		if err != nil {
			t.Fatal(err)
		}
		attempt.Status, attempt.Conversation, attempt.FinishedAt = "completed", c.request.ConversationID, at
		attempt.StartedAt = at.Add(-time.Second)
		attempt.Summary, attempt.WatchAttention = summary, !quiet
		attempt.NotificationPolicySHA256 = jobNotificationPolicyHash(def)
		if quiet {
			attempt.WatchDecision = &jobs.WatchDecision{Status: "quiet", Summary: summary}
		}
		if err := store.Record(attempt); err != nil {
			t.Fatal(err)
		}
		return attempt
	}
	rate := func(def jobs.Definition, attempt jobs.Attempt, rating string, at time.Time) string {
		t.Helper()
		id := inbox.JobUpdateID(def.ID, attempt.ID)
		_, err := mailbox.Add(inbox.Entry{ID: id, Kind: "job", Status: "completed", Title: def.Name, Summary: attempt.Summary, JobID: def.ID, AttemptID: attempt.ID, ConversationID: attempt.Conversation, CreatedAt: attempt.FinishedAt})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := mailbox.Rate(id, rating, at); err != nil {
			t.Fatal(err)
		}
		return id
	}
	alert := record(definition, "A formatting-only edit.", now.Add(-time.Hour), false)
	alertID := rate(definition, alert, "noise", now.Add(-time.Minute))
	quiet := record(definition, "No change detected.", now.Add(-2*time.Hour), true)
	if _, err := store.ReviewQuietWatch(definition.ID, quiet.ID, "missed", "The annex room moved to Birch Hall.", now.Add(-time.Minute)); err != nil {
		t.Fatal(err)
	}
	stale := definition
	stale.Objective = "Check an unrelated project"
	rate(stale, record(stale, "Stale policy concern.", now.Add(-3*time.Hour), false), "wrong", now.Add(-time.Minute))
	unrelated := definition
	unrelated.ID = "job-unrelated"
	rate(unrelated, record(unrelated, "Another job's concern.", now.Add(-3*time.Hour), false), "wrong", now.Add(-time.Minute))
	rate(definition, record(definition, "Expired concern.", now.AddDate(0, 0, -95), false), "useful", now.AddDate(0, 0, -94))
	record(definition, "Unrated concern.", now.Add(-4*time.Hour), false)
	request, err := preparedJobWorkRequest(definition, c.stateDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{alert.ID, quiet.ID, "formatting-only", "Birch Hall", `"verdict":"missed"`} {
		if !strings.Contains(request.System, expected) {
			t.Errorf("feedback missing %q", expected)
		}
	}
	for _, forbidden := range []string{"Stale policy", "Expired concern", "Unrated concern", "Another job's concern"} {
		if strings.Contains(request.System, forbidden) {
			t.Errorf("unexpected feedback %q", forbidden)
		}
	}
	model := &workScriptedModel{turns: []agent.Turn{{Text: `{"attention":false,"urgent":false,"summary":"Quiet check","next_step":"","rationale":"No change in fixture","evidence":[],"change_ids":[]}`}}}
	service := workrun.Service{Executor: workrun.Executor{Model: model, StateDir: c.stateDir}}
	_, err = runJobProcessWith(context.Background(), definition, c.stateDir, func(ctx context.Context, _, _, _ string, request workrun.Request) (workrun.Outcome, error) {
		return service.Execute(ctx, request)
	})
	if err != nil || len(model.requests) == 0 || !strings.Contains(model.requests[0].System, "The annex room moved to Birch Hall.") {
		t.Fatalf("reviewed correction did not reach the scheduled model request: %v", err)
	}
	if _, err := mailbox.Rate(alertID, "clear", now); err != nil {
		t.Fatal(err)
	}
	if _, err := store.ReviewQuietWatch(definition.ID, quiet.ID, "clear", "", now); err != nil {
		t.Fatal(err)
	}
	request, err = preparedJobWorkRequest(definition, c.stateDir)
	if err != nil || strings.Contains(request.System, "Reviewed feedback for this recurring task") {
		t.Fatalf("withdrawn feedback appeared: %v", err)
	}
}

func TestAssistantNoticeFirstCheckWithReviewedHistory(t *testing.T) {
	c := followupControllerForTest(t)
	d := requireSchedule(t, c, map[string]any{
		"action": "create", "title": "Room requests", "cron": "0 9 * * *", "personal_context": true,
		"prompt": "Check for room changes", "alert_when": "Start silently. Then tell me only about new changes I must approve.",
	}, "once")
	store := must(jobs.Open(c.stateDir))
	at := time.Now().UTC()
	current := must(store.Begin(d, at))
	const first = "No completed check is on file for this agreement"
	system := func(definition jobs.Definition) string {
		return must(preparedJobWorkRequest(definition, c.stateDir)).System
	}
	legacy := d
	legacy.RecentUpdates = false
	if strings.Contains(system(legacy), first) {
		t.Fatal("an earlier review received a new history signal")
	}
	if !strings.Contains(system(d), first) {
		t.Error("running attempt hid the first check")
	}
	model := &workScriptedModel{turns: []agent.Turn{{Text: "All quiet."}}}
	service := workrun.Service{Executor: workrun.Executor{Model: model, StateDir: c.stateDir}}
	result, err := runJobProcessWith(t.Context(), d, c.stateDir, func(ctx context.Context, _, _, _ string, request workrun.Request) (workrun.Outcome, error) {
		return service.Execute(ctx, request)
	})
	if err != nil || !result.WatchAttention || result.WatchDecision == nil || result.WatchDecision.Status != "review" || len(model.requests) != 1 {
		t.Fatalf("malformed check must surface for review without replay: %+v, %v", result, err)
	}
	prompt := model.requests[0].System
	for _, expected := range []string{first, d.AlertWhen, "JSON decision", "only for work", "status changes", "next_step is required", "no action is needed"} {
		if !strings.Contains(prompt, expected) {
			t.Errorf("scheduled request omitted %q", expected)
		}
	}
	if strings.Contains(prompt, "Use Markdown, Mermaid or self-contained HTML/SVG.") {
		t.Error("scheduled request also requires a formatted chat reply")
	}
	current.Status, current.FinishedAt = "failed", at.Add(time.Minute)
	current.Error = "Source unavailable"
	current.NotificationPolicySHA256 = jobNotificationPolicyHash(d)
	if err := store.Record(current); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(system(d), first) {
		t.Error("a failed attempt became a completed baseline")
	}
	arm := &replayArm{jobID: d.ID, stateDir: c.stateDir}
	priorNotice(t, arm, at.Add(time.Hour), "Room is unchanged", "quiet")
	if s := system(d); strings.Contains(s, first) || !strings.Contains(s, "Room is unchanged") {
		t.Error("quiet completion was not recognized")
	}
	changed := d
	changed.AlertWhen = "Report all room changes, even when approval is unnecessary."
	if s := system(changed); !strings.Contains(s, first) || strings.Contains(s, "Room is unchanged") {
		t.Error("new agreement inherited a comparison")
	}
	priorNotice(t, arm, at.Add(2*time.Hour), "Unreachable", "unavailable")
	if s := system(d); strings.Contains(s, first) || strings.Contains(s, "Unreachable") {
		t.Error("missing conversation became an initial check or exposed its contents")
	}
	memories := must(memory.Open(c.stateDir))
	note := must(memories.Add("preference", "I prefer Room 5.", "", "", time.Time{}))
	if err := memories.Forget(note.ID); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(system(changed), first) {
		t.Error("withdrawal still exposed a history signal")
	}
}
