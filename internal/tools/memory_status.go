package tools

import (
	"context"
	"encoding/json"
	"slices"
	"time"

	"github.com/gongahkia/bag-of-noids/internal/agent"
	"github.com/gongahkia/bag-of-noids/internal/memory"
)

type memoryStatus struct{ PersonalKnowledge }

func (memoryStatus) Definition() agent.ToolDefinition {
	return agent.ToolDefinition{Name: "memory_status", Description: "Inspect saved-memory freshness and review needs in this goal plus personal scope. Also returns the local Markdown category directory for explicitly requested file edits; normal filesystem permission still applies. Returns bounded metadata without stale fact text. Use it when a remembered fact is unavailable or the user asks what needs confirmation. Review in Memory; this tool cannot confirm, save, restore forgotten facts, or resolve contradictions. Current messages outrank older recall.", Parameters: json.RawMessage(`{"type":"object","additionalProperties":false,"properties":{}}`)}
}

func (t memoryStatus) Execute(ctx context.Context, raw json.RawMessage) (agent.ToolResult, error) {
	var args struct{}
	if err := decodeArguments(raw, &args); err != nil {
		return agent.ToolResult{}, err
	}
	if err := ctx.Err(); err != nil {
		return agent.ToolResult{}, err
	}
	records, err := t.Memories.List(t.GoalID, true)
	warning := memory.ReadWarning(err)
	if err != nil && warning == "" {
		return agent.ToolResult{}, err
	}
	type item struct {
		ID          string    `json:"id"`
		Subject     string    `json:"subject,omitempty"`
		GoalID      string    `json:"goal_id,omitempty"`
		Status      string    `json:"status"`
		Reason      string    `json:"reason,omitempty"`
		Updated     time.Time `json:"updated"`
		Confirmed   time.Time `json:"last_confirmed"`
		ReviewAfter time.Time `json:"review_after"`
	}
	items := []item{}
	truncated := false
	for _, r := range records {
		if slices.Contains(t.ExcludedIDs, r.ID) {
			continue
		}
		if len(items) == 64 {
			truncated = true
			break
		}
		status, reason := "current", r.RecallIssue
		switch {
		case !r.ExpiresAt.IsZero() && !r.ExpiresAt.After(time.Now()):
			status, reason = "expired", "Explicit expiry reached; review before reuse."
		case r.SourceStatus == "changed" || r.SourceStatus == "unavailable":
			status, reason = "source_needs_review", "Linked source changed or is unavailable."
		case !r.Recallable():
			status = "needs_review"
		}
		items = append(items, item{r.ID, r.Subject, r.GoalID, status, reason, r.UpdatedAt, r.LastConfirmedAt, r.ReviewAfter})
	}
	content, err := success(map[string]any{"items": items, "truncated": truncated, "warning": warning, "markdown_directory": t.Memories.MarkdownDirectory(), "file_editing": "Category Markdown files are local editable views. Read their instructions and request filesystem permission before editing. Edit existing memory/note text between its markers; IDs, scope, approvals, routines and source metadata remain managed by Noids. Refresh Memory or start a new request to import edits.", "authority": "metadata only; unavailable facts are excluded from recall; use Memory for reviewed corrections"})
	return agent.ToolResult{Content: content}, err
}
