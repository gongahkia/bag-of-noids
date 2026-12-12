package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gongahkia/hot-cross-buns/internal/action"
	"github.com/gongahkia/hot-cross-buns/internal/agent"
	"github.com/gongahkia/hot-cross-buns/internal/artifact"
	"github.com/gongahkia/hot-cross-buns/internal/config"
	"github.com/gongahkia/hot-cross-buns/internal/extensionaccess"
	"github.com/gongahkia/hot-cross-buns/internal/goal"
	"github.com/gongahkia/hot-cross-buns/internal/jobs"
	"github.com/gongahkia/hot-cross-buns/internal/memory"
	"github.com/gongahkia/hot-cross-buns/internal/workrun"
)

type restartProbe struct {
	Model, Project, Job, Source, Run, Fact string
	Scope                                  extensionaccess.Scope
	Granted                                bool
}

type restartDouble struct {
	name, system string
}

func (m *restartDouble) Complete(_ context.Context, r agent.TurnRequest) (agent.Turn, error) {
	m.system = r.System
	return agent.Turn{Text: "Checked with " + m.name}, nil
}

func TestAssistantProfileAfterProcessRestart(t *testing.T) {
	if os.Getenv("HCB_TEST_RESTART_CHILD") == "1" {
		var probe restartProbe
		if err := json.NewDecoder(os.Stdin).Decode(&probe); err != nil {
			t.Fatal(err)
		}
		probe.check(t)
		return
	}
	arm := newReplayArm(t, loadReplayDataset(t), "restart", false, "scripted", "morning")
	goals := must(goal.Open(arm.stateDir))
	project := must(goals.Add("Riverside", "Coordinate volunteer shifts", arm.source))
	must(goals.InitializePlan(project.ID, "Run the booth", []string{"Pick up badges"}))
	notes := must(memory.Open(arm.stateDir))
	old := must(notes.Add("fact", "Riverside volunteer shifts start at 7 am", project.ID, "owner", time.Time{}))
	unrelated := must(goals.Add("Other club", "Quiz", t.TempDir()))
	must(notes.Add("fact", "Riverside volunteer shifts include private canary MAROON-414", unrelated.ID, "owner", time.Time{}))
	scope := extensionaccess.Scope{Extension: "labels", Tool: "extension_labels_count", Hash: strings.Repeat("d", 64)}
	grants := must(extensionaccess.Open(arm.stateDir))
	if err := grants.Grant(scope); err != nil {
		t.Fatal(err)
	}
	probe := restartProbe{Job: arm.jobID, Project: project.ID, Source: arm.source, Scope: scope, Granted: true}
	run := func(state, settings string, p restartProbe) {
		t.Helper()
		if err := must(config.New(settings)).Update(func(s *config.Settings) error {
			s.Defaults = config.Defaults{Provider: "scripted", Model: p.Model}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		cmd := exec.CommandContext(t.Context(), must(os.Executable()), "-test.run=^TestAssistantProfileAfterProcessRestart$", "-test.count=1", "-test.parallel=1")
		cmd.Env = append(os.Environ(), "HCB_TEST_RESTART_CHILD=1", "HOT_CROSS_BUNS_CONFIG_DIR="+settings,
			"HOT_CROSS_BUNS_STATE_DIR="+state, "HOT_CROSS_BUNS_DATA_DIR="+t.TempDir())
		cmd.Stdin = bytes.NewReader(must(json.Marshal(p)))
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("restart %s: %v: %s", p.Run, err, out)
		}
	}
	for i, model := range []string{"morning", "evening", "morning"} {
		probe.Model, probe.Run = model, fmt.Sprintf("restart-%d", i)
		switch i {
		case 0:
			probe.Fact = "start at 7 am"
		case 1:
			must(notes.Correct(old.ID, "Riverside volunteer shifts start at 9 am", "owner"))
			probe.Fact = "start at 9 am"
		case 2:
			if err := grants.RevokeTool(scope); err != nil {
				t.Fatal(err)
			}
			probe.Granted = false
		}
		run(arm.stateDir, arm.configDir, probe)
		run(t.TempDir(), t.TempDir(), restartProbe{Run: "fresh-" + probe.Run, Model: model, Scope: scope, Source: must(filepath.EvalSymlinks(t.TempDir()))})
	}
}

func (p restartProbe) check(t *testing.T) {
	t.Helper()
	state := os.Getenv("HOT_CROSS_BUNS_STATE_DIR")
	settings := must(configuredDefaults())
	if settings.Model != p.Model || settings.Provider != "scripted" {
		t.Fatal("wrong model for restarted service")
	}
	policy := must(must(extensionaccess.Open(state)).Get())
	if policy.Allows(p.Scope) != p.Granted {
		t.Fatal("tool authority changed after restart")
	}
	records := must(must(jobs.Open(state)).List())
	if p.Job == "" {
		if len(records) > 0 || len(must(must(goal.Open(state)).List())) > 0 {
			t.Fatal("fresh profile received private state")
		}
	} else if len(records) != 1 || records[0].ID != p.Job || records[0].SourcePath != p.Source || !records[0].Enabled {
		t.Fatal("schedule identity or source lost across restart")
	}
	r := workrun.Request{RunID: p.Run, StateDir: state, Provider: "scripted/" + settings.Model, SourcePath: p.Source, GoalID: p.Project, Mode: action.Inspect,
		Contract: artifact.InspectionContract(), Objective: "When do Riverside volunteer shifts start?", DisableDelegation: true, MaxSteps: 3}
	if err := applyMemoryContext(state, &r); err != nil {
		t.Fatal(err)
	}
	if err := applyGoalPlanContext(state, &r); err != nil {
		t.Fatal(err)
	}
	model := &restartDouble{name: settings.Model}
	service := workrun.Service{Defaults: &r, Executor: workrun.Executor{StateDir: state, Model: model}}
	result, err := service.Execute(t.Context(), r)
	if err != nil || result.Manifest.Status != artifact.Completed || !strings.Contains(result.Result.FinalText, settings.Model) {
		t.Fatalf("model did not run on restart: %v", err)
	}
	if strings.Contains(model.system, "MAROON-414") || strings.Contains(model.system, "Pick up badges") != (p.Project != "") {
		t.Fatal("project scope changed")
	}
	for _, fact := range []string{"start at 7 am", "start at 9 am"} {
		if strings.Contains(model.system, fact) != (fact == p.Fact) {
			t.Fatal("missing, stale or leaked memory")
		}
	}
}
