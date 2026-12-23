package workrun

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/gongahkia/hot-cross-buns/internal/action"
	"github.com/gongahkia/hot-cross-buns/internal/agent"
	"github.com/gongahkia/hot-cross-buns/internal/artifact"
	"github.com/gongahkia/hot-cross-buns/internal/snapshot"
)

func TestRefreshedSourceListingAfterReopen(t *testing.T) {
	state, source := t.TempDir(), t.TempDir()
	put := func(path, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(source, path), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	put("old.txt", "old")
	put("same.txt", "no change")
	put("news.txt", "Friday")
	request := Request{SourcePath: source, Objective: "Check the notices.", Mode: action.Inspect,
		Contract: artifact.InspectionContract(), MaxSteps: 5}
	first, err := (Service{Executor: Executor{StateDir: state, Model: &scriptedModel{turns: []agent.Turn{
		{ToolCalls: []agent.ToolCall{{ID: "original", Name: "read_file", Arguments: json.RawMessage(`{"path":"source/news.txt"}`)}}},
		{Text: "Friday"},
	}}}}).Execute(t.Context(), request)
	if err != nil {
		t.Fatal(err)
	}

	put("same.txt", "no change")
	put("news.txt", "Monday")
	put("add me.txt", "new")
	put("hidden.txt", "not captured")
	if err := os.Remove(filepath.Join(source, "old.txt")); err != nil {
		t.Fatal(err)
	}
	request.ConversationID = first.ConversationID
	request.RefreshSource = true
	request.SnapshotOptions = snapshot.Options{Excludes: []string{"hidden.txt"}}
	request.Objective = "Recheck the folder."
	model := &scriptedModel{turns: []agent.Turn{
		{ToolCalls: []agent.ToolCall{{ID: "list", Name: "list_files", Arguments: json.RawMessage(`{"path":"source"}`)}}},
		{ToolCalls: []agent.ToolCall{{ID: "verify", Name: "read_file", Arguments: json.RawMessage(`{"path":"source/news.txt"}`)}}},
		{Text: "Monday"},
	}}
	executor := Executor{StateDir: state, DeferredTools: true, Model: agent.WithContextPolicy(model, agent.ContextPolicy{Window: 32768, OutputReserve: 4096})}
	followup, err := (Service{Executor: executor}).Execute(t.Context(), request)
	if err != nil || followup.SnapshotID == first.SnapshotID || len(model.requests) != 3 {
		t.Fatalf("followup: %v, calls=%d", err, len(model.requests))
	}
	system := model.requests[0].System
	if !strings.Contains(system, "1 added, 1 changed, 1 no longer captured") || !strings.Contains(system, "source_changes") ||
		!strings.Contains(system, "saved constraints") || !strings.Contains(system, "unaffected facts") ||
		!strings.Contains(system, "remaining options") || !strings.Contains(system, "missing criterion") {
		t.Error("no comparison to the previous frozen folder")
	}
	for _, private := range []string{"hidden.txt", "add me.txt", "old.txt", source} {
		if strings.Contains(system, private) {
			t.Error("filename or local path in system instructions")
		}
	}
	var previous, current bool
	var listing struct {
		Result struct {
			Files   []string
			Changes map[string]string `json:"source_changes"`
		}
	}
	for _, m := range model.requests[2].Messages {
		if m.Role != agent.RoleTool {
			continue
		}
		switch m.ToolCallID {
		case "list":
			if err := json.Unmarshal([]byte(m.Content), &listing); err != nil {
				t.Fatal(err)
			}
		case "original":
			previous = strings.Contains(m.Content, "Friday")
		case "verify":
			current = strings.Contains(m.Content, "Monday")
		}
	}
	if !previous || !current || !reflect.DeepEqual(listing.Result.Files, []string{"source/add me.txt", "source/news.txt", "source/same.txt"}) ||
		!reflect.DeepEqual(listing.Result.Changes, map[string]string{"source/add me.txt": "added", "source/news.txt": "changed"}) {
		t.Fatalf("historical=%v current=%v listing=%+v", previous, current, listing.Result)
	}

	// A refresh with identical bytes cannot carry over the previous hints.
	again := &scriptedModel{turns: []agent.Turn{
		{ToolCalls: []agent.ToolCall{{ID: "again", Name: "list_files", Arguments: json.RawMessage(`{"path":"."}`)}}},
		{Text: "No changes"},
	}}
	if _, err := (Service{Executor: Executor{StateDir: state, Model: again}}).Execute(t.Context(), request); err != nil {
		t.Fatal(err)
	}
	if len(again.requests) != 2 || !strings.Contains(again.requests[0].System, "no captured file contents changed") {
		t.Fatal("an unchanged capture was not distinguished")
	}
	for _, m := range again.requests[1].Messages {
		if m.Role == agent.RoleTool && m.ToolCallID == "again" && strings.Contains(m.Content, "source_changes") {
			t.Error("stale change marks survived another refresh")
		}
	}
}

func TestSourceRefreshKeepsOldPathsAndChangedFoldersOutOfInstructions(t *testing.T) {
	before := snapshot.Manifest{ID: "old", SourcePath: "first", SHA256: "1", Entries: []snapshot.Entry{{Path: "removed one"}, {Path: "removed two"}}}
	current := snapshot.Manifest{ID: "new", SourcePath: "second", SHA256: "2", Entries: []snapshot.Entry{{Path: "untrusted"}}}
	if hint := describeSourceRefresh(before, current, nil); !strings.Contains(hint, "folder has changed") || strings.Contains(hint, "removed") || strings.Contains(hint, "untrusted") || strings.Contains(hint, "source_changes") {
		t.Errorf("bad cross-folder hint: %q", hint)
	}
	if hint := describeSourceRefresh(before, before, nil); hint != "" {
		t.Errorf("compared snapshot with itself: %q", hint)
	}
	current.SourcePath = before.SourcePath
	current.Entries = nil
	if hint := describeSourceRefresh(before, current, nil); !strings.Contains(hint, "0 added, 0 changed, 2 no longer captured") || strings.Contains(hint, "removed") {
		t.Errorf("missing or overdisclosing removal notice: %q", hint)
	}
}

// A follow-up reads the folder as it is now without being asked to refresh,
// and keeps the same copy when nothing changed.
func TestFollowUpReadsEditedFiles(t *testing.T) {
	state, source := t.TempDir(), t.TempDir()
	path := filepath.Join(source, "news.txt")
	if err := os.WriteFile(path, []byte("Friday"), 0o600); err != nil {
		t.Fatal(err)
	}
	ask := func(conversation string) (Outcome, *scriptedModel) {
		t.Helper()
		model := &scriptedModel{turns: []agent.Turn{
			{ToolCalls: []agent.ToolCall{{ID: "read", Name: "read_file", Arguments: json.RawMessage(`{"path":"source/news.txt"}`)}}},
			{Text: "Done."},
		}}
		outcome, err := (Service{Executor: Executor{StateDir: state, Model: model}}).Execute(t.Context(), Request{SourcePath: source, ConversationID: conversation,
			Objective: "What does the notice say?", Mode: action.Inspect, Contract: artifact.InspectionContract(), MaxSteps: 5})
		if err != nil {
			t.Fatal(err)
		}
		return outcome, model
	}
	first, _ := ask("")
	same, _ := ask(first.ConversationID)
	if same.SnapshotID != first.SnapshotID {
		t.Fatal("an unchanged folder was copied again")
	}
	if err := os.WriteFile(path, []byte("Moved to Monday"), 0o600); err != nil {
		t.Fatal(err)
	}
	edited, model := ask(first.ConversationID)
	if edited.SnapshotID == first.SnapshotID {
		t.Fatal("the follow-up kept the old copy")
	}
	last := model.requests[len(model.requests)-1].Messages
	if !strings.Contains(last[len(last)-1].Content, "Moved to Monday") {
		t.Fatalf("the follow-up read an old file: %s", last[len(last)-1].Content)
	}
	if !strings.Contains(model.requests[0].System, "1 changed") {
		t.Fatal("the model was not told the folder changed")
	}
	// The folder is gone: the last copy still answers, and says it may be old.
	if err := os.RemoveAll(source); err != nil {
		t.Fatal(err)
	}
	gone, model := ask(first.ConversationID)
	if gone.SnapshotID != edited.SnapshotID || !strings.Contains(model.requests[0].System, "may be out of date") {
		t.Fatal("a missing folder was not reported")
	}
}
