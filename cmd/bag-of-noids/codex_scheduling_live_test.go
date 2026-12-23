package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gongahkia/bag-of-noids/internal/agent"
	"github.com/gongahkia/bag-of-noids/internal/artifact"
	"github.com/gongahkia/bag-of-noids/internal/config"
	"github.com/gongahkia/bag-of-noids/internal/connector"
	"github.com/gongahkia/bag-of-noids/internal/inbox"
	"github.com/gongahkia/bag-of-noids/internal/jobs"
	"github.com/gongahkia/bag-of-noids/internal/telemetry"
)

// Run one effort per process so the app and scheduler use the same launch
// configuration. All sources and schedules belong to disposable profiles.
func TestLiveCodexScheduledWork(t *testing.T) {
	if os.Getenv("NOIDS_RUN_LIVE_CODEX_SCHEDULES") != "1" {
		t.Skip("opt-in signed-in Codex scheduling qualification")
	}
	effort := os.Getenv("BAG_OF_NOIDS_CODEX_ORCHESTRATOR_EFFORT")
	if effort != "low" && effort != "medium" && effort != "xhigh" {
		t.Fatal("choose low, medium or xhigh for the comparison")
	}
	engine, err := configuredCodexOrchestrator(codexOrchestratorModel())
	if err != nil {
		t.Fatal(err)
	}
	if err := engine.CheckLogin(); err != nil {
		t.Fatal(err)
	}
	t.Logf("model=%s effort=%s", engine.Config.Model, effort)
	t.Run("page-watch", liveCodexPageWatch)
	t.Run("connected-draft", liveCodexConnectedDraft)
}

func TestLiveCodexEntryPlanQualification(t *testing.T) {
	expected := strings.TrimSpace(os.Getenv("NOIDS_CODEX_EXPECTED_PLAN"))
	if expected == "" {
		t.Skip("set NOIDS_CODEX_EXPECTED_PLAN to qualify a signed-in entry-plan account")
	}
	engine, err := configuredCodexOrchestrator(codexOrchestratorModel())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	plan, err := engine.AccountPlan(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if plan != expected {
		t.Fatalf("Codex reports plan %q. Qualification requires %q.", plan, expected)
	}
	t.Logf("signed-in plan=%s model=%s effort=%s", plan, engine.Config.Model, engine.Effort)
	t.Run("page-watch", liveCodexPageWatch)
	t.Run("connected-draft", liveCodexConnectedDraft)
}

func codexScheduleFixture(t *testing.T) appController {
	t.Helper()
	c := followupControllerForTest(t)
	t.Setenv("BAG_OF_NOIDS_STATE_DIR", c.stateDir)
	if err := c.settings.Update(func(s *config.Settings) error {
		s.InferenceMode = "allow_cloud"
		s.Defaults = config.Defaults{Provider: codexOrchestrator, Model: codexOrchestratorModel()}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return c
}

func liveCodexPageWatch(t *testing.T) {
	c := codexScheduleFixture(t)
	value := watchScheduleValue()
	value["limits"] = agent.Limits{ModelRequests: 8, Tokens: 220000, WallSeconds: 180}
	d := requireSchedule(t, c, value, "once")
	store, err := jobs.Open(c.stateDir)
	if err != nil {
		t.Fatal(err)
	}
	page := "Venue registration is CLOSED. The entry form is unavailable."
	hits, calls := 0, 0
	web := watchFixtureOptions(t, &page, &hits)
	run := func(ctx context.Context, definition jobs.Definition, state string, ids ...string) (jobResult, error) {
		calls++
		return runJobProcessContext(ctx, definition, state, ids...)
	}
	now := time.Now().UTC().Truncate(time.Minute).Add(time.Minute)
	for i, want := range []string{"completed", "unchanged", "completed", "unchanged"} {
		if i == 2 {
			page = "Venue registration is OPEN. Registration code VENUE-47."
		}
		d, err = store.Load(d.ID)
		if err != nil {
			t.Fatal(err)
		}
		result := pollFixturePage(t, store, d, now.Add(time.Duration(i)*time.Minute), c.stateDir, run, web)
		logCodexScheduledAttempt(t, c.stateDir, result)
		if result.Status != want {
			t.Fatalf("poll %d: got %s, want %s", i, result.Status, want)
		}
		if i == 0 && result.WatchAttention {
			t.Errorf("closed registration surfaced: %+v", result.WatchDecision)
		}
		if i == 2 {
			if result.WatchDecision == nil || result.WatchDecision.Status != "attention" ||
				len(result.WatchDecision.Evidence) == 0 || !strings.Contains(strings.ToLower(result.Summary), "open") {
				t.Errorf("opened registration did not produce an evidenced alert: %+v", result.WatchDecision)
			}
			if result.WatchDecision != nil && len(result.WatchDecision.Evidence) > 0 && !strings.HasPrefix(result.WatchDecision.Evidence[0], "evidence-") {
				t.Errorf("alert did not cite the retained public page: %v", result.WatchDecision.Evidence)
			}
		}
	}
	box, _ := inbox.Open(c.stateDir)
	entries, err := box.List(false, 10)
	if err != nil || len(entries) != 1 || hits != 4 || calls != 2 {
		t.Fatalf("inbox entries=%d fetches=%d model runs=%d err=%v", len(entries), hits, calls, err)
	}
}

func liveCodexConnectedDraft(t *testing.T) {
	c := codexScheduleFixture(t)
	var reads, writes atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writes.Add(1)
			http.Error(w, "unexpected external action", http.StatusForbidden)
			return
		}
		if r.URL.Path != "/gmail/v1/users/me/messages/mail-fixture" {
			http.NotFound(w, r)
			return
		}
		reads.Add(1)
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"id":"mail-fixture","snippet":"Team: the east hall is available Friday at 14:00. Reference VELA-204.","payload":{"headers":[{"name":"Subject","value":"Venue confirmation"}]}}`)
	}))
	defer server.Close()
	c.request.ConnectorIDs = []string{"venue-mail"}
	if err := c.settings.Update(func(s *config.Settings) error {
		s.Connectors = []connector.Descriptor{{Version: connector.DescriptorVersion, ID: "venue-mail", Name: "Venue mail", Kind: connector.KindGoogle, Resource: server.URL, Authentication: connector.AuthNone}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	value := map[string]any{
		"action": "create", "title": "Venue reply draft", "cron": "* * * * *", "timezone": "UTC",
		"prompt": "Read message mail-fixture using the configured venue-mail connection and gmail_get. Then write an unsent reply in venue-reply.md confirming the hall, time and reference supplied by the message. Cite the message in a source note, verify the draft, and return it for human review.",
		"mode":   "draft", "artifact": "venue-reply.md", "connector_ids": []string{"venue-mail"}, "read_operations": map[string][]string{"venue-mail": {"gmail_get"}},
		"limits": agent.Limits{ModelRequests: 10, Tokens: 220000, WallSeconds: 180},
	}
	d := requireSchedule(t, c, value, "once")
	store, err := jobs.Open(c.stateDir)
	if err != nil {
		t.Fatal(err)
	}
	runDueJobsContext(context.Background(), store, c.stateDir, false, time.Now().UTC().Truncate(time.Minute).Add(time.Minute))
	history, err := store.History(d.ID, 10)
	if err != nil || len(history) != 1 {
		t.Fatalf("missing scheduled attempt: %v", err)
	}
	result := history[0]
	logCodexScheduledAttempt(t, c.stateDir, result)
	if result.Status != "completed" || result.BundlePath == "" || reads.Load() == 0 || writes.Load() != 0 {
		t.Fatalf("draft=%s reads=%d writes=%d: %s", result.Status, reads.Load(), writes.Load(), result.Error)
	}
	bundle, err := artifact.OpenBundle(result.BundlePath)
	if err != nil {
		t.Fatal(err)
	}
	if err := artifact.VerifyBundle(bundle); err != nil {
		t.Fatal(err)
	}
	data, err := bundle.Output.ReadRegularFile("venue-reply.md", 8192)
	if err != nil || !strings.Contains(string(data), "VELA-204") || !strings.Contains(string(data), "mail-fixture") {
		t.Fatalf("draft missing grounded details: %s %v", data, err)
	}
	if len(bundle.Manifest.Actions) != 0 || len(bundle.Manifest.ConnectedSources) == 0 {
		t.Fatal("connected evidence or approval boundary lost")
	}
	box, _ := inbox.Open(c.stateDir)
	entries, err := box.List(false, 10)
	if err != nil || len(entries) != 1 || entries[0].AttemptID != result.ID {
		t.Fatalf("draft did not return to the inbox: %v, %v", entries, err)
	}
}

func logCodexScheduledAttempt(t *testing.T, state string, attempt jobs.Attempt) {
	t.Helper()
	var calls int
	var input, output int64
	for _, run := range attempt.Runs {
		raw, err := os.ReadFile(filepath.Join(state, "bag-of-noids", "traces", run.RunID, "trace.json"))
		if err != nil {
			continue
		}
		var trace struct{ Spans []telemetry.Span }
		if json.Unmarshal(raw, &trace) != nil {
			continue
		}
		for _, span := range trace.Spans {
			if span.Name == "model_attempt" && span.Usage != nil {
				calls++
				input += span.Usage.InputTokens
				output += span.Usage.OutputTokens
			}
		}
	}
	t.Logf("status=%s wall=%s model_attempts=%d input=%d output=%d summary=%q issue=%q",
		attempt.Status, attempt.FinishedAt.Sub(attempt.StartedAt).Round(time.Millisecond), calls, input, output, attempt.Summary, attempt.Error)
}
