package workrun

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gongahkia/bag-of-noids/internal/action"
	"github.com/gongahkia/bag-of-noids/internal/agent"
	"github.com/gongahkia/bag-of-noids/internal/artifact"
	"github.com/gongahkia/bag-of-noids/internal/fileaccess"
)

func TestInlineFilesystemReviewResumesOriginalTaskAndPersistsOnlyChosenScope(t *testing.T) {
	for _, choice := range []string{"once", "always", "full", "deny"} {
		t.Run(choice, func(t *testing.T) {
			state, source, folder := t.TempDir(), t.TempDir(), t.TempDir()
			path := filepath.Join(folder, "note")
			os.WriteFile(path, []byte("live fixture"), 0600)
			raw, _ := json.Marshal(map[string]string{"operation": "read", "path": path})
			model := &scriptedModel{turns: []agent.Turn{{ToolCalls: []agent.ToolCall{{ID: "live", Name: "filesystem", Arguments: raw}}}, {Text: "Inspected the live fixture."}}}
			if choice == "deny" {
				model.turns = append(model.turns, agent.Turn{Text: "File access was denied; no authorized recovery remains."})
			}
			operation := (Service{Executor: Executor{Model: model, StateDir: state}}).Start(context.Background(), Request{SourcePath: source, Objective: "Read this live file", Mode: action.Inspect, Contract: artifact.InspectionContract(), ForegroundApp: true, DisableDelegation: true, MaxSteps: 4})
			defer operation.Cancel()
			select {
			case review := <-operation.Interactions:
				if review.Kind != "file_access" {
					t.Fatal(review.Kind)
				}
				if operation.RespondPermission(review.ID, "untrusted") == nil {
					t.Fatal("unknown choice accepted")
				}
				if choice == "deny" {
					if err := operation.Respond(review.ID, false); err != nil {
						t.Fatal(err)
					}
				} else {
					if err := operation.RespondPermission(review.ID, choice); err != nil {
						t.Fatal(err)
					}
				}
				if operation.RespondPermission(review.ID, "full") == nil {
					t.Fatal("approval reused")
				}
			case <-time.After(5 * time.Second):
				t.Fatal("no inline permission request")
			}
			select {
			case done := <-operation.Done:
				if done.Err != nil {
					t.Fatal(done.Err)
				}
			case <-time.After(10 * time.Second):
				t.Fatal("original task did not resume")
			}
			content := model.requests[1].Messages[len(model.requests[1].Messages)-1].Content
			if choice != "deny" && !strings.Contains(content, "live fixture") {
				t.Fatal("original tool did not receive live file", content)
			}
			if choice == "deny" && strings.Contains(content, "live fixture") {
				t.Fatal("denied file content leaked")
			}
			store, _ := fileaccess.Open(state)
			policy, _ := store.Get()
			if policy.Full != (choice == "full") || len(policy.Grants) != map[string]int{"always": 1}[choice] {
				t.Fatal(policy)
			}
		})
	}
}

func TestCompactWorkCanEditAndReadBackALiveFile(t *testing.T) {
	folder := t.TempDir()
	filename := filepath.Join(folder, "demo.md")
	if err := os.WriteFile(filename, []byte("# Old heading\n\nKeep this paragraph.\n"), 0600); err != nil {
		t.Fatal(err)
	}
	const updated = "# Demo prep\n\nKeep this paragraph.\n"
	profile := agent.ContextPolicy{Window: 32768, OutputReserve: 4096, MaxInput: 26087}
	steps := 0
	backend := agent.WithContextPolicy(guidedDraftModel(func(turn agent.TurnRequest) (agent.Turn, error) {
		steps++
		if !slices.ContainsFunc(turn.Tools, func(tool agent.ToolDefinition) bool { return tool.Name == "filesystem" }) {
			t.Fatal("compact Work omitted the live filesystem tool")
		}
		switch steps {
		case 1:
			return agent.Turn{Text: "I have requested permission."}, nil
		case 2:
			if turn.RequiredTool != "filesystem" || !strings.Contains(turn.Messages[len(turn.Messages)-1].Content, "no live filesystem result was recorded") {
				t.Fatal("Work accepted completion without a filesystem call")
			}
			return dynamicCall("filesystem", map[string]any{"operation": "read", "path": filename}), nil
		case 3:
			return agent.Turn{Text: "I read the file but cannot edit it."}, nil
		case 4:
			if turn.RequiredTool != "filesystem" || !strings.Contains(turn.Messages[len(turn.Messages)-1].Content, "live file edit is still pending") {
				t.Fatal("Work accepted an edit that stopped after reading the file")
			}
			var result struct {
				Result struct{ SHA256 string } `json:"result"`
			}
			var read string
			for _, message := range slices.Backward(turn.Messages) {
				if isLiveFileResult(message) {
					read = message.Content
					break
				}
			}
			if err := json.Unmarshal([]byte(read), &result); err != nil || result.Result.SHA256 == "" {
				t.Fatalf("live read failed: %s", read)
			}
			return dynamicCall("filesystem", map[string]any{"operation": "write", "path": filename, "content": updated, "expected_sha256": "last_read"}), nil
		case 5:
			return dynamicCall("filesystem", map[string]any{"operation": "read", "path": filename}), nil
		default:
			if !strings.Contains(turn.Messages[len(turn.Messages)-1].Content, "Demo prep") {
				t.Fatal("read-back missed the file edit")
			}
			return agent.Turn{Text: "Verified the heading change."}, nil
		}
	}), profile)
	routerCalls := 0
	router := guidedDraftModel(func(turn agent.TurnRequest) (agent.Turn, error) {
		routerCalls++
		if len(turn.Tools) != 0 || turn.Output == nil || turn.Output.Name != "work_worker_route" {
			t.Fatal("the foreground orchestrator received the worker tool surface")
		}
		return agent.Turn{Text: `{"complexity":"simple","model":"fixture/worker"}`}, nil
	})
	var reviews int
	out, err := (Executor{DeferredTools: true, Model: router, StateDir: t.TempDir(),
		WorkerModels: []WorkerModel{{Provider: "fixture/router", Model: router}, {Provider: "fixture/worker", Model: backend}}}).Execute(context.Background(), Request{
		SourcePath: t.TempDir(), ForegroundApp: true, Mode: action.Draft, Contract: artifact.OptionalDraftContract(),
		RequireLiveFileResult: true,
		Objective:             "Change the heading in " + filename + " in place and verify the file.",
		ApproveFilesystem: func(context.Context, fileaccess.Review) (string, error) {
			reviews++
			return "once", nil
		},
	})
	if err != nil || reviews != 2 || out.Result.FinalText != "Verified the heading change." {
		t.Fatalf("edit did not finish after read and write reviews: %v (reviews=%d)", err, reviews)
	}
	if routerCalls != 1 || !slices.ContainsFunc(out.Manifest.Subagents, func(record artifact.SubagentEvidence) bool {
		return record.Agent == "work_worker" && record.Status == "completed"
	}) {
		t.Fatalf("expected one routing turn and a completed worker, got %d calls and %+v", routerCalls, out.Manifest.Subagents)
	}
	data, err := os.ReadFile(filename)
	if err != nil || string(data) != updated {
		t.Fatalf("unexpected saved contents: %q, %v", data, err)
	}
}

func TestLiveFileCompletionReportsActualToolFailure(t *testing.T) {
	var live liveFileEditProgress
	check := live.completion(nil)
	event := agent.Event{Kind: agent.EventToolFinished, ToolCall: &agent.ToolCall{Name: "filesystem"}, ToolResult: `{"ok":false,"error":"write access was declined"}`}
	live.observe(event)
	var rejected agent.CompletionRejected
	if err := check(nil); !errors.As(err, &rejected) || rejected.Reason != "write access was declined" {
		t.Fatalf("expected a terminal write failure, got %v", err)
	}
	event.ToolResult = `{"ok":false,"error":"existing file needs the exact SHA-256 from a fresh read; file was not changed"}`
	live.observe(event)
	var retry agent.ToolResultRequired
	if err := check(nil); !errors.As(err, &retry) || retry.Name != "filesystem" || !strings.Contains(retry.Reason, "last_read") {
		t.Fatalf("expected a fresh version retry, got %v", err)
	}
	event.ToolResult = `{"ok":true,"result":{"operation":"write","sha256":"new"}}`
	live.observe(event)
	event.ToolResult = `{"ok":true,"result":{"operation":"read","sha256":"new"}}`
	live.observe(event)
	if err := check(nil); err != nil {
		t.Fatalf("committed write should count after compaction removes it from the prompt: %v", err)
	}
	var next liveFileEditProgress
	if err := next.completion(nil)(nil); !errors.As(err, &retry) {
		t.Fatalf("a later task cannot reuse the previous write to complete: %v", err)
	}
}

func TestLiveEditCompletesAfterApprovalExceedsExecutionBudget(t *testing.T) {
	folder := t.TempDir()
	filename := filepath.Join(folder, "note.md")
	const before = "# Demo prep\n\nKeep this paragraph.\n"
	const after = "# Demo rehearsal\n\nKeep this paragraph.\n"
	if err := os.WriteFile(filename, []byte(before), 0600); err != nil {
		t.Fatal(err)
	}
	model := &scriptedModel{turns: []agent.Turn{
		dynamicCall("filesystem", map[string]any{"operation": "request_access", "path": folder, "access": "write"}),
		dynamicCall("filesystem", map[string]any{"operation": "write", "path": filename, "content": after, "expected_sha256": fmt.Sprintf("%x", sha256.Sum256([]byte(before)))}),
		dynamicCall("filesystem", map[string]any{"operation": "read", "path": filename}),
		{Text: "Verified the new heading on disk."},
	}}
	ctx, cancel := context.WithTimeout(t.Context(), 12*time.Second)
	defer cancel()
	operation := (Service{Executor: Executor{Model: model, StateDir: t.TempDir()}}).Start(ctx, Request{
		SourcePath: t.TempDir(), ForegroundApp: true, Mode: action.Draft, Contract: artifact.OptionalDraftContract(),
		Objective: "Change the heading in the live file and read it back.", DisableDelegation: true, Limits: agent.Limits{WallSeconds: 2},
	})
	defer operation.Cancel()
	var review Interaction
	select {
	case review = <-operation.Interactions:
		if review.Kind != "file_access" {
			t.Fatalf("expected filesystem approval, got %q", review.Kind)
		}
	case <-ctx.Done():
		t.Fatal("no file review")
	}
	select {
	case result := <-operation.Done:
		t.Fatalf("Work ended during the review: %v", result.Err)
	case <-time.After(2200 * time.Millisecond):
	}
	if data, err := os.ReadFile(filename); err != nil || string(data) != before {
		t.Fatalf("file before approval = %q, %v", data, err)
	}
	if err := operation.RespondPermission(review.ID, "once"); err != nil {
		t.Fatal(err)
	}
	select {
	case result := <-operation.Done:
		if result.Err != nil || result.Outcome.Result.FinalText != "Verified the new heading on disk." {
			t.Fatalf("Work could not finish after approval: %q, %v", result.Outcome.Result.FinalText, result.Err)
		}
	case <-ctx.Done():
		t.Fatal("Work did not finish after approval")
	}
	if data, err := os.ReadFile(filename); err != nil || string(data) != after {
		t.Fatalf("file after approval = %q, %v", data, err)
	}
	last := model.requests[len(model.requests)-1]
	if !strings.Contains(last.Messages[len(last.Messages)-1].Content, "Demo rehearsal") {
		t.Fatal("the final turn did not receive the read-back result")
	}
}

func TestBackgroundWorkHasNoLiveFilesystemTool(t *testing.T) {
	model := &scriptedModel{turns: []agent.Turn{{Text: "Read-only task."}}}
	_, err := (Executor{Model: model, StateDir: t.TempDir()}).Execute(context.Background(), Request{SourcePath: t.TempDir(), Objective: "Inspect", Mode: action.Inspect, Contract: artifact.InspectionContract(), DisableDelegation: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range model.requests[0].Tools {
		if tool.Name == "filesystem" {
			t.Fatal("background task inherited live files")
		}
	}
}
