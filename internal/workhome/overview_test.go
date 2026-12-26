package workhome

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gongahkia/bag-of-noids/internal/action"
	"github.com/gongahkia/bag-of-noids/internal/artifact"
	"github.com/gongahkia/bag-of-noids/internal/filelock"
	"github.com/gongahkia/bag-of-noids/internal/goal"
	"github.com/gongahkia/bag-of-noids/internal/inbox"
	"github.com/gongahkia/bag-of-noids/internal/jobs"
	"github.com/gongahkia/bag-of-noids/internal/suggestion"
	"github.com/gongahkia/bag-of-noids/internal/usage"
	"github.com/gongahkia/bag-of-noids/internal/workhistory"
	"github.com/gongahkia/bag-of-noids/internal/workrun"
)

func findSection(t *testing.T, view Overview, id string) OverviewSection {
	t.Helper()
	for _, s := range view.Sections {
		if s.ID == id {
			return s
		}
	}
	t.Fatal("missing section", id)
	return OverviewSection{}
}
func hasOverviewItem(section OverviewSection, kind, target string) bool {
	for _, item := range section.Items {
		if item.Kind == kind && (target == "" || item.Target == target) {
			return true
		}
	}
	return false
}
func TestOverviewUnifiesChangesReviewsPlansAndBlockersWithoutMutatingThem(t *testing.T) {
	root, source := t.TempDir(), t.TempDir()
	now := time.Now()
	gs, _ := goal.Open(root)
	g, err := gs.Add("Offsite", "Choose a venue", source)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := gs.InitializePlan(g.ID, "Choose a venue", []string{"Resolve capacity", "Compare quotes"})
	if err != nil {
		t.Fatal(err)
	}
	plan, err = gs.ApplyPlanChange(g.ID, goal.PlanChange{Kind: "update_step", StepID: plan.Steps[0].ID, Status: goal.StepBlocked, ExpectedRevision: plan.Revision})
	if err != nil {
		t.Fatal(err)
	}
	_, err = gs.ApplyPlanChange(g.ID, goal.PlanChange{Kind: "set_next_review", NextReviewAt: now.Add(-time.Hour), ExpectedRevision: plan.Revision})
	if err != nil {
		t.Fatal(err)
	}
	is, _ := inbox.Open(root)
	entry, err := is.Add(inbox.Entry{Kind: "job", Title: "Deadline changed", Summary: "A decision is due tomorrow.", Status: "completed", GoalID: g.ID, CreatedAt: now.Add(-time.Minute)})
	if err != nil {
		t.Fatal(err)
	}
	proposals, _ := suggestion.Open(root)
	proposal, err := proposals.Create(suggestion.Record{Kind: "note", Title: "Updated deadline", Body: "Review tomorrow", GoalID: g.ID, WorkID: "work-proposal"})
	if err != nil {
		t.Fatal(err)
	}
	store, _ := jobs.Open(root)
	definition, err := store.Save(jobs.Definition{Name: "Project check", Enabled: true, Schedule: "0 9 * * *", Timezone: "UTC", Missed: "skip", SourcePath: source, RefreshSnapshot: true, Objective: "Check project changes", Mode: action.Inspect, Contract: artifact.InspectionContract(), GoalID: g.ID})
	if err != nil {
		t.Fatal(err)
	}
	ledger, _ := usage.Open(root)
	if err = ledger.SavePolicy(usage.Policy{Paused: true}); err != nil {
		t.Fatal(err)
	}
	view, err := ReadOverview(context.Background(), root, false, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Sections) != 5 {
		t.Fatal("the overview sections are not visible")
	}
	if !hasOverviewItem(findSection(t, view, "changed"), "inbox", entry.ID) {
		t.Fatal("new result missing")
	}
	needs := findSection(t, view, "needs")
	if !hasOverviewItem(needs, "suggestion", proposal.ID) || !hasOverviewItem(needs, "inbox", entry.ID) || !hasOverviewItem(needs, "plan", g.ID) {
		t.Fatal("reviews were not brought together")
	}
	if !hasOverviewItem(findSection(t, view, "next"), "plan", g.ID) {
		t.Fatal("next step missing")
	}
	blocked := findSection(t, view, "blocked")
	if !hasOverviewItem(blocked, "plan", g.ID) || !hasOverviewItem(blocked, "usage", "") {
		t.Fatal("blockers were hidden")
	}
	if !hasOverviewItem(findSection(t, view, "delayed"), "recovery", "") {
		t.Fatal("the supervisor outage was not shown separately")
	}
	// A schedule's calendar time becomes visible only with a live supervisor.
	online, err := ReadOverview(context.Background(), root, true, now)
	if err != nil {
		t.Fatal(err)
	}
	if !hasOverviewItem(findSection(t, online, "next"), "check", definition.ID) {
		t.Fatal("next scheduled check missing")
	}
	if err = MarkOverviewSeen(root, view.At); err != nil {
		t.Fatal(err)
	}
	reviewed, err := ReadOverview(context.Background(), root, false, now.Add(time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if findSection(t, reviewed, "changed").Total != 0 {
		t.Fatal("reviewed changes did not clear")
	}
	if !hasOverviewItem(findSection(t, reviewed, "needs"), "inbox", entry.ID) {
		t.Fatal("reviewing changes silently marked a result read")
	}
	saved, _ := proposals.Load(proposal.ID)
	if saved.Status != "pending" {
		t.Fatal("reading overview accepted a proposal")
	}
	current, _ := store.Load(definition.ID)
	if !current.Enabled {
		t.Fatal("reading overview changed a check")
	}
}

func TestOverviewDistinguishesMissedCatchUpAndFailedChecks(t *testing.T) {
	root, source := t.TempDir(), t.TempDir()
	store, err := jobs.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	slot := time.Now().UTC().Truncate(time.Minute).Add(time.Hour)
	save := func(name, missed string, at time.Time) jobs.Definition {
		t.Helper()
		d, err := store.Save(jobs.Definition{Name: name, Enabled: true, RunAt: at, Timezone: "UTC", Missed: missed,
			SourcePath: source, RefreshSnapshot: true, Objective: "Inspect the source", Mode: action.Inspect, Contract: artifact.InspectionContract()})
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	skipped, catchup := save("Skips missed runs", "skip", slot), save("Catches up", "run_once", slot)
	failed := save("Failed read", "run_once", slot.Add(time.Hour))
	attempt, err := store.Begin(failed, slot.Add(-time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	attempt.Status, attempt.Error, attempt.FinishedAt = "failed", "Account needs reconnection", attempt.StartedAt
	attempt.NotificationPolicySHA256, _ = failed.CheckPolicyDigest()
	if err := store.Record(attempt); err != nil {
		t.Fatal(err)
	}
	if err := store.Observe(slot.Add(-time.Minute), true); err != nil {
		t.Fatal(err)
	}
	view, err := ReadOverview(context.Background(), root, false, slot.Add(2*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	delayed, blocked := findSection(t, view, "delayed"), findSection(t, view, "blocked")
	if !hasOverviewItem(delayed, "check_delay", skipped.ID) || !hasOverviewItem(delayed, "check_delay", catchup.ID) ||
		!hasOverviewItem(blocked, "check", failed.ID) || hasOverviewItem(blocked, "check", skipped.ID) ||
		hasOverviewItem(blocked, "check", catchup.ID) {
		t.Fatalf("wrong separation: delayed=%+v blocked=%+v", delayed, blocked)
	}
}
func TestOverviewShowsStoppedWorkAndCorruptStoresAsBlockers(t *testing.T) {
	root := t.TempDir()
	now := time.Now()
	history, _ := workhistory.Open(root)
	if _, err := history.Start(workhistory.Start{ID: "interrupted", Objective: "Interrupted project review", Mode: action.Inspect, ExternalActions: action.Forbid, StartedAt: now}); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "bag-of-noids", "suggestions"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "bag-of-noids", "suggestions", "suggestion-broken.json"), []byte("{broken"), 0600); err != nil {
		t.Fatal(err)
	}
	view, err := ReadOverview(context.Background(), root, false, now)
	if err != nil {
		t.Fatal(err)
	}
	blocked := findSection(t, view, "blocked")
	if !hasOverviewItem(blocked, "work", "interrupted") {
		t.Fatal("stopped run was hidden")
	}
	found := false
	for _, item := range blocked.Items {
		if strings.Contains(item.Title, "Could not read proposed changes") {
			found = true
		}
	}
	if !found {
		t.Fatal("unreadable state was presented as healthy")
	}
}
func TestOverviewKeepsDeterministicBoundedListsAndCancellation(t *testing.T) {
	root := t.TempDir()
	store, _ := inbox.Open(root)
	now := time.Now()
	for i := 0; i < 55; i++ {
		if _, err := store.Add(inbox.Entry{Kind: "job", Title: "Result", Summary: "Retained update", Status: "completed", CreatedAt: now.Add(-time.Duration(i) * time.Minute)}); err != nil {
			t.Fatal(err)
		}
	}
	view, err := ReadOverview(context.Background(), root, true, now)
	if err != nil {
		t.Fatal(err)
	}
	changed := findSection(t, view, "changed")
	if changed.Total != 55 || len(changed.Items) != 50 {
		t.Fatal("bounded results hid the total")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err = ReadOverview(ctx, root, true, now); err != context.Canceled {
		t.Fatal("cancellation was ignored", err)
	}
}

func TestOverviewSeparatesLiveReviewsFromStaleDecisionRecords(t *testing.T) {
	root := t.TempDir()
	now := time.Now()
	history, _ := workhistory.Open(root)
	lease, err := history.AcquireRun("awaiting-review")
	if err != nil {
		t.Fatal(err)
	}
	defer lease.Close()
	if _, err = history.Start(workhistory.Start{ID: "awaiting-review", Objective: "Review this exact action", Mode: action.Inspect, ExternalActions: action.Forbid, StartedAt: now}); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, "bag-of-noids", "interactions", "awaiting-review")
	if err = os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	lock, err := os.OpenFile(filepath.Join(dir, "active.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if err = filelock.Lock(lock, filelock.Exclusive); err != nil {
		t.Fatal(err)
	}
	record := workrun.InteractionRecord{Version: 1, Status: "pending", Interaction: workrun.Interaction{ID: 1, Kind: "approval", Preview: map[string]string{"action": "review only"}}}
	data, _ := json.Marshal(record)
	if err = os.WriteFile(filepath.Join(dir, "1.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
	view, err := ReadOverview(context.Background(), root, true, now)
	if err != nil {
		t.Fatal(err)
	}
	if !hasOverviewItem(findSection(t, view, "needs"), "decision", "awaiting-review") {
		t.Fatal("live review was not actionable")
	}
	if err = filelock.Unlock(lock); err != nil {
		t.Fatal(err)
	}
	view, err = ReadOverview(context.Background(), root, true, now)
	if err != nil {
		t.Fatal(err)
	}
	if hasOverviewItem(findSection(t, view, "needs"), "decision", "awaiting-review") {
		t.Fatal("stale record appeared answerable")
	}
	if !hasOverviewItem(findSection(t, view, "blocked"), "work", "awaiting-review") {
		t.Fatal("stale decision was hidden")
	}
}

func TestOverviewKeepsAnActiveGoalReachableWithoutAPlan(t *testing.T) {
	root := t.TempDir()
	goals, _ := goal.Open(root)
	g, err := goals.Add("Choose a venue", "", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	view, err := ReadOverview(context.Background(), root, false, time.Now())
	if err != nil || !hasOverviewItem(findSection(t, view, "next"), "goal", g.ID) {
		t.Fatal("an active goal without scheduled steps became unreachable", err)
	}
}

func TestAReminderShownInTheChatNeedsNoSecondCard(t *testing.T) {
	root, now := t.TempDir(), time.Now()
	mailbox, err := inbox.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	reminder := inbox.Entry{Kind: "job", Reminder: true, Title: "Water the basil", Summary: "Water the basil.", Status: "completed", CreatedAt: now.Add(-time.Minute)}
	waiting, err := mailbox.Add(reminder)
	if err != nil {
		t.Fatal(err)
	}
	reminder.DeliveredAt = now
	shown, err := mailbox.Add(reminder)
	if err != nil {
		t.Fatal(err)
	}
	view, err := ReadOverview(context.Background(), root, true, now)
	if err != nil {
		t.Fatal(err)
	}
	if section := findSection(t, view, "needs"); !hasOverviewItem(section, "inbox", waiting.ID) || hasOverviewItem(section, "inbox", shown.ID) || waiting.CanRate() {
		t.Fatalf("wrong reminders raised: %+v", section.Items)
	}
}

func TestOverviewDropsUnreadResultsOfCancelledTasksOnly(t *testing.T) {
	root, now := t.TempDir(), time.Now()
	schedules, err := jobs.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	mailbox, err := inbox.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	results := map[string]string{}
	ids := map[string]string{}
	for _, name := range []string{"kept", "cancelled"} {
		task, err := schedules.Save(jobs.Definition{Name: name, Enabled: true, Schedule: "0 9 * * *", Timezone: "UTC", Missed: "skip", SourcePath: t.TempDir(), RefreshSnapshot: true, Objective: "Check", Mode: action.Inspect, Contract: artifact.InspectionContract()})
		if err != nil {
			t.Fatal(err)
		}
		entry, err := mailbox.Add(inbox.Entry{Kind: "job", Title: name, Summary: "Needs a look", Status: "failed", JobID: task.ID, CreatedAt: now.Add(-time.Minute)})
		if err != nil {
			t.Fatal(err)
		}
		results[name], ids[name] = entry.ID, task.ID
	}
	needs := func() OverviewSection {
		view, err := ReadOverview(context.Background(), root, true, now)
		if err != nil {
			t.Fatal(err)
		}
		return findSection(t, view, "needs")
	}
	if section := needs(); !hasOverviewItem(section, "inbox", results["kept"]) || !hasOverviewItem(section, "inbox", results["cancelled"]) {
		t.Fatalf("an unread result is missing: %+v", section.Items)
	}
	if err := schedules.Remove(ids["cancelled"]); err != nil {
		t.Fatal(err)
	}
	if section := needs(); !hasOverviewItem(section, "inbox", results["kept"]) || hasOverviewItem(section, "inbox", results["cancelled"]) {
		t.Fatalf("wrong results after cancelling: %+v", section.Items)
	}
	if entry, err := mailbox.Load(results["cancelled"]); err != nil || !entry.ReadAt.IsZero() {
		t.Fatal("the result itself was changed", err)
	}
}

func TestOverviewSendsNoDateForAnUndatedStep(t *testing.T) {
	root := t.TempDir()
	goals, err := goal.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	g, err := goals.Add("Offsite", "Choose a venue", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := goals.InitializePlan(g.ID, "Choose a venue", []string{"Compare quotes"}); err != nil {
		t.Fatal(err)
	}
	view, err := ReadOverview(context.Background(), root, true, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	next := findSection(t, view, "next")
	data, err := json.Marshal(next)
	if err != nil || !hasOverviewItem(next, "plan", g.ID) || strings.Contains(string(data), "0001-01-01") {
		t.Fatalf("an undated step is sent as overdue: %s %v", data, err)
	}
}
