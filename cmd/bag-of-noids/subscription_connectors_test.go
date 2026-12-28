package main

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/gongahkia/bag-of-noids/internal/connector"
)

type syntheticSubscription struct {
	tools map[string][]connector.SubscriptionTool
	fail  map[string]error
	calls []string
}

func (s *syntheticSubscription) SubscriptionTools(_ context.Context, _, namespace string) ([]connector.SubscriptionTool, error) {
	return s.tools[namespace], nil
}

func (s *syntheticSubscription) CallSubscriptionTool(_ context.Context, _, tool string, _ json.RawMessage) (json.RawMessage, error) {
	s.calls = append(s.calls, tool)
	if err := s.fail[tool]; err != nil {
		return nil, err
	}
	return json.RawMessage(`{"content":[]}`), nil
}

func TestSubscriptionSelfTestMakesARealRead(t *testing.T) {
	bridge := &syntheticSubscription{
		tools: map[string][]connector.SubscriptionTool{
			"gmail":           {{Name: "gmail.get_profile", ReadOnly: true}, {Name: "gmail.send_email"}},
			"google_calendar": {{Name: "google_calendar.get_profile", ReadOnly: true}},
		},
		fail: map[string]error{"google_calendar.get_profile": errors.New("the connector reported an error: Google Calendar is not connected")},
	}
	checks := checkSubscriptionConnectors(context.Background(), bridge, "codex")
	if len(checks) != 2 || !checks[0].OK || checks[1].OK {
		t.Fatalf("checks = %+v", checks)
	}
	if !strings.Contains(checks[1].Detail, "ChatGPT's connected apps") || !strings.Contains(checks[1].Detail, "not connected") {
		t.Fatalf("calendar detail = %q", checks[1].Detail)
	}
	if strings.Join(bridge.calls, ",") != "gmail.get_profile,google_calendar.get_profile" {
		t.Fatalf("calls = %v", bridge.calls)
	}
}

func TestSubscriptionSelfTestWithNoToolsSaysHowToFix(t *testing.T) {
	checks := checkSubscriptionConnectors(context.Background(), &syntheticSubscription{}, "codex")
	for _, check := range checks {
		if check.OK || !strings.Contains(check.Detail, "ChatGPT's connected apps") {
			t.Fatalf("check = %+v", check)
		}
	}
}

func TestSubscriptionDescriptorsAreValid(t *testing.T) {
	if _, err := connector.NewRegistry(subscriptionDescriptors("codex")); err != nil {
		t.Fatal(err)
	}
}
