package cliagent

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gongahkia/bag-of-noids/internal/agent"
)

// NOIDS_RUN_LIVE_PI=1 [NOIDS_LIVE_PI_MODEL=openai-codex/gpt-5.6-luna] go test ./internal/cliagent -run TestLivePiBridge -v
func TestLivePiBridge(t *testing.T) {
	if os.Getenv("NOIDS_RUN_LIVE_PI") != "1" {
		t.Skip("opt-in request through the user's signed-in Pi")
	}
	install, err := FindPi()
	if err != nil {
		t.Fatal(err)
	}
	bridge := &PiBridge{Install: install}
	defer bridge.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	models, err := bridge.Models(ctx)
	if err != nil || len(models) == 0 {
		t.Fatal("no Pi models", err)
	}
	name := os.Getenv("NOIDS_LIVE_PI_MODEL")
	if name == "" {
		name = models[0].NoidsName()
	}
	t.Log("pi", install.Version, "models", len(models), "using", name)
	model := PiModel{Bridge: bridge, Name: name}
	tool := agent.ToolDefinition{Name: "word_count", Description: "Count the words in a text.", Parameters: json.RawMessage(`{"type":"object","properties":{"text":{"type":"string"}},"required":["text"],"additionalProperties":false}`)}
	history := []agent.Message{{Role: agent.RoleUser, Content: `Use word_count on "red green blue".`}}
	first, err := model.Complete(ctx, agent.TurnRequest{System: "You are Noids. Use the offered tools when asked.", Messages: history, Tools: []agent.ToolDefinition{tool}})
	if err != nil || len(first.ToolCalls) != 1 || first.ToolCalls[0].Name != "word_count" || !first.Usage.Reported {
		t.Fatalf("first turn %+v %v", first, err)
	}
	t.Log("first usage", first.Usage.InputTokens, first.Usage.OutputTokens)
	call := first.ToolCalls[0]
	history = append(history,
		agent.Message{Role: agent.RoleAgent, Content: first.Text, ToolCalls: first.ToolCalls, ProviderData: first.ProviderData},
		agent.Message{Role: agent.RoleTool, ToolCallID: call.ID, ToolName: call.Name, Content: "3"})
	second, err := model.Complete(ctx, agent.TurnRequest{System: "You are Noids.", Messages: history, Tools: []agent.ToolDefinition{tool}})
	if err != nil || len(second.ToolCalls) != 0 || !strings.Contains(second.Text, "3") {
		t.Fatalf("second turn %+v %v", second, err)
	}
	// History written by another Noids model (no Pi provider data) replays too.
	foreign := []agent.Message{
		{Role: agent.RoleUser, Content: `Use word_count on "a b".`},
		{Role: agent.RoleAgent, ToolCalls: []agent.ToolCall{{ID: "call_foreign1", Name: "word_count", Arguments: json.RawMessage(`{"text":"a b"}`)}}},
		{Role: agent.RoleTool, ToolCallID: "call_foreign1", ToolName: "word_count", Content: "2"},
	}
	third, err := model.Complete(ctx, agent.TurnRequest{System: "You are Noids.", Messages: foreign, Tools: []agent.ToolDefinition{tool}})
	if err != nil || !strings.Contains(third.Text, "2") {
		t.Fatalf("foreign history %+v %v", third, err)
	}
	// Structured output follows Noids' JSON-in-text contract.
	type answer struct {
		Kind string `json:"kind"`
	}
	value, err := agent.CompleteStructured(ctx, model, agent.TurnRequest{System: "Classify the message.", Messages: []agent.Message{{Role: agent.RoleUser, Content: "hello"}}},
		agent.OutputContract{Name: "answer", Schema: json.RawMessage(`{"type":"object","properties":{"kind":{"type":"string","enum":["greeting","other"]}},"required":["kind"],"additionalProperties":false}`)},
		func(answer) error { return nil })
	if err != nil || value.Kind != "greeting" {
		t.Fatalf("structured %+v %v", value, err)
	}
}
