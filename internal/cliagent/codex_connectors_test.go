package cliagent

import (
	"encoding/json"
	"strings"
	"testing"
)

// The shape below follows Codex App Server's mcpServerStatus/list reply; the
// tool names and hints are the ones a Codex sign-in's Gmail and Calendar
// apps report. No account data.
const syntheticStatus = `{"data":[
 {"name":"node_repl","tools":{"x":{"name":"x"}}},
 {"name":"codex_apps","tools":{
  "gmail.search_emails":{"name":"gmail.search_emails","title":"Search","description":"Search mail","inputSchema":{"type":"object"},"annotations":{"readOnlyHint":true,"destructiveHint":false}},
  "gmail.send_email":{"name":"gmail.send_email","annotations":{"readOnlyHint":false,"destructiveHint":false,"openWorldHint":true}},
  "google_calendar.delete_event":{"name":"google_calendar.delete_event","annotations":{"readOnlyHint":false,"destructiveHint":true}},
  "gmail.unhinted":{"name":"gmail.unhinted"}
 }}],"nextCursor":"page-2"}`

func TestParseConnectorStatusKeepsHints(t *testing.T) {
	tools, next, err := parseConnectorStatus(json.RawMessage(syntheticStatus))
	if err != nil {
		t.Fatal(err)
	}
	if next != "page-2" || len(tools) != 4 {
		t.Fatalf("next=%q tools=%d", next, len(tools))
	}
	byName := map[string]ConnectorTool{}
	for _, tool := range tools {
		byName[tool.Name] = tool
	}
	if !byName["gmail.search_emails"].ReadOnly || byName["gmail.send_email"].ReadOnly || byName["gmail.unhinted"].ReadOnly {
		t.Fatalf("read-only hints wrong: %+v", byName)
	}
	if !byName["google_calendar.delete_event"].Destructive || !byName["gmail.unhinted"].Destructive {
		t.Fatalf("destructive defaults wrong: %+v", byName)
	}
}

func TestConnectorCallResult(t *testing.T) {
	ok, err := connectorCallResult(json.RawMessage(`{"content":[{"type":"text","text":"3 unread"}],"structuredContent":{"count":3}}`))
	if err != nil || !strings.Contains(string(ok), `"count":3`) || !strings.Contains(string(ok), "3 unread") {
		t.Fatalf("ok=%s err=%v", ok, err)
	}
	_, err = connectorCallResult(json.RawMessage(`{"content":[{"type":"text","text":"Gmail is not connected"}],"isError":true}`))
	if err == nil || !strings.Contains(err.Error(), "not connected") {
		t.Fatalf("err = %v", err)
	}
}

func TestConnectorArgsKeepAppsOnly(t *testing.T) {
	args := strings.Join(codexConnectorArgs(), " ")
	for _, off := range []string{"shell_tool", "plugins", "hooks", "multi_agent", "image_generation"} {
		if !strings.Contains(args, "--disable "+off) {
			t.Errorf("%s left on: %s", off, args)
		}
	}
	if strings.Contains(args, "--disable apps") {
		t.Fatalf("apps disabled: %s", args)
	}
}
