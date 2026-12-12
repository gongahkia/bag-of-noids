package workrun

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/gongahkia/hot-cross-buns/internal/action"
	"github.com/gongahkia/hot-cross-buns/internal/agent"
	"github.com/gongahkia/hot-cross-buns/internal/artifact"
)

type appControllerFixture struct {
	afterReply bool
	review     bool
	applied    int
}

func (f *appControllerFixture) Inspect(context.Context, AppQuery) (any, error) {
	return map[string]string{"model": "fixture"}, nil
}
func (f *appControllerFixture) Prepare(context.Context, AppChange) (AppMutation, error) {
	return AppMutation{AfterReply: f.afterReply, Review: f.review, Preview: map[string]string{"setting": "theme", "after": "mono"}, Apply: func(context.Context) (any, error) {
		f.applied++
		return "saved", nil
	}}, nil
}

type appReplyModel struct {
	fixture *appControllerFixture
	calls   int
	fail    bool
}

func (m *appReplyModel) Complete(context.Context, agent.TurnRequest) (agent.Turn, error) {
	m.calls++
	if m.calls == 1 {
		return agent.Turn{ToolCalls: []agent.ToolCall{{ID: "app-edit", Name: "hot_cross_buns_app_update", Arguments: json.RawMessage(`{"setting":"theme","value":{"theme":"mono"}}`)}}}, nil
	}
	if m.fixture.applied != 0 {
		return agent.Turn{}, errors.New("change applied before the final reply")
	}
	if m.fail {
		return agent.Turn{}, errors.New("reply failed")
	}
	return agent.Turn{Text: "The change is scheduled after this reply."}, nil
}

func TestAppChangesAfterReplyRequireSuccessfulCompletion(t *testing.T) {
	for _, fail := range []bool{false, true} {
		fixture := &appControllerFixture{afterReply: true}
		model := &appReplyModel{fixture: fixture, fail: fail}
		_, err := (Executor{App: fixture, Model: model, StateDir: t.TempDir()}).Execute(context.Background(), Request{ForegroundApp: true, SourcePath: t.TempDir(), Objective: "Update a Hot Cross Buns setting", Mode: action.Inspect, Contract: artifact.InspectionContract()})
		if fail && (err == nil || fixture.applied != 0) {
			t.Fatalf("failed reply applied a change: %v, %d", err, fixture.applied)
		}
		if !fail && (err != nil || fixture.applied != 1) {
			t.Fatalf("completed reply did not apply exactly once: %v, %d", err, fixture.applied)
		}
	}
}

func TestAppToolsAreForegroundOnly(t *testing.T) {
	f := &appControllerFixture{}
	if len(applicationTools(f, Request{})) != 0 || len(applicationTools(nil, Request{ForegroundApp: true})) != 0 {
		t.Fatal("app controls escaped the foreground adapter")
	}
	if len(applicationTools(f, Request{ForegroundApp: true})) != 2 {
		t.Fatal("foreground app did not receive inspection and update tools")
	}
}

func TestAppChangesRespectExactReviewAndReportAppliedResults(t *testing.T) {
	for _, decision := range []string{"unavailable", "declined", "approved"} {
		t.Run(decision, func(t *testing.T) {
			f := &appControllerFixture{review: true}
			request := Request{ForegroundApp: true}
			if decision != "unavailable" {
				request.ApproveAppChange = func(_ context.Context, preview any) (bool, error) {
					if preview.(map[string]string)["after"] != "mono" {
						t.Fatal("review lost the exact change")
					}
					return decision == "approved", nil
				}
			}
			result, err := applicationTools(f, request)[1].Execute(context.Background(), json.RawMessage(`{"setting":"theme","value":{"theme":"mono"}}`))
			if decision == "unavailable" && err == nil {
				t.Fatal("review-required change ran without a review channel")
			}
			if decision == "approved" {
				if err != nil || f.applied != 1 || !strings.Contains(result.Content, `"status":"applied"`) {
					t.Fatalf("approved result = %s, %v; applied=%d", result.Content, err, f.applied)
				}
			} else if f.applied != 0 {
				t.Fatal("unapproved change executed")
			}
		})
	}
}

func TestAppToolsRejectUnknownAndTrailingArguments(t *testing.T) {
	f := &appControllerFixture{}
	tool := applicationTools(f, Request{ForegroundApp: true})[1]
	for _, args := range []string{`null`, `{"setting":"theme","value":{},"command":"rm"}`, `{"setting":"theme","value":{}} {}`} {
		if _, err := tool.Execute(context.Background(), json.RawMessage(args)); err == nil {
			t.Fatalf("accepted invalid arguments %s", args)
		}
	}
	if f.applied != 0 {
		t.Fatal("invalid request changed the app")
	}
}

func TestDeclinedExtensionInstallNeedsANewRequest(t *testing.T) {
	f := &appControllerFixture{review: true}
	reviews := 0
	request := Request{ForegroundApp: true, ApproveAppChange: func(context.Context, any) (bool, error) {
		reviews++
		return reviews > 1, nil
	}}
	install := json.RawMessage(`{"setting":"extension_setup","value":{"action":"create","id":"letters"}}`)
	if _, err := applicationTools(f, request)[1].Execute(t.Context(), install); err == nil || !strings.Contains(err.Error(), "inspect") || reviews != 0 {
		t.Fatalf("setup before discovery: %v reviews=%d", err, reviews)
	}
	renamed := json.RawMessage(`{"setting":"extension_setup","value":{"action":"create","id":"letter-tools"}}`)
	offer := func() agent.Tool {
		surface := applicationTools(f, request)
		if _, err := surface[0].Execute(t.Context(), json.RawMessage(`{"topic":"extensions"}`)); err != nil {
			t.Fatal(err)
		}
		return surface[1]
	}
	tool := offer()
	for _, proposal := range []json.RawMessage{install, install, renamed} {
		result, err := tool.Execute(t.Context(), proposal)
		if err != nil || !strings.Contains(result.Content, `"status":"declined"`) || reviews != 1 || f.applied != 0 {
			t.Fatalf("repeated a declined setup: reviews=%d applied=%d result=%q error=%v", reviews, f.applied, result.Content, err)
		}
	}
	if _, err := offer().Execute(t.Context(), install); err != nil || reviews != 2 || f.applied != 1 {
		t.Fatalf("fresh request did not offer its own decision: %v", err)
	}
}

func TestAppInspectionSuppliesScopedUpdateReference(t *testing.T) {
	tool := applicationTools(&appControllerFixture{}, Request{ForegroundApp: true})[0]
	result, err := tool.Execute(context.Background(), json.RawMessage(`{"topic":"schedules"}`))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result.Content, "starts_at") || !strings.Contains(result.Content, "expected_digest") || !strings.Contains(result.Content, "inclusive") || strings.Contains(result.Content, "daily_requests") {
		t.Fatalf("missing or unrelated update help: %s", result.Content)
	}
}
