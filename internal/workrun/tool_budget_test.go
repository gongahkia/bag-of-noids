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
	bootstrap := func() (string, []string) { return workBootstrap(req, nil, surface, policy, true, "\nReviewed context") }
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
	req.Limits.ModelRequests, req.ScheduledJobID = 16, ""
	if got, _ := bootstrap(); got != full {
		t.Error("a foreground run was affected by the schedule budget")
	}
}
