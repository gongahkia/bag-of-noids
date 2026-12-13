package workrun

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/gongahkia/hot-cross-buns/internal/agent"
	"github.com/gongahkia/hot-cross-buns/internal/extensionaccess"
	"github.com/gongahkia/hot-cross-buns/internal/workspace"
)

type countingTool struct{ calls *int }

func (t countingTool) Definition() agent.ToolDefinition {
	return agent.ToolDefinition{Name: "extension_demo_echo"}
}
func (t countingTool) Execute(context.Context, json.RawMessage) (agent.ToolResult, error) {
	*t.calls++
	return agent.ToolResult{Content: "ran"}, nil
}

func TestExtensionToolsNeedAReviewOrAnExactSavedGrant(t *testing.T) {
	calls := 0
	hash := "sha256:v1"
	factory := func(workspace.Root) []ExtensionTool {
		return []ExtensionTool{{Extension: "demo", Hash: hash, Tool: countingTool{&calls}}}
	}
	state := t.TempDir()
	if tools := extensionTools(Request{StateDir: state, ExtensionTools: factory}, workspace.Root{}); len(tools) != 0 {
		t.Fatal("a background run offered an extension tool the user never always allowed")
	}
	var reviewed []ExtensionReview
	choice := "deny"
	request := Request{StateDir: state, ForegroundApp: true, ExtensionTools: factory, ApproveExtensionCall: func(_ context.Context, review ExtensionReview) (string, error) {
		reviewed = append(reviewed, review)
		return choice, nil
	}}
	tools := extensionTools(request, workspace.Root{})
	if len(tools) != 1 || tools[0].Definition().Name != "extension_demo_echo" {
		t.Fatalf("tools=%v", tools)
	}
	result, err := tools[0].Execute(context.Background(), json.RawMessage(`{"x":1}`))
	if err != nil || calls != 0 || result.Content == "ran" {
		t.Fatalf("declined call ran: %+v %v calls=%d", result, err, calls)
	}
	choice = "once"
	if result, err = tools[0].Execute(context.Background(), json.RawMessage(`{"x":2}`)); err != nil || calls != 1 || result.Content != "ran" {
		t.Fatalf("approved call: %+v %v calls=%d", result, err, calls)
	}
	if len(reviewed) != 2 || reviewed[1].Kind != "extension_call" || reviewed[1].Hash != hash || string(reviewed[1].Arguments) != `{"x":2}` {
		t.Fatalf("review=%+v", reviewed)
	}
	if tools := extensionTools(Request{StateDir: state, ExtensionTools: factory}, workspace.Root{}); len(tools) != 0 {
		t.Fatal("allow once was saved")
	}
	choice = "always"
	if _, err := tools[0].Execute(context.Background(), json.RawMessage(`{}`)); err != nil || calls != 2 {
		t.Fatal(err)
	}
	if _, err := tools[0].Execute(context.Background(), json.RawMessage(`{}`)); err != nil || calls != 3 || len(reviewed) != 3 {
		t.Fatal("an always-allowed tool asked again", len(reviewed))
	}
	background := extensionTools(Request{StateDir: state, ExtensionTools: factory}, workspace.Root{})
	if len(background) != 1 {
		t.Fatal("a scheduled run did not get the always-allowed tool")
	}
	if _, err := background[0].Execute(context.Background(), json.RawMessage(`{}`)); err != nil || calls != 4 {
		t.Fatal(err)
	}
	hash = "sha256:v2"
	if tools := extensionTools(Request{StateDir: state, ExtensionTools: factory}, workspace.Root{}); len(tools) != 0 {
		t.Fatal("a changed extension kept its grant")
	}
	if _, err := extensionTools(Request{StateDir: state, ForegroundApp: true, ExtensionTools: factory, ApproveExtensionCall: func(context.Context, ExtensionReview) (string, error) { return "sometimes", nil }}, workspace.Root{})[0].Execute(context.Background(), json.RawMessage(`{}`)); err == nil || calls != 4 {
		t.Fatal("accepted an unknown choice")
	}
}

func TestEnabledExtensionToolsStartListed(t *testing.T) {
	calls := 0
	request := Request{StateDir: t.TempDir(), ForegroundApp: true, ApproveExtensionCall: func(context.Context, ExtensionReview) (string, error) { return "once", nil }, ExtensionTools: func(workspace.Root) []ExtensionTool {
		return []ExtensionTool{{Extension: "demo", Hash: "sha256:x", Tool: countingTool{&calls}}}
	}}
	surface := extensionTools(request, workspace.Root{})
	surface[0] = withActivityIcon(surface[0], false)
	if names := initialWorkTools(surface, false); len(names) != 1 || names[0] != "extension_demo_echo" {
		t.Fatalf("initial=%v", names)
	}
	if names := initialWorkTools(surface, true); len(names) != 0 {
		t.Fatalf("compact context listed extension tools: %v", names)
	}
}

type failingTool struct{}

func (failingTool) Definition() agent.ToolDefinition {
	return agent.ToolDefinition{Name: "extension_demo_fail"}
}
func (failingTool) Execute(context.Context, json.RawMessage) (agent.ToolResult, error) {
	return agent.ToolResult{}, errors.New("script crashed")
}

func TestFailedExtensionCallsAreRecordedForSettings(t *testing.T) {
	state := t.TempDir()
	request := Request{StateDir: state, ForegroundApp: true, ApproveExtensionCall: func(context.Context, ExtensionReview) (string, error) { return "once", nil },
		ExtensionTools: func(workspace.Root) []ExtensionTool {
			return []ExtensionTool{{Extension: "demo", Hash: "sha256:x", Tool: failingTool{}}}
		}}
	if _, err := extensionTools(request, workspace.Root{})[0].Execute(context.Background(), json.RawMessage(`{"q":1}`)); err == nil {
		t.Fatal("failure hidden")
	}
	store, _ := extensionaccess.Open(state)
	failures, err := store.Failures("demo")
	if err != nil || len(failures) != 1 || failures[0].Error != "script crashed" || failures[0].Arguments != `{"q":1}` || failures[0].Hash != "sha256:x" {
		t.Fatal(failures, err)
	}
	for _, input := range []string{
		`{"nested":[{"access_token":"synthetic-private-value"}]}`,
		`{"client\u005fsecret":"synthetic-private-value"}`,
		`{"url":"https://example.test/report?signature=synthetic-private-value"}`,
	} {
		if _, err = extensionTools(request, workspace.Root{})[0].Execute(t.Context(), json.RawMessage(input)); err == nil {
			t.Fatal("failure hidden")
		}
	}
	failures, err = store.Failures("demo")
	if err != nil || len(failures) != 4 {
		t.Fatal("missing extension failure diagnostics")
	}
	for _, failure := range failures[:3] {
		if strings.Contains(failure.Arguments+failure.Error, "synthetic-private") || failure.Hash != "sha256:x" {
			t.Error("credential-like arguments retained in local settings")
		}
	}
}

func TestSameSourceMatchesASymlinkedChatFolder(t *testing.T) {
	real := t.TempDir()
	resolved, err := filepath.EvalSymlinks(real)
	if err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(resolved, link); err != nil {
		t.Fatal(err)
	}
	if !SameSource(link, resolved) || !SameSource(resolved, resolved) {
		t.Fatal("a symlinked chat folder did not match its resolved checkpoint")
	}
	if SameSource(filepath.Join(link, "missing"), resolved) || SameSource(resolved, link) || SameSource("", resolved) {
		t.Fatal("unrelated, unresolvable or empty sources matched")
	}
}

func TestExtensionDuplicateInFlightDoesNotQueueAnotherReview(t *testing.T) {
	var calls int
	var reviewing atomic.Bool
	started, release := make(chan struct{}), make(chan struct{})
	request := Request{
		StateDir: t.TempDir(), ForegroundApp: true,
		ExtensionTools: func(workspace.Root) []ExtensionTool {
			return []ExtensionTool{{Extension: "demo", Hash: "v1", Tool: countingTool{&calls}}}
		},
		ApproveExtensionCall: func(ctx context.Context, p ExtensionReview) (string, error) {
			if !reviewing.CompareAndSwap(false, true) {
				return "", errors.New("extra review")
			}
			close(started)
			select {
			case <-release:
				return "once", nil
			case <-ctx.Done():
				return "", ctx.Err()
			}
		},
	}
	tool := extensionTools(request, workspace.Root{})[0]
	result := make(chan error, 1)
	go func() {
		_, err := tool.Execute(t.Context(), json.RawMessage(`{"from":1,"to":2}`))
		result <- err
	}()
	select {
	case <-started:
	case err := <-result:
		t.Fatalf("did not reach review: %v", err)
	}
	_, duplicate := tool.Execute(t.Context(), json.RawMessage(`{ "to": 2, "from": 1 }`))
	close(release)
	if err := <-result; err != nil || !errors.Is(duplicate, extensionCallPending) || calls != 1 {
		t.Fatalf("first: %v, duplicate: %v, calls: %d", err, duplicate, calls)
	}
}
