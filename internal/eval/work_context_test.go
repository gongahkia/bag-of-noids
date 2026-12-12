package eval

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gongahkia/hot-cross-buns/internal/action"
	"github.com/gongahkia/hot-cross-buns/internal/agent"
	"github.com/gongahkia/hot-cross-buns/internal/artifact"
	"github.com/gongahkia/hot-cross-buns/internal/goal"
	"github.com/gongahkia/hot-cross-buns/internal/memory"
	"github.com/gongahkia/hot-cross-buns/internal/workrun"
)

type continuityRecorder struct{ systems []string }

func (m *continuityRecorder) Complete(_ context.Context, req agent.TurnRequest) (agent.Turn, error) {
	m.systems = append(m.systems, req.System)
	return agent.Turn{Text: "Checked."}, nil
}

func TestLiveEvaluationProjectsTheCurrentGoalIntoEachConfiguredTurn(t *testing.T) {
	for _, configured := range []bool{true, false} {
		for _, without := range []bool{false, true} {
			t.Run(fmt.Sprintf("defaults-%t/control-%t", configured, without), func(t *testing.T) {
				root := t.TempDir()
				if err := os.Mkdir(filepath.Join(root, "records"), 0700); err != nil {
					t.Fatal(err)
				}
				c := WorkCase{ID: "context", Family: "continuity", Split: WorkSplitDevelopment, Source: "records", Objective: "Prepare today's brief.",
					Mode: action.Inspect, Contract: artifact.InspectionContract(), MaxSteps: 2,
					Goal:      &WorkGoalSeed{Title: "Berry garden", Context: "Track only flowers", Steps: []string{"Visit orchard"}, Memory: []string{"Bring a straw basket"}},
					Followups: []WorkFollowup{{Objective: "Which plants need attention?", GoalContext: "Track only herbs"}},
					Graders:   []WorkGrader{{Kind: "status", Version: 1, Expected: "completed"}}}
				data := WorkDataset{ID: "goal-state", Target: "work.v1", Version: 1, Cases: []WorkCase{c}}
				options := WorkEvalOptions{ID: "goal-state", ReportDir: filepath.Join(root, "report"), Provider: "synthetic", Model: "recorder", Attempts: 1,
					Live: true, BaselineNoGoal: without, MaxRequests: 8, Split: WorkSplitDevelopment}
				model := &continuityRecorder{}
				defaults := &workrun.Request{Provider: "synthetic/recorder"}
				var state string
				result, err := RunWorkExperiment(t.Context(), filepath.Join(root, "dataset.json"), data, options, func(_ WorkCase, dir string) (workrun.Service, error) {
					state = dir
					s := workrun.Service{Executor: workrun.Executor{StateDir: dir, Model: model}}
					if configured {
						s.Defaults = defaults
					}
					return s, nil
				})
				if err != nil || result.Passed != 1 || len(model.systems) != 2 {
					t.Fatalf("missing turns: %d calls, %v, %v", len(model.systems), err, result.Categories)
				}
				for i, system := range model.systems {
					for _, marker := range []string{"Berry garden", "Bring a straw basket", "Visit orchard", []string{"Track only flowers", "Track only herbs"}[i]} {
						if strings.Contains(system, marker) == without {
							t.Errorf("turn %d, wrong context for %q", i+1, marker)
						}
					}
					if i == 1 && strings.Contains(system, "Track only flowers") {
						t.Error("earlier preference leaked through correction")
					}
				}
				if defaults.GoalID != "" || defaults.MemoryContext != "" || defaults.GoalPlanContext != "" {
					t.Fatal("mutated service factory defaults")
				}
				if without {
					projects, err := goal.Open(state)
					if err != nil {
						t.Fatal(err)
					}
					records, err := projects.List()
					if err != nil || len(records) != 0 {
						t.Fatal("control profile contains the private goal")
					}
					store, err := memory.Open(state)
					if err != nil {
						t.Fatal(err)
					}
					facts, err := store.ListAll(false)
					if err != nil || len(facts) != 0 {
						t.Fatal("control profile contains private memory")
					}
				}
			})
		}
	}
}
