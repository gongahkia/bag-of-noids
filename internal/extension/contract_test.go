package extension

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/gongahkia/hot-cross-buns/internal/sandbox"
	"github.com/gongahkia/hot-cross-buns/internal/workspace"
)

func TestExtensionInputIsCheckedBeforeApproval(t *testing.T) {
	source := writeExtension(t, `{"version":1,"id":"intake","name":"Intake","tools":[{
	  "name":"sum","description":"Sum readings",
	  "parameters":{"type":"object","properties":{"readings":{"type":"array","items":{"type":"integer","minimum":0},"minItems":1}},"required":["readings"],"additionalProperties":false},
	  "command":["bin/sum"]
	}]}`, map[string]fileSpec{"bin/sum": {contents: "#!/bin/sh\necho '{\"content\":\"5\"}'\n", mode: 0o755}})
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := store.Install(source, false)
	if err != nil {
		t.Fatal(err)
	}
	root, err := workspace.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	reviews := 0
	tool := NewSet(bundle).Tools(root, ToolPolicy{Sandbox: sandbox.DefaultPolicy(), Approve: func(context.Context, string, string) error {
		reviews++
		return nil
	}})[0]
	for _, raw := range []string{`null`, `[]`, `{}`, `{"readings":[]}`, `{"readings":[1,-2]}`, `{"readings":["5"]}`,
		`{"readings":[5],"path":"/"}`, `{"readings":[4],"readings":[5]}`, `{"readings":[5]}{}`} {
		if _, err := tool.Execute(t.Context(), json.RawMessage(raw)); err == nil || reviews != 0 {
			t.Fatalf("invalid input reached approval or execution: %s %v, reviews=%d", raw, err, reviews)
		}
	}
	result, err := tool.Execute(t.Context(), json.RawMessage(`{"readings":[2,3]}`))
	if runtime.GOOS == "windows" {
		if err == nil || result.Content != "" || reviews != 1 {
			t.Fatalf("expected a reviewed script to stay unavailable: %v, reviews=%d", err, reviews)
		}
		return
	}
	if err != nil || reviews != 1 || strings.TrimSpace(result.Content) != "5" {
		t.Fatalf("valid input: %+v %v reviews=%d", result, err, reviews)
	}
}

func TestExtensionSchemaIsOfflineAndUnambiguous(t *testing.T) {
	file := filepath.ToSlash(filepath.Join(t.TempDir(), "forbidden.json"))
	if err := os.WriteFile(file, []byte(`{"type":"object"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(file, "/") {
		file = "/" + file
	}
	for _, schema := range []string{`null`, `{"type":"string"}`, `{"required":"one"}`, `{"type":"object","type":"object"}`,
		`{"$ref":"file://` + file + `"}`, `{"$ref":"https://example.invalid/schema"}`, `{"properties":{"a":{"type":"unknown"}}}`,
		`{"properties":{"b":{"minimum":1e999999999}}}`, strings.Repeat("[", 50) + strings.Repeat("]", 50)} {
		if _, err := compileSchema([]byte(schema), true); err == nil {
			t.Fatalf("accepted invalid or external schema %s", schema)
		}
	}
	local := ToolManifest{Parameters: json.RawMessage(`{"type":"object","$defs":{"count":{"type":"integer"}},"properties":{"count":{"$ref":"#/$defs/count"}}}`)}
	if err := local.compile(); err != nil {
		t.Fatal(err)
	}
	if err := (SidecarTool{specification: local}).ValidateArguments([]byte(`{"count":"private-42"}`)); err == nil || strings.Contains(err.Error(), "private-42") || !strings.Contains(err.Error(), "count") {
		t.Fatalf("schema error should identify the field without its value: %v", err)
	}
}

func TestExtensionOutputContractAndLegacyText(t *testing.T) {
	spec := ToolManifest{Parameters: json.RawMessage(`{"type":"object"}`), OutputSchema: json.RawMessage(`{"type":"object","required":["count"],"properties":{"count":{"type":"integer","minimum":0}},"additionalProperties":false}`)}
	if err := spec.compile(); err != nil {
		t.Fatal(err)
	}
	tool := SidecarTool{specification: spec}
	for _, raw := range []string{`{}`, `null`, `{"content":null}`, `{"Content":"x"}`, `{"content":"x","content":"y"}`, `{"content":"x"}{}`, `{"content":"x","extra":true}`} {
		if _, err := (SidecarTool{}).response([]byte(raw)); err == nil {
			t.Errorf("accepted invalid envelope %s", raw)
		}
	}
	for _, content := range []string{`x`, `{}`, `{"count":-1}`, `{"count":2,"command":"browser_click"}`, `{"count":1,"count":2}`, `{"count":0} {}`} {
		envelope, _ := json.Marshal(map[string]string{"content": content})
		if _, err := tool.response(envelope); err == nil || !strings.Contains(err.Error(), "output_schema") {
			t.Errorf("accepted invalid output %s, %v", content, err)
		}
	}
	good := `{"count":3}`
	envelope, _ := json.Marshal(map[string]string{"content": good})
	if content, err := tool.response(envelope); err != nil || content != good {
		t.Fatalf("lost structured response: %s %v", content, err)
	}
	if content, err := (SidecarTool{}).response([]byte(`{"content":"plain text"}`)); err != nil || content != "plain text" {
		t.Fatalf("lost legacy response: %s %v", content, err)
	}
}

func TestBindingPreflightChecksOnlyProvableConflicts(t *testing.T) {
	mk := func(input, output string) SidecarTool {
		t.Helper()
		spec := ToolManifest{Name: "fixture", Parameters: json.RawMessage(input), OutputSchema: json.RawMessage(output)}
		if err := spec.compile(); err != nil {
			t.Fatal(err)
		}
		return SidecarTool{specification: spec}
	}
	before := mk(`{}`, `{"type":"object","properties":{"size":{"type":"integer"},"word":{"type":"string"},"variant":{"type":["integer","null"]}},"additionalProperties":false}`)
	next := mk(`{"type":"object","properties":{"total":{"type":"number"},"separator":{"enum":["-",":"]}},"additionalProperties":false,"required":["total","separator"]}`, "")
	valid := map[string]json.RawMessage{"separator": json.RawMessage(`"-"`)}
	dotted := map[string]string{"total": "$.size"}
	if err := next.ValidateBindings(before, valid, dotted); err != nil || dotted["total"] != "size" {
		t.Errorf("unambiguous shorthand: %v, %v", dotted, err)
	}
	for _, schema := range []string{
		"",
		`{"type":"object","properties":{"size":{"type":"integer"}}}`,
		`{"type":"object","properties":{"size":{"type":"string"},"$.size":{"type":"integer"}},"additionalProperties":false}`,
		`{"type":"object","properties":{"size":{"type":"string"}},"patternProperties":{"size$":{"type":"integer"}},"additionalProperties":false}`,
	} {
		literal := map[string]string{"total": "$.size"}
		if err := next.ValidateBindings(mk("{}", schema), valid, literal); err != nil || literal["total"] != "$.size" {
			t.Errorf("literal key changed for %s: %v, %v", schema, literal, err)
		}
	}
	for _, bad := range []map[string]string{
		{"unknown": "size"}, {"total": "unknown"}, {"total": "word"}, {"total": "$text"}, {"total": "$"},
		{"total": "$.word"}, {"total": "$.result.size"}, {"total": "$.$text"}, {"total": "$.unknown"},
	} {
		if err := next.ValidateBindings(before, valid, bad); err == nil {
			t.Errorf("invalid binding accepted: %v", bad)
		}
	}
	for _, bad := range []map[string]json.RawMessage{nil, {"separator": json.RawMessage(`"wrong"`)}, {"separator": json.RawMessage(`"-"`), "undeclared": json.RawMessage("1")}} {
		if err := next.ValidateBindings(before, bad, map[string]string{"total": "size"}); err == nil {
			t.Errorf("literal mismatch not caught")
		}
	}
	for _, source := range []string{"size", "variant"} {
		if err := next.ValidateBindings(before, valid, map[string]string{"total": source}); err != nil {
			t.Errorf("compatible field %s: %v", source, err)
		}
	}
	for _, schema := range []string{"", `{"type":"object","patternProperties":{"^qty":{"type":"integer"}},"additionalProperties":false}`, `{"oneOf":[{"type":"string"},{"type":"object"}]}`} {
		if err := next.ValidateBindings(mk("{}", schema), valid, map[string]string{"total": "qty"}); err != nil {
			t.Errorf("unexpected rejection for %s: %v", schema, err)
		}
	}
}

func TestOutputFieldDiscoveryUsesOnlyBoundedValidatedNames(t *testing.T) {
	makeTool := func(raw string) SidecarTool {
		t.Helper()
		spec := ToolManifest{Name: "route", Description: "Plan a route.", Parameters: json.RawMessage(`{"type":"object"}`), OutputSchema: json.RawMessage(raw)}
		if err := spec.compile(); err != nil {
			t.Fatal(err)
		}
		return SidecarTool{specification: spec}
	}
	plain := makeTool("").Definition()
	before := makeTool(`{
		"type":"object","properties":{
			"zone":{"type":"string","description":"private explanation","examples":["sample street"]},
			"arrivals":{"type":"object","properties":{"hidden":{}}},
			"denied":false, "password":{"type":"string"}, "access_token":{},
			"extra\ninstruction":{}, "a.dotted.name":{}, "$text":{}, "a_key_over_the_documented_limit":{}
		},"additionalProperties":false
	}`)
	def := before.Definition()
	if string(def.Parameters) != string(plain.Parameters) || def.Name != plain.Name ||
		!strings.HasPrefix(def.Description, plain.Description) || !strings.Contains(def.Description, `["arrivals","zone"]`) {
		t.Fatalf("unexpected discovery metadata: %s", def.Description)
	}
	for _, private := range []string{"private explanation", "sample street", "hidden", "denied", "password", "access_token", "instruction", "dotted", "$text", "a_key_over"} {
		if strings.Contains(def.Description, private) {
			t.Errorf("exposed %q", private)
		}
	}
	for _, raw := range []string{`{"type":"string","properties":{"unused":{}}}`, `{"type":"object","additionalProperties":true}`, `{"type":"object","properties":{"token":{}}}`} {
		if makeTool(raw).Definition().Description != plain.Description {
			t.Errorf("claimed field names for %s", raw)
		}
	}
	uncompiled := SidecarTool{specification: ToolManifest{Name: "route", Description: "Plan a route.", Parameters: plain.Parameters, OutputSchema: before.specification.OutputSchema}}
	if uncompiled.Definition().Description != plain.Description {
		t.Fatal("advertised fields before validation")
	}
	many := makeTool(`{"type":"object","properties":{"z":{},"g":{},"f":{},"d":{},"b":{},"c":{},"e":{},"a":{}}}`)
	if hint := many.Definition().Description; !strings.Contains(hint, `["a","b","c","d","e","f"]`) || len(hint)-len(plain.Description) > 192 {
		t.Fatalf("unbounded or unstable hint: %s", hint)
	}
	fields := map[string]bool{}
	for _, prefix := range []string{"u", "v", "w", "x", "y", "z"} {
		fields[prefix+strings.Repeat("a", 23)] = true
	}
	data, err := json.Marshal(map[string]any{"type": "object", "properties": fields})
	if err != nil {
		t.Fatal(err)
	}
	if size := len(makeTool(string(data)).Definition().Description) - len(plain.Description); size == 0 || size > 192 {
		t.Fatalf("unexpected hint size %d", size)
	}
	next := makeTool("")
	err = next.ValidateBindings(before, nil, map[string]string{"destination": "unknown"})
	if err == nil || !strings.Contains(err.Error(), `["arrivals","zone"]`) || strings.Contains(err.Error(), "hidden") {
		t.Fatalf("expected safe correction for unknown field, got %v", err)
	}
}
