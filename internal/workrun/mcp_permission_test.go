package workrun

import (
	"context"
	"encoding/json"
	"github.com/gongahkia/bag-of-noids/internal/action"
	"github.com/gongahkia/bag-of-noids/internal/agent"
	"github.com/gongahkia/bag-of-noids/internal/artifact"
	"github.com/gongahkia/bag-of-noids/internal/mcpaccess"
	"github.com/gongahkia/bag-of-noids/internal/tools"
	"strings"
	"testing"
	"time"
)

func TestMCPServicePersistsExplicitAlwaysChoiceAndPollsWithoutAnotherReview(t *testing.T) {
	state := t.TempDir()
	app := &mcpAppFixture{session: &mcpSessionFixture{}}
	model := &scriptedModel{turns: []agent.Turn{
		{ToolCalls: []agent.ToolCall{{ID: "first", Name: "bag_of_noids_mcp", Arguments: mcpArgs("list_bookings")}}},
		{ToolCalls: []agent.ToolCall{{ID: "poll", Name: "bag_of_noids_mcp", Arguments: mcpArgs("wait_operation")}}},
		{Text: "Read complete."},
	}}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	service := Service{Executor: Executor{App: app, Model: model, StateDir: state}}
	operation := service.Start(ctx, Request{RunID: "mcp-permission", ForegroundApp: true, SourcePath: t.TempDir(), Objective: "Read and await live result", Mode: action.Inspect, Contract: artifact.InspectionContract(), DisableDelegation: true, MaxSteps: 5})
	defer operation.Cancel()
	go func() {
		for range operation.Events {
		}
	}()
	select {
	case interaction := <-operation.Interactions:
		if interaction.Kind != "mcp_call" {
			t.Fatal("untyped MCP review", interaction.Kind)
		}
		if e := operation.RespondPermission(interaction.ID, "full"); e == nil {
			t.Fatal("accepted unrelated permission")
		}
		if e := operation.RespondPermission(interaction.ID, "always"); e != nil {
			t.Fatal(e)
		}
	case <-ctx.Done():
		t.Fatal("MCP review did not arrive")
	}
	select {
	case result := <-operation.Done:
		if result.Err != nil {
			t.Fatal(result.Err)
		}
	case interaction, ok := <-operation.Interactions:
		if ok {
			t.Fatal("saved MCP grant asked again for polling", interaction)
		}
		result := <-operation.Done
		if result.Err != nil {
			t.Fatal(result.Err)
		}
	case <-ctx.Done():
		t.Fatal("MCP task did not finish")
	}
	records, e := ReadInteractionRecords(state, "mcp-permission")
	if e != nil || len(records) != 1 || records[0].PermissionChoice != "always" {
		t.Fatal("explicit decision not retained", records, e)
	}
	data, _ := json.Marshal(records[0])
	if !strings.Contains(string(data), "sagasu") {
		t.Fatal("review lost scope")
	}
}

func TestMCPAlwaysAllowsReadsAndJournaledActionsButKeepsModeAndRevocation(t *testing.T) {
	state := t.TempDir()
	session := &mcpSessionFixture{}
	app := &mcpAppFixture{session: session}
	reviews := 0
	attempt := &mcpAttempt{}
	request := Request{StateDir: state, ForegroundApp: true, Mode: action.Act, Contract: artifact.Contract{ExternalActions: action.Approve}, ApproveMCPCall: func(context.Context, mcpaccess.Review) (string, error) { reviews++; return "always", nil }}
	policy := tools.ConnectorPolicy{BeginAction: func(action.Proposal) (tools.ActionAttempt, error) { return attempt, nil }}
	tool := newChatMCP(app, request, policy)
	if _, e := tool.Execute(context.Background(), mcpArgs("list_bookings")); e != nil {
		t.Fatal(e)
	}
	tool.Close()
	tool = newChatMCP(app, request, policy)
	defer tool.Close()
	if _, e := tool.Execute(context.Background(), mcpArgs("wait_operation")); e != nil {
		t.Fatal(e)
	}
	if _, e := tool.Execute(context.Background(), mcpArgs("book_room")); e != nil {
		t.Fatal(e)
	}
	if reviews != 1 || len(session.calls) != 3 || len(attempt.records) != 1 || attempt.records[0].Status != action.Executed {
		t.Fatal("always approval not reused or action not journaled", reviews, session.calls, attempt.records)
	}
	tool.request.Mode = action.Inspect
	if _, e := tool.Execute(context.Background(), mcpArgs("book_room")); e == nil {
		t.Fatal("grant bypassed inspect mode")
	}
	if len(session.calls) != 3 {
		t.Fatal("inspect dispatched a write")
	}
	store, _ := mcpaccess.Open(state)
	p, _ := store.Get()
	if e := store.Revoke(p.Revision, p.Grants[0]); e != nil {
		t.Fatal(e)
	}
	tool.request.ApproveMCPCall = func(context.Context, mcpaccess.Review) (string, error) { reviews++; return "deny", nil }
	out, e := tool.Execute(context.Background(), mcpArgs("wait_operation"))
	if e != nil || !strings.Contains(out.Content, "declined") || len(session.calls) != 3 || reviews != 2 {
		t.Fatal("revocation did not prompt and deny", out, e)
	}
}
