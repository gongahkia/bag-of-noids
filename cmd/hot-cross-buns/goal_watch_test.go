package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gongahkia/hot-cross-buns/internal/action"
	"github.com/gongahkia/hot-cross-buns/internal/agent"
	"github.com/gongahkia/hot-cross-buns/internal/artifact"
	"github.com/gongahkia/hot-cross-buns/internal/connector"
	"github.com/gongahkia/hot-cross-buns/internal/goal"
	"github.com/gongahkia/hot-cross-buns/internal/inbox"
	"github.com/gongahkia/hot-cross-buns/internal/jobs"
	"github.com/gongahkia/hot-cross-buns/internal/suggestion"
	"github.com/gongahkia/hot-cross-buns/internal/workrun"
	"github.com/gongahkia/hot-cross-buns/internal/workspace"
)

func TestGoalWatchChangedSourceIsQuietAcrossRestart(t *testing.T) {
	state, source := t.TempDir(), t.TempDir()
	t.Setenv("HOT_CROSS_BUNS_STATE_DIR", state)
	if err := os.WriteFile(filepath.Join(source, "venue.txt"), []byte("Venue A available\n"), 0600); err != nil {
		t.Fatal(err)
	}
	goals, err := goal.Open(state)
	if err != nil {
		t.Fatal(err)
	}
	record, err := goals.Add("Plan offsite", "Confirm a venue", source)
	if err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	if err := goalCommand([]string{"watch", record.ID, "--task", "Watch venue changes"}, &output); err != nil {
		t.Fatal(err)
	}
	store, err := jobs.Open(state)
	if err != nil {
		t.Fatal(err)
	}
	definitions, err := store.List()
	if err != nil || len(definitions) != 1 || !definitions[0].GoalWatch || !definitions[0].ChangeOnly || definitions[0].Mode != action.Inspect {
		t.Fatalf("watch definition = %#v, %v", definitions, err)
	}
	now := time.Now().UTC().Truncate(time.Minute).Add(time.Minute)
	calls := 0
	execute := func(_ context.Context, _ jobs.Definition, _ string, _ ...string) (jobResult, error) {
		calls++
		return jobResult{Status: "completed", Summary: "Venue A is available", ResultSHA256: "initial", WatchAttention: false}, nil
	}
	runDueJobsContextWith(context.Background(), store, state, false, now, execute)
	if calls != 1 {
		t.Fatalf("first watch called model %d times", calls)
	}
	mailbox, err := inbox.Open(state)
	if err != nil {
		t.Fatal(err)
	}
	entries, err := mailbox.List(false, 0)
	if err != nil || len(entries) != 0 {
		t.Fatalf("quiet watch inbox = %#v, %v", entries, err)
	}
	// A new store models a supervisor restart. No input change means no call.
	store, err = jobs.Open(state)
	if err != nil {
		t.Fatal(err)
	}
	runDueJobsContextWith(context.Background(), store, state, false, now.Add(time.Minute), execute)
	if calls != 1 {
		t.Fatalf("unchanged restart called model %d times", calls)
	}
	if err := os.WriteFile(filepath.Join(source, "venue.txt"), []byte("Venue A cancelled; Venue B available\n"), 0600); err != nil {
		t.Fatal(err)
	}
	execute = func(_ context.Context, _ jobs.Definition, _ string, _ ...string) (jobResult, error) {
		calls++
		return jobResult{Status: "completed", Summary: "Venue A cancelled; review Venue B and a reply draft", ResultSHA256: "changed", WatchAttention: true, Urgent: true}, nil
	}
	runDueJobsContextWith(context.Background(), store, state, false, now.Add(2*time.Minute), execute)
	entries, err = mailbox.List(false, 0)
	if err != nil || len(entries) != 1 || entries[0].GoalID != record.ID || !entries[0].Urgent || calls != 2 {
		t.Fatalf("changed watch inbox = %#v; calls=%d; err=%v", entries, calls, err)
	}
	runDueJobsContextWith(context.Background(), store, state, false, now.Add(3*time.Minute), execute)
	entries, err = mailbox.List(false, 0)
	if err != nil || len(entries) != 1 || calls != 2 {
		t.Fatalf("duplicate after unchanged minute: entries=%#v calls=%d err=%v", entries, calls, err)
	}
	history, err := store.History(definitions[0].ID, 0)
	if err != nil || len(history) != 4 || history[0].Status != "unchanged" || !history[1].Urgent {
		t.Fatalf("watch attempts = %#v, %v", history, err)
	}
}

func TestGoalWatchHashCrossesDueTimeOnce(t *testing.T) {
	state, source := t.TempDir(), t.TempDir()
	goals, err := goal.Open(state)
	if err != nil {
		t.Fatal(err)
	}
	record, err := goals.Add("Plan offsite", "", source)
	if err != nil {
		t.Fatal(err)
	}
	due := time.Now().UTC().Add(5 * time.Minute)
	plan, err := goals.ApplyPlanChange(record.ID, goal.PlanChange{Kind: "add_step", ExpectedRevision: 0, Title: "Confirm venue", DueAt: due})
	if err != nil {
		t.Fatal(err)
	}
	_, err = goals.ApplyPlanChange(record.ID, goal.PlanChange{Kind: "set_next_review", ExpectedRevision: plan.Revision, NextReviewAt: due})
	if err != nil {
		t.Fatal(err)
	}
	d := jobs.Definition{GoalID: record.ID, GoalWatch: true, ChangeOnly: true, RefreshSnapshot: true, SourcePath: source, Objective: "Watch"}
	before, err := localJobInputHashAt(d, state, due.Add(-time.Second))
	if err != nil {
		t.Fatal(err)
	}
	after, err := localJobInputHashAt(d, state, due.Add(time.Second))
	if err != nil || before == after {
		t.Fatalf("due crossing unchanged: %s %s %v", before, after, err)
	}
	later, err := localJobInputHashAt(d, state, due.Add(time.Hour))
	if err != nil || later != after {
		t.Fatalf("due state was not stable: %s %s %v", after, later, err)
	}
}

func TestGoalWatchAttentionCannotHideArtifactsOrSuggestions(t *testing.T) {
	quiet := `{"attention":false,"summary":"No new decision is needed.","evidence":[]}`
	if attention, _ := classifyGoalWatchResult(quiet, nil, nil, watchReferenceSet{}); attention {
		t.Fatal("explicit quiet response was surfaced")
	}
	if attention, _ := classifyGoalWatchResult(quiet, nil, []artifact.File{{Path: "reply.md"}}, watchReferenceSet{}); !attention {
		t.Fatal("draft artifact was hidden by quiet response")
	}
	if attention, _ := classifyGoalWatchResult(quiet, []agent.Message{{Role: agent.RoleTool, ToolName: "suggest_change", Content: `{"ok":true}`}}, nil, watchReferenceSet{}); !attention {
		t.Fatal("reviewable suggestion was hidden by quiet response")
	}
	if attention, summary := classifyGoalWatchResult(quiet, []agent.Message{{Role: agent.RoleTool, ToolName: "suggest_change", Content: `{"ok":false,"error":"invalid plan"}`}}, nil, watchReferenceSet{}); !attention || !strings.Contains(summary, "could not queue") {
		t.Fatalf("failed suggestion was hidden: attention=%t summary=%q", attention, summary)
	}
	if attention, _ := classifyGoalWatchResult("I found a changed date.", nil, nil, watchReferenceSet{}); !attention {
		t.Fatal("unstructured response was hidden")
	}
}

func TestGoalWatchUrgencyRequiresValidAttentiveDecision(t *testing.T) {
	for _, candidate := range []struct {
		output string
		urgent bool
	}{
		{`{"attention":true,"urgent":true,"summary":"Venue cancelled; book replacement today."}`, true},
		{"```json\n{\"attention\":true,\"urgent\":true,\"summary\":\"Deadline changed.\"}\n```", true},
		{`{"attention":true,"urgent":false,"summary":"Routine update."}`, false},
		{`{"attention":false,"urgent":true,"summary":"Nothing changed."}`, false},
		{`{"attention":true,"summary":"Old-format response."}`, false},
		{`{"attention":true,"urgent":true}`, false},
		{"malformed", false},
	} {
		if got := goalWatchUrgent(candidate.output); got != candidate.urgent {
			t.Fatalf("urgency for %q = %t", candidate.output, got)
		}
	}
}

func TestGoalWatchAlertShowsBoundedEvidenceOrReviewWarning(t *testing.T) {
	source := t.TempDir()
	contents := []byte("Venue changed.\nReview alternatives.\n")
	if err := os.WriteFile(filepath.Join(source, "venue.md"), contents, 0600); err != nil {
		t.Fatal(err)
	}
	root, err := workspace.Open(source)
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(contents)
	workPath := t.TempDir()
	if err := os.Mkdir(filepath.Join(workPath, "evidence"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workPath, "evidence/retained.txt"), contents, 0600); err != nil {
		t.Fatal(err)
	}
	references := newWatchReferenceSet(artifact.Manifest{Evidence: []artifact.Evidence{{ID: "local-venue", Locator: "source/venue.md", SHA256: hex.EncodeToString(digest[:]), SnapshotPath: "evidence/retained.txt"}}}, nil, goal.Plan{Steps: []goal.Step{{ID: "2"}}}, workspace.Work{Path: workPath, Source: root})
	for _, status := range []struct{ decision, want string }{
		{`{"attention":true,"summary":"Venue changed.","evidence":["local-venue"]}`, "review"},
		{`{"attention":true,"summary":"Venue changed.","next_step":"No action is needed.","evidence":["local-venue"]}`, "attention"},
		{`{"attention":false,"summary":"Venue changed.","evidence":["local-venue"]}`, "quiet"},
	} {
		got := evaluateGoalWatchResult(status.decision, nil, nil, references, nil)
		if got.Status != status.want || !containsString(got.Evidence, "local-venue") {
			t.Errorf("expected %s with retained evidence, got %+v", status.want, got)
		}
	}
	withEvidence := `{"attention":true,"summary":"Venue changed.","evidence":["source/venue.md:3","source/venue.md:3","goal plan step 2"]}`
	attention, summary := classifyGoalWatchResult(withEvidence, nil, nil, references)
	if !attention || !strings.Contains(summary, "[evidence: goal plan step 2]") || !strings.Contains(summary, "other references unverified") {
		t.Fatalf("evidence was not shown: %t %q", attention, summary)
	}
	valid := `{"attention":true,"summary":"Venue changed.","evidence":["source/venue.md:1"]}`
	if attention, summary = classifyGoalWatchResult(valid, nil, nil, references); !attention || !strings.Contains(summary, "[evidence: source/venue.md:1]") {
		t.Fatalf("retained line reference was rejected: %t %q", attention, summary)
	}

	for _, reference := range []string{"source/venue.md:1-2", "source/venue.md:2-2"} {
		if !references.allows(reference) {
			t.Fatalf("valid source range rejected: %s", reference)
		}
	}
	for _, reference := range []string{"source/venue.md:0-1", "source/venue.md:2-1", "source/venue.md:1-3", "source/venue.md:1-", "source/venue.md:1-2-3"} {
		if references.allows(reference) {
			t.Fatalf("invalid source range accepted: %s", reference)
		}
	}
	if err := os.WriteFile(filepath.Join(source, "venue.md"), []byte("Changed after the run.\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if references.allows("source/venue.md:1") || references.allows("source/venue.md:1-2") || references.allows("local-venue") {
		t.Fatal("changed source line was accepted as retained evidence")
	}
	fabricated := `{"attention":true,"summary":"Venue changed.","evidence":["source/missing.md:1"]}`
	if attention, summary = classifyGoalWatchResult(fabricated, nil, nil, references); !attention || !strings.Contains(summary, "evidence missing or unverified") {
		t.Fatalf("fabricated reference was treated as evidence: %t %q", attention, summary)
	}
	withoutEvidence := `{"attention":true,"summary":"Venue changed.","evidence":[]}`
	attention, summary = classifyGoalWatchResult(withoutEvidence, nil, nil, references)
	if !attention || !strings.Contains(summary, "evidence missing or unverified; review Work run") {
		t.Fatalf("unsupported alert was not flagged: %t %q", attention, summary)
	}
	selected, unverified := verifiedWatchEvidence([]string{"source/venue.md:1\nspoofed", strings.Repeat("x", 120)}, references)
	if !unverified || len(selected) != 0 {
		t.Errorf("accepted invalid evidence: %v", selected)
	}
	value := watchEvidencePreview(selected)
	if strings.Contains(value, "\n") || len(value) > 210 {
		t.Fatalf("unsafe evidence: %q", value)
	}
}

func TestGoalWatchEvidenceSurvivesTheNotificationPreview(t *testing.T) {
	long := "source/" + strings.Repeat("report-", 19) + "July; final.md:2"
	sources := []string{long, "north; west", "meter-3"}
	allowed := watchReferenceSet{items: map[string]bool{long: true, sources[1]: true, sources[2]: true}}
	evaluate := func(alert bool, refs ...string) jobs.WatchDecision {
		t.Helper()
		data, err := json.Marshal(goalWatchDecision{Attention: &alert, Summary: "Water usage changed.", NextStep: "Check meter.", Evidence: refs})
		if err != nil {
			t.Fatal(err)
		}
		return evaluateGoalWatchResult(string(data), nil, nil, allowed, nil)
	}
	for _, alert := range []bool{true, false} {
		d := evaluate(alert, append(slices.Clone(sources), long)...)
		want := "quiet"
		if alert {
			want = "attention"
		}
		if !slices.Equal(d.Evidence, sources) || d.Status != want {
			t.Errorf("lost or split an exact citation: %+v", d)
		}
		if strings.Contains(d.Summary, long) || strings.Contains(d.Summary, sources[2]) {
			t.Fatal("structured citations expanded the notification preview")
		}
		a := jobs.Attempt{ID: "attempt-1", Status: "completed", Summary: d.Summary, WatchDecision: &d, WatchAttention: alert}
		entry, err := recordJobInbox(t.TempDir(), jobs.Definition{ID: "water", Name: "Water usage", AlertWhen: "Usage changes"}, a)
		if err != nil || alert && !slices.Equal(entry.Evidence, sources) || !alert && entry.ID != "" {
			t.Errorf("inbox evidence = %v, id = %q, err = %v", entry.Evidence, entry.ID, err)
		}
		invalid := evaluate(alert, long, "invented")
		if invalid.Status != "review" || !slices.Equal(invalid.Evidence, []string{long}) {
			t.Errorf("invalid reference accepted: %+v", invalid)
		}
	}
	tooLong := strings.Repeat("€", 171)
	allowed.items[tooLong] = true
	if d := evaluate(false, tooLong); d.Status != "review" || len(d.Evidence) != 0 {
		t.Error("an oversize reference must not turn into a different reference")
	}
	many := strings.Fields("one two three four five six seven eight nine")
	for _, id := range many {
		allowed.items[id] = true
	}
	if d := evaluate(true, many...); d.Status != "review" || !slices.Equal(d.Evidence, many[:8]) {
		t.Errorf("overflow = %+v", d)
	}

	now := time.Now()
	goals := must(goal.Open(t.TempDir()))
	garden := must(goals.Add("Garden", "Maintain irrigation", t.TempDir()))
	plan := must(goals.InitializePlan(garden.ID, "Check water", []string{"Read gauge", "Review rates", "Inspect hose"}))
	var refs []string
	for _, step := range plan.Steps {
		refs = append(refs, "goal plan step "+step.ID)
	}
	allowed = newWatchReferenceSet(artifact.Manifest{}, nil, plan, workspace.Work{})
	decision := evaluate(true, refs...)
	digest := localWatchDecisionDigest(decision, plan, now, nil)
	plan.Steps[2].DueAt = now.Add(-time.Hour)
	if digest == "" || digest == localWatchDecisionDigest(decision, plan, now, nil) {
		t.Error("the third cited step changed without changing the notification digest")
	}
}

func TestGoalWatchConnectedReferencesRequireObservedOperationAndSelectedItem(t *testing.T) {
	workPath := t.TempDir()
	if err := os.Mkdir(filepath.Join(workPath, "connected"), 0700); err != nil {
		t.Fatal(err)
	}
	makeSource := func(operation, name, data string) connector.Provenance {
		t.Helper()
		path := "connected/" + name
		if err := os.WriteFile(filepath.Join(workPath, path), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		digest := sha256.Sum256([]byte(data))
		return connector.Provenance{ConnectorID: "google", Operation: operation, SnapshotPath: path, SHA256: hex.EncodeToString(digest[:])}
	}
	manifest := artifact.Manifest{ConnectedSources: []connector.Provenance{
		makeSource("gmail_list", "list.json", `{"messages":[{"id":"mail-1"}]}`),
		makeSource("gmail_get", "detail.json", `{"id":"mail-1","snippet":"Venue changed"}`),
	}}
	items := []jobs.WatchItem{{Source: "google/gmail_list", ID: "mail-1"}, {Source: "google/calendar_events", ID: "event-1"}}
	references := newWatchReferenceSet(manifest, items, goal.Plan{}, workspace.Work{Path: workPath})
	listOnly := newWatchReferenceSet(artifact.Manifest{ConnectedSources: manifest.ConnectedSources[:1]}, items, goal.Plan{}, workspace.Work{Path: workPath})
	if listOnly.allows("google/gmail_list mail-1") {
		t.Fatal("Gmail list ID was treated as message-content evidence without a detail read")
	}
	if !references.allows("google/gmail_list mail-1") || !references.allows("google/gmail_list") {
		t.Fatal("observed Gmail reference was rejected")
	}
	for _, candidate := range []string{"google/gmail_list mail-2", "google/calendar_events event-1", "google/gmail_get mail-1"} {
		if references.allows(candidate) {
			t.Fatalf("unobserved connected item or operation was accepted: %q", candidate)
		}
	}
	attention, summary := classifyGoalWatchResult(`{"attention":true,"summary":"Mail changed.","evidence":["google/gmail_list mail-1","google/gmail_list mail-2"]}`, nil, nil, references)
	if !attention || !strings.Contains(summary, "[evidence: google/gmail_list mail-1]") || !strings.Contains(summary, "other references unverified") {
		t.Fatalf("connected reference result = %t %q", attention, summary)
	}
	if err := os.WriteFile(filepath.Join(workPath, "connected", "detail.json"), []byte(`{"id":"mail-2"}`), 0600); err != nil {
		t.Fatal(err)
	}
	tampered := newWatchReferenceSet(manifest, items, goal.Plan{}, workspace.Work{Path: workPath})
	if tampered.allows("google/gmail_list mail-1") {
		t.Fatal("tampered connected detail was treated as retained evidence")
	}
}

func TestGoalWatchRetainsGateAndConversationAfterManyQuietMinutes(t *testing.T) {
	state, source := t.TempDir(), t.TempDir()
	goals, err := goal.Open(state)
	if err != nil {
		t.Fatal(err)
	}
	record, err := goals.Add("Plan offsite", "", source)
	if err != nil {
		t.Fatal(err)
	}
	store, err := jobs.Open(state)
	if err != nil {
		t.Fatal(err)
	}
	d, err := store.Save(jobs.Definition{Name: "Offsite", GoalID: record.ID, GoalWatch: true, Enabled: true, Schedule: "* * * * *", Missed: "run_once", SourcePath: source, RefreshSnapshot: true, ChangeOnly: true, Objective: "Watch goal", Mode: action.Inspect, Contract: artifact.InspectionContract()})
	if err != nil {
		t.Fatal(err)
	}
	hash, err := localJobInputHash(d, state)
	if err != nil {
		t.Fatal(err)
	}
	first, err := store.Begin(d, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	first.Status, first.InputSHA256, first.NotificationPolicySHA256, first.Conversation, first.FinishedAt = "completed", hash, jobNotificationPolicyHash(d), "work-original", time.Now().UTC()
	if err := store.Record(first); err != nil {
		t.Fatal(err)
	}
	for range 51 {
		attempt, err := store.Begin(d, time.Now().UTC())
		if err != nil {
			t.Fatal(err)
		}
		attempt.Status, attempt.FinishedAt = "unchanged", time.Now().UTC()
		if err := store.Record(attempt); err != nil {
			t.Fatal(err)
		}
	}
	request, err := preparedJobWorkRequest(d, state)
	if err != nil || request.ConversationID != "work-original" {
		t.Fatalf("watch conversation after quiet minutes = %q, %v", request.ConversationID, err)
	}
	current, err := store.Begin(d, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	current = executeJobContextWith(context.Background(), d, current, state, false, func(_ context.Context, _ jobs.Definition, _ string, _ ...string) (jobResult, error) {
		calls++
		return jobResult{Status: "completed"}, nil
	})
	if current.Status != "unchanged" || calls != 0 {
		t.Fatalf("watch gate after quiet minutes = %s; calls=%d", current.Status, calls)
	}
}

func TestGoalWatchOffsiteDraftAndPlanSuggestionStayForReview(t *testing.T) {
	state, source := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(source, "venue.txt"), []byte("Venue A cancelled. Venue B has availability.\n"), 0600); err != nil {
		t.Fatal(err)
	}
	goals, err := goal.Open(state)
	if err != nil {
		t.Fatal(err)
	}
	record, err := goals.Add("Plan offsite", "Decide venue", source)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := goals.ApplyPlanChange(record.ID, goal.PlanChange{Kind: "add_step", ExpectedRevision: 0, Title: "Confirm Venue A"})
	if err != nil {
		t.Fatal(err)
	}
	args, _ := json.Marshal(map[string]any{"kind": "plan", "title": "Recheck venue", "plan_change": map[string]any{"kind": "update_step", "expected_revision": plan.Revision, "step_id": plan.Steps[0].ID, "status": goal.StepBlocked, "evidence": []string{"source/venue.txt:1"}, "dependency_action": "preserve"}})
	model := &workScriptedModel{turns: []agent.Turn{
		{ToolCalls: []agent.ToolCall{{ID: "read", Name: "read_file", Arguments: json.RawMessage(`{"path":"source/venue.txt"}`)}}},
		{ToolCalls: []agent.ToolCall{{ID: "suggest", Name: "suggest_change", Arguments: args}}},
		{ToolCalls: []agent.ToolCall{{ID: "draft", Name: "write_artifact", Arguments: json.RawMessage(`{"path":"venue-reply.md","content":"Subject: Offsite venue update\n\nCould you confirm Venue B capacity and hold it for us?\n"}`)}}},
		{ToolCalls: []agent.ToolCall{{ID: "status", Name: "artifact_status", Arguments: json.RawMessage(`{}`)}}},
		{Text: `{"attention":true,"summary":"Venue A cancelled; review the blocked plan step and the Venue B reply draft.","evidence":["source/venue.txt:1"]}`},
	}}
	service := workrun.Service{Executor: workrun.Executor{Model: model, StateDir: state}}
	var observed workrun.Outcome
	store, err := jobs.Open(state)
	if err != nil {
		t.Fatal(err)
	}
	definition, err := store.Save(jobs.Definition{Name: "Offsite", GoalID: record.ID, GoalWatch: true, Enabled: true, Schedule: "* * * * *", Timezone: "UTC", Missed: "run_once", SourcePath: source, Objective: "Review venue change and draft a reply", Mode: action.Draft, Contract: artifact.DefaultContract("venue-reply.md"), MaxSteps: 8, RefreshSnapshot: true, ChangeOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	result, err := runJobProcessWith(context.Background(), definition, state, func(ctx context.Context, _, _, _ string, request workrun.Request) (workrun.Outcome, error) {
		observed, err = service.Execute(ctx, request)
		return observed, err
	}, "offsite-watch")
	if err != nil || result.Status != "completed" || !result.WatchAttention || !strings.Contains(result.Summary, "Venue A cancelled") {
		t.Fatalf("watch result = %#v, %v", result, err)
	}
	if _, err := os.Stat(filepath.Join(result.ManifestPath, "..", "output", "venue-reply.md")); err != nil {
		t.Fatalf("draft artifact absent: %v", err)
	}
	suggestions, err := suggestion.Open(state)
	if err != nil {
		t.Fatal(err)
	}
	pending, err := suggestions.List("pending")
	if err != nil || len(pending) != 1 || pending[0].GoalID != record.ID {
		t.Fatalf("plan proposal = %#v, %v; tool results=%v", pending, err, observed.Result.Messages)
	}
	unchangedPlan, err := goals.LoadPlan(record.ID)
	if err != nil || unchangedPlan.Steps[0].Status != goal.StepPending {
		t.Fatalf("unreviewed plan was changed: %#v, %v", unchangedPlan, err)
	}
}

func TestLocalScheduledBlockCrossingsAreStableAndNeverCompleteTasks(t *testing.T) {
	state := t.TempDir()
	goals, _ := goal.Open(state)
	record, _ := goals.Add("Workshop", "", t.TempDir())
	start := time.Date(2026, 10, 30, 9, 0, 0, 0, time.UTC)
	plan, err := goals.ApplyPlanChange(record.ID, goal.PlanChange{Kind: "add_step", Title: "Draft", StartsAt: start, EndsAt: start.Add(time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	definition := jobs.Definition{GoalID: record.ID, GoalWatch: true, ChangeOnly: true, RefreshSnapshot: true, SourcePath: record.SourcePath}
	hashAt := func(now time.Time) string {
		value, err := localJobInputHashAt(definition, state, now)
		if err != nil {
			t.Fatal(err)
		}
		return value
	}
	before := hashAt(start.Add(-time.Minute))
	begun := hashAt(start)
	ended := hashAt(start.Add(time.Hour))
	if before == begun || begun == ended || ended != hashAt(start.Add(2*time.Hour)) {
		t.Fatal("scheduled boundaries did not produce stable change gates")
	}
	current, _ := goals.LoadPlan(record.ID)
	if current.Revision != plan.Revision || current.Steps[0].Status != goal.StepPending {
		t.Fatal("time passing changed reported progress")
	}
}
