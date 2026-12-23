package workrun

import (
	"context"

	"github.com/gongahkia/bag-of-noids/internal/agent"
)

const retainedContextPrefix = "Bag of Noids compacted context from earlier turns:\n"

// compactRetainedContext keeps Work conversation history bounded before the
// next Work transaction. It lives with Work because its result becomes part of
// a Work revision; it is not a dependency on the legacy run/session runtime.
func compactRetainedContext(ctx context.Context, model agent.Model, messages []agent.Message, onStart func()) ([]agent.Message, string, bool, error) {
	prepared, err := agent.PrepareContext(ctx, model, agent.TurnRequest{Messages: messages}, "", projectFilesystemHistory, onStart)
	return prepared.Retained.Messages, prepared.Summary, prepared.Summary != "", err
}
