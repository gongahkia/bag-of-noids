package workrun

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/gongahkia/bag-of-noids/internal/agent"
	"github.com/gongahkia/bag-of-noids/internal/fileaccess"
)

func fileHistoryPair(t *testing.T, id, path, op, version, expected string) []agent.Message {
	t.Helper()
	args := map[string]string{"path": path, "operation": op}
	value := fileaccess.Result{Path: path, Operation: op, SHA256: fmt.Sprintf("%x", sha256.Sum256([]byte(version)))}
	if op == "read" {
		value.Text = version
	} else {
		args["expected_sha256"], args["content"] = expected, version
	}
	arguments, err := json.Marshal(args)
	if err != nil {
		t.Fatal(err)
	}
	result, err := json.Marshal(map[string]any{"ok": true, "result": value})
	if err != nil {
		t.Fatal(err)
	}
	return []agent.Message{
		{Role: agent.RoleAgent, ToolCalls: []agent.ToolCall{{Name: "filesystem", ID: id, Arguments: arguments}}},
		{Role: agent.RoleTool, ToolName: "filesystem", ToolCallID: id, Content: string(result)},
	}
}

func TestFilesystemHistoryTrimsBeforeCompactionAndRetainsEvidence(t *testing.T) {
	path := "/work/rehearsal.md"
	padding := strings.Repeat("Reference material with no edits.\n", 140)
	before, after := "Return Draw.\n"+padding, "Return Tie.\n"+padding
	messages := []agent.Message{{Role: agent.RoleUser, Content: "Change Draw to Tie and read it back."}}
	messages = append(messages, fileHistoryPair(t, "read", path, "read", before, "")...)
	messages = append(messages, fileHistoryPair(t, "write", path, "write", after, "last_read")...)
	withoutReadback, removed := projectFilesystemHistory(messages)
	if removed != 1 || string(withoutReadback[3].ToolCalls[0].Arguments) != string(messages[3].ToolCalls[0].Arguments) {
		t.Fatal("the write payload must remain available until readback")
	}
	messages = append(messages, fileHistoryPair(t, "verify", path, "read", after, "")...)
	messages = append(messages, agent.Message{Role: agent.RoleUser, Content: "Now edit that file again."})
	request := agent.TurnRequest{Messages: messages}
	spy := &compactionModel{}
	policy := agent.ContextPolicy{Window: 8192, OutputReserve: 1024}
	model := agent.WithContextPolicy(spy, policy)
	prepared, err := agent.PrepareContext(context.Background(), model, request, messages[7].Content, projectFilesystemHistory, nil)
	if err != nil || len(spy.requests) != 0 || prepared.Trim == nil || prepared.Trim.Entries != 2 {
		t.Fatalf("summary requests=%d trim=%+v err=%v", len(spy.requests), prepared.Trim, err)
	}
	if prepared.Trim.EstimatedInputBefore <= policy.InputLimit() || prepared.Trim.EstimatedInputAfter >= policy.InputLimit() {
		t.Fatalf("expected trimming to avoid compaction: %+v", prepared.Trim)
	}
	prompt := prepared.Prompt.Messages
	if !strings.Contains(prompt[2].Content, "Return Draw.") || !strings.Contains(prompt[2].Content, "Return Tie.") || strings.Contains(prompt[2].Content, "Reference material") {
		t.Fatal("expected a small change span in the older read")
	}
	if prompt[4].Content != messages[4].Content || prompt[6].Content != messages[6].Content || prompt[7].Content != messages[7].Content || strings.Contains(string(prompt[3].ToolCalls[0].Arguments), "Reference material") {
		t.Fatal("expected the committed receipt, current verification and follow-up to remain intact")
	}
	if !strings.Contains(prepared.Retained.Messages[2].Content, "Reference material") || !strings.Contains(string(prepared.Retained.Messages[3].ToolCalls[0].Arguments), "Reference material") {
		t.Fatal("the original before and after text must survive in retained history")
	}
	request.Messages = append([]agent.Message{
		{Role: agent.RoleUser, Content: strings.Repeat("Earlier discussion. ", 260)},
		{Role: agent.RoleAgent, Content: "Earlier reply."},
	}, messages...)
	compacted, err := agent.PrepareContext(context.Background(), model, request, messages[7].Content, projectFilesystemHistory, nil)
	if err != nil || compacted.Summary == "" || len(spy.requests) == 0 {
		t.Fatalf("expected compaction after trimming the longer prompt, got %v", err)
	}
	var foundRead, foundWrite bool
	for _, message := range append(compacted.Retained.ArchivedMessages, compacted.Retained.Messages...) {
		foundRead = foundRead || message.Content == messages[2].Content
		for _, call := range message.ToolCalls {
			foundWrite = foundWrite || call.ID == "write" && string(call.Arguments) == string(messages[3].ToolCalls[0].Arguments)
		}
	}
	if !foundRead || !foundWrite {
		t.Fatal("model-based compaction must preserve the unprojected evidence in replay")
	}
}

func TestFilesystemHistoryPreservesFailuresAndDifferentUnverifiedVersions(t *testing.T) {
	file := "/work/a.md"
	version := strings.Repeat("previous text\n", 100)
	messages := fileHistoryPair(t, "read", file, "read", version, "")
	messages = append(messages, fileHistoryPair(t, "read", file, "read", version, "")...)
	failure := agent.Message{Role: agent.RoleTool, ToolCallID: "write", ToolName: "filesystem", Content: `{"ok":false,"error":"file changed; read again"}`}
	messages = append(messages, agent.Message{Role: agent.RoleAgent, ToolCalls: []agent.ToolCall{{Name: "filesystem", ID: "write", Arguments: json.RawMessage(`{"operation":"write"}`)}}}, failure)
	messages = append(messages, fileHistoryPair(t, "read", file, "read", strings.Repeat("unrelated edit\n", 100), "")...)
	projected, removed := projectFilesystemHistory(messages)
	if removed != 1 || projected[1].Content == messages[1].Content || projected[3].Content != messages[3].Content || projected[5].Content != failure.Content || projected[7].Content != messages[7].Content {
		t.Fatal("only the repeated same-version read should be trimmed")
	}
}

func TestFilesystemHistoryCapsSingleLegacyFullReadBeforeBudgetCheck(t *testing.T) {
	contents := "# First line\n" + strings.Repeat("Large unaffected contents.\n", 4000)
	messages := []agent.Message{{Role: agent.RoleUser, Content: "Edit this file in place."}}
	messages = append(messages, fileHistoryPair(t, "large-read", "/work/large.md", "read", contents, "")...)
	model := agent.WithContextPolicy(&compactionModel{}, agent.ContextPolicy{Window: 8192})
	prepared, err := agent.PrepareContext(t.Context(), model, agent.TurnRequest{Messages: messages}, messages[0].Content, projectFilesystemHistory, nil)
	if err != nil || prepared.Trim == nil || prepared.Summary != "" {
		t.Fatalf("large legacy read blocked the edit: %+v, %v", prepared.Trim, err)
	}
	if !strings.Contains(prepared.Prompt.Messages[2].Content, "opening excerpt") || prepared.Retained.Messages[2].Content != messages[2].Content {
		t.Fatal("bounded replay did not preserve the captured observation")
	}
}
