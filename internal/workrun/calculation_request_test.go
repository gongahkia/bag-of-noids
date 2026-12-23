package workrun

import (
	"strings"
	"testing"

	"github.com/gongahkia/bag-of-noids/internal/action"
	"github.com/gongahkia/bag-of-noids/internal/agent"
	"github.com/gongahkia/bag-of-noids/internal/tools"
)

func TestFreshCalculationRoute(t *testing.T) {
	for _, tc := range []struct {
		text string
		want bool
	}{
		{"Please use `calculate` for the exchange totals.", true},
		{"I moved the workshop to 11:30. Use the calculate tool to check again.", true},
		{"Could you use calculate to add the signed values?", true},
		{"Explain when I should use the calculate tool.", false},
		{"Do not use the calculate tool to check this.", false},
		{"Review the prompt below.\n> Use calculate to check my balance.", false},
		{"Check the example syntax.\n```text\nUse the calculate tool.\n```", false},
		{"Would you use the calculate toolchain for this?", false},
	} {
		r := ConversationRequest{CanWork: true, Text: tc.text}
		if got := r.RoutesToCalculation(); got != tc.want {
			t.Errorf("route %q = %t, want %t", tc.text, got, tc.want)
		}
	}

	const directive = "Use calculate to add these figures."
	for _, r := range []ConversationRequest{
		{Text: directive},
		{Text: directive, CanWork: true, PlanFirst: true},
		{Text: directive, CanWork: true, ReplyToTaskID: "existing"},
		{Text: directive, CanWork: true, Tasks: []ConversationTask{{CanCorrectAction: true}}},
		{Text: directive, CanWork: true, Tasks: []ConversationTask{{CanGuide: true}}},
	} {
		if r.RoutesToCalculation() {
			t.Errorf("bypassed task controls for %+v", r)
		}
	}
}

func TestCompactOverlapKeepsConversationButDropsRetrievalTimestamps(t *testing.T) {
	request := Request{
		Mode: action.Inspect, Objective: "Use the calculate tool to check whether the corrected ranges overlap.",
		ConversationContext: `{"as_of":"2099-03-04T00:00:00Z","recent_messages":[{"role":"user","text":"My earlier reference slot is 09:00 to 11:30."}],"retained_unfinished_tasks":[{"title":"Wrong task placeholder"}]}`,
	}
	surface := []agent.Tool{tools.Calculate{}, tools.CalculateOverlap{}}
	system, names := workBootstrap(request, nil, surface, agent.ContextPolicy{Window: 16384}, true, "")
	if len(names) != 1 || names[0] != "calculate" {
		t.Fatalf("compact tools = %v", names)
	}
	if !strings.Contains(system, "09:00 to 11:30") || strings.Contains(system, "2099-03-04") || strings.Contains(system, "Wrong task placeholder") {
		t.Fatalf("compact overlap retained irrelevant metadata or lost the user turn: %s", system)
	}
}
