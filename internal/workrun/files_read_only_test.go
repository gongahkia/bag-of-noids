package workrun

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gongahkia/bag-of-noids/internal/action"
	"github.com/gongahkia/bag-of-noids/internal/agent"
	"github.com/gongahkia/bag-of-noids/internal/artifact"
)

func TestAGuessedQuestionCanStillEndInAReviewedEdit(t *testing.T) {
	for _, origin := range []string{"auto", "explicit"} {
		t.Run(origin, func(t *testing.T) {
			folder := t.TempDir()
			path := filepath.Join(folder, "garden.md")
			os.WriteFile(path, []byte("Mint every day."), 0600)
			raw, _ := json.Marshal(map[string]string{"operation": "request_access", "path": folder, "access": "write"})
			model := &scriptedModel{turns: []agent.Turn{{ToolCalls: []agent.ToolCall{{ID: "live", Name: "filesystem", Arguments: raw}}}, {Text: "Done."}, {Text: "Done."}}}
			operation := (Service{Executor: Executor{Model: model, StateDir: t.TempDir()}}).Start(context.Background(), Request{SourcePath: t.TempDir(), Objective: "Change mint in garden.md", Mode: action.Inspect, DecisionOrigin: origin, Contract: artifact.InspectionContract(), ForegroundApp: true, DisableDelegation: true, MaxSteps: 4})
			defer operation.Cancel()
			asked, reviews := false, operation.Interactions
			for {
				select {
				case review, open := <-reviews:
					if !open {
						reviews = nil
						continue
					}
					asked = true
					if err := operation.Respond(review.ID, false); err != nil {
						t.Fatal(err)
					}
					continue
				case <-operation.Done:
				case <-time.After(10 * time.Second):
					t.Fatal("timed out")
				}
				break
			}
			if asked != (origin == "auto") {
				t.Fatalf("%s: asked %v", origin, asked)
			}
			if body, _ := os.ReadFile(path); string(body) != "Mint every day." {
				t.Fatal("changed without approval")
			}
		})
	}
	for name, request := range map[string]Request{"scheduled": {DecisionOrigin: "auto"}, "planned": {ForegroundApp: true, Mode: action.Inspect, DecisionOrigin: "auto", TaskPlan: &TaskPlanReference{}}} {
		if !request.filesReadOnly() {
			t.Fatal(name)
		}
	}
}
