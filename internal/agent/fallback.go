package agent

import (
	"context"
	"errors"
	"net"
	"sync"
	"syscall"
	"time"
)

// EventModelFallback records that a step ran on a backup model because the
// chosen one was unavailable.
const EventModelFallback EventKind = "model_fallback"

// NamedModel is a model with the label shown when Noids switches to it.
type NamedModel struct {
	Label string
	Model Model
}

// FallbackModel runs each step on the chosen model and, when its provider is
// unavailable, on the next backup in the user's order. It never falls back
// after text has streamed, for a cancelled step, or for errors about the
// request itself, which a different model would repeat.
type FallbackModel struct {
	Primary   NamedModel
	Fallbacks []NamedModel
	Now       func() time.Time

	mu        sync.Mutex
	failures  int
	lastFail  time.Time
	coolUntil time.Time
}

// fallbackCooldown keeps an unavailable primary out of the way for a while,
// so each step does not wait on a provider that just refused.
var fallbackCooldown = 10 * time.Minute

// providerUnavailable is implemented by adapter errors that know the
// provider, not the request, is at fault (an exhausted plan, a rejected login).
type providerUnavailable interface{ ProviderUnavailable() bool }

// ProviderOutage classifies a model error. permanent outages (rejected
// login, exhausted plan) switch at once; transient ones (rate limits, server
// errors, network failures) switch on the second failure in a row.
func ProviderOutage(ctx context.Context, err error) (outage, permanent bool) {
	if err == nil || ctx.Err() != nil || errors.Is(err, context.Canceled) {
		return false, false
	}
	var unavailable providerUnavailable
	if errors.As(err, &unavailable) && unavailable.ProviderUnavailable() {
		return true, true
	}
	var status ProviderHTTPError
	if errors.As(err, &status) {
		switch {
		case status.Status == 401 || status.Status == 402 || status.Status == 403:
			return true, true
		case status.Status == 408 || status.Status == 429 || status.Status >= 500:
			return true, false
		}
		return false, false
	}
	var retry RetryAfterError
	var network net.Error
	if errors.As(err, &retry) || errors.Is(err, context.DeadlineExceeded) || errors.As(err, &network) ||
		errors.Is(err, syscall.ECONNREFUSED) || errors.Is(err, syscall.ECONNRESET) {
		return true, false
	}
	return false, false
}

type fallbackReporterKey struct{}

// WithFallbackReporter receives a sentence each time a step switches model.
func WithFallbackReporter(ctx context.Context, report func(string)) context.Context {
	return context.WithValue(ctx, fallbackReporterKey{}, report)
}

func reportFallback(ctx context.Context, text string) {
	if report, _ := ctx.Value(fallbackReporterKey{}).(func(string)); report != nil {
		report(text)
	}
}

func (m *FallbackModel) now() time.Time {
	if m.Now != nil {
		return m.Now()
	}
	return time.Now()
}

// order returns the models to try for one step.
func (m *FallbackModel) order(images bool) []NamedModel {
	m.mu.Lock()
	cooling := m.now().Before(m.coolUntil)
	m.mu.Unlock()
	models := []NamedModel{}
	if !cooling {
		models = append(models, m.Primary)
	}
	for _, backup := range m.Fallbacks {
		if visual, ok := backup.Model.(VisualInputModel); images && ok && !visual.SupportsVisualInput() {
			continue
		}
		models = append(models, backup)
	}
	if cooling {
		// The primary still serves if every backup is unsuitable or fails.
		models = append(models, m.Primary)
	}
	return models
}

// primaryFailed records a primary outage and reports whether to try a backup
// now. A transient failure switches only when it repeats within two minutes.
func (m *FallbackModel) primaryFailed(permanent bool) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.now()
	if now.Sub(m.lastFail) > 2*time.Minute {
		m.failures = 0
	}
	m.failures++
	m.lastFail = now
	if permanent || m.failures >= 2 {
		m.coolUntil = now.Add(fallbackCooldown)
		return true
	}
	return false
}

func (m *FallbackModel) primaryWorked() {
	m.mu.Lock()
	m.failures, m.coolUntil = 0, time.Time{}
	m.mu.Unlock()
}

func hasImages(r TurnRequest) bool {
	for _, message := range r.Messages {
		if len(message.Images) > 0 {
			return true
		}
	}
	return false
}

// withoutProviderState removes adapter-private state from history. Each
// adapter stores its own format there, so a backup must not read the
// primary's, and a backup's turn must not leave state the primary misreads.
func withoutProviderState(r TurnRequest) TurnRequest {
	messages := make([]Message, len(r.Messages))
	for i, message := range r.Messages {
		message.ProviderData = nil
		messages[i] = message
	}
	r.Messages = messages
	return r
}

func (m *FallbackModel) run(ctx context.Context, r TurnRequest, call func(Model, TurnRequest, *bool) (Turn, error)) (Turn, error) {
	if r.Computer != nil {
		// Computer control stays on the chosen model.
		streamed := false
		return call(m.Primary.Model, r, &streamed)
	}
	var firstErr error
	var firstTurn Turn
	var failed string
	for i, candidate := range m.order(hasImages(r)) {
		streamed := false
		primary := candidate.Model == m.Primary.Model
		request := r
		if !primary {
			request = withoutProviderState(r)
		}
		turn, err := call(candidate.Model, request, &streamed)
		if err == nil && !primary {
			turn.ProviderData = nil
		}
		if err == nil {
			if primary {
				m.primaryWorked()
			}
			if failed != "" {
				reportFallback(ctx, "Used "+candidate.Label+" because "+failed+" was unavailable")
			}
			return turn, nil
		}
		if i == 0 {
			firstErr, firstTurn = err, turn
		}
		outage, permanent := ProviderOutage(ctx, err)
		if !outage || streamed {
			return turn, err
		}
		if primary && !m.primaryFailed(permanent) {
			return turn, err
		}
		if failed == "" {
			failed = candidate.Label
		}
	}
	return firstTurn, firstErr
}

func (m *FallbackModel) Complete(ctx context.Context, r TurnRequest) (Turn, error) {
	return m.run(ctx, r, func(model Model, r TurnRequest, _ *bool) (Turn, error) { return model.Complete(ctx, r) })
}

func (m *FallbackModel) CompleteStream(ctx context.Context, r TurnRequest, delta func(string)) (Turn, error) {
	return m.run(ctx, r, func(model Model, r TurnRequest, streamed *bool) (Turn, error) {
		if stream, ok := model.(StreamingModel); ok {
			return stream.CompleteStream(ctx, r, func(text string) {
				if text != "" {
					*streamed = true
				}
				delta(text)
			})
		}
		return model.Complete(ctx, r)
	})
}

// ContextPolicy is the smallest window among the models, so a request sized
// for the chosen model also fits a backup.
func (m *FallbackModel) ContextPolicy() ContextPolicy {
	policy := ContextFor(m.Primary.Model)
	for _, backup := range m.Fallbacks {
		if other := ContextFor(backup.Model); other.InputLimit() < policy.InputLimit() {
			policy = other
		}
	}
	return policy
}

func (m *FallbackModel) SupportsVisualInput() bool {
	if visual, ok := m.Primary.Model.(VisualInputModel); ok {
		return visual.SupportsVisualInput()
	}
	return true
}

// ComputerUse follows the chosen model only; computer control never moves
// to a backup mid-task.
func (m *FallbackModel) ComputerUse() (ComputerUse, bool) {
	if computer, ok := m.Primary.Model.(ComputerUseModel); ok {
		return computer.ComputerUse()
	}
	return ComputerUse{}, false
}
