package workrun

import (
	"context"
	"encoding/json"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gongahkia/bag-of-noids/internal/agent"
	"github.com/gongahkia/bag-of-noids/internal/approvalgrant"
	"github.com/gongahkia/bag-of-noids/internal/tools"
)

func TestAlwaysAllowSkipsTheNextIdenticalCommandReview(t *testing.T) {
	state, _, request := claimedPlanFixture(t, []string{"read", "code", "checks", "draft"})
	request.RunID = "always-command"
	request.EnableCode = true
	var executed atomic.Int32
	argv := []string{"reviewed-fixture-command", "exact-argument"}
	model := &scriptedModel{turns: []agent.Turn{
		{ToolCalls: []agent.ToolCall{{ID: "code", Name: "delegate_agents", Arguments: json.RawMessage(`{"tasks":[{"agent":"code","task":"Perform the bounded fixture check"}]}`)}}},
		{ToolCalls: []agent.ToolCall{{ID: "report", Name: "write_artifact", Arguments: json.RawMessage(`{"path":"brief.md","content":"The fixture command ran twice."}`)}}},
		{Text: "Prepared brief.md for normal artifact review."},
	}}
	service := Service{Executor: Executor{Model: model, StateDir: state, Code: func(ctx context.Context, code CodeRequest) (CodeResult, error) {
		for range 2 {
			decision, err := code.Approve(ctx, argv)
			if err != nil {
				return CodeResult{}, err
			}
			if decision != tools.CommandAllowOnce {
				return CodeResult{}, errors.New("fixture command denied")
			}
			executed.Add(1)
		}
		return CodeResult{Summary: "Fixture command observed twice"}, nil
	}}}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	operation := service.Start(ctx, request)
	defer operation.Cancel()
	var interaction Interaction
	select {
	case interaction = <-operation.Interactions:
	case <-ctx.Done():
		t.Fatal("command review did not become pending")
	}
	if interaction.Remember == "" {
		t.Fatal("command review did not offer Always allow")
	}
	if err := operation.RespondPermission(interaction.ID, "full"); err == nil {
		t.Fatal("accepted a choice this review does not offer")
	}
	if err := operation.RespondPermission(interaction.ID, "always"); err != nil {
		t.Fatal(err)
	}
	go func() {
		for range operation.Events {
		}
	}()
	select {
	case result := <-operation.Done:
		if result.Err != nil {
			t.Fatal(result.Err)
		}
	case again, open := <-operation.Interactions:
		if open {
			t.Fatal("saved rule asked again", again)
		}
		if result := <-operation.Done; result.Err != nil {
			t.Fatal(result.Err)
		}
	case <-ctx.Done():
		t.Fatal("task did not finish")
	}
	if executed.Load() != 2 {
		t.Fatal("expected both commands to run", executed.Load())
	}
	grants, _ := approvalgrant.Open(state)
	if list, _ := grants.List(); len(list) != 1 || list[0].Kind != "command" {
		t.Fatal("rule not listed in Allowed", list)
	}
}
