package cliagent

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/gongahkia/bag-of-noids/internal/agent"
)

func TestCodexModelDisablesBuiltInActionsForEveryTurn(t *testing.T) {
	for _, codeMode := range []bool{false, true} {
		args := codexModelArgs(codeMode)
		disabled := make(map[string]bool)
		for i, arg := range args {
			if arg == "--disable" {
				disabled[args[i+1]] = true
			}
		}
		for _, name := range []string{"image_generation", "view_image", "shell_tool", "apps", "plugins", "hooks", "skill_search", "multi_agent", "multi_agent_v2"} {
			if !disabled[name] {
				t.Errorf("code mode %t: missing guard for %s", codeMode, name)
			}
		}
		if disabled["code_mode_host"] == codeMode {
			t.Fatalf("code mode host setting does not match Noids tools: %v", args)
		}
	}
}

func TestCodexDynamicToolsRegisterNoidsDefinitions(t *testing.T) {
	specs := codexDynamicTools([]agent.ToolDefinition{
		{Name: "read_file", Description: "Read a file.", Parameters: json.RawMessage(`{"type":"object","properties":{"path":{"type":"string"}}}`)},
		{Name: "discover_tools", Description: "Expose more tools."},
	})
	if len(specs) != 2 || specs[0]["type"] != "function" || specs[0]["name"] != "read_file" || specs[0]["description"] != "Read a file." ||
		string(specs[0]["inputSchema"].(json.RawMessage)) != `{"type":"object","properties":{"path":{"type":"string"}}}` {
		t.Fatalf("specs=%+v", specs)
	}
	if schema := string(specs[1]["inputSchema"].(json.RawMessage)); schema != `{"type":"object","properties":{}}` {
		t.Fatalf("tool without parameters registered schema %s", schema)
	}
}

func codexEvents(t *testing.T, events ...string) *rpcWire {
	t.Helper()
	wire := &rpcWire{events: make(chan json.RawMessage, len(events))}
	for _, event := range events {
		wire.events <- json.RawMessage(event)
	}
	return wire
}

func TestCodexDynamicToolCallsReturnToNoidsLoopWithSampleUsage(t *testing.T) {
	defer func(previous time.Duration) { codexCallSettle = previous }(codexCallSettle)
	codexCallSettle = 20 * time.Millisecond
	wire := codexEvents(t,
		`{"method":"rawResponse/completed","params":{"threadId":"own","turnId":"turn","responseId":"one","usage":{"inputTokens":6700,"outputTokens":21}}}`,
		`{"method":"item/started","params":{"threadId":"own","turnId":"turn","item":{"type":"dynamicToolCall"}}}`,
		`{"id":0,"method":"item/tool/call","params":{"threadId":"own","turnId":"turn","callId":"call-a","tool":"read_file","arguments":{"path":"notes.txt"}}}`,
		`{"id":1,"method":"item/tool/call","params":{"threadId":"own","turnId":"turn","callId":"call-b","tool":"read_file","arguments":{"path":"deadlines.txt"}}}`,
	)
	turn, err := readCodexModelTurn(context.Background(), wire, "own", "turn", map[string]bool{"read_file": true})
	if err != nil || len(turn.ToolCalls) != 2 || turn.ToolCalls[0].ID != "call-a" || turn.ToolCalls[1].Name != "read_file" ||
		string(turn.ToolCalls[1].Arguments) != `{"path":"deadlines.txt"}` {
		t.Fatalf("turn=%+v err=%v", turn, err)
	}
	if !turn.Usage.Reported || turn.Usage.InputTokens != 6700 || turn.Usage.OutputTokens != 21 {
		t.Fatalf("tool turn lost its sample usage: %+v", turn.Usage)
	}
}

func TestCodexRejectsItemsWithOnlySafeCategories(t *testing.T) {
	for kind, category := range map[string]string{
		"imageGeneration": "image generation", "imageView": "image viewing", "webSearch": "web search",
		"collabAgentToolCall": "agent call", "subAgentActivity": "agent activity", "commandExecution": "command",
		"fileChange": "file change", "mcpToolCall": "MCP call", "hookPrompt": "hook",
		"functionCallOutput": "tool output", "enteredReviewMode": "review start", "exitedReviewMode": "review end",
		"unlisted-private-marker": "unknown type",
	} {
		wire := codexEvents(t,
			`{"method":"rawResponse/completed","params":{"threadId":"own","turnId":"turn","usage":{"inputTokens":155,"outputTokens":19}}}`,
			`{"method":"item/completed","params":{"threadId":"own","turnId":"turn","item":{"type":"agentMessage","text":"private text"}}}`,
			`{"id":0,"method":"item/tool/call","params":{"threadId":"own","turnId":"turn","callId":"one","tool":"read_file","arguments":{"path":"note.txt"}}}`,
			`{"method":"item/started","params":{"threadId":"own","turnId":"turn","item":{"type":"`+kind+`","name":"private tool","text":"private argument"}}}`)
		turn, err := readCodexModelTurn(t.Context(), wire, "own", "turn", map[string]bool{"read_file": true})
		want := codexTurnError("Noids stopped this turn because Codex reported an unsupported event (" + category + ")")
		if !errors.Is(err, want) || len(turn.ToolCalls) != 0 || turn.Text != "" || turn.Usage.InputTokens != 155 || turn.Usage.OutputTokens != 19 {
			t.Errorf("%s: expected a bounded error, metered usage and no partial results", category)
		}
	}
}

func TestCodexDynamicToolCallsStayInScopeWithoutPartialCalls(t *testing.T) {
	scope := map[string]bool{"read_file": true}
	valid := `{"id":0,"method":"item/tool/call","params":{"threadId":"own","turnId":"turn","callId":"ok","tool":"read_file","arguments":{"path":"notes.txt"}}}`
	for _, event := range []string{
		`{"id":1,"method":"item/tool/call","params":{"threadId":"own","turnId":"turn","callId":"x","tool":"shell","arguments":{}}}`,
		`{"id":1,"method":"item/tool/call","params":{"threadId":"own","turnId":"turn","callId":"x","tool":"read_file","namespace":"other","arguments":{}}}`,
		`{"id":1,"method":"item/tool/call","params":{"threadId":"own","turnId":"turn","callId":"x","tool":"read_file","arguments":[]}}`,
		`{"id":1,"method":"item/tool/call","params":{"threadId":"subagent","turnId":"turn","callId":"x","tool":"read_file","arguments":{}}}`,
		`{"id":1,"method":"item/tool/requestUserInput","params":{"threadId":"own","turnId":"turn"}}`,
		`{"method":"item/started","params":{"threadId":"own","turnId":"turn","item":{"type":"imageGeneration"}}}`,
		`{"method":"item/completed","params":{"threadId":"own","turnId":"turn","item":{"type":"imageView"}}}`,
		`{"method":"item/started","params":{"threadId":"own","turnId":"turn","item":{"type":"collabAgentToolCall"}}}`,
	} {
		turn, err := readCodexModelTurn(context.Background(), codexEvents(t, valid, event), "own", "turn", scope)
		if err == nil || len(turn.ToolCalls) != 0 || turn.Text != "" {
			t.Fatalf("accepted %s: %+v %v", event, turn, err)
		}
	}
	// Without registered Noids tools a dynamic tool item is a built-in action.
	if _, err := readCodexModelTurn(context.Background(), codexEvents(t, `{"method":"item/started","params":{"threadId":"own","turnId":"turn","item":{"type":"dynamicToolCall"}}}`), "own", "turn", nil); !errors.Is(err, codexTurnError("Noids stopped this turn because Codex reported an unsupported event (unexpected tool call)")) {
		t.Fatal("expected a safe rejection of a dynamic tool item on a turn without Noids tools")
	}
}

func TestCodexMayWait(t *testing.T) {
	turn, err := readCodexModelTurn(context.Background(), codexEvents(t,
		`{"method":"item/started","params":{"threadId":"own","turnId":"turn","item":{"type":"sleep","durationMs":500}}}`,
		`{"method":"item/completed","params":{"threadId":"own","turnId":"turn","item":{"type":"agentMessage","text":"done"}}}`,
		`{"method":"turn/completed","params":{"threadId":"own","turn":{"id":"turn","status":"completed"}}}`), "own", "turn", nil)
	if err != nil || turn.Text != "done" {
		t.Fatalf("%q %v", turn.Text, err)
	}
}

func TestCodexModelReplaysToolResultsAsCorrelatedHistory(t *testing.T) {
	history, input, err := codexModelInput([]agent.Message{
		{Role: agent.RoleUser, Content: "Read the file and draft a brief."},
		{Role: agent.RoleAgent, ToolCalls: []agent.ToolCall{{ID: "read-one", Name: "read_file", Arguments: json.RawMessage(`{"path":"rehearsal.txt"}`)}}},
		{Role: agent.RoleTool, ToolCallID: "read-one", ToolName: "read_file", Content: "The rehearsal is at 14:20."},
	})
	if err != nil || len(history) != 3 || len(input) != 1 || history[0]["role"] != "user" {
		t.Fatalf("history=%+v input=%q err=%v", history, input, err)
	}
	if history[1]["type"] != "function_call" || history[1]["call_id"] != "read-one" ||
		history[2]["type"] != "function_call_output" || history[2]["call_id"] != "read-one" ||
		history[2]["output"] != "The rehearsal is at 14:20." {
		t.Fatalf("tool history lost correlation: %+v", history)
	}
}

func TestCodexModelHandsOverImages(t *testing.T) {
	photo := agent.Image{Name: "receipt.png", MediaType: "image/png", Data: []byte("png")}
	history, input, err := codexModelInput([]agent.Message{
		{Role: agent.RoleUser, IsObservation: true, Content: "Screenshot", Images: []agent.Image{photo}},
		{Role: agent.RoleUser, Content: "What did I pay?", Images: []agent.Image{photo}},
	})
	data, _ := json.Marshal([]any{history, input})
	if err != nil || !strings.Contains(string(data), `{"image_url":"data:image/png;base64,cG5n","type":"input_image"}`) || !strings.Contains(string(data), `{"type":"image","url":"data:image/png;base64,cG5n"}`) {
		t.Fatal(string(data), err)
	}
}

func TestCodexModelRejectsNativeSideEffectsAndHonorsCancellation(t *testing.T) {
	for _, event := range []string{
		`{"id":10,"method":"item/commandExecution/requestApproval","params":{"threadId":"own","turnId":"turn"}}`,
		`{"method":"item/started","params":{"threadId":"own","turnId":"turn","item":{"type":"mcpToolCall"}}}`,
	} {
		wire := &rpcWire{events: make(chan json.RawMessage, 1)}
		wire.events <- json.RawMessage(event)
		if _, err := readCodexModelTurn(context.Background(), wire, "own", "turn", nil); err == nil {
			t.Fatalf("accepted native action: %s", event)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	wire := &rpcWire{events: make(chan json.RawMessage)}
	if _, err := readCodexModelTurn(ctx, wire, "own", "turn", nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled model turn: %v", err)
	}
}

func TestCodexModelReturnsCompletedTextAndUsageForOwnedTurn(t *testing.T) {
	wire := &rpcWire{events: make(chan json.RawMessage, 4)}
	for _, event := range []string{
		`{"method":"item/completed","params":{"threadId":"own","turnId":"turn","item":{"type":"agentMessage","text":"result"}}}`,
		`{"method":"item/completed","params":{"threadId":"other","turnId":"turn","item":{"type":"agentMessage","text":"unrelated"}}}`,
		`{"method":"thread/tokenUsage/updated","params":{"threadId":"own","turnId":"turn","tokenUsage":{"total":{"inputTokens":40,"outputTokens":12}}}}`,
		`{"method":"turn/completed","params":{"threadId":"own","turn":{"id":"turn","status":"completed"}}}`,
	} {
		wire.events <- json.RawMessage(event)
	}
	turn, err := readCodexModelTurn(context.Background(), wire, "own", "turn", nil)
	if err != nil || turn.Text != "result" || !turn.Usage.Reported || turn.Usage.InputTokens != 40 || turn.Usage.OutputTokens != 12 {
		t.Fatalf("turn=%+v err=%v", turn, err)
	}
}
