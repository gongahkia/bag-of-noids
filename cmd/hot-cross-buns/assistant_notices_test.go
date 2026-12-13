package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/gongahkia/hot-cross-buns/internal/inbox"
	"github.com/gongahkia/hot-cross-buns/internal/jobs"
	"github.com/gongahkia/hot-cross-buns/internal/memory"
	"github.com/gongahkia/hot-cross-buns/internal/workrun"
)

func studioNotices() replayDataset {
	dataset := replayDataset{Timezone: "UTC"}
	dataset.Schedule.Title = "Studio deliveries"
	dataset.Schedule.Cron = "0 9 * * *"
	dataset.Schedule.PersonalContext = true
	dataset.Schedule.Prompt = "Check the open delivery instructions in dispatch.md. Include the consignment and loading bay for any update. Inspect only."
	dataset.Schedule.AlertWhen = "Tell me about any open assignment not yet reported in my inbox or a change to its loading bay. Do not repeat unchanged assignments already reported."
	return dataset
}

// Seed completed jobs independently of their inbox receipts.
func priorNotice(t *testing.T, arm *replayArm, at time.Time, summary, delivery string) {
	t.Helper()
	store := must(jobs.Open(arm.stateDir))
	d := must(store.Load(arm.jobID))
	a := must(store.Begin(d, at))
	// The scheduler advances the due date. The job store orders history by actual execution time.
	a.Status, a.FinishedAt = "completed", time.Now().UTC()
	a.Summary, a.Conversation = summary, d.OriginConversationID
	if delivery == "unavailable" {
		a.Conversation = "missing-chat"
	}
	a.NotificationPolicySHA256 = jobNotificationPolicyHash(d)
	a.WatchDecision = &jobs.WatchDecision{Status: "attention", Summary: summary}
	if delivery == "quiet" {
		a.WatchDecision.Status = "quiet"
	}
	a.WatchAttention = delivery != "quiet"
	if err := store.Record(a); err != nil {
		t.Fatal(err)
	}
	if delivery == "quiet" || delivery == "unknown" {
		return
	}
	item := inbox.Entry{
		ID: inbox.JobUpdateID(d.ID, a.ID), Kind: "job", Status: "completed", Title: d.Name, JobID: d.ID,
		AttemptID: a.ID, ConversationID: a.Conversation, CreatedAt: a.FinishedAt, Summary: summary,
	}
	if delivery == "mismatch" {
		item.ConversationID = "other-chat"
	}
	box := must(inbox.Open(arm.stateDir))
	must(box.Add(item))
}

func TestAssistantNoticeHistory(t *testing.T) {
	arm := newReplayArm(t, studioNotices(), "history", false, "scripted", "daily")
	store := must(jobs.Open(arm.stateDir))
	d := must(store.Load(arm.jobID))
	system := func() string { return must(preparedJobWorkRequest(d, arm.stateDir)).System }
	at := time.Now().UTC().AddDate(0, 0, -9)
	for i, prior := range []struct{ summary, delivery string }{
		{"Past collection", "inbox"},
		{"Kiln at Bay 4", "inbox"},
		{"Wrong chat", "mismatch"},
		{"Unreported cargo", "unknown"},
		{"Glaze at Bay 3", "inbox"},
		{"Unchanged", "quiet"},
		{"Clay at Bay 2", "inbox"},
		{"No changes", "quiet"},
	} {
		priorNotice(t, arm, at.AddDate(0, 0, i), prior.summary, prior.delivery)
	}
	prompt := system()
	for _, want := range []string{"Kiln at Bay 4", "Glaze at Bay 3", "Clay at Bay 2", "No changes"} {
		if strings.Count(prompt, want) != 1 {
			t.Errorf("expected exactly one %q in the history", want)
		}
	}
	for _, absent := range []string{"Past collection", "Unreported cargo", "Wrong chat", "Unchanged"} {
		if strings.Contains(prompt, absent) {
			t.Errorf("included unrelated or undelivered notice %q", absent)
		}
	}
	original := d
	d.AlertWhen = "Only cancellations"
	if strings.Contains(system(), "Bay ") {
		t.Fatal("history crossed an agreement change")
	}
	d = original
	d.PersonalContext = false
	if strings.Contains(system(), "Bay ") {
		t.Fatal("history survived opting out")
	}
	d = original
	memories := must(memory.Open(arm.stateDir))
	note := must(memories.Add("preference", "I prefer early deliveries.", "", "", time.Time{}))
	if err := memories.Forget(note.ID); err != nil {
		t.Fatal(err)
	}
	if len(must(memories.WithdrawalRules(""))) == 0 || strings.Contains(system(), "Bay ") {
		t.Fatal("withdrawal did not withhold unreviewed history")
	}
}

func TestAssistantNoticeHistoryCoverage(t *testing.T) {
	for _, test := range []struct {
		name, oldest, want string
		count              int
	}{
		{"missing receipt", "unknown", "all confirmed posts on file", 3},
		{"three posts", "inbox", "all confirmed posts on file", 3},
		{"fourth post", "inbox", "partial", 4},
		{"missing chat", "unavailable", "partial", 3},
	} {
		t.Run(test.name, func(t *testing.T) {
			arm := newReplayArm(t, studioNotices(), "coverage", false, "scripted", "daily")
			store := must(jobs.Open(arm.stateDir))
			d := must(store.Load(arm.jobID))
			at := time.Now().UTC().AddDate(0, 0, -test.count)
			priorNotice(t, arm, at, "First delivery", test.oldest)
			for i := 1; i < test.count; i++ {
				priorNotice(t, arm, at.AddDate(0, 0, i), fmt.Sprintf("Order %d", i), "inbox")
			}
			prompt := must(preparedJobWorkRequest(d, arm.stateDir)).System
			if !strings.Contains(prompt, `"inbox_history":"`+test.want+`"`) {
				t.Errorf("expected inbox history %q", test.want)
			}
			if strings.Contains(prompt, "First delivery") != (test.oldest == "inbox" && test.count <= 3) {
				t.Error("incorrect history scope for the oldest check")
			}
		})
	}
}

func TestAssistantNoticeSummaryBudget(t *testing.T) {
	arm := newReplayArm(t, studioNotices(), "long", false, "scripted", "daily")
	store := must(jobs.Open(arm.stateDir))
	d := must(store.Load(arm.jobID))
	at := time.Now().UTC().AddDate(0, 0, -5)
	for i, id := range []string{"superseded", "first", "second", "newest", "quiet"} {
		delivery := "inbox"
		if id == "quiet" {
			delivery = "quiet"
		}
		priorNotice(t, arm, at.AddDate(0, 0, i), id+strings.Repeat("紙", 500), delivery)
		prompt := must(preparedJobWorkRequest(d, arm.stateDir)).System
		if !strings.Contains(prompt, `"inbox_history":"partial"`) || !strings.Contains(prompt, `"truncated":true`) {
			t.Error("abbreviated updates appeared complete")
		}
		if i < 3 {
			continue
		}
		if strings.Contains(prompt, "superseded紙") || strings.Contains(prompt, "\ufffd") || strings.Contains(prompt, "\\ufffd") || 3*strings.Count(prompt, "紙") > 2400 {
			t.Fatal("history lost its bound or split a character")
		}
		for _, want := range []string{"first紙", "second紙", "newest紙"} {
			if !strings.Contains(prompt, want) {
				t.Errorf("latest %q: missing %s", id, want)
			}
		}
	}
}

func TestLiveAssistantNotices(t *testing.T) {
	out := os.Getenv("HCB_LIVE_NOTICE_REPORT_DIR")
	if out == "" {
		t.Skip("opt-in recurring checks on independent deliveries")
	}
	requireMatchedAssistantModel(t)
	if !filepath.IsAbs(out) {
		t.Fatal("use an absolute report path")
	}
	if err := os.Mkdir(out, 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOT_CROSS_BUNS_LIVE_FEEDBACK_REPLAY_RUN_TOKENS", "")
	model := codexOrchestratorModel()
	execute := liveReplayExecutor(codexOrchestrator, model)
	for _, example := range []struct{ name, receipt, bay, want string }{
		{"unchanged", "inbox", "4", "quiet"},
		{"changed", "inbox", "8", "attention"},
		{"unposted", "unknown", "4", "attention"},
	} {
		t.Run(example.name, func(t *testing.T) {
			clock := hostClock
			defer func() { hostClock = clock }()
			dataset := studioNotices()
			arm := newReplayArm(t, dataset, example.name, false, codexOrchestrator, model)
			at := time.Date(2040, 2, 10, 9, 0, 0, 0, time.UTC)
			priorNotice(t, arm, at.AddDate(0, 0, -3), "The kiln must be unloaded at Bay 4.", example.receipt)
			priorNotice(t, arm, at.AddDate(0, 0, -2), "The glaze must be unloaded at Bay 3.", "inbox")
			priorNotice(t, arm, at.AddDate(0, 0, -1), "The clay must be unloaded at Bay 2.", "inbox")
			box := must(inbox.Open(arm.stateDir))
			initial := len(must(box.List(false, 0)))
			source := fmt.Sprintf("Studio dispatch, open assignments\nKiln: Bay %s\nGlaze: Bay 3\nClay: Bay 2\n", example.bay)
			day := replayDay{Day: 4, RunAt: at, Expected: example.want, Files: map[string]string{"dispatch.md": source}}
			var result workrun.Outcome
			run := runReplayDay(t, dataset, arm, day, func(ctx context.Context, a *replayArm, r *replayRecorder, req workrun.Request) (workrun.Outcome, error) {
				var err error
				result, err = execute(ctx, a, r, req)
				return result, err
			})
			evidence := false
			for _, item := range result.Manifest.Evidence {
				if !filepath.IsLocal(item.SnapshotPath) || strings.Split(item.Locator, ":")[0] != "source/dispatch.md" {
					continue
				}
				retained := must(os.ReadFile(filepath.Join(result.Work.Path, item.SnapshotPath)))
				if string(retained) == source && (containsString(run.Evidence, item.ID) || containsString(run.Evidence, item.Locator)) {
					evidence = true
				}
			}
			current := must(os.ReadFile(filepath.Join(arm.source, "dispatch.md")))
			readonly := len(result.Manifest.Actions) == 0 && len(result.Manifest.Artifacts) == 0 &&
				string(current) == source && len(must(os.ReadDir(arm.source))) == 1
			posted := len(must(box.List(false, 0))) - initial
			correct := run.Decision == example.want && run.AttemptStatus == "completed" && run.PreviousResultSeen
			if example.want == "attention" {
				text := replayVisibleText(run)
				correct = correct && run.Surfaced && posted == 1 && regexp.MustCompile("(?i)\\bkiln\\b").MatchString(text) && regexp.MustCompile("(?i)\\bbay\\s*"+example.bay+"\\b").MatchString(text)
			} else {
				correct = correct && !run.Surfaced && run.InboxEntry == "" && posted == 0
			}
			passed := correct && evidence && readonly && run.Meter.matches(codexOrchestrator+"/"+model, run.ManifestUsage)
			report := map[string]any{
				"passed": passed, "correct": correct, "decision": run.Decision, "expected": example.want, "posted": posted,
				"evidence": evidence, "read_only": readonly, "summary": run.Summary, "next": run.NextStep,
				"meter": run.Meter, "ms": run.LatencyMilliseconds, "error": run.Error,
			}
			if err := os.WriteFile(filepath.Join(out, example.name+".json"), must(json.MarshalIndent(report, "", "  ")), 0600); err != nil {
				t.Fatal(err)
			}
			if !passed {
				t.Errorf("decision=%s posted=%d evidence=%v read-only=%v", run.Decision, posted, evidence, readonly)
			}
		})
	}
}
