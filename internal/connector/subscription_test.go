package connector

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/gongahkia/hot-cross-buns/internal/action"
)

type fakeBridge struct {
	tools []SubscriptionTool
	calls []string
	fail  error
}

func (f *fakeBridge) SubscriptionTools(_ context.Context, brain, namespace string) ([]SubscriptionTool, error) {
	var out []SubscriptionTool
	for _, tool := range f.tools {
		if strings.HasPrefix(tool.Name, namespace+".") {
			out = append(out, tool)
		}
	}
	return out, nil
}

func (f *fakeBridge) CallSubscriptionTool(_ context.Context, brain, tool string, arguments json.RawMessage) (json.RawMessage, error) {
	f.calls = append(f.calls, brain+" "+tool+" "+string(arguments))
	if f.fail != nil {
		return nil, f.fail
	}
	return json.RawMessage(`{"content":[{"type":"text","text":"3 unread"}]}`), nil
}

func subscriptionRuntime(t *testing.T, bridge *fakeBridge) Runtime {
	t.Helper()
	registry, err := NewRegistry([]Descriptor{{Version: DescriptorVersion, ID: "gmail", Name: "Gmail (Codex)", Kind: KindSubscription, Resource: SubscriptionResource("codex", "gmail"), Authentication: AuthNone}})
	if err != nil {
		t.Fatal(err)
	}
	return Runtime{Registry: registry, Subscription: bridge}
}

func syntheticGmailTools() []SubscriptionTool {
	return []SubscriptionTool{
		{Name: "gmail.search_emails", ReadOnly: true},
		{Name: "gmail.send_email", ReadOnly: false},
		{Name: "google_calendar.search_events", ReadOnly: true},
	}
}

func TestSubscriptionDescriptorValidation(t *testing.T) {
	good := Descriptor{Version: DescriptorVersion, ID: "gmail", Name: "Gmail", Kind: KindSubscription, Resource: "subscription://codex/gmail", Authentication: AuthNone}
	if err := good.Validate(); err != nil {
		t.Fatalf("valid descriptor refused: %v", err)
	}
	for name, change := range map[string]func(*Descriptor){
		"other brain":  func(d *Descriptor) { d.Resource = "subscription://other/gmail" },
		"https":        func(d *Descriptor) { d.Resource = "https://example.com/gmail" },
		"bearer":       func(d *Descriptor) { d.Authentication = AuthBearer },
		"tool mapping": func(d *Descriptor) { d.SearchTool = "gmail.search_emails" },
	} {
		bad := good
		change(&bad)
		if bad.Validate() == nil {
			t.Errorf("%s: descriptor accepted", name)
		}
	}
}

func TestSubscriptionStatusListsOnlyThisService(t *testing.T) {
	bridge := &fakeBridge{tools: syntheticGmailTools()}
	result, err := subscriptionRuntime(t, bridge).Invoke(context.Background(), action.Inspect, "gmail", "status", json.RawMessage(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(result.Data), "gmail.send_email") || strings.Contains(string(result.Data), "google_calendar") {
		t.Fatalf("status = %s", result.Data)
	}
	if err := result.Provenance.Validate(); err != nil {
		t.Fatalf("provenance: %v", err)
	}
	if len(bridge.calls) != 0 {
		t.Fatalf("status called a tool: %v", bridge.calls)
	}
}

func TestSubscriptionReadRunsOnlyReadOnlyTools(t *testing.T) {
	bridge := &fakeBridge{tools: syntheticGmailTools()}
	runtime := subscriptionRuntime(t, bridge)
	if _, err := runtime.Invoke(context.Background(), action.Inspect, "gmail", "read", json.RawMessage(`{"tool":"gmail.search_emails","arguments":{"query":"is:unread"}}`)); err != nil {
		t.Fatal(err)
	}
	for _, input := range []string{
		`{"tool":"gmail.send_email","arguments":{"to":"a@example.com"}}`,
		`{"tool":"google_calendar.search_events","arguments":{}}`,
		`{"tool":"gmail.missing","arguments":{}}`,
		`{"tool":"gmail.search_emails","arguments":[]}`,
	} {
		if _, err := runtime.Invoke(context.Background(), action.Inspect, "gmail", "read", json.RawMessage(input)); err == nil {
			t.Errorf("read accepted %s", input)
		}
	}
	if len(bridge.calls) != 1 {
		t.Fatalf("calls = %v", bridge.calls)
	}
}

func TestSubscriptionActionNeedsReviewAndRunsOnce(t *testing.T) {
	bridge := &fakeBridge{tools: syntheticGmailTools()}
	runtime := subscriptionRuntime(t, bridge)
	if _, err := runtime.Invoke(context.Background(), action.Act, "gmail", "action", json.RawMessage(`{"payload":{"tool":"gmail.send_email","arguments":{}}}`)); err == nil {
		t.Fatal("action ran without review")
	}
	prepared, err := runtime.PrepareAction("gmail", "action", json.RawMessage(`{"payload":{"tool":"gmail.send_email","arguments":{"to":"a@example.com","body":"hi"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	if prepared.Proposal.Target != "subscription://codex/gmail#tool=gmail.send_email" || !strings.Contains(prepared.Proposal.Preview, "a@example.com") {
		t.Fatalf("proposal = %+v", prepared.Proposal)
	}
	if _, err := runtime.ExecutePreparedWithEvidence(context.Background(), action.Act, prepared); err != nil {
		t.Fatal(err)
	}
	if len(bridge.calls) != 1 || !strings.Contains(bridge.calls[0], "gmail.send_email") {
		t.Fatalf("calls = %v", bridge.calls)
	}
	readOnly, err := runtime.PrepareAction("gmail", "action", json.RawMessage(`{"payload":{"tool":"gmail.search_emails","arguments":{}}}`))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := runtime.ExecutePreparedWithEvidence(context.Background(), action.Act, readOnly); err == nil {
		t.Fatal("a read-only tool ran as an action")
	}
	bridge.fail = errors.New("network")
	failed, _ := runtime.PrepareAction("gmail", "action", json.RawMessage(`{"payload":{"tool":"gmail.send_email","arguments":{"to":"b@example.com"}}}`))
	if _, err := runtime.ExecutePreparedWithEvidence(context.Background(), action.Act, failed); !isUncertain(err) {
		t.Fatalf("failed send should be uncertain, got %v", err)
	}
}

func TestSubscriptionWithoutBridgeSaysSo(t *testing.T) {
	registry, _ := NewRegistry([]Descriptor{{Version: DescriptorVersion, ID: "gmail", Name: "Gmail", Kind: KindSubscription, Resource: "subscription://codex/gmail", Authentication: AuthNone}})
	_, err := Runtime{Registry: registry}.Invoke(context.Background(), action.Inspect, "gmail", "status", json.RawMessage(`{}`))
	if err == nil || !strings.Contains(err.Error(), "subscription") {
		t.Fatalf("err = %v", err)
	}
}

func isUncertain(err error) bool {
	var marked interface{ OutcomeUncertain() bool }
	return errors.As(err, &marked) && marked.OutcomeUncertain()
}
