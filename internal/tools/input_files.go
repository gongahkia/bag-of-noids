package tools

import (
	"context"
	"encoding/json"

	"github.com/gongahkia/bag-of-noids/internal/agent"
	"github.com/gongahkia/bag-of-noids/internal/attachment"
)

// ListInputFiles exposes metadata for explicitly selected originals, never the
// private upload store or raw binary content. References are not file mounts.
type ListInputFiles struct{ Files []attachment.OriginalMetadata }

func (t ListInputFiles) Definition() agent.ToolDefinition {
	return agent.ToolDefinition{Name: "list_input_files", Description: "List selected originals and exact input/... references for extract_document, inspect_table, supported artifact tools or reviewed connector attachments. Does not return original bytes.", Parameters: schema(`{"type":"object","properties":{},"additionalProperties":false}`)}
}

func (t ListInputFiles) Execute(_ context.Context, raw json.RawMessage) (agent.ToolResult, error) {
	if err := decodeArguments(raw, &struct{}{}); err != nil {
		return agent.ToolResult{}, err
	}
	content, err := success(struct {
		Files []attachment.OriginalMetadata `json:"files"`
	}{Files: t.Files})
	return agent.ToolResult{Content: content}, err
}
