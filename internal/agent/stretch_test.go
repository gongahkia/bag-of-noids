package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

type countingModel struct {
	turn  func(step int, request TurnRequest) Turn
	turns int
}

func (m *countingModel) Complete(_ context.Context, request TurnRequest) (Turn, error) {
	m.turns++
	return m.turn(m.turns, request), nil
}

type echoTool struct{}

func (echoTool) Definition() ToolDefinition {
	return ToolDefinition{Name: "look", Description: "Looks", Parameters: json.RawMessage(`{"type":"object"}`)}
}
func (echoTool) Execute(context.Context, json.RawMessage) (ToolResult, error) {
	return ToolResult{Content: "seen"}, nil
}

func look(at int) Turn {
	return Turn{ToolCalls: []ToolCall{{ID: fmt.Sprint("call-", at), Name: "look", Arguments: json.RawMessage(fmt.Sprintf(`{"at":%d}`, at))}}}
}

func TestALongJobGoesOnWhileItGetsSomewhere(t *testing.T) {
	model := &countingModel{turn: func(step int, _ TurnRequest) Turn {
		if step == 9 {
			return Turn{Text: "finished"}
		}
		return look(step)
	}}
	extended := 0
	result, err := (Runner{Model: model, Tools: []Tool{echoTool{}}}).Run(t.Context(), RunOptions{Task: "look", MaxSteps: 3, StepCeiling: 12, OnEvent: func(event Event) {
		if event.Kind == EventRunExtended {
			extended++
		}
	}})
	if err != nil || result.FinalText != "finished" || result.Steps != 9 || extended != 3 {
		t.Fatalf("%q after %d steps, extended %d times: %v", result.FinalText, result.Steps, extended, err)
	}
}

func TestAJobGoingRoundInCirclesHandsOver(t *testing.T) {
	for name, test := range map[string]struct {
		at    func(step int) int
		steps int
	}{
		"the same call again and again": {func(int) int { return 1 }, 4},
		"the longest a job may be":      {func(step int) int { return step }, 12},
	} {
		model := &countingModel{turn: func(step int, request TurnRequest) Turn {
			if len(request.Tools) == 0 {
				if !strings.Contains(request.System, "last step") {
					t.Error("the model was not told")
				}
				return Turn{Text: "this far"}
			}
			return look(test.at(step))
		}}
		result, err := (Runner{Model: model, Tools: []Tool{echoTool{}}}).Run(t.Context(), RunOptions{Task: "look", MaxSteps: 4, StepCeiling: 12})
		if err != nil || result.FinalText != "this far" || result.Steps != test.steps {
			t.Errorf("%s: %q after %d steps: %v", name, result.FinalText, result.Steps, err)
		}
	}
}

func TestAJobThatCalledNothingIsNotGettingSomewhere(t *testing.T) {
	var p stretchProgress
	if p.keeps(false) {
		t.Fatal("a job without a single call went on")
	}
	if !p.keeps(true) {
		t.Fatal("a job resumed at its last step was cut off")
	}
}
