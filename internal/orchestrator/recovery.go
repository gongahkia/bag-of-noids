package orchestrator

import (
	"context"
	"errors"

	"github.com/gongahkia/bag-of-noids/internal/agent"
)

type RecoveryAttempt struct {
	Role   string `json:"role"`
	Status string `json:"status"`
}

func (s *Supervisor) validateFallbacks(r StartRequest) error {
	if len(r.Fallbacks) == 0 {
		return nil
	}
	if len(r.Fallbacks) > 2 || r.Continue != "" || r.Baseline != "" || !s.registry[r.Agent].FallbackSafe || s.registry[r.Agent].Profile != nil {
		return errors.New("fallback requires fresh read-only work and at most two alternatives")
	}
	seen := map[string]bool{r.Agent: true}
	for _, name := range r.Fallbacks {
		role, ok := s.registry[name]
		if !ok || !role.FallbackSafe || role.Profile != nil || seen[name] {
			return errors.New("fallback must select distinct host-approved read-only specialists")
		}
		seen[name] = true
	}
	return nil
}

func preExecutionFailure(err error) bool {
	if err == nil || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, agent.ErrBudget) || errors.Is(err, agent.ErrPolicy) {
		return false
	}
	d := agent.ProviderDiagnosticFrom(err)
	if d == nil || d.Transport != "cli" {
		return false
	}
	switch d.Phase {
	case "configuration", "checkout preparation", "sandbox preparation":
		return true
	}
	return false
}

func (s *Supervisor) recover(ctx context.Context, e *taskExecution, invocation Invocation, result Result, err error) (Result, error) {
	s.mu.Lock()
	fallbacks := append([]string(nil), e.task.Fallbacks...)
	s.mu.Unlock()
	for _, name := range fallbacks {
		if ctx.Err() != nil {
			return result, ctx.Err()
		}
		if !preExecutionFailure(err) {
			break
		}
		s.mu.Lock()
		if s.used >= s.options.MaxDelegations || e.task.Native != nil || e.task.SessionID != "" {
			s.mu.Unlock()
			break
		}
		s.used++
		role := s.registry[name]
		e.steering, e.controls = nil, nil
		e.task.Steerable = false
		attempts := append([]RecoveryAttempt(nil), e.task.RecoveryAttempts...)
		if len(attempts) == 0 {
			attempts = append(attempts, RecoveryAttempt{Role: e.task.Role, Status: "failed"})
		}
		e.task.RecoveryAttempts = append(attempts, RecoveryAttempt{Role: name, Status: "running"})
		persistErr := s.persist(e.task)
		task := e.task
		s.mu.Unlock()
		if persistErr != nil {
			return result, persistErr
		}
		s.emit(task)
		// a provider switch starts a fresh session and cannot inherit control messages.
		invocation.SessionID, invocation.OnState, invocation.Controls, invocation.Steering = "", nil, nil, nil
		result, err = role.Run(ctx, invocation)
		result.SessionID = ""
		s.mu.Lock()
		status := "completed"
		if err != nil {
			status = "failed"
		}
		e.task.RecoveryAttempts = append([]RecoveryAttempt(nil), e.task.RecoveryAttempts...)
		e.task.RecoveryAttempts[len(e.task.RecoveryAttempts)-1].Status = status
		persistErr = s.persist(e.task)
		s.mu.Unlock()
		if persistErr != nil {
			return result, persistErr
		}
	}
	return result, err
}
