package main

import (
	"strings"
	"testing"
	"time"

	"github.com/gongahkia/hot-cross-buns/internal/config"
	"github.com/gongahkia/hot-cross-buns/internal/extensionaccess"
	"github.com/gongahkia/hot-cross-buns/internal/goal"
	"github.com/gongahkia/hot-cross-buns/internal/jobs"
	"github.com/gongahkia/hot-cross-buns/internal/memory"
	"github.com/gongahkia/hot-cross-buns/internal/workrun"
)

func TestAssistantContinuityAcrossModels(t *testing.T) {
	dataset := loadReplayDataset(t)
	arm := newReplayArm(t, dataset, "continuity", false, "scripted", "first")
	state := arm.stateDir
	projects := must(goal.Open(state))
	project := must(projects.Add("Harbour", "Prepare the shipping list", arm.source))
	must(projects.InitializePlan(project.ID, "Pack the crates", []string{"Confirm pickup"}))
	memories := must(memory.Open(state))
	old := must(memories.Add("fact", "Harbour pickup is Wednesday", project.ID, "owner", time.Time{}))
	must(memories.Correct(old.ID, "Harbour pickup is Thursday", "owner"))
	scope := extensionaccess.Scope{Extension: "crates", Tool: "extension_crates_count", Hash: strings.Repeat("a", 64)}
	if err := must(extensionaccess.Open(state)).Grant(scope); err != nil {
		t.Fatal(err)
	}
	before := must(must(jobs.Open(state)).Load(arm.jobID))

	// Reopen stores and prepare the request as a new runtime would for each engine.
	for _, name := range []string{"first", "second", "first"} {
		if err := must(config.New(arm.configDir)).Update(func(s *config.Settings) error {
			s.Defaults.Model = name
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		defaults := must(configuredDefaults())
		if defaults.Model != name {
			t.Fatalf("wrong engine after reload: %+v", defaults)
		}
		work := workrun.Request{Provider: defaults.Provider + "/" + defaults.Model, GoalID: project.ID, Objective: "Confirm Harbour pickup"}
		if err := applyMemoryContext(state, &work); err != nil {
			t.Fatal(err)
		}
		if err := applyGoalPlanContext(state, &work); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(work.MemoryContext, "Thursday") || strings.Contains(work.MemoryContext, "Wednesday") || !strings.Contains(work.GoalPlanContext, "Confirm pickup") {
			t.Fatalf("lost or stale project context for %s: %s / %s", name, work.MemoryContext, work.GoalPlanContext)
		}
		if got := must(must(goal.Open(state)).Load(project.ID)); got.SourcePath != arm.source {
			t.Fatalf("project moved to %s", got.SourcePath)
		}
		checks := must(must(jobs.Open(state)).List())
		if len(checks) != 1 || checks[0].ID != before.ID || checks[0].AlertWhen != before.AlertWhen || checks[0].Schedule != before.Schedule || checks[0].OriginConversationID != before.OriginConversationID {
			t.Fatalf("lost or duplicated schedule for %s", name)
		}
		policy := must(must(extensionaccess.Open(state)).Get())
		changed := scope
		changed.Hash = strings.Repeat("b", 64)
		if !policy.Allows(scope) || policy.Allows(changed) {
			t.Fatalf("changed grant for %s", name)
		}
	}
	other := t.TempDir()
	if len(must(must(goal.Open(other)).List()))+len(must(must(memory.Open(other)).ListAll(false)))+len(must(must(jobs.Open(other)).List())) != 0 || must(must(extensionaccess.Open(other)).Get()).Allows(scope) {
		t.Fatal("private context crossed profiles")
	}
}

func TestRecurringReplayGraderControls(t *testing.T) {
	dataset := loadReplayDataset(t)
	for _, test := range []struct {
		expected, decision, outcome string
		shown                       bool
	}{
		{"attention", "quiet", "missed", false},
		{"quiet", "attention", "repeat_or_unneeded_alert", true},
		{"quiet", "", "failed_or_skipped", false},
		{"quiet", "quiet", "correct_quiet", false},
		{"attention", "attention", "not_delivered", false},
	} {
		run := replayRun{Expected: test.expected, Decision: test.decision, Surfaced: test.shown}
		scoreReplayRun(dataset, &replayArm{}, &run, workrun.Outcome{})
		if run.Outcome != test.outcome {
			t.Fatalf("%s / %s: got %s, want %s", test.expected, test.decision, run.Outcome, test.outcome)
		}
	}
}
