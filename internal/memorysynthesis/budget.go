package memorysynthesis

import (
	"context"
	"github.com/gongahkia/bag-of-noids/internal/agent"
)

// The shared usage ledger remains authoritative. This additional per-pass
// estimate bounds calls even when a provider omits token-usage reports.
type synthesisBudget struct {
	agent.Model
	calls, remaining int
}

func (m *synthesisBudget) ContextPolicy() agent.ContextPolicy { return agent.ContextFor(m.Model) }
func (m *synthesisBudget) Complete(ctx context.Context, r agent.TurnRequest) (agent.Turn, error) {
	if e := ctx.Err(); e != nil {
		return agent.Turn{}, e
	}
	if r.MaxOutputTokens <= 0 || r.MaxOutputTokens > 2048 {
		r.MaxOutputTokens = 2048
	}
	estimate := m.ContextPolicy().RequestTokens(r) + r.MaxOutputTokens
	if m.calls >= 8 || estimate > m.remaining {
		return agent.Turn{}, agent.ErrBudget
	}
	m.calls++
	m.remaining -= estimate
	return m.Model.Complete(ctx, r)
}
