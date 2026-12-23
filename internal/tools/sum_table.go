package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/gongahkia/bag-of-noids/internal/agent"
)

// SumTable totals one column against exact filters in the full selected table.
type SumTable struct{ InspectTable }

func (SumTable) Definition() agent.ToolDefinition {
	return agent.ToolDefinition{Name: "sum_table", Description: "Sum a numeric CSV or XLSX column exactly across all rows. Set path to the selected input reference, column to its header, and where to exact header/value matches. All filters must match. Returns total and matching row numbers.", Parameters: schema(`{"type":"object","additionalProperties":false,"required":["path","column"],"properties":{"path":{"type":"string"},"sheet":{"type":"string"},"column":{"type":"string"},"where":{"type":"object","maxProperties":16,"additionalProperties":{"type":"string"}}}}`)}
}

func (t SumTable) Execute(ctx context.Context, raw json.RawMessage) (agent.ToolResult, error) {
	var input struct {
		TableSource
		Column string            `json:"column"`
		Where  map[string]string `json:"where"`
	}
	if err := decodeArguments(raw, &input); err != nil {
		return agent.ToolResult{}, fmt.Errorf("%w: %v", agent.ErrInvalidToolArguments, err)
	}
	if input.Column == "" || len(input.Where) > 16 {
		return agent.ToolResult{}, fmt.Errorf("%w: choose a numeric column and up to 16 filters", agent.ErrInvalidToolArguments)
	}
	table, err := t.read(input.TableSource)
	if err != nil {
		return agent.ToolResult{}, err
	}
	column := slices.Index(table.Rows[0], input.Column)
	if column < 0 {
		return agent.ToolResult{}, fmt.Errorf("%w: column %q is missing; available headers are %q", agent.ErrInvalidToolArguments, input.Column, table.Rows[0])
	}
	filters := make(map[int]string, len(input.Where))
	for name, value := range input.Where {
		index := slices.Index(table.Rows[0], name)
		if index < 0 {
			return agent.ToolResult{}, fmt.Errorf("%w: filter column %q is missing; available headers are %q", agent.ErrInvalidToolArguments, name, table.Rows[0])
		}
		filters[index] = value
	}
	type match struct {
		Row   int    `json:"row"`
		Value string `json:"value"`
	}
	const previewLimit = 64
	matches := make([]match, 0, previewLimit)
	values := make([]string, 0)
nextRow:
	for index, row := range table.Rows[1:] {
		if err := ctx.Err(); err != nil {
			return agent.ToolResult{}, err
		}
		for field, value := range filters {
			if row[field] != value {
				continue nextRow
			}
		}
		value := strings.TrimSpace(row[column])
		if !validDecimalOperand(value) {
			return agent.ToolResult{}, fmt.Errorf("row %d of column %q is not a signed decimal", index+2, input.Column)
		}
		values = append(values, value)
		if len(matches) < previewLimit {
			matches = append(matches, match{Row: index + 2, Value: value})
		}
	}
	total, err := exactDecimalTotal(values)
	if err != nil {
		return agent.ToolResult{}, err
	}
	content, err := success(map[string]any{
		"source": table.Source, "sha256": table.SHA256, "column": input.Column, "where": input.Where,
		"total": total, "rows_checked": len(table.Rows) - 1, "matched_rows": len(values), "matches": matches,
		"matches_truncated": len(values) > len(matches),
	})
	return agent.ToolResult{Content: content}, err
}
