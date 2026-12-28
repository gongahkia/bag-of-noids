package main

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/gongahkia/bag-of-noids/internal/connector"
)

type failingCallBridge struct{ tools []connector.SubscriptionTool }

func (b failingCallBridge) SubscriptionTools(context.Context, string, string) ([]connector.SubscriptionTool, error) {
	return b.tools, nil
}
func (failingCallBridge) CallSubscriptionTool(context.Context, string, string, json.RawMessage) (json.RawMessage, error) {
	return nil, errors.New("Gmail is not connected")
}

func TestScheduledCheckStopsWhenASubscriptionSourceIsDown(t *testing.T) {
	registry, err := connector.NewRegistry(append(subscriptionDescriptors("codex"), connector.Descriptor{Version: connector.DescriptorVersion, ID: "page", Name: "Page", Kind: connector.KindHTTPJSON, Resource: "https://example.test/data.json", Authentication: connector.AuthNone}))
	if err != nil {
		t.Fatal(err)
	}
	tools := []connector.SubscriptionTool{{Name: "gmail.get_profile", ReadOnly: true}, {Name: "google_calendar.get_profile", ReadOnly: true}}
	if err := preflightServices(context.Background(), registry, listingBridge{tools: tools}, []string{"gmail", "google-calendar", "page"}); err != nil {
		t.Fatalf("working sources must pass: %v", err)
	}
	err = preflightServices(context.Background(), registry, failingCallBridge{tools: tools}, []string{"gmail", "page"})
	if err == nil || !strings.Contains(err.Error(), "Gmail") || !strings.Contains(err.Error(), "Connect Gmail in") {
		t.Fatalf("a failed read must stop the check and name the fix: %v", err)
	}
	if err := preflightServices(context.Background(), registry, failingCallBridge{}, []string{"page"}); err != nil {
		t.Fatalf("non-subscription sources are not probed: %v", err)
	}
	// Codex lists Gmail, but none of the reads Noids knows: may still work.
	if err := preflightServices(context.Background(), registry, failingCallBridge{tools: []connector.SubscriptionTool{{Name: "gmail.other", ReadOnly: true}}}, []string{"gmail"}); err != nil {
		t.Fatalf("an inconclusive check must not block: %v", err)
	}
}
