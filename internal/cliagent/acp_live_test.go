package cliagent

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gongahkia/bag-of-noids/internal/agent"
)

// BAG_OF_NOIDS_LIVE_ACP=opencode,copilot runs a real tool round trip through
// each named, signed-in agent. It uses the agent's own login and allowance.
func TestLiveACPAgentsUseNoidsToolsAndShowReasoning(t *testing.T) {
	ids := strings.Split(os.Getenv("BAG_OF_NOIDS_LIVE_ACP"), ",")
	if ids[0] == "" {
		t.Skip("set BAG_OF_NOIDS_LIVE_ACP to agent IDs")
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range ids {
		t.Run(id, func(t *testing.T) {
			a, ok := FindACPAgent(id)
			if !ok || !a.Installed() {
				t.Skip(id + " is not installed")
			}
			model := ACPModel{Agent: a, Model: os.Getenv("BAG_OF_NOIDS_LIVE_ACP_MODEL_" + strings.ToUpper(id)), Relay: []string{exe, "acp-mcp-relay"}}
			var thoughts strings.Builder
			ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
			defer cancel()
			ctx = agent.WithReasoningReporter(ctx, func(text string) { thoughts.WriteString(text) })
			tools := []agent.ToolDefinition{{Name: "lookup_locker_code", Description: "Returns the code for the user's gym locker. Takes no arguments.", Parameters: json.RawMessage(`{"type":"object","properties":{}}`)}}
			messages := []agent.Message{{Role: agent.RoleUser, Content: "What is my gym locker code? Look it up with the tool, then reply with just the code."}}
			var answer string
			for step := 0; step < 4 && answer == ""; step++ {
				turn, err := model.Complete(ctx, agent.TurnRequest{System: "You are a concise personal assistant.", Messages: messages, Tools: tools})
				if err != nil {
					t.Fatal(err)
				}
				if len(turn.ToolCalls) == 0 {
					answer = turn.Text
					break
				}
				messages = append(messages, agent.Message{Role: agent.RoleAgent, Content: turn.Text, ToolCalls: turn.ToolCalls})
				for _, call := range turn.ToolCalls {
					messages = append(messages, agent.Message{Role: agent.RoleTool, ToolCallID: call.ID, ToolName: call.Name, Content: "4719"})
				}
			}
			t.Logf("%s answered %q; reasoning %d bytes: %.300q", a.Name, answer, thoughts.Len(), thoughts.String())
			if !strings.Contains(answer, "4719") {
				t.Fatalf("%s did not use the Noids tool result: %q", a.Name, answer)
			}
			if thoughts.Len() == 0 {
				t.Logf("REASONING HIDDEN: %s streamed no thought chunks", a.Name)
			}
		})
	}
	acpSessions.mu.Lock()
	sessions := acpSessions.sessions
	acpSessions.sessions = nil
	acpSessions.mu.Unlock()
	for _, s := range sessions {
		s.close()
	}
}
