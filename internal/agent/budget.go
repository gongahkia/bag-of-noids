package agent

import (
	"context"
	"errors"
	"fmt"
	"sync"
)

type Usage struct {
	UnknownRequests int      `json:"unknown_requests"`
	ModelRequests   int      `json:"model_requests"`
	InputTokens     int64    `json:"input_tokens"`
	OutputTokens    int64    `json:"output_tokens"`
	Reported        bool     `json:"reported"`
	Estimated       bool     `json:"estimated"`
	KnownCost       *float64 `json:"known_cost,omitempty"`
}
type Limits struct {
	ModelRequests int   `json:"model_requests"`
	Tokens        int64 `json:"tokens"`
	WallSeconds   int   `json:"wall_seconds"`
}
type Budget struct {
	Parent *Budget
	mu     sync.Mutex
	Limits Limits
	usage  Usage
}

var ErrBudget = errors.New("aggregate model budget exhausted")

// RestrictRemaining narrows future reservations without resetting usage or
// increasing the enclosing task/parent budget. In-flight calls stay accounted.
func (b *Budget) RestrictRemaining(requests int, tokens int64) error {
	if requests < 1 || requests > 128 || tokens < 1000 || tokens > 1000000 {
		return errors.New("invalid routine budget")
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	used := b.usage.InputTokens + b.usage.OutputTokens
	if used < 0 || used > int64(^uint64(0)>>1)-tokens {
		return ErrBudget
	}
	b.Limits.ModelRequests = min(b.Limits.ModelRequests, b.usage.ModelRequests+requests)
	cap := used + tokens
	if b.Limits.Tokens == 0 || cap < b.Limits.Tokens {
		b.Limits.Tokens = cap
	}
	return nil
}

func (b *Budget) reserve() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.usage.ModelRequests >= b.Limits.ModelRequests || (b.Limits.Tokens > 0 && b.usage.InputTokens+b.usage.OutputTokens >= b.Limits.Tokens) {
		return ErrBudget
	}
	if b.Parent != nil {
		if err := b.Parent.reserve(); err != nil {
			return err
		}
	}
	b.usage.ModelRequests++
	b.usage.UnknownRequests++
	return nil
}
func (b *Budget) release() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.usage.ModelRequests--
	b.usage.UnknownRequests--
	if b.Parent != nil {
		b.Parent.release()
	}
}

func (b *Budget) record(usage Usage) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if usage.Reported || usage.Estimated {
		b.usage.UnknownRequests--
	}
	b.usage.InputTokens += usage.InputTokens
	b.usage.OutputTokens += usage.OutputTokens
	b.usage.Reported = b.usage.Reported || usage.Reported
	b.usage.Estimated = b.usage.Estimated || usage.Estimated
	if b.Parent != nil {
		b.Parent.record(usage)
	}
}
func (b *Budget) Usage() Usage { b.mu.Lock(); defer b.mu.Unlock(); return b.usage }

func (b *Budget) CurrentLimits() Limits { b.mu.Lock(); defer b.mu.Unlock(); return b.Limits }

// A shared budget can run out well before the runner's step limit. This
// advisory estimate neither reserves another call nor changes its authority.
func budgetNotice(model Model) string {
	m, ok := model.(*budgetModel)
	if !ok {
		return ""
	}
	remaining := 5
	tokenPressure := false
	for b := m.budget; b != nil; b = b.Parent {
		limits, used := b.CurrentLimits(), b.Usage()
		remaining = min(remaining, limits.ModelRequests-used.ModelRequests)
		known := used.ModelRequests - used.UnknownRequests
		if known > 0 && limits.Tokens > 0 {
			spent := used.InputTokens + used.OutputTokens
			if (limits.Tokens-spent)/3 <= spent/int64(known) {
				tokenPressure = true
			}
		}
	}
	if remaining <= 0 || remaining > 4 && !tokenPressure {
		return ""
	}
	var notice string
	if remaining == 1 {
		notice = "This is the last available model request."
	} else if remaining <= 4 {
		notice = fmt.Sprintf("At most %d model requests remain including this one.", remaining)
	}
	if tokenPressure {
		if notice != "" {
			notice += " "
		}
		notice += "Recent usage suggests the token allowance may run out soon."
	}
	return "\n" + notice + " Group independent reads where possible. Leave room to report verified results. Keep required checks and approvals. Describe any unfinished work honestly."
}

type budgetModel struct {
	model  Model
	budget *Budget
}

func WithBudget(model Model, budget *Budget) Model {
	if budget == nil {
		return model
	}
	return &budgetModel{model, budget}
}
func (m *budgetModel) Complete(ctx context.Context, request TurnRequest) (Turn, error) {
	if err := ctx.Err(); err != nil {
		return Turn{}, err
	}
	if err := m.budget.reserve(); err != nil {
		return Turn{}, err
	}
	turn, err := m.model.Complete(ctx, request)
	if errors.Is(err, ErrBudget) {
		m.budget.release()
	} else {
		m.budget.record(turn.Usage)
	}
	return turn, err
}
func (m *budgetModel) CompleteStream(ctx context.Context, request TurnRequest, delta func(string)) (Turn, error) {
	if model, ok := m.model.(StreamingModel); ok {
		if err := ctx.Err(); err != nil {
			return Turn{}, err
		}
		if err := m.budget.reserve(); err != nil {
			return Turn{}, err
		}
		turn, err := model.CompleteStream(ctx, request, delta)
		if errors.Is(err, ErrBudget) {
			m.budget.release()
		} else {
			m.budget.record(turn.Usage)
		}
		return turn, err
	}
	return m.Complete(ctx, request)
}
func (m *budgetModel) SupportsVisualInput() bool {
	if model, ok := m.model.(VisualInputModel); ok {
		return model.SupportsVisualInput()
	}
	return true
}

func (m *budgetModel) ComputerUse() (ComputerUse, bool) {
	if model, ok := m.model.(ComputerUseModel); ok {
		return model.ComputerUse()
	}
	return ComputerUse{}, false
}

func (m *budgetModel) ContextPolicy() ContextPolicy { return ContextFor(m.model) }
