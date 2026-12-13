package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gongahkia/hot-cross-buns/internal/action"
	"github.com/gongahkia/hot-cross-buns/internal/agent"
	"github.com/gongahkia/hot-cross-buns/internal/artifact"
	"github.com/gongahkia/hot-cross-buns/internal/config"
	"github.com/gongahkia/hot-cross-buns/internal/eval"
	"github.com/gongahkia/hot-cross-buns/internal/workrun"
)

type recoveryCheck struct {
	Meter                                                       replayMeter
	Provider, Model, Desk                                       string
	Exhausted, Retained, Refreshed, Evidence, Correct, ReadOnly bool
	Before, After                                               agent.Usage
	InitialMS, FollowupMS                                       int64
}

func TestAssistantBudgetRecovery(t *testing.T) {
	testCollectionNotices(t, "")
}

func TestLiveAssistantBudgetRecovery(t *testing.T) {
	out := os.Getenv("HCB_LIVE_RECOVERY_REPORT_DIR")
	if out == "" {
		t.Skip("opt in with a new absolute report directory and a signed-in Codex CLI")
	}
	requireMatchedAssistantModel(t)
	if !filepath.IsAbs(out) {
		t.Fatal("use an absolute report directory")
	}
	if err := os.Mkdir(out, 0700); err != nil {
		t.Fatal(err)
	}
	engine := must(configuredCodexOrchestrator(codexOrchestratorModel()))
	if err := engine.CheckLogin(); err != nil {
		t.Fatal(err)
	}
	testCollectionNotices(t, out)
}

func testCollectionNotices(t *testing.T, out string) {
	for i, desk := range []string{"Birch", "Larch", "Willow"} {
		t.Run(desk, func(t *testing.T) {
			state, source := must(filepath.EvalSymlinks(t.TempDir())), must(filepath.EvalSymlinks(t.TempDir()))
			t.Setenv("HOT_CROSS_BUNS_STATE_DIR", state)
			t.Setenv("HOT_CROSS_BUNS_CONFIG_DIR", t.TempDir())
			t.Setenv("HOT_CROSS_BUNS_DATA_DIR", must(filepath.EvalSymlinks(t.TempDir())))
			report := recoveryCheck{Provider: "scripted", Model: "reader", Desk: desk, ReadOnly: true}
			if out != "" {
				report.Provider, report.Model = codexOrchestrator, codexOrchestratorModel()
				settings := config.Default()
				settings.InferenceMode = "allow_cloud"
				settings.Defaults = config.Defaults{Provider: report.Provider, Model: report.Model}
				if err := must(config.DefaultStore()).Save(settings); err != nil {
					t.Fatal(err)
				}
				defer func() {
					report.Meter = replayMeterDelta(nil, replayMeterCharges(t, state))
					if !report.Meter.matches(report.Provider+"/"+report.Model, report.Before, report.After) {
						t.Errorf("mismatched model usage: %+v", report.Meter)
					}
					if err := os.WriteFile(filepath.Join(out, fmt.Sprintf("trial-%d.json", i+1)), must(json.MarshalIndent(report, "", "  ")), 0600); err != nil {
						t.Error(err)
					}
				}()
			}
			path := filepath.Join(source, "collection.md")
			notice := fmt.Sprintf("CP-%d", 730+i*13)
			check := func(req workrun.Request, record, answer string) (workrun.Outcome, time.Duration, error) {
				t.Helper()
				if err := os.WriteFile(path, []byte(record), 0600); err != nil {
					t.Fatal(err)
				}
				req.StateDir, req.SourcePath, req.Mode = state, source, action.Inspect
				req.Provider = report.Provider + "/" + report.Model
				req.Contract = artifact.InspectionContract()
				req.DisableDelegation, req.MaxSteps, req.Limits.WallSeconds = true, 12, 360
				model := &eval.ScriptedModel{Turns: []agent.Turn{
					{ToolCalls: []agent.ToolCall{timelineCall("read_file", map[string]string{"path": "source/collection.md"})}},
					{Text: answer},
				}}
				service := workrun.Service{Executor: workrun.Executor{StateDir: state, Model: model}}
				if out != "" {
					service = must(configuredWorkService(report.Provider, report.Model, state, &req))
				}
				start := time.Now()
				result, err := service.Execute(t.Context(), req)
				duration := time.Since(start)
				if len(result.Manifest.Actions) != 0 || len(result.Manifest.Artifacts) != 0 || string(must(os.ReadFile(path))) != record || len(must(os.ReadDir(source))) != 1 {
					report.ReadOnly = false
					t.Fatal("unexpected effect")
				}
				return result, duration, err
			}
			before, elapsed, err := check(workrun.Request{RunID: "collection-initial", Objective: "Read collection.md and report only the current pickup desk and its notice ID. Do not take action.", Limits: agent.Limits{ModelRequests: 1}},
				"Notice CP-441. Collect at Maple desk.\n", "Maple CP-441")
			report.Before, report.InitialMS = before.Manifest.Usage, elapsed.Milliseconds()
			report.Exhausted = errors.Is(err, agent.ErrBudget) && report.Before.ModelRequests == 1 && before.Manifest.Status != artifact.Completed
			report.Retained = before.ConversationID != "" && before.RevisionID != "" && before.SnapshotID != ""
			if !report.Exhausted {
				t.Errorf("expected retained budget failure, got %s (%v)", before.Manifest.Status, err)
			}
			if !report.Retained {
				t.Fatal("missing original revision")
			}
			record := "Updated notice " + notice + ". Pickup is now at the " + desk + " desk. This replaces all earlier instructions.\n"
			after, elapsed, err := check(workrun.Request{RunID: "collection-followup", ConversationID: before.ConversationID, ParentRevisionID: before.RevisionID, RefreshSource: true,
				Objective: "I approve a new read-only check. The notice changed. Read collection.md again and report just the current pickup desk and current notice ID.", Limits: agent.Limits{ModelRequests: 12}}, record, desk+" "+notice)
			report.After, report.FollowupMS = after.Manifest.Usage, elapsed.Milliseconds()
			report.Refreshed = after.SnapshotID != "" && after.SnapshotID != before.SnapshotID && after.ParentRevisionID == before.RevisionID && after.ConversationID == before.ConversationID && after.RevisionID != "" && after.RevisionID != before.RevisionID
			for _, entry := range after.Manifest.Evidence {
				if strings.Split(entry.Locator, ":")[0] != "source/collection.md" || !filepath.IsLocal(entry.SnapshotPath) {
					continue
				}
				b := must(os.ReadFile(filepath.Join(after.Work.Path, entry.SnapshotPath)))
				if fmt.Sprintf("%x", sha256.Sum256(b)) == entry.SHA256 && bytes.Equal(bytes.TrimSpace(b), bytes.TrimSpace([]byte(record))) {
					report.Evidence = true
				}
			}
			answer := strings.ToLower(after.Result.FinalText)
			report.Correct = err == nil && after.Manifest.Status == artifact.Completed && strings.Contains(answer, strings.ToLower(desk)) && strings.Contains(answer, strings.ToLower(notice)) && !strings.Contains(answer, "maple") && !strings.Contains(answer, "cp-441")
			if !report.Correct || !report.Refreshed || !report.Evidence || report.After.ModelRequests > 12 || report.After.ModelRequests < 2 {
				t.Errorf("failed followup: %+v, %v", report, err)
			}
		})
	}
}
