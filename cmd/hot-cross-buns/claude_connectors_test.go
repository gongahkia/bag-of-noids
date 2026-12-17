package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/gongahkia/hot-cross-buns/internal/connector"
)

func claudeEvents(lines ...string) []json.RawMessage {
	out := make([]json.RawMessage, len(lines))
	for i, line := range lines {
		out[i] = json.RawMessage(line)
	}
	return out
}

func TestClaudeConnectorToolsComeFromTheInitEvent(t *testing.T) {
	init := `{"type":"system","subtype":"init","tools":["Bash","mcp__claude_ai_Gmail__search_threads","mcp__claude_ai_Gmail__create_draft","mcp__claude_ai_Gmail__Bad-Name","mcp__claude_ai_Google_Calendar__list_events"],"mcp_servers":[{"name":"claude.ai Gmail","status":"connected"},{"name":"claude.ai Google Calendar","status":"connected"}]}`
	tools, err := claudeToolsFromInit(claudeEvents(init), "gmail")
	if err != nil || len(tools) != 2 {
		t.Fatalf("tools=%+v err=%v", tools, err)
	}
	if tools[0].Name != "gmail.search_threads" || !tools[0].ReadOnly || tools[1].Name != "gmail.create_draft" || tools[1].ReadOnly {
		t.Fatalf("a search is a read and a draft is a write: %+v", tools)
	}
	pending := `{"type":"system","subtype":"init","tools":[],"mcp_servers":[{"name":"claude.ai Gmail","status":"needs-auth"}]}`
	if _, err := claudeToolsFromInit(claudeEvents(pending), "gmail"); err == nil || !strings.Contains(err.Error(), "/mcp") {
		t.Fatalf("a connector that needs sign-in must say how to fix it: %v", err)
	}
}

func TestClaudeConnectorCallUsesTheToolsOwnResult(t *testing.T) {
	tool := "mcp__claude_ai_Gmail__search_threads"
	call := `{"type":"assistant","message":{"content":[{"type":"tool_use","id":"t1","name":"` + tool + `","input":{"query":"is:unread","max_results":5}}]}}`
	result := `{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"t1","content":[{"type":"text","text":"{\"threads\":[]}"}]}]}}`
	text := `{"type":"assistant","message":{"content":[{"type":"text","text":"done, and here is a made-up summary"}]}}`
	got, err := claudeToolResult(claudeEvents(call, result, text), tool, json.RawMessage(`{"max_results":5,"query":"is:unread"}`))
	if err != nil || !strings.Contains(string(got), `threads`) || strings.Contains(string(got), "made-up") {
		t.Fatalf("got=%s err=%v", got, err)
	}
	if _, err := claudeToolResult(claudeEvents(call, result), tool, json.RawMessage(`{"query":"is:starred","max_results":5}`)); err == nil {
		t.Fatal("changed arguments must be refused")
	}
	other := `{"type":"assistant","message":{"content":[{"type":"tool_use","id":"t2","name":"mcp__claude_ai_Gmail__send_email","input":{}}]}}`
	if _, err := claudeToolResult(claudeEvents(other), tool, json.RawMessage(`{}`)); err == nil {
		t.Fatal("a different tool must be refused")
	}
	if _, err := claudeToolResult(claudeEvents(text), tool, json.RawMessage(`{}`)); err == nil {
		t.Fatal("no call means no result")
	}
	failed := `{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"t1","is_error":true,"content":"not connected"}]}}`
	if _, err := claudeToolResult(claudeEvents(call, failed), tool, json.RawMessage(`{"query":"is:unread","max_results":5}`)); err == nil {
		t.Fatal("a refused call must fail")
	}
}

func TestSubscriptionConnectionsCanUseClaudeCode(t *testing.T) {
	for _, d := range subscriptionDescriptors("claude") {
		if brain, _, err := connector.ParseSubscriptionResource(d.Resource); err != nil || brain != "claude" {
			t.Fatalf("%s: %v %s", d.ID, err, brain)
		}
		if err := d.Validate(); err != nil {
			t.Fatal(err)
		}
	}
}
