package workrun

import (
	"context"
	"encoding/json"

	"github.com/gongahkia/bag-of-noids/internal/agent"
	"github.com/gongahkia/bag-of-noids/internal/workactivity"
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
