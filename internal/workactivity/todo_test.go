package workactivity

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/gongahkia/hot-cross-buns/internal/agent"
)

func TestTodoListTravelsWithTheTraceAndIsNotAStep(t *testing.T) {
	trace := New(time.Now())
	send := func(arguments, failure string) {
		call := &agent.ToolCall{ID: "todo", Name: TodoTool, Arguments: json.RawMessage(arguments)}
		trace.Record(agent.Event{Kind: agent.EventToolCalled, ToolCall: call})
		trace.Record(agent.Event{Kind: agent.EventToolFinished, ToolCall: call, ToolError: failure})
	}
	send(`{"note":"About a minute.","items":[{"text":"Read the inbox","state":"running"},{"text":"Draft replies","state":"pending"}]}`, "")
	if trace.Todo == nil || len(trace.Todo.Items) != 2 || trace.Todo.Note != "About a minute." || len(trace.Entries) != 0 {
		t.Fatalf("list not shown on its own: %+v %+v", trace.Todo, trace.Entries)
	}
	copy := trace.Clone()
	// A refused list leaves the last good one in place.
	send(`{"items":[]}`, "a to-do list has 1 to 12 items")
	send(`{"items":[{"text":"Read the inbox","state":"completed"},{"text":"Draft replies","state":"running"}]}`, "")
	if trace.Todo.Items[0].State != "completed" || copy.Todo.Items[0].State != "running" {
		t.Fatal("an update changed the copy already sent to the page")
	}
}

func TestParseTodoRefusesWhatCannotBeShown(t *testing.T) {
	long := strings.Repeat("x", 121)
	for _, raw := range []string{`null`, `{"items":[]}`, `{"items":[{"text":" ","state":"pending"}]}`, `{"items":[{"text":"a","state":"done"}]}`,
		`{"items":[{"text":"a\nb","state":"pending"}]}`, `{"items":[{"text":"` + long + `","state":"pending"}]}`,
		`{"items":[{"text":"a","state":"running"},{"text":"b","state":"running"}]}`} {
		if _, err := ParseTodo(json.RawMessage(raw)); err == nil {
			t.Errorf("accepted %.60s", raw)
		}
	}
}
