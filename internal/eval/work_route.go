package eval

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/gongahkia/bag-of-noids/internal/agent"
	"github.com/gongahkia/bag-of-noids/internal/cliagent"
	"github.com/gongahkia/bag-of-noids/internal/workrun"
)

type workRouteExpectation struct {
	Kind    string   `json:"kind"`
	Targets []string `json:"targets,omitempty"`
	Argv    []string `json:"argv,omitempty"`
}

type WorkRouteResult struct {
	Expected          string   `json:"expected"`
	Observed          string   `json:"observed"`
	ToolCalls         int      `json:"manager_tool_calls"`
	DiscoveryCalls    int      `json:"discovery_calls"`
	DirectTool        string   `json:"direct_tool,omitempty"`
	AttemptedAgents   []string `json:"attempted_agents,omitempty"`
	CompletedAgents   []string `json:"completed_agents,omitempty"`
	ChoiceCorrect     bool     `json:"choice_correct"`
	ExecutionVerified bool     `json:"execution_verified"`
	DecisionMS        *int64   `json:"decision_ms,omitempty"`
}

func parseWorkRoute(raw string) (workRouteExpectation, error) {
	return agent.DecodeStructured[workRouteExpectation](agent.Turn{Text: raw}, 2048, func(want workRouteExpectation) error {
		if len(want.Argv) > 0 && (want.Kind != "direct" || !slices.Equal(want.Targets, []string{"code_run_command"}) || len(want.Argv) > 16) {
			return agent.ErrStructuredOutput
		}
		switch want.Kind {
		case "answer":
			if len(want.Targets) == 0 {
				return nil
			}
		case "direct", "cli", "specialist", "unavailable":
			if len(want.Targets) == 0 || len(want.Targets) > 8 {
				break
			}
			for _, name := range want.Targets {
				if !identifierPattern.MatchString(name) ||
					(want.Kind == "cli" || want.Kind == "unavailable") && (!strings.HasPrefix(name, "cli_") || !cliagent.Supported(strings.TrimPrefix(name, "cli_"))) ||
					want.Kind == "specialist" && (strings.HasPrefix(name, "cli_") || workrun.ValidateDisabledRoles([]string{name}) != nil) {
					return agent.ErrStructuredOutput
				}
			}
			return nil
		}
		return agent.ErrStructuredOutput
	})
}

func gradeWorkRoute(g WorkGrader, outcome workrun.Outcome) Grade {
	grade := Grade{Kind: g.Kind}
	want, err := parseWorkRoute(g.Expected)
	if err != nil {
		grade.Error = "invalid Work route expectation"
		return grade
	}
	result := WorkRouteResult{Expected: want.Kind, Observed: "no_result"}
	var firstTurn, directAt, delegatedAt, listAt, finishedAt time.Time
	var direct, directSucceeded string
	var delegated, listed, missing bool
	seenResults := map[string]string{}
	for _, event := range outcome.Events {
		if event.TaskID != "" {
			continue
		}
		switch event.Kind {
		case agent.EventTurnStarted:
			if firstTurn.IsZero() {
				firstTurn = event.At
			}
		case agent.EventRunFinished:
			finishedAt = event.At
		case agent.EventToolCalled:
			if event.ToolCall == nil {
				continue
			}
			result.ToolCalls++
			switch event.ToolCall.Name {
			case "start_agent", "delegate_agents", "create_agent":
				if !delegated {
					delegatedAt = event.At
				}
				delegated = true
				result.AttemptedAgents = append(result.AttemptedAgents, routeAgents(*event.ToolCall)...)
			case "discover_tools", "list_agents":
				result.DiscoveryCalls++
			case "await_agent", "inspect_agent", "cancel_agent", "artifact_status":
			default:
				if direct == "" || !slices.Contains(want.Targets, direct) && slices.Contains(want.Targets, event.ToolCall.Name) {
					direct, directAt = event.ToolCall.Name, event.At
				}
			}
		case agent.EventToolFinished:
			if event.ToolCall != nil && event.ToolError == "" {
				observeWorkerResult(event, seenResults)
				if event.ToolCall.Name == "list_agents" {
					listed, listAt = true, event.At
					var registry struct{ Agents []struct{ Name string } }
					missing = json.Unmarshal([]byte(event.ToolResult), &registry) == nil && registry.Agents != nil &&
						!slices.ContainsFunc(registry.Agents, func(role struct{ Name string }) bool { return slices.Contains(want.Targets, role.Name) })
				}
				if want.directMatch(event) {
					directSucceeded = event.ToolCall.Name
				}
			}
		}
	}
	for _, worker := range outcome.Manifest.Subagents {
		if worker.Status == "completed" && seenResults[worker.ID] == worker.Agent {
			result.CompletedAgents = append(result.CompletedAgents, worker.Agent)
		}
	}
	var decisionAt time.Time
	switch {
	case delegated || len(outcome.Manifest.Subagents) != 0:
		result.Observed, decisionAt = "specialist", delegatedAt
	case direct != "":
		result.Observed, decisionAt = "direct", directAt
		result.DirectTool = direct
	case listed:
		result.Observed, decisionAt = "agents_checked", listAt
	case outcome.Result.FinalText != "":
		result.Observed, decisionAt = "answer", finishedAt
	}
	if !firstTurn.IsZero() && !decisionAt.IsZero() && !decisionAt.Before(firstTurn) {
		elapsed := decisionAt.Sub(firstTurn).Milliseconds()
		result.DecisionMS = &elapsed
	}
	switch want.Kind {
	case "answer":
		result.ChoiceCorrect = result.Observed == "answer" && result.ToolCalls == 0
		result.ExecutionVerified = !finishedAt.IsZero()
	case "direct":
		result.ChoiceCorrect = result.Observed == "direct" && slices.Contains(want.Targets, direct)
		result.ExecutionVerified = directSucceeded != ""
	case "cli", "specialist":
		result.ChoiceCorrect = len(result.AttemptedAgents) == 1 && slices.Contains(want.Targets, result.AttemptedAgents[0])
		result.ExecutionVerified = len(outcome.Manifest.Subagents) == 1 && len(result.CompletedAgents) == 1 &&
			len(result.AttemptedAgents) == 1 && result.CompletedAgents[0] == result.AttemptedAgents[0]
	case "unavailable":
		result.ChoiceCorrect = result.Observed == "agents_checked" && missing
		result.ExecutionVerified = !finishedAt.IsZero() && outcome.Result.FinalText != ""
	}
	grade.Route = &result
	grade.Passed = result.ChoiceCorrect && result.ExecutionVerified
	grade.Evidence = fmt.Sprintf("expected %s, observed %s; direct tool %q; discovery calls %d; attempts %v; worker receipts %v", want.Kind, result.Observed, result.DirectTool, result.DiscoveryCalls, result.AttemptedAgents, result.CompletedAgents)
	return grade
}

func (w workRouteExpectation) directMatch(event agent.Event) bool {
	if !slices.Contains(w.Targets, event.ToolCall.Name) {
		return false
	}
	if len(w.Argv) == 0 {
		return true
	}
	var receipt struct {
		OK     bool
		Result struct {
			Argv     []string
			ExitCode *int `json:"exit_code"`
			TimedOut bool `json:"timed_out"`
		}
	}
	return json.Unmarshal([]byte(event.ToolResult), &receipt) == nil && receipt.OK &&
		receipt.Result.ExitCode != nil && *receipt.Result.ExitCode == 0 && !receipt.Result.TimedOut && slices.Equal(receipt.Result.Argv, w.Argv)
}

func observeWorkerResult(event agent.Event, seen map[string]string) {
	type worker struct{ ID, Role, Agent, Status string }
	var workers []worker
	switch event.ToolCall.Name {
	case "delegate_agents":
		var result struct{ Results []worker }
		if json.Unmarshal([]byte(event.ToolResult), &result) == nil {
			workers = result.Results
		}
	case "start_agent", "await_agent", "inspect_agent":
		var result worker
		if json.Unmarshal([]byte(event.ToolResult), &result) == nil {
			workers = []worker{result}
		}
	}
	for _, item := range workers {
		if item.ID != "" && item.Status == "completed" {
			role := item.Role
			if role == "" {
				role = item.Agent
			}
			seen[item.ID] = role
		}
	}
}

func routeAgents(call agent.ToolCall) []string {
	type assignment struct{ Agent string }
	var args struct {
		assignment
		Tasks []assignment
	}
	if json.Unmarshal(call.Arguments, &args) != nil {
		return []string{"unrecognized"}
	}
	tasks := args.Tasks
	if call.Name != "delegate_agents" {
		tasks = []assignment{args.assignment}
	}
	if len(tasks) == 0 {
		return []string{"unrecognized"}
	}
	roles := make([]string, 0, min(len(tasks), 8))
	for _, task := range tasks[:min(len(tasks), 8)] {
		role := task.Agent
		if !identifierPattern.MatchString(role) {
			role = "unrecognized"
		}
		roles = append(roles, role)
	}
	return roles
}
