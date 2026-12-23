package tools

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/gongahkia/bag-of-noids/internal/agent"
)

// CalculateOverlap exposes the comparison without unrelated sum or shift inputs.
type CalculateOverlap struct{}

func (CalculateOverlap) Definition() agent.ToolDefinition {
	return agent.ToolDefinition{
		Name:        "calculate_overlap",
		Description: "Check a proposed instant or interval against an existing half-open interval. Copy the dates, times and signed offsets supplied by the user. For example, 14:00 UTC-07:00 ends in T14:00:00-07:00. Z means offset +00:00. Ask for missing values.",
		Parameters: json.RawMessage(`{"type":"object","additionalProperties":false,"required":["proposed","reference_start","reference_end"],"properties":{
			"proposed":{"type":"string","description":"The proposed instant as RFC3339. For a proposed interval use two RFC3339 timestamps separated by a slash."},
			"reference_start":{"type":"string","description":"The start of the existing interval as a full RFC3339 timestamp."},
			"reference_end":{"type":"string","description":"The end of the existing interval as a full RFC3339 timestamp."}
		}}`),
	}
}

func (CalculateOverlap) Execute(ctx context.Context, raw json.RawMessage) (agent.ToolResult, error) {
	if err := ctx.Err(); err != nil {
		return agent.ToolResult{}, err
	}
	var input struct {
		Proposed       string `json:"proposed"`
		ReferenceStart string `json:"reference_start"`
		ReferenceEnd   string `json:"reference_end"`
	}
	if err := decodeArguments(raw, &input); err != nil {
		return agent.ToolResult{}, invalidCalculationArguments(err.Error())
	}
	start, end, interval := strings.Cut(input.Proposed, "/")
	if interval && end == "" {
		return agent.ToolResult{}, invalidCalculationArguments("provide the end of the proposed interval or omit the slash for a single instant")
	}
	return overlapTimes(start, end, input.ReferenceStart, input.ReferenceEnd)
}
