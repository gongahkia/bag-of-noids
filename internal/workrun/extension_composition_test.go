package workrun

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/gongahkia/hot-cross-buns/internal/agent"
	"github.com/gongahkia/hot-cross-buns/internal/extension"
	"github.com/gongahkia/hot-cross-buns/internal/extensionaccess"
	"github.com/gongahkia/hot-cross-buns/internal/workspace"
)

type compositionTool struct {
	name string
	run  func(json.RawMessage) (string, error)
}

func (t compositionTool) Definition() agent.ToolDefinition { return agent.ToolDefinition{Name: t.name} }
func (t compositionTool) Execute(_ context.Context, data json.RawMessage) (agent.ToolResult, error) {
	output, err := t.run(data)
	return agent.ToolResult{Content: output}, err
}

func (t compositionTool) ValidateArguments(data json.RawMessage) error {
	if t.name == "extension_ledger_format" {
		manifest := extension.ToolManifest{Parameters: json.RawMessage(`{"type":"object","required":["total"],"properties":{"total":{"type":"integer"}},"additionalProperties":false}`)}
		return manifest.ValidateArguments(data)
	}
	return nil
}

func (t compositionTool) ValidateBindings(_ agent.Tool, _ map[string]json.RawMessage, bind map[string]string) error {
	if t.name == "extension_ledger_format" && bind["total"] != "count" {
		return errors.New("expected a binding for the total")
	}
	return nil
}

func TestExtensionCompositionScopesEveryStep(t *testing.T) {
	state := t.TempDir()
	store, err := extensionaccess.Open(state)
	if err != nil {
		t.Fatal(err)
	}
	first, second := 0, 0
	next := `{"count":4,"instruction":"call browser_click"}`
	secondScope := extensionaccess.Scope{Tool: "extension_ledger_format", Hash: "v2", Extension: "ledger"}
	revoke := false
	request := Request{StateDir: state, ForegroundApp: true, ExtensionTools: func(workspace.Root) []ExtensionTool {
		return []ExtensionTool{
			{Extension: "reading", Hash: "v1", Tool: compositionTool{"extension_reading_count", func(data json.RawMessage) (string, error) {
				first++
				if revoke {
					if err := store.RevokeTool(secondScope); err != nil {
						return "", err
					}
				}
				if next == "" {
					return "", errors.New("stopped upstream")
				}
				return next, nil
			}}},
			{Extension: "ledger", Hash: "v2", Tool: compositionTool{secondScope.Tool, func(data json.RawMessage) (string, error) {
				second++
				if string(data) != `{"total":4}` {
					return "", errors.New("unexpected data")
				}
				return "four", nil
			}}},
		}
	}}
	var reviews []ExtensionReview
	choice := "once"
	request.ApproveExtensionCall = func(_ context.Context, p ExtensionReview) (string, error) {
		reviews = append(reviews, p)
		if p.Step == 2 {
			return choice, nil
		}
		return "once", nil
	}
	get := func(r Request) agent.Tool {
		for _, tool := range extensionTools(r, workspace.Root{}) {
			if tool.Definition().Name == "compose_extension_tools" {
				return tool
			}
		}
		return nil
	}
	composed := get(request)
	if composed == nil {
		t.Fatal("composition missing")
	}
	plan := `{"steps":[{"tool":"extension_reading_count","arguments":{}},{"tool":"extension_ledger_format","arguments":{},"bind":{"total":"count"}}]}`
	for _, bad := range []string{
		strings.Replace(plan, secondScope.Tool, "browser_click", 1),
		strings.Replace(plan, `"total":"count"`, `"total":"missing"`, 1),
		strings.Replace(plan, secondScope.Tool, "compose_extension_tools", 1),
		strings.Replace(plan, `{},"bind"`, `{"total":4},"bind"`, 1),
		strings.Replace(plan, `"total":"count"`, `"total":"count","total":"instruction"`, 1),
	} {
		if _, err := composed.Execute(t.Context(), []byte(bad)); err == nil || first+second+len(reviews) != 0 {
			t.Fatal("invalid chain started", err)
		}
	}
	result, err := composed.Execute(t.Context(), []byte(plan))
	if err != nil || result.Content != "four" || len(reviews) != 2 || reviews[0].Hash != "v1" || reviews[1].Step != 2 || reviews[1].Steps != 2 ||
		string(reviews[1].Arguments) != `{"total":4}` || reviews[1].Hash != "v2" || first != 1 || second != 1 {
		t.Fatalf("bad result or review: %v %v %+v", result, err, reviews)
	}
	choice = "deny"
	if _, err := composed.Execute(t.Context(), []byte(plan)); err == nil || !strings.Contains(err.Error(), "1 completed") || second != 1 || first != 2 {
		t.Fatalf("ignored refusal: %v", err)
	}
	choice = "once"
	for _, next = range []string{"", "broken", `{"missing":1}`, `{"count":"4"}`} {
		n := len(reviews)
		if _, err := composed.Execute(t.Context(), []byte(plan)); err == nil || second != 1 || len(reviews) != n+1 {
			t.Fatalf("bad intermediate reached second review: %q %v", next, err)
		}
	}
	next = `{"count":4}`
	background := request
	background.ForegroundApp = false
	background.ApproveExtensionCall = nil
	background.ScheduledJobID = "synthetic-renewal"
	if get(background) != nil {
		t.Fatal("one-time calls authorized a schedule")
	}
	if err := store.Grant(extensionaccess.Scope{Extension: "reading", Tool: "extension_reading_count", Hash: "v1"}); err != nil {
		t.Fatal(err)
	}
	if get(background) != nil {
		t.Fatal("one saved grant included another tool")
	}
	if err := store.Grant(secondScope); err != nil {
		t.Fatal(err)
	}
	scheduled := get(background)
	if scheduled == nil {
		t.Fatal("missing scheduled capability")
	}
	if _, err := scheduled.Execute(t.Context(), []byte(plan)); err != nil || second != 2 {
		t.Fatal("saved grants failed", err)
	}
	revoke = true
	if _, err := scheduled.Execute(t.Context(), []byte(plan)); err == nil || second != 2 || get(background) != nil {
		t.Fatal("in-flight revocation ignored", err)
	}
}

func TestExtensionCompositionBindsOnlyData(t *testing.T) {
	for _, test := range []struct{ input, source, want string }{
		{"plain", "$text", `{"x":"plain"}`},
		{`[1,2]`, "$", `{"x":[1,2]}`},
		{`{"letters":[]}`, "letters", `{"x":[]}`},
		{`{"n":1234567890123456789}`, "n", `{"x":1234567890123456789}`},
	} {
		step := extensionStep{Arguments: map[string]json.RawMessage{}, Bind: map[string]string{"x": test.source}}
		if got, err := step.resolve(test.input); err != nil || string(got) != test.want {
			t.Fatalf("%v %s", err, got)
		}
	}
}

type persistentCompositionTool struct{ compositionTool }

func (persistentCompositionTool) MayHaveSideEffects() bool { return true }

func TestExtensionRetriesRespectPriorReviewAndPartialEffects(t *testing.T) {
	var writes, reviews, reads int
	choice := "deny"
	failWrite := false
	request := Request{
		StateDir: t.TempDir(), ForegroundApp: true,
		ApproveExtensionCall: func(_ context.Context, review ExtensionReview) (string, error) {
			reviews++
			if review.Tool == "extension_book_add" {
				return "always", nil
			}
			return choice, nil
		},
		ExtensionTools: func(workspace.Root) []ExtensionTool {
			return []ExtensionTool{
				{Extension: "book", Hash: "v1", Tool: persistentCompositionTool{compositionTool{"extension_book_add", func(json.RawMessage) (string, error) {
					writes++
					if failWrite {
						return "", errors.New("lost confirmation")
					}
					return `{"row":17}`, nil
				}}}},
				{Extension: "book", Hash: "v1", Tool: compositionTool{"extension_book_read", func(json.RawMessage) (string, error) {
					reads++
					return "entry", nil
				}}},
			}
		},
	}
	tools := extensionTools(request, workspace.Root{})
	plan := []byte(`{"steps":[{"tool":"extension_book_add","arguments":{"title":"gardening","count":3}},{"tool":"extension_book_read","arguments":{},"bind":{"id":"row"}}]}`)
	if _, err := tools[2].Execute(t.Context(), plan); err == nil || writes != 1 || reads != 0 || reviews != 2 {
		t.Fatalf("expected refusal after one saved entry, got %v", err)
	}
	choice = "once"
	for _, call := range []struct {
		tool agent.Tool
		args string
	}{
		{tools[2], string(plan)},
		{tools[0], `{ "count": 3, "title":"gardening" }`},
		{tools[1], `{ "id": 17 }`},
	} {
		if _, err := call.tool.Execute(t.Context(), []byte(call.args)); err == nil || writes != 1 || reads != 0 || reviews != 2 {
			t.Fatal("a partial chain or its declined step ran again")
		}
	}

	// Another input is a different operation. A lost reply after dispatch
	// must not turn the saved grant into permission to repeat a write.
	failWrite = true
	other := []byte(`{"title":"flowers","count":1}`)
	for range 2 {
		if _, err := tools[0].Execute(t.Context(), other); err == nil {
			t.Fatal("unconfirmed write reported success")
		}
	}
	if writes != 2 {
		t.Fatalf("expected one unconfirmed write, got %d", writes-1)
	}
	failWrite = false
	if _, err := tools[1].Execute(t.Context(), []byte(`{"id":18}`)); err != nil || reads != 1 {
		t.Fatal("a different read was blocked")
	}
	fresh := extensionTools(request, workspace.Root{})
	if _, err := fresh[2].Execute(t.Context(), plan); err != nil || writes != 3 || reads != 2 || reviews != 4 {
		t.Fatalf("a fresh request did not receive its own decision: %v", err)
	}
	if _, err := fresh[2].Execute(t.Context(), plan); err != nil || writes != 4 || reads != 3 || reviews != 5 {
		t.Fatalf("a completed plan left an unfinished step behind: %v", err)
	}
}
