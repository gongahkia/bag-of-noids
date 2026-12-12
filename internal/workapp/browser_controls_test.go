package workapp

import (
	"context"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gongahkia/hot-cross-buns/internal/uisnapshot"
)

func TestBrowserGrantRequiresReviewAndIsConsumedByOneTask(t *testing.T) {
	var calls []RunOptions
	m := New(Config{Run: func(_, _, _ string, options RunOptions) RunResult { calls = append(calls, options); return RunResult{} }, Controls: func(_ context.Context, family, action string, args []string) (ControlScreen, error) {
		if family != "browser" {
			t.Fatal(family)
		}
		screen := ControlScreen{Panel: uisnapshot.Panel{Kind: "browser", Title: "Browser"}, Actions: []ControlAction{{Key: "G", Label: "Use for next task", Action: "grant", Review: true}}}
		if action == "grant" {
			screen.BrowserGrant = &BrowserGrant{SessionID: "browser-test", Policy: "reviewed-policy"}
		}
		return screen, nil
	}})
	m.conversation = "work-one"
	next, cmd := m.runLocalCommand("/browser")
	m = next.(Model)
	next, _ = m.Update(cmd())
	m = next.(Model)
	m, cmd = productKey(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("g")})
	if cmd != nil || m.options.BrowserSession != "" || !m.controlReview {
		t.Fatal("grant escaped review")
	}
	m, cmd = productKey(m, tea.KeyMsg{Type: tea.KeyEnter})
	next, _ = m.Update(cmd())
	m = next.(Model)
	if m.options.BrowserSession != "browser-test" {
		t.Fatal("reviewed grant missing")
	}
	if m.BridgeState().WorkDetails.BrowserSession != "browser-test" {
		t.Fatal("selection hidden")
	}
	m.input = "Inspect the page"
	next, cmd = m.submitComposerInput()
	m = next.(Model)
	if m.options.BrowserSession != "" || m.options.BrowserPolicy != "" {
		t.Fatal("grant remained selected")
	}
	_ = cmd()
	m.input = "An unrelated follow-up"
	next, cmd = m.submitComposerInput()
	m = next.(Model)
	_ = cmd()
	if len(calls) != 2 || calls[0].BrowserSession != "browser-test" || calls[0].BrowserPolicy != "reviewed-policy" || calls[1].BrowserSession != "" {
		t.Fatalf("wrong per-task grants: %#v", calls)
	}
}

func TestBrowserGrantQueueAndChatBoundary(t *testing.T) {
	m := New(Config{})
	m.conversation = "work-one"
	m.options.BrowserSession, m.options.BrowserPolicy = "browser-test", "policy"
	m.running = true
	m.input = "Inspect browser when ready"
	next, _ := m.submitRunningInput()
	m = next.(Model)
	if len(m.queue) != 1 || m.queue[0].options.BrowserSession != "browser-test" || m.options.BrowserSession != "" {
		t.Fatal("queue did not capture and consume grant")
	}
	m.input = "Then summarize"
	next, _ = m.submitRunningInput()
	m = next.(Model)
	if len(m.queue) != 2 || m.queue[1].options.BrowserSession != "" {
		t.Fatal("grant leaked to another queued task")
	}
	m.controlFamily = "browser"
	next, _ = m.Update(controlDone{Generation: m.controlGeneration, Screen: ControlScreen{BrowserGrant: &BrowserGrant{SessionID: "browser-other", Policy: "policy", ConversationID: "work-other"}}})
	m = next.(Model)
	if m.options.BrowserSession != "" {
		t.Fatal("another chat's delayed review granted access")
	}
}

func TestBrowserSubmissionChecksTheExactPolicyAndConsumesOnlyItsOwnGrant(t *testing.T) {
	var captured []RunOptions
	reviews := 0
	m := New(Config{Run: func(_, _, _ string, o RunOptions) RunResult { captured = append(captured, o); return RunResult{} }, Controls: func(_ context.Context, family, action string, args []string) (ControlScreen, error) {
		if family != "browser" || action != "link-grant" || len(args) != 2 {
			t.Fatal("unexpected review")
		}
		reviews++
		return ControlScreen{BrowserGrant: &BrowserGrant{SessionID: "paired", Policy: "current"}}, nil
	}})
	m.conversation = "work-one"
	submit := func(id, policy string) tea.Cmd {
		next, cmd := m.SubmitBridgeUploads(BridgeUploadSubmission{RequestID: id, Context: "conversation:work-one", Text: "Compare these pages", BrowserReview: &BridgeBrowserReview{SessionID: "paired", Policy: policy}})
		m = next.(Model)
		return cmd
	}
	m.options.BrowserSession = "another"
	if submit("a", "current") != nil || m.options.BrowserSession != "another" || reviews != 0 {
		t.Fatal("borrowed a preselected grant")
	}
	m.options.BrowserSession = ""
	if submit("b", "stale") != nil || reviews != 1 || m.options.BrowserSession != "" || m.bridgeUploadResult.Error == "" {
		t.Fatal("stale grant admitted")
	}
	cmd := submit("c", "current")
	if cmd == nil || m.options.BrowserSession != "" || reviews != 2 {
		t.Fatalf("failed to submit scoped task: %+v", m.bridgeUploadResult)
	}
	_ = cmd()
	if len(captured) != 1 || captured[0].BrowserSession != "paired" || captured[0].BrowserPolicy != "current" {
		t.Fatalf("lost grant: %+v", captured)
	}
}

func TestBrowserTakeoverPanelStaysInRunningChat(t *testing.T) {
	m := New(Config{ManagedSessions: true, Controls: func(context.Context, string, string, []string) (ControlScreen, error) { return ControlScreen{}, nil }})
	m.running = true
	m.conversation = "work-active"
	next, cmd := m.NavigateBridge("/browser")
	m = next.(Model)
	if m.sessionRequest != nil || m.controlFamily != "browser" || cmd == nil {
		t.Fatal("takeover navigated away from active work")
	}
}
