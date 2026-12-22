package agent

import (
	"context"
	"strings"
	"time"
)

// ContextUsage describes an admitted request estimate, never billing or memory size.
type ContextUsage struct {
	Policy      ContextPolicy `json:"policy"`
	InputTokens int           `json:"input_tokens"`
	// SystemTokens and ToolTokens are the parts of InputTokens spent on
	// instructions and tool definitions; the rest is the conversation.
	SystemTokens  int       `json:"system_tokens,omitempty"`
	ToolTokens    int       `json:"tool_tokens,omitempty"`
	InputLimit    int       `json:"input_limit"`
	OutputReserve int       `json:"output_reserve"`
	Summarized    bool      `json:"summarized"`
	At            time.Time `json:"at"`
}
type contextReporterKey struct{}

type reasoningReporterKey struct{}

// WithReasoningReporter lets a model report visible reasoning while a turn
// runs. The runner turns each report into an EventReasoningDelta.
func WithReasoningReporter(ctx context.Context, report func(string)) context.Context {
	return context.WithValue(ctx, reasoningReporterKey{}, report)
}

// ReportReasoning sends visible reasoning text to the run's activity, if any.
func ReportReasoning(ctx context.Context, text string) {
	if report, _ := ctx.Value(reasoningReporterKey{}).(func(string)); report != nil && text != "" {
		report(text)
	}
}

func WithContextReporter(ctx context.Context, report func(ContextUsage)) context.Context {
	return context.WithValue(ctx, contextReporterKey{}, report)
}
func reportContext(ctx context.Context, p ContextPolicy, r TurnRequest) {
	report, _ := ctx.Value(contextReporterKey{}).(func(ContextUsage))
	if report == nil {
		return
	}
	limit := p.Window - max(256, p.Window/16) - r.MaxOutputTokens
	if p.MaxInput > 0 {
		limit = min(limit, p.MaxInput)
	}
	base := p.RequestTokens(TurnRequest{})
	system := p.RequestTokens(TurnRequest{System: r.System})
	tools := p.RequestTokens(TurnRequest{Tools: r.Tools, Computer: r.Computer}) - base
	messages := p.RequestTokens(TurnRequest{Messages: r.Messages}) - base
	value := ContextUsage{Policy: p, InputTokens: system + tools + messages, SystemTokens: system, ToolTokens: tools, InputLimit: limit, OutputReserve: r.MaxOutputTokens, At: time.Now().UTC()}
	for _, m := range r.Messages {
		value.Summarized = value.Summarized || strings.HasPrefix(m.Content, compactedContextPrefix)
	}
	report(value)
}
