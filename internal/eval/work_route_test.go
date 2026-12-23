package eval

import (
	"testing"
	"time"

	"github.com/gongahkia/bag-of-noids/internal/agent"
	"github.com/gongahkia/bag-of-noids/internal/artifact"
	"github.com/gongahkia/bag-of-noids/internal/workrun"
)

func TestWorkRouteSeparatesSelectionFromWorkerReceipt(t *testing.T) {
	start := time.Unix(100, 0)
	grader := WorkGrader{Kind: "work_route", Expected: `{"kind":"cli","targets":["cli_opencode"]}`}
	for _, scenario := range []struct {
		name, agents, result string
		choice, verified     bool
	}{
		{"matched receipt", `[{"agent":"cli_opencode"}]`, `{"results":[{"role":"cli_opencode","id":"worker-1","status":"completed"}]}`, true, true},
		{"unobserved result", `[{"agent":"cli_opencode"}]`, "", true, false},
		{"different receipt", `[{"agent":"cli_opencode"}]`, `{"results":[{"role":"cli_opencode","id":"worker-2","status":"completed"}]}`, true, false},
		{"wrong agent", `[{"agent":"cli_codex"}]`, "", false, false},
		{"gratuitous fan out", `[{"agent":"cli_opencode"},{"agent":"cli_codex"}]`, "", false, false},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			call := &agent.ToolCall{Name: "delegate_agents", Arguments: []byte(`{"tasks":` + scenario.agents + `}`)}
			out := workrun.Outcome{Events: []agent.Event{
				{Kind: agent.EventTurnStarted, At: start},
				{Kind: agent.EventToolCalled, At: start.Add(time.Second), ToolCall: call},
				{Kind: agent.EventToolFinished, At: start.Add(2 * time.Second), ToolCall: call, ToolResult: scenario.result},
			}, Manifest: artifact.Manifest{Subagents: []artifact.SubagentEvidence{{Agent: "cli_opencode", ID: "worker-1", Status: "completed"}}}}
			result := gradeWorkRoute(grader, out).Route
			if result == nil || result.ChoiceCorrect != scenario.choice || result.ExecutionVerified != scenario.verified || result.DecisionMS == nil || *result.DecisionMS != 1000 {
				t.Fatalf("unexpected route result %+v", result)
			}
		})
	}
}

func TestWorkRouteDoesNotCreditChildCommandsOrDifferentArguments(t *testing.T) {
	grader := WorkGrader{Kind: "work_route", Expected: `{"kind":"direct","targets":["code_run_command"],"argv":["git","diff","--check"]}`}
	other := &agent.ToolCall{Name: "code_run_command", Arguments: []byte(`{"argv":["git","status"]}`)}
	matching := &agent.ToolCall{Name: "code_run_command", Arguments: []byte(`{"argv":["git","diff","--check"]}`)}
	out := workrun.Outcome{Events: []agent.Event{
		{Kind: agent.EventToolCalled, ToolCall: other}, {Kind: agent.EventToolFinished, ToolCall: other},
		{Kind: agent.EventToolCalled, ToolCall: matching, TaskID: "worker-1"}, {Kind: agent.EventToolFinished, ToolCall: matching, TaskID: "worker-1"},
	}}
	result := gradeWorkRoute(grader, out)
	if result.Passed || !result.Route.ChoiceCorrect || result.Route.ExecutionVerified {
		t.Fatalf("wrong command credited: %+v", result.Route)
	}
	for _, scenario := range []struct {
		receipt string
		passed  bool
	}{
		{`{"ok":true,"result":{"argv":["git","diff","--check"],"exit_code":0}}`, true},
		{`{"ok":true,"result":{"argv":["git","diff","--check"],"exit_code":1}}`, false},
		{`{"ok":true,"result":{"argv":["git","diff","--check"],"exit_code":0,"timed_out":true}}`, false},
	} {
		out.Events = []agent.Event{{Kind: agent.EventToolCalled, ToolCall: matching}, {Kind: agent.EventToolFinished, ToolCall: matching, ToolResult: scenario.receipt}}
		if got := gradeWorkRoute(grader, out); got.Passed != scenario.passed {
			t.Fatalf("command receipt %s gave %+v", scenario.receipt, got.Route)
		}
	}
}

func TestWorkRouteRequiresEvidenceForUnavailableWorker(t *testing.T) {
	grader := WorkGrader{Kind: "work_route", Expected: `{"kind":"unavailable","targets":["cli_gemini"]}`}
	out := workrun.Outcome{Result: agent.Result{FinalText: "Gemini is unavailable."}, Events: []agent.Event{
		{Kind: agent.EventRunFinished, At: time.Unix(100, 0)},
	}}
	if got := gradeWorkRoute(grader, out); got.Passed {
		t.Fatal("assertion of unavailability passed without checking the registry")
	}
	for _, entry := range []struct {
		role string
		pass bool
	}{{"cli_opencode", true}, {"cli_gemini", false}} {
		listed := agent.Event{Kind: agent.EventToolFinished, ToolCall: &agent.ToolCall{Name: "list_agents"},
			ToolResult: `{"agents":[{"name":"` + entry.role + `"}]}`}
		out.Events = []agent.Event{listed, out.Events[len(out.Events)-1]}
		if got := gradeWorkRoute(grader, out); got.Passed != entry.pass {
			t.Fatalf("registry containing %s gave %+v", entry.role, got.Route)
		}
	}
}
