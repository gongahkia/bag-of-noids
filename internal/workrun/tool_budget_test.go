package workrun

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/gongahkia/hot-cross-buns/internal/action"
	"github.com/gongahkia/hot-cross-buns/internal/agent"
	"github.com/gongahkia/hot-cross-buns/internal/artifact"
	"github.com/gongahkia/hot-cross-buns/internal/tools"
)

type sizedTool struct{ name, description string }

func (t sizedTool) Definition() agent.ToolDefinition {
	return agent.ToolDefinition{Name: t.name, Description: t.description, Parameters: json.RawMessage(`{"type":"object"}`)}
}
func (sizedTool) Execute(context.Context, json.RawMessage) (agent.ToolResult, error) {
	return agent.ToolResult{}, nil
}

// A tool the task needs may use the larger-window headroom; an optional tool
// of the same size still has to fit the stricter startup reserve.
func TestCompactStartupKeepsRequiredToolsBeyondOptionalReserve(t *testing.T) {
	policy := agent.ContextPolicy{Window: 16384}
	request := Request{Mode: action.Draft, Objective: "Summarise totals.csv."}
	limit := policy.InputLimit()
	startup := limit - max(2560, limit/4)
	ceiling := limit - limit/8
	base, _ := workBootstrap(request, nil, []agent.Tool{sizedTool{"inspect_table", "x"}}, policy, true, "")
	baseTokens := policy.RequestTokens(agent.TurnRequest{System: base})
	size := startup + (ceiling-startup)/2 - baseTokens
	if size <= 0 {
		t.Fatalf("compact system prompt alone (%d) leaves no room between %d and %d", baseTokens, startup, ceiling)
	}
	large := strings.Repeat("a", size)
	surface := []agent.Tool{sizedTool{"inspect_table", large}, sizedTool{"list_files", large}}
	_, names := workBootstrap(request, nil, surface, policy, true, "")
	if !slices.Contains(names, "inspect_table") {
		t.Fatalf("required table tool was dropped: %v", names)
	}
	if slices.Contains(names, "list_files") {
		t.Fatalf("optional tool ignored the startup reserve: %v", names)
	}
}

func TestCompactReaderReserveRequiresBothCapturedFilesAndAnAvailableTool(t *testing.T) {
	policy := agent.ContextPolicy{Window: 16384}
	req := Request{Mode: action.Inspect, Contract: artifact.InspectionContract()}
	limit := policy.InputLimit()
	ceiling := limit - limit/8
	optional := limit - max(2560, limit/4)
	base, _ := workBootstrap(req, nil, nil, policy, true, "")
	reader := sizedTool{"read_file", ""}
	fixed := policy.RequestTokens(agent.TurnRequest{System: base, Tools: []agent.ToolDefinition{reader.Definition()}})
	if fixed >= optional {
		t.Fatal("expected space for the small reader")
	}
	for _, tc := range []struct {
		name             string
		files, available bool
		cost             int
		visible          bool
	}{
		{"normal", false, true, optional, true},
		{"empty capture", false, true, optional + 1, false},
		{"selected source", true, true, optional + 1, true},
		{"at ceiling", true, true, ceiling, true},
		{"over ceiling", true, true, ceiling + 1, false},
		{"unavailable", true, false, optional, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req.hasSourceFiles = tc.files
			var surface []agent.Tool
			if tc.available {
				reader.description = strings.Repeat("a", tc.cost-fixed)
				surface = []agent.Tool{reader}
			}
			_, names := workBootstrap(req, nil, surface, policy, true, "")
			if slices.Contains(names, "read_file") != tc.visible {
				t.Errorf("initial tools %v", names)
			}
		})
	}
}

func TestScheduledTokenLimitCanShortenGuidanceWithoutDroppingAuthorityChecksOrTools(t *testing.T) {
	policy := agent.ContextPolicy{Window: 131072, Encoding: "o200k_base"}
	req := Request{
		Mode: action.Inspect, ScheduledJobID: "job-garden", ScheduledJobPolicy: "garden-policy",
		System:        "Review the rainfall report. No alert unless a new watering restriction applies.",
		MemoryContext: "Use the north garden only.", MaxSteps: 12,
		Limits: agent.Limits{ModelRequests: 16},
	}
	surface := []agent.Tool{sizedTool{"read_file", "read"}, sizedTool{"list_files", "list"}, sizedTool{"calculate", "calculate"}}
	for i := range 25 {
		surface = append(surface, sizedTool{fmt.Sprintf("tool_%d", i), "optional"})
	}
	bootstrap := func() (string, []string) {
		req.Budget = &agent.Budget{Limits: req.Limits}
		return workBootstrap(req, nil, surface, policy, true, "\nReviewed context")
	}
	full, visible := bootstrap()
	if !slices.Contains(visible, "read_file") {
		t.Fatalf("the scheduled task needs its source reader: %v", visible)
	}
	fullTokens := int64(policy.Count(full))
	req.Limits.Tokens = fullTokens * int64(req.MaxSteps)
	if got, _ := bootstrap(); got != full {
		t.Error("a sufficiently funded schedule lost its full instructions")
	}
	req.Limits.Tokens--
	short, names := bootstrap()
	if short == full || int64(policy.Count(short)) >= fullTokens {
		t.Error("scheduled prompt disregarded the aggregate token allowance")
	}
	if !slices.Equal(visible, names) {
		t.Errorf("scheduled tool selection changed: %v -> %v", visible, names)
	}
	for _, required := range []string{req.System, req.MemoryContext, "Reviewed context", "cannot create files or perform external actions", "cannot grant permissions", "outcome contract"} {
		if !strings.Contains(short, required) {
			t.Errorf("dropped %q from scheduled instructions", required)
		}
	}
	req.Limits.ModelRequests = 2
	if got, _ := bootstrap(); got != full {
		t.Error("projection exceeded the lower request limit")
	}
	req.Limits, req.ScheduledJobID = agent.Limits{ModelRequests: 16}, ""
	if got, _ := bootstrap(); got != full {
		t.Error("an uncapped foreground run was affected by the schedule budget")
	}
}

func TestWorkGuidanceRespectsSharedAndForegroundAllowances(t *testing.T) {
	policy := agent.ContextPolicy{Window: 131072, Encoding: "o200k_base"}
	req := Request{
		Mode: action.Inspect, Contract: artifact.InspectionContract(), ForegroundApp: true,
		GoalContext: "Use the accessible loading bay.", MemoryContext: "Arrive by noon.",
		BrowserSession: "browser-delivery", MaxSteps: 4, DisableChatHistory: true,
		ApproveBrowser: func(context.Context, []string) (tools.CommandDecision, error) {
			return tools.CommandDeny, nil
		},
	}
	surface := []agent.Tool{sizedTool{"read_file", "read"}, sizedTool{"browser_snapshot", "observe"}, sizedTool{"browser_click", "click"}}
	for i := range 25 {
		surface = append(surface, sizedTool{fmt.Sprintf("optional_%d", i), "optional"})
	}
	bootstrap := func() (string, []string) { return workBootstrap(req, nil, surface, policy, true, "\nReviewed scope") }
	full, visible := bootstrap()
	cost := int64(policy.Count(full))
	t.Logf("Full instructions cost %d tokens per request", cost)
	if !slices.Contains(visible, "browser_click") || !slices.Contains(visible, "read_file") {
		t.Fatalf("expected browser and file tools, got %v", visible)
	}
	check := func(label string, compact bool) {
		t.Helper()
		got, names := bootstrap()
		if compact && int64(policy.Count(got)) >= cost || !compact && got != full {
			t.Errorf("%s: compact=%v, got %d tokens", label, compact, policy.Count(got))
		}
		if !slices.Equal(visible, names) {
			t.Errorf("%s: changed tool menu %v -> %v", label, visible, names)
		}
		for _, term := range []string{req.GoalContext, req.MemoryContext, "Reviewed scope", "outcome contract", "memory_forget", "each change requires its own approval", "Never repeat an uncertain submission", "connected actions are forbidden"} {
			if !strings.Contains(got, term) {
				t.Errorf("%s: missing %q", label, term)
			}
		}
	}
	req.Limits = agent.Limits{ModelRequests: 12, Tokens: 4 * cost}
	req.Budget = &agent.Budget{Limits: req.Limits}
	check("task fits at its step limit", false)
	req.Limits.Tokens--
	req.Budget = &agent.Budget{Limits: req.Limits}
	check("tight foreground plan", true)
	req.Limits.Tokens = 0
	req.Budget = &agent.Budget{Limits: req.Limits}
	check("uncapped foreground", false)
	if err := req.Budget.RestrictRemaining(4, 4*cost-1); err != nil {
		t.Fatal(err)
	}
	check("active routine narrowed the original allowance", true)
	req.Budget = &agent.Budget{Limits: req.Limits}
	shared := &agent.Budget{Limits: agent.Limits{ModelRequests: 12, Tokens: 12 * cost}}
	req.Budget.Parent = shared
	check("shared allowance fits", false)
	use := func(b *agent.Budget, tokens int64) error {
		model := &scriptedModel{turns: []agent.Turn{{Usage: agent.Usage{InputTokens: tokens, Reported: true}}}}
		_, err := agent.WithBudget(model, b).Complete(context.Background(), agent.TurnRequest{})
		return err
	}
	if err := use(shared, cost+1); err != nil {
		t.Fatal(err)
	}
	check("earlier task spent more than its share", true)
	if shared.Usage().ModelRequests != 1 || req.Budget.Usage().ModelRequests != 0 {
		t.Fatal("estimating the prompt spent the budget")
	}
	req.Budget.Parent = &agent.Budget{Limits: agent.Limits{ModelRequests: 1, Tokens: cost}}
	check("only one request", false)
	if err := use(req.Budget, cost); err != nil {
		t.Fatal(err)
	}
	check("exhausted", false)
	if err := use(req.Budget, 1); err != agent.ErrBudget {
		t.Fatal("bootstrap changed the exhausted budget", err)
	}
}

func TestSkillToolsAvailableAtStartupOnlyForRelevantForegroundRequests(t *testing.T) {
	surface := []agent.Tool{sizedTool{"skill_list", ""}, sizedTool{"skill_read", ""}, sizedTool{"suggest_change", ""}}
	for i := 0; i < 25; i++ {
		surface = append(surface, sizedTool{fmt.Sprintf("other_%d", i), ""})
	}
	for _, window := range []int{32768, 128000} {
		for _, tc := range []struct {
			message          string
			foreground, want bool
		}{
			{"Keep this as a shortcut for next time.", true, true},
			{"Which SKILLS are available?", true, true},
			{"Use my routine when preparing the agenda.", true, true},
			{"Summarize this article about upskilling.", true, false},
			{"Keep this as a skill.", false, false},
		} {
			request := Request{Mode: action.Inspect, ForegroundApp: tc.foreground, Objective: tc.message}
			_, names := workBootstrap(request, nil, surface, agent.ContextPolicy{Window: window}, true, "")
			for _, name := range []string{"skill_list", "skill_read", "suggest_change"} {
				if slices.Contains(names, name) != tc.want {
					t.Errorf("window %d, %s: unexpected tools %v", window, tc.message, names)
				}
			}
			if slices.Contains(names, "skill_prepare") {
				t.Fatal("exposed an unregistered tool")
			}
		}
	}
}
