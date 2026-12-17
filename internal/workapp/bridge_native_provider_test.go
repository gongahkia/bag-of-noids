package workapp

import (
	"github.com/gongahkia/hot-cross-buns/internal/modelcatalog"
	"github.com/gongahkia/hot-cross-buns/internal/workrun"
	"reflect"
	"strings"
	"testing"
)

func TestNativeProviderStatusPreservesExactPendingApprovalAndRejectsLateResult(t *testing.T) {
	calls := 0
	m := New(Config{ManagedSessions: true, NativeProviders: func(a modelcatalog.NativeProviderAction) modelcatalog.NativeProviderResult {
		calls++
		return modelcatalog.NativeProviderResult{RequestID: a.RequestID, Action: a.Action, Notice: "observed"}
	}})
	m.interaction = &workrun.Interaction{ID: 17, Kind: "inert-test"}
	m.messages = append(m.messages, approvalMessage(*m.interaction))
	before := m.BridgeState().PendingApproval
	if before == nil || before.Token == "" {
		t.Fatal("missing exact pending review")
	}
	next, cmd := m.ApplyNativeProvider(modelcatalog.NativeProviderAction{RequestID: "read-status", Action: "status"})
	m = next.(Model)
	if cmd == nil || calls != 0 {
		t.Fatal("status not admitted as finite command")
	}
	// A delayed result from another request cannot replace this read.
	next, _ = m.finishNativeProvider(modelcatalog.NativeProviderResult{RequestID: "old-status", Action: "status"})
	m = next.(Model)
	if m.nativeProviderResult != nil || m.nativeProviderPending != "read-status" {
		t.Fatal("late result changed current request")
	}
	next, _ = m.Update(cmd())
	m = next.(Model)
	if calls != 1 || m.nativeProviderPending != "" || m.nativeProviderResult.Notice != "observed" {
		t.Fatal("missing exact completion")
	}
	if !reflect.DeepEqual(before, m.BridgeState().PendingApproval) || m.interaction == nil {
		t.Fatal("status observation altered canonical pending approval")
	}
	next, again := m.ApplyNativeProvider(modelcatalog.NativeProviderAction{RequestID: "read-status", Action: "status"})
	m = next.(Model)
	if again != nil || calls != 1 || !reflect.DeepEqual(before, m.BridgeState().PendingApproval) {
		t.Fatal("duplicate read caused replay or approval change")
	}
}

func TestManagedNativeDoesNotExposeLegacyModelLifecyclePanel(t *testing.T) {
	called := false
	m := New(Config{ManagedSessions: true, Models: func() (ModelPanel, error) { called = true; return nil, nil }})
	next, cmd := m.openModels()
	m = next.(Model)
	if called || cmd != nil || m.models != nil || !strings.Contains(m.status, "Models and Providers") {
		t.Fatal("unreviewed legacy model lifecycle exposed to native host")
	}
}

func TestNativeProviderFutureRefreshPreservesExactApproval(t *testing.T) {
	m := New(Config{ManagedSessions: true, SelectedModel: func() (string, string, error) { return "openai", "gpt-5.6", nil }, NativeProviders: func(a modelcatalog.NativeProviderAction) modelcatalog.NativeProviderResult {
		return modelcatalog.NativeProviderResult{RequestID: a.RequestID, Action: a.Action, Confirmed: true, Changed: true}
	}})
	m.interaction = &workrun.Interaction{ID: 44, Kind: "inert-test"}
	m.messages = append(m.messages, approvalMessage(*m.interaction))
	pending := m.BridgeState().PendingApproval
	next, cmd := m.ApplyNativeProvider(modelcatalog.NativeProviderAction{RequestID: "future-selection", Action: "fallbacks"})
	m = next.(Model)
	next, _ = m.Update(cmd())
	m = next.(Model)
	if !reflect.DeepEqual(pending, m.BridgeState().PendingApproval) {
		t.Fatal("future selection changed exact approval identity")
	}
}
