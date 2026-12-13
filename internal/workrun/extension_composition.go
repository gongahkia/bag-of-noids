package workrun

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/gongahkia/hot-cross-buns/internal/agent"
	"github.com/gongahkia/hot-cross-buns/internal/extension"
)

// Only the reviewed tools already available to this request can participate.
// Tool results supply data, never a tool name, a permission or another plan.
type extensionComposition map[string]reviewedExtensionTool

type extensionStep struct {
	Tool      string                     `json:"tool"`
	Arguments map[string]json.RawMessage `json:"arguments"`
	Bind      map[string]string          `json:"bind,omitempty"`
}

func (c extensionComposition) Definition() agent.ToolDefinition {
	return agent.ToolDefinition{
		Name:        "compose_extension_tools",
		Description: `Run 2 to 6 linked extension tools in one chain. Start here for a chain. Probing steps separately risks duplicate effects. For a single operation use its individual tool. Each step checks its grant and needs tool and arguments ({} if all bound). After step 1, "bind":{"quantity":"units"} copies the previous output's top-level units field into quantity. Omit bound keys from arguments. Use $text for raw content or $ for parsed JSON. Only the final result is returned. Respect declines. Verify earlier effects before retrying a failed chain.`,
		Parameters:  json.RawMessage(`{"type":"object","properties":{"steps":{"type":"array","minItems":2,"maxItems":6,"items":{"type":"object","properties":{"tool":{"type":"string"},"arguments":{"type":"object"},"bind":{"type":"object","additionalProperties":{"type":"string"}}},"required":["tool","arguments"],"additionalProperties":false}}},"required":["steps"],"additionalProperties":false}`),
	}
}

func (c extensionComposition) Execute(ctx context.Context, arguments json.RawMessage) (agent.ToolResult, error) {
	var plan struct {
		Steps []extensionStep `json:"steps"`
	}
	if _, err := extension.DecodeValue(arguments); err != nil {
		return agent.ToolResult{}, err
	}
	if err := DecodeAppArguments(arguments, &plan); err != nil {
		return agent.ToolResult{}, err
	}
	if len(plan.Steps) < 2 || len(plan.Steps) > 6 {
		return agent.ToolResult{}, errors.New("provide 2 to 6 extension steps")
	}
	// Check the entire static plan before the first possible side effect.
	for i, step := range plan.Steps {
		if _, ok := c[step.Tool]; !ok {
			return agent.ToolResult{}, fmt.Errorf("step %d requires an available installed extension tool", i+1)
		}
		if step.Arguments == nil || (i == 0) != (len(step.Bind) == 0) || len(step.Bind) > 16 {
			return agent.ToolResult{}, fmt.Errorf("step %d needs an arguments object. Bind previous results only after the first step", i+1)
		}
		for key, source := range step.Bind {
			if _, exists := step.Arguments[key]; exists || key == "" || source == "" {
				return agent.ToolResult{}, fmt.Errorf("step %d needs a nonempty binding that does not overwrite an argument", i+1)
			}
		}
		if i == 0 {
			continue
		}
		if validator, ok := c[step.Tool].inner.(interface {
			ValidateBindings(agent.Tool, map[string]json.RawMessage, map[string]string) error
		}); ok {
			previous := c[plan.Steps[i-1].Tool].inner
			if err := validator.ValidateBindings(previous, step.Arguments, step.Bind); err != nil {
				return agent.ToolResult{}, fmt.Errorf("step %d (%s): %w", i+1, step.Tool, err)
			}
		}
	}
	var result agent.ToolResult
	var completed []extensionAttempt
	for i, step := range plan.Steps {
		if err := ctx.Err(); err != nil {
			return agent.ToolResult{}, err
		}
		args, err := step.resolve(result.Content)
		if err == nil {
			tool := c[step.Tool]
			tool.step, tool.steps = i+1, len(plan.Steps)
			tool.completed = &completed
			result, err = tool.Execute(ctx, args)
		}
		if err != nil {
			return agent.ToolResult{}, fmt.Errorf("stopped at step %d (%s) after %d completed steps. Check their effects before retrying: %w", i+1, step.Tool, i, err)
		}
	}
	// A failed later step cannot roll back an earlier network or storage
	// effect. Release earlier calls only after the whole plan succeeds.
	for _, prior := range completed {
		prior.attempts.CompareAndDelete(prior.key, extensionStepCompleted)
	}
	return result, nil
}

func (s extensionStep) resolve(previous string) (json.RawMessage, error) {
	var parsed any
	var decoded bool
	total := 0
	for target, source := range s.Bind {
		var value any = previous
		if source != "$text" {
			if !decoded {
				var err error
				parsed, err = extension.DecodeValue([]byte(previous))
				if err != nil {
					return nil, errors.New("the previous step did not return valid structured data")
				}
				decoded = true
			}
			value = parsed
			if source != "$" {
				obj, _ := parsed.(map[string]any)
				var found bool
				if value, found = obj[source]; !found {
					return nil, fmt.Errorf("the previous result is missing field %q. Bind a top-level field by its bare name", source)
				}
			}
		}
		data, err := json.Marshal(value)
		if err != nil {
			return nil, err
		}
		total += len(data)
		if total > 64*1024 {
			return nil, errors.New("bound data exceeds 64 KiB")
		}
		s.Arguments[target] = data
	}
	return json.Marshal(s.Arguments)
}
