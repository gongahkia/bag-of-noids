package cliagent

import (
	"bufio"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/gongahkia/bag-of-noids/internal/agent"
)

// TestPiBridgeHelperProcess is the fake bridge. It answers like
// pi_bridge.mjs and records every request it receives on stderr-free stdout.
func TestPiBridgeHelperProcess(t *testing.T) {
	if os.Getenv("NOIDS_PI_FAKE_BRIDGE") != "1" {
		return
	}
	out := json.NewEncoder(os.Stdout)
	out.Encode(map[string]any{"ready": true})
	scanner := bufio.NewScanner(os.Stdin)
	scanner.Buffer(make([]byte, 1<<20), 1<<20)
	for scanner.Scan() {
		var request map[string]any
		json.Unmarshal(scanner.Bytes(), &request)
		id, _ := request["id"].(string)
		switch request["op"] {
		case "models":
			out.Encode(map[string]any{"id": id, "models": []map[string]any{
				{"provider": "openai-codex", "id": "gpt-5.6-luna", "name": "Luna", "context_window": 272000, "max_tokens": 128000},
				{"provider": "bad provider", "id": "x"},
			}})
		case "abort":
			out.Encode(map[string]any{"id": "aborted-" + request["target"].(string)})
		case "complete":
			context, _ := request["context"].(map[string]any)
			messages, _ := context["messages"].([]any)
			last, _ := messages[len(messages)-1].(map[string]any)
			text, _ := last["content"].(string)
			tools, _ := context["tools"].([]any)
			switch {
			case strings.Contains(text, "hang"):
				continue
			case strings.Contains(text, "crash"):
				os.Exit(3)
			case strings.Contains(text, "fail"):
				out.Encode(map[string]any{"id": id, "error": "provider\nrejected the request"})
			case strings.Contains(text, "rogue"):
				out.Encode(map[string]any{"id": id, "message": map[string]any{"role": "assistant", "api": "openai-codex-responses", "content": []any{map[string]any{"type": "toolCall", "id": "call_1", "name": "delete_everything", "arguments": map[string]any{}}}}})
			default:
				echo, _ := json.Marshal(map[string]any{"tools": len(tools), "required": request["required"], "system": context["systemPrompt"], "messages": messages})
				out.Encode(map[string]any{"id": id, "message": map[string]any{
					"role": "assistant", "api": "openai-codex-responses", "stopReason": "toolUse",
					"content": []any{map[string]any{"type": "text", "text": string(echo)}, map[string]any{"type": "toolCall", "id": "call_1|fc_1", "name": "word_count", "arguments": map[string]any{"text": "red green blue"}}},
					"usage":   map[string]any{"input": 60, "output": 20, "cacheRead": 6},
				}})
			}
		}
	}
	os.Exit(0)
}

func fakePiBridge(t *testing.T) *PiBridge {
	bridge := &PiBridge{Command: func() *exec.Cmd {
		cmd := exec.Command(os.Args[0], "-test.run=^TestPiBridgeHelperProcess$")
		cmd.Env = append(os.Environ(), "NOIDS_PI_FAKE_BRIDGE=1")
		return cmd
	}}
	t.Cleanup(bridge.Close)
	return bridge
}

var piWordCount = agent.ToolDefinition{Name: "word_count", Description: "Count words.", Parameters: json.RawMessage(`{"type":"object","properties":{"text":{"type":"string"}}}`)}

func TestPiModelReturnsOfferedToolCallsToNoids(t *testing.T) {
	bridge := fakePiBridge(t)
	ctx := context.Background()
	models, err := bridge.Models(ctx)
	if err != nil || len(models) != 1 || models[0].NoidsName() != "openai-codex/gpt-5.6-luna" || models[0].ContextWindow != 272000 {
		t.Fatal("invalid model names must be dropped", models, err)
	}
	model := PiModel{Bridge: bridge, Name: "openai-codex/gpt-5.6-luna"}
	turn, err := model.Complete(ctx, agent.TurnRequest{System: "sys", Messages: []agent.Message{{Role: agent.RoleUser, Content: "count"}}, Tools: []agent.ToolDefinition{piWordCount}})
	if err != nil || len(turn.ToolCalls) != 1 || turn.ToolCalls[0].Name != "word_count" || string(turn.ToolCalls[0].Arguments) != `{"text":"red green blue"}` {
		t.Fatalf("%+v %v", turn, err)
	}
	if turn.Usage.InputTokens != 66 || turn.Usage.OutputTokens != 20 || !turn.Usage.Reported || len(turn.ProviderData) == 0 {
		t.Fatal("usage or replay data missing", turn.Usage)
	}
	if _, err := model.Complete(ctx, agent.TurnRequest{Messages: []agent.Message{{Role: agent.RoleUser, Content: "rogue"}}, Tools: []agent.ToolDefinition{piWordCount}}); err == nil || !strings.Contains(err.Error(), "did not offer") {
		t.Fatal("accepted a tool Noids did not offer", err)
	}
	if _, err := model.Complete(ctx, agent.TurnRequest{Messages: []agent.Message{{Role: agent.RoleUser, Content: "fail"}}}); err == nil || strings.Contains(err.Error(), "\n") || !strings.Contains(err.Error(), "rejected the request") {
		t.Fatal("bridge error not reported on one line", err)
	}
}

func TestPiModelSendsOnlyTheRequiredTool(t *testing.T) {
	model := PiModel{Bridge: fakePiBridge(t), Name: "openai-codex/gpt-5.6-luna"}
	other := agent.ToolDefinition{Name: "other", Parameters: json.RawMessage(`{"type":"object"}`)}
	turn, err := model.Complete(context.Background(), agent.TurnRequest{Messages: []agent.Message{{Role: agent.RoleUser, Content: "count"}}, Tools: []agent.ToolDefinition{other, piWordCount}, RequiredTool: "word_count"})
	if err != nil {
		t.Fatal(err)
	}
	var echo struct {
		Tools    int    `json:"tools"`
		Required bool   `json:"required"`
		System   string `json:"system"`
	}
	json.Unmarshal([]byte(turn.Text), &echo)
	if echo.Tools != 1 || !echo.Required || !strings.Contains(echo.System, "requires a call to word_count") {
		t.Fatalf("%+v", echo)
	}
	if _, err := model.Complete(context.Background(), agent.TurnRequest{Messages: []agent.Message{{Role: agent.RoleUser, Content: "count"}}, Tools: []agent.ToolDefinition{other}, RequiredTool: "word_count"}); err == nil {
		t.Fatal("ran without the required tool")
	}
}

func TestPiModelCancellationAndBridgeFailure(t *testing.T) {
	bridge := fakePiBridge(t)
	model := PiModel{Bridge: bridge, Name: "openai-codex/gpt-5.6-luna"}
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	if _, err := model.Complete(ctx, agent.TurnRequest{Messages: []agent.Message{{Role: agent.RoleUser, Content: "hang"}}}); err != context.DeadlineExceeded {
		t.Fatal("cancellation was not honoured", err)
	}
	if _, err := model.Complete(context.Background(), agent.TurnRequest{Messages: []agent.Message{{Role: agent.RoleUser, Content: "crash"}}}); err == nil {
		t.Fatal("a crashed bridge reported success")
	}
	// The next request starts a fresh bridge.
	if _, err := model.Complete(context.Background(), agent.TurnRequest{Messages: []agent.Message{{Role: agent.RoleUser, Content: "count"}}, Tools: []agent.ToolDefinition{piWordCount}}); err != nil {
		t.Fatal("bridge did not restart", err)
	}
}

func TestPiMessagesReplayPiStateAndTranslateOtherHistory(t *testing.T) {
	own := json.RawMessage(`{"role":"assistant","api":"openai-codex-responses","content":[{"type":"text","text":"mine"}]}`)
	messages, err := piMessages([]agent.Message{
		{Role: agent.RoleUser, Content: "hi", Images: []agent.Image{{MediaType: "image/png", Data: []byte{1, 2}}}},
		{Role: agent.RoleAgent, Content: "theirs", ToolCalls: []agent.ToolCall{{ID: "call_a", Name: "word_count", Arguments: json.RawMessage(`{"text":"a"}`)}}},
		{Role: agent.RoleTool, ToolCallID: "call_a", ToolName: "word_count", Content: "1"},
		{Role: agent.RoleAgent, Content: "mine", ProviderData: own},
	})
	if err != nil || len(messages) != 4 {
		t.Fatal(messages, err)
	}
	data, _ := json.Marshal(messages)
	text := string(data)
	for _, want := range []string{`{"data":"AQI=","mimeType":"image/png","type":"image"}`, `"api":"noids-history"`, `"stopReason":"toolUse"`, `{"arguments":{"text":"a"},"id":"call_a","name":"word_count","type":"toolCall"}`, `"role":"toolResult"`, `"toolCallId":"call_a"`, `{"role":"assistant","api":"openai-codex-responses","content":[{"type":"text","text":"mine"}]}`} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %s in %s", want, text)
		}
	}
	if _, err := piMessages([]agent.Message{{Role: agent.RoleAgent, ToolCalls: []agent.ToolCall{{ID: "x", Name: "y", Arguments: json.RawMessage(`{`)}}}}); err == nil {
		t.Fatal("accepted invalid history arguments")
	}
}

func TestPiVersionGate(t *testing.T) {
	for version, want := range map[string]bool{"0.85.0": true, "0.85.1": true, "0.86.0-beta.1": true, "1.0.0": true, "0.84.9": false, "0.9.0": false, "x": false} {
		if piVersionSupported(version) != want {
			t.Fatal(version)
		}
	}
	if !ValidPiModelName("openai-codex/gpt-5.6-luna") || !ValidPiModelName("openrouter/anthropic/claude-sonnet-5") || ValidPiModelName("gpt-5") || ValidPiModelName("a b/c") {
		t.Fatal("model name validation")
	}
}
