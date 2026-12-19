package tools

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/gongahkia/hot-cross-buns/internal/agent"
	"github.com/gongahkia/hot-cross-buns/internal/memory"
	"github.com/gongahkia/hot-cross-buns/internal/worksession"
)

type privacyHistoryModel struct{ calls int }

func (m *privacyHistoryModel) Complete(_ context.Context, r agent.TurnRequest) (agent.Turn, error) {
	m.calls++
	var checks []struct{ ID, User, Assistant, Title, Folder string }
	if err := json.Unmarshal([]byte(r.Messages[0].Content), &checks); err != nil {
		return agent.Turn{}, err
	}
	var verdicts []map[string]string
	for _, check := range checks {
		verdict := "clear"
		if strings.Contains(check.User+check.Assistant+check.Title+check.Folder, "Harbor") {
			verdict = "blocked"
		}
		verdicts = append(verdicts, map[string]string{"id": check.ID, "verdict": verdict})
	}
	data, _ := json.Marshal(map[string]any{"verdicts": verdicts})
	return agent.Turn{Text: string(data)}, nil
}

func TestChatHistoryFiltersUntrackedCopiesAcrossSearchReadAndRestart(t *testing.T) {
	root := t.TempDir()
	sessions, _ := worksession.Open(root)
	old := time.Now().Add(-time.Hour)
	c, err := sessions.Create("Planning", t.TempDir(), "snap-test", old)
	if err != nil {
		t.Fatal(err)
	}
	for _, revision := range []worksession.Revision{
		{ID: "rev-private", Objective: "Planning: my home is Harbor City.", FinalText: "I'll use your Harbor City home for the plan.", CreatedAt: old},
		{ID: "rev-safe", ParentRevisionID: "rev-private", Objective: "Planning: the venue is Birch Hall.", FinalText: "Noted Birch Hall.", CreatedAt: old.Add(time.Minute)},
	} {
		revision.SnapshotID, revision.BundlePath, revision.Status = "snap-test", "/bundle/source", "completed"
		if _, err := sessions.AddRevision(c.ID, revision); err != nil {
			t.Fatal(err)
		}
	}
	before, _ := sessions.LoadRevision(c.ID, "rev-private")
	memories, _ := memory.Open(root)
	r, err := memories.RememberChat(memory.ChatInput{Subject: "profile.city", Kind: "fact", Quote: "I live in Harbor City.", ConversationID: "work-tracked-elsewhere", RunID: "run-tracked"})
	if err != nil {
		t.Fatal(err)
	}
	if err := memories.Forget(r.ID); err != nil {
		t.Fatal(err)
	}
	if blocked, err := memories.HistorySuppressed(c.ID, ""); err != nil || blocked {
		t.Fatal("fixture was already tracked", blocked, err)
	}
	for restart := 0; restart < 2; restart++ {
		model := &privacyHistoryModel{}
		h := ChatHistory{StateDir: root, CurrentConversation: "work-current", Semantics: model}
		for _, request := range []struct {
			tool agent.Tool
			args any
			safe bool
		}{
			{chatSearch{h}, map[string]string{"query": "Planning"}, true},
			{chatSearch{h}, map[string]string{"query": "Planning", "conversation_id": c.ID, "before_revision": "rev-private"}, false},
			{chatRead{h}, map[string]string{"conversation_id": c.ID}, true},
			{chatRead{h}, map[string]string{"conversation_id": c.ID, "before_revision": "rev-private"}, false},
		} {
			raw, _ := json.Marshal(request.args)
			result, err := request.tool.Execute(context.Background(), raw)
			if err != nil || strings.Contains(result.Content, "Harbor") || strings.Contains(result.Content, "rev-private\"") || (request.safe && !strings.Contains(result.Content, "Birch Hall")) || !strings.Contains(result.Content, `"withheld_historical_turns":1`) {
				t.Fatal("untracked copy leaked or unrelated history lost", result.Content, err)
			}
		}
		// After a restart, remembered verdicts for the same text and rules may
		// answer without the model; the output above must still be filtered.
		if restart == 0 && model.calls == 0 {
			t.Fatal("history bypassed semantic screening")
		}
	}
	after, _ := sessions.LoadRevision(c.ID, "rev-private")
	if !reflect.DeepEqual(before, after) {
		t.Fatal("agent filter changed user-visible transcript")
	}
	args, _ := json.Marshal(map[string]string{"conversation_id": c.ID})
	// With no classifier, only verdicts already given for this exact text
	// under these rules may be used; nothing unchecked is returned.
	if result, err := (chatRead{ChatHistory{StateDir: root}}).Execute(context.Background(), args); err == nil && (strings.Contains(result.Content, "Harbor") || !strings.Contains(result.Content, `"withheld_historical_turns":1`)) {
		t.Fatal("offline classifier fell back to raw history", result, err)
	}
}

func TestChatHistoryRechecksNewTurnsWithoutCachingEarlierClearance(t *testing.T) {
	root := t.TempDir()
	sessions, _ := worksession.Open(root)
	c, err := sessions.Create("Planning", t.TempDir(), "snap-test", time.Now().Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sessions.AddRevision(c.ID, worksession.Revision{ID: "rev-clear", SnapshotID: "snap-test", Objective: "The venue is Birch Hall.", BundlePath: "/synthetic/bundle", Status: "completed"}); err != nil {
		t.Fatal(err)
	}
	memories, _ := memory.Open(root)
	r, err := memories.RememberChat(memory.ChatInput{Subject: "profile.city", Kind: "fact", Quote: "I live in Harbor City.", ConversationID: "work-other", RunID: "run-other"})
	if err != nil {
		t.Fatal(err)
	}
	if err := memories.Forget(r.ID); err != nil {
		t.Fatal(err)
	}
	m := &privacyHistoryModel{}
	h := ChatHistory{StateDir: root, Semantics: m}
	raw, _ := json.Marshal(map[string]string{"conversation_id": c.ID})
	result, err := h.Tools()[1].Execute(context.Background(), raw)
	if err != nil || !strings.Contains(result.Content, "Birch Hall") {
		t.Fatal(result.Content, err)
	}
	priorCalls := m.calls
	if _, err := sessions.AddRevision(c.ID, worksession.Revision{ID: "rev-new-copy", ParentRevisionID: "rev-clear", SnapshotID: "snap-test", Objective: "My home is Harbor City.", BundlePath: "/synthetic/bundle", Status: "completed"}); err != nil {
		t.Fatal(err)
	}
	result, err = h.Tools()[1].Execute(context.Background(), raw)
	if err != nil || strings.Contains(result.Content, "Harbor") || !strings.Contains(result.Content, "Birch Hall") || m.calls <= priorCalls || !strings.Contains(result.Content, `"withheld_historical_turns":1`) {
		t.Fatal("old clearance reused for new source", result.Content, m.calls, err)
	}
}

func TestChatHistoryIndexedDialogueScopeAndExactRead(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	store, err := worksession.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	old := now.Add(-time.Hour)
	current, err := store.CreateChat(t.TempDir(), old)
	if err != nil {
		t.Fatal(err)
	}
	other, err := store.CreateChat(t.TempDir(), old)
	if err != nil {
		t.Fatal(err)
	}
	admit := func(chat, id, message string, at time.Time) worksession.DialogueTurn {
		t.Helper()
		turn, err := store.AdmitDialogue(chat, id, message, json.RawMessage(`{}`), at)
		if err != nil {
			t.Fatal(err)
		}
		return turn
	}
	admit(current.ID, "history-nearby-note", "Open the rehearsal checklist.", old)
	match := admit(current.ID, "history-matching-note", "The saffron code is ASTER.", old.Add(time.Minute))
	future := admit(current.ID, "history-newer-note", "The later saffron code is ZINNIA.", now.Add(time.Minute))
	foreign := admit(other.ID, "history-foreign-note", "Another chat's saffron code is TULIP.", old)
	history := ChatHistory{StateDir: root, CurrentConversation: "work-execution", OriginConversation: current.ID, CurrentOnly: true, Before: now}
	run := func(tool agent.Tool, args map[string]any) (string, error) {
		t.Helper()
		raw, _ := json.Marshal(args)
		result, err := tool.Execute(ctx, raw)
		return result.Content, err
	}
	search := history.Tools()[0]
	read := history.Tools()[1]
	result, err := run(search, map[string]any{"query": "saffron", "scope": "current", "kind": "dialogue"})
	if err != nil || !strings.Contains(result, "dialogue:"+match.ID) || !strings.Contains(result, "ASTER") ||
		strings.Contains(result, "ZINNIA") || strings.Contains(result, "TULIP") || strings.Contains(result, "checklist") {
		t.Fatalf("bounded current-chat search: %s, %v", result, err)
	}
	result, err = run(read, map[string]any{"conversation_id": current.ID, "source_id": "dialogue:" + match.ID, "neighbors": 1})
	if err != nil || !strings.Contains(result, "ASTER") || !strings.Contains(result, "checklist") || strings.Contains(result, "ZINNIA") {
		t.Fatalf("exact read with neighbors: %s, %v", result, err)
	}
	for _, denied := range []worksession.DialogueTurn{future, foreign} {
		if result, err := run(read, map[string]any{"conversation_id": denied.ConversationID, "source_id": "dialogue:" + denied.ID}); err == nil || result != "" {
			t.Fatalf("source outside admitted scope: %s, %v", result, err)
		}
	}
	history.CurrentOnly = false
	result, err = run(history.Tools()[0], map[string]any{"query": "saffron"})
	if err != nil || !strings.Contains(result, "TULIP") || !strings.Contains(result, "ASTER") {
		t.Fatalf("permitted cross-chat search: %s, %v", result, err)
	}
}

func TestChatHistoryExactWorkSourceReturnsOnlyRequestedFileReferences(t *testing.T) {
	root := t.TempDir()
	store, err := worksession.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	chat, err := store.CreateChat(t.TempDir(), time.Now().Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	path := chat.SourcePath + "/rehearsal.md"
	hash := strings.Repeat("a", 64)
	for _, revision := range []worksession.Revision{
		{ID: "rev-inactive", Objective: "An abandoned branch"},
		{ID: "rev-kept", Objective: "Rehearsal notes", FinalText: "The notes were updated.", Replay: &worksession.ReplayState{
			Version: 1, LiveFilesTracked: true, LiveFiles: []worksession.LiveFileReference{{Path: path, SHA256: hash}},
			Messages: []agent.Message{{Role: agent.RoleTool, Content: "Private tool payload."}},
		}},
	} {
		revision.SnapshotID, revision.BundlePath, revision.Status = "snap-test", "/bundle", "completed"
		if _, err := store.AddRevision(chat.ID, revision); err != nil {
			t.Fatal(err)
		}
	}
	tool := ChatHistory{StateDir: root, CurrentConversation: chat.ID, CurrentOnly: true, Before: time.Now()}.Tools()[1]
	for _, check := range []struct {
		key   string
		files bool
	}{{"rev-kept", false}, {"rev-kept", true}, {"rev-inactive", true}} {
		raw, _ := json.Marshal(map[string]any{"conversation_id": chat.ID, "source_id": "work:" + check.key, "include_file_refs": check.files})
		result, err := tool.Execute(context.Background(), raw)
		if check.key == "rev-inactive" {
			if err == nil || result.Content != "" {
				t.Fatalf("unselected Work branch was readable: %s", result.Content)
			}
			continue
		}
		if err != nil || strings.Contains(result.Content, path) != check.files ||
			strings.Contains(result.Content, hash) != check.files || strings.Contains(result.Content, "Private tool payload") {
			t.Fatalf("incorrect file reference projection: %s, %v", result.Content, err)
		}
	}
}
