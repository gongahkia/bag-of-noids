package workrun

import (
	"context"
	"encoding/json"

	"github.com/gongahkia/hot-cross-buns/internal/agent"
	"github.com/gongahkia/hot-cross-buns/internal/workactivity"
)

// todoTool shows the person a live to-do list above the message box. It has
// no effect beyond that: the list reaches the page with the activity trace.
type todoTool struct{}

func (todoTool) Definition() agent.ToolDefinition {
	return agent.ToolDefinition{Name: workactivity.TodoTool,
		Description: "Show the person a live to-do list for this task, above their message box. Send the whole list each time. Use plain words for what they get, not tool names or file paths.",
		Parameters:  json.RawMessage(`{"type":"object","additionalProperties":false,"required":["items"],"properties":{"note":{"type":"string","description":"One short sentence to the person, for example that this will take a minute or two."},"items":{"type":"array","minItems":1,"maxItems":12,"items":{"type":"object","additionalProperties":false,"required":["text","state"],"properties":{"text":{"type":"string","description":"At most 120 characters."},"state":{"type":"string","enum":["pending","running","completed"]}}}}}}`)}
}

func (todoTool) Execute(ctx context.Context, arguments json.RawMessage) (agent.ToolResult, error) {
	if err := ctx.Err(); err != nil {
		return agent.ToolResult{}, err
	}
	if _, err := workactivity.ParseTodo(arguments); err != nil {
		return agent.ToolResult{}, err
	}
	return agent.ToolResult{Content: `{"shown":true}`}, nil
}

// TodoGuidance keeps the list for work big enough to need one, and free: it
// travels beside the step's other calls instead of costing a turn.
const TodoGuidance = `When a request needs three or more distinct pieces of work, call update_todo in your very first turn, in the same turn as your first other tool calls, with 3 to 7 items and a note saying what you're doing and roughly how long it may take. Mark one item running. As pieces finish, send the updated list in the same turn as your next tool calls, never in a turn of its own. Skip the list for quick questions and single lookups. Mark an item completed only once it is really done.`

// OutcomeGuidance is about the reply after work, which people read first.
const OutcomeGuidance = `After doing work, open your reply with what matters most to the person: the answer, the most urgent thing, or what they need to decide, by name and time. Mention a file you made in passing. Don't report on your process: no validation, evidence, tools, staging or what the app declined, unless it changes what they should do.`
