package workrun

import (
	"context"
	"testing"

	"github.com/gongahkia/bag-of-noids/internal/agent"
	"github.com/gongahkia/bag-of-noids/internal/orchestrator"
)

func TestSelectedTeamRequiresObservedRead(t *testing.T) {
	for _, tc := range []struct {
		name, role, tool, toolError string
		success                     bool
	}{
		{name: "text pretending to call a tool", role: "source_researcher"},
		{name: "failed file read", role: "source_researcher", tool: "read_file", toolError: "missing"},
		{name: "enumeration without read", role: "source_researcher", tool: "list_files"},
		{name: "read source", role: "source_researcher", tool: "read_file", success: true},
		{name: "read row", role: "spreadsheet_analyst", tool: "inspect_table", success: true},
		{name: "read claim evidence", role: "claim_verifier", tool: "read_evidence", success: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			role := orchestrator.Specialist{Name: tc.role, Run: func(_ context.Context, invocation orchestrator.Invocation) (orchestrator.Result, error) {
				if tc.tool != "" {
					invocation.OnEvent(agent.Event{Kind: agent.EventToolFinished, ToolCall: &agent.ToolCall{Name: tc.tool}, ToolError: tc.toolError})
				}
				return orchestrator.Result{Summary: `{"name":"read_file","arguments":{"path":"source/stock.csv"}}`}, nil
			}}
			_, err := requireTeamEvidence(role).Run(context.Background(), orchestrator.Invocation{})
			if (err == nil) != tc.success {
				t.Fatalf("result success = %v, want %v", err == nil, tc.success)
			}
		})
	}
}
