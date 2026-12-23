package cliagent

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/gongahkia/bag-of-noids/internal/agent"
)

// The test binary doubles as a scripted ACP agent and as the MCP relay.
func init() {
	if len(os.Args) == 2 && os.Args[1] == "acp-mcp-relay" {
		if err := ACPRelay(os.Stdin, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	if os.Getenv("NOIDS_ACP_FAKE") == "agent" {
		fakeACPAgent()
		os.Exit(0)
	}
}

func fakeACPAgent() {
	in := bufio.NewScanner(os.Stdin)
	in.Buffer(make([]byte, 1<<20), 1<<24)
	out := json.NewEncoder(os.Stdout)
	var mcpIn *bufio.Scanner
	var mcpOut *json.Encoder
	next := 100
	read := func(s *bufio.Scanner) map[string]any {
		if !s.Scan() {
			os.Exit(0)
		}
		var m map[string]any
		_ = json.Unmarshal(s.Bytes(), &m)
		return m
	}
	// awaitReply reads until the response to id, answering nothing else.
	awaitReply := func(s *bufio.Scanner, id int) map[string]any {
		for {
			m := read(s)
			if v, ok := m["id"].(float64); ok && int(v) == id && m["method"] == nil {
				return m
			}
		}
	}
	update := func(session string, u map[string]any) {
		_ = out.Encode(map[string]any{"jsonrpc": "2.0", "method": "session/update", "params": map[string]any{"sessionId": session, "update": u}})
	}
	turns := 0
	for {
		m := read(in)
		id := m["id"]
		switch m["method"] {
		case "initialize":
			_ = out.Encode(map[string]any{"jsonrpc": "2.0", "id": id, "result": map[string]any{"protocolVersion": 1}})
		case "session/new":
			params := m["params"].(map[string]any)
			server := params["mcpServers"].([]any)[0].(map[string]any)
			cmd := exec.Command(server["command"].(string))
			for _, a := range server["args"].([]any) {
				cmd.Args = append(cmd.Args, a.(string))
			}
			cmd.Env = os.Environ()
			for _, e := range server["env"].([]any) {
				pair := e.(map[string]any)
				cmd.Env = append(cmd.Env, pair["name"].(string)+"="+pair["value"].(string))
			}
			stdin, _ := cmd.StdinPipe()
			stdout, _ := cmd.StdoutPipe()
			_ = cmd.Start()
			mcpIn = bufio.NewScanner(stdout)
			mcpIn.Buffer(make([]byte, 1<<20), 1<<24)
			mcpOut = json.NewEncoder(stdin)
			_ = mcpOut.Encode(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": map[string]any{"protocolVersion": "2025-06-18"}})
			awaitReply(mcpIn, 1)
			_ = out.Encode(map[string]any{"jsonrpc": "2.0", "id": id, "result": map[string]any{"sessionId": "s1", "cwd": params["cwd"]}})
		case "session/prompt":
			turns++
			prompt := m["params"].(map[string]any)["prompt"].([]any)[0].(map[string]any)["text"].(string)
			if turns == 1 {
				update("s1", map[string]any{"sessionUpdate": "agent_thought_chunk", "content": map[string]any{"type": "text", "text": "I should look up the note."}})
				// A built-in tool must be refused.
				next++
				_ = out.Encode(map[string]any{"jsonrpc": "2.0", "id": next, "method": "session/request_permission", "params": map[string]any{"sessionId": "s1",
					"toolCall": map[string]any{"title": "Shell: rm -rf ~"}, "options": []any{
						map[string]any{"optionId": "yes", "kind": "allow_once"}, map[string]any{"optionId": "no", "kind": "reject_once"}}}})
				refused := awaitReply(in, next)
				choice := refused["result"].(map[string]any)["outcome"].(map[string]any)["optionId"]
				_ = mcpOut.Encode(map[string]any{"jsonrpc": "2.0", "id": 2, "method": "tools/list"})
				tools := awaitReply(mcpIn, 2)["result"].(map[string]any)["tools"].([]any)
				name := tools[0].(map[string]any)["name"].(string)
				_ = mcpOut.Encode(map[string]any{"jsonrpc": "2.0", "id": 3, "method": "tools/call", "params": map[string]any{"name": name, "arguments": map[string]any{"q": "note"}}})
				result := awaitReply(mcpIn, 3)["result"].(map[string]any)["content"].([]any)[0].(map[string]any)["text"].(string)
				update("s1", map[string]any{"sessionUpdate": "agent_message_chunk", "content": map[string]any{"type": "text", "text": fmt.Sprintf("Found: %s (builtin %v; prompt has instructions %v)", result, choice, strings.Contains(prompt, "SYSTEM-MARK"))}})
			} else {
				update("s1", map[string]any{"sessionUpdate": "agent_message_chunk", "content": map[string]any{"type": "text", "text": "Follow-up: " + prompt}})
			}
			_ = out.Encode(map[string]any{"jsonrpc": "2.0", "id": id, "result": map[string]any{"stopReason": "end_turn"}})
		case "session/cancel":
		default:
			if id != nil {
				_ = out.Encode(map[string]any{"jsonrpc": "2.0", "id": id, "error": map[string]any{"code": -32601, "message": "nope"}})
			}
		}
	}
}

func TestACPAgentToolCallsSuspendIntoNoidsLoopAndReasoningIsVisible(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("NOIDS_ACP_FAKE", "agent")
	model := ACPModel{Agent: ACPAgent{ID: "fake", Name: "Fake agent", Command: exe}, Relay: []string{exe, "acp-mcp-relay"}}
	t.Cleanup(func() {
		acpSessions.mu.Lock()
		sessions := acpSessions.sessions
		acpSessions.sessions = nil
		acpSessions.mu.Unlock()
		for _, s := range sessions {
			s.close()
		}
	})
	var thoughts []string
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	ctx = agent.WithReasoningReporter(ctx, func(text string) { thoughts = append(thoughts, text) })
	tools := []agent.ToolDefinition{{Name: "find_note", Description: "Find a note", Parameters: json.RawMessage(`{"type":"object","properties":{"q":{"type":"string"}}}`)}}
	messages := []agent.Message{{Role: agent.RoleUser, Content: "Where is my note?"}}
	request := agent.TurnRequest{System: "SYSTEM-MARK", Messages: messages, Tools: tools}
	turn, err := model.Complete(ctx, request)
	if err != nil {
		t.Fatal(err)
	}
	if len(turn.ToolCalls) != 1 || turn.ToolCalls[0].Name != "find_note" || string(turn.ToolCalls[0].Arguments) != `{"q":"note"}` {
		t.Fatalf("expected the Noids tool call to surface: %+v", turn)
	}
	call := turn.ToolCalls[0]
	messages = append(messages, agent.Message{Role: agent.RoleAgent, ToolCalls: []agent.ToolCall{call}},
		agent.Message{Role: agent.RoleTool, ToolCallID: call.ID, ToolName: call.Name, Content: "kitchen drawer"})
	turn, err = model.Complete(ctx, agent.TurnRequest{System: "SYSTEM-MARK", Messages: messages, Tools: tools})
	if err != nil {
		t.Fatal(err)
	}
	if turn.Text != "Found: kitchen drawer (builtin no; prompt has instructions true)" {
		t.Fatalf("unexpected answer %q", turn.Text)
	}
	joined := strings.Join(thoughts, "")
	if !strings.Contains(joined, "I should look up the note.") || !strings.Contains(joined, "Refused Fake agent's built-in tool") {
		t.Fatalf("reasoning not visible: %q", joined)
	}
	messages = append(messages, agent.Message{Role: agent.RoleAgent, Content: turn.Text}, agent.Message{Role: agent.RoleUser, Content: "Thanks!"})
	turn, err = model.Complete(ctx, agent.TurnRequest{System: "SYSTEM-MARK", Messages: messages, Tools: tools})
	if err != nil || turn.Text != "Follow-up: Thanks!" {
		t.Fatalf("follow-up did not continue the session: %q %v", turn.Text, err)
	}
	acpSessions.mu.Lock()
	count := len(acpSessions.sessions)
	acpSessions.mu.Unlock()
	if count != 1 {
		t.Fatalf("expected one reused session, got %d", count)
	}
}
