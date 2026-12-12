package workapp

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/gongahkia/hot-cross-buns/internal/workrun"
)

func TestExtensionTrialReviewDoesNotPromiseInstallation(t *testing.T) {
	preview := map[string]any{"setting": "extension_setup", "action": "trial", "id": "demo", "storage": true,
		"tools": []string{"extension_demo_read"}, "checks": []map[string]any{{"tool": "read", "arguments": map[string]any{}, "expect_exact": "7"}}}
	result := approvalMessage(workrun.Interaction{ID: 2, Kind: "app_change", Preview: preview}).result
	if result.Title != "Try extension: demo" || !strings.Contains(result.Footer, "checks only") ||
		len(result.Sections) != 1 || !strings.Contains(result.Sections[0].Lines[0], "exactly") || !strings.Contains(result.Fields[3].Value, "Temporary") {
		t.Fatalf("misleading trial review: %+v", result)
	}
}

func TestExtensionReviewsShowExactFilesAndCallArguments(t *testing.T) {
	preview := map[string]any{"setting": "extension_setup", "action": "create", "id": "demo", "name": "Demo", "bundle_sha256": "abc", "tools": []string{"extension_demo_echo"},
		"files": []map[string]string{{"path": "tools/echo.py", "content": "#!/usr/bin/env python3\nprint('```')\n"}}, "effect": "Install these exact files.",
		"checks":  []map[string]any{{"tool": "echo", "arguments": map[string]any{"x": 1}, "expect": "1"}},
		"network": []string{"api.example.com"}, "storage": true}
	result := approvalMessage(workrun.Interaction{ID: 1, Kind: "app_change", Preview: preview}).result
	if result.Title != "Install extension: demo" || result.Preview != nil || len(result.Sections) != 2 || result.Sections[1].Lines[0] != `echo {"x":1} → expects “1”` {
		t.Fatalf("result=%+v", result)
	}
	fields := map[string]string{}
	for _, field := range result.Fields {
		fields[field.Label] = field.Value
	}
	if fields["Network"] != "api.example.com" || !strings.Contains(fields["Storage"], "private data folder") {
		t.Fatalf("access not shown: %+v", result.Fields)
	}
	code := result.Sections[0].Markdown
	if !strings.HasPrefix(code, "````python\n#!/usr/bin/env python3\nprint('```')\n````") {
		t.Fatalf("file not shown verbatim in a safe fence: %q", code)
	}
	call := approvalMessage(workrun.Interaction{ID: 2, Kind: "extension_call", Preview: workrun.ExtensionReview{Kind: "extension_call", Extension: "demo", Tool: "extension_demo_echo", Arguments: json.RawMessage(`{"x":1}`)}}).result
	if call.Title != "Run extension tool: demo" || call.Fields[1].Value != `{"x":1}` || !strings.Contains(call.Footer, "Always allow") {
		t.Fatalf("call=%+v", call)
	}
}
