package orchestrator

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/gongahkia/bag-of-noids/internal/agent"
)

func TestRecoveryUsesOrderedAlternativesWithoutManagerTurn(t *testing.T) {
	calls := []string{}
	role := func(name string, fail bool) Specialist {
		r := HostedSpecialist(name, "Read-only fixture", func(_ context.Context, i Invocation) (Result, error) {
			calls = append(calls, name)
			if fail {
				return Result{}, agent.ProviderRequestError{Diagnostic: agent.ProviderDiagnostic{Transport: "cli", Phase: "configuration"}, Cause: errors.New("fixture missing credential")}
			}
			if i.SessionID != "" || i.OnState != nil {
				t.Error("fallback inherited a native session")
			}
			return Result{Summary: "Verified fixture evidence", SessionID: "fallback-native"}, nil
		})
		r.FallbackSafe = true
		return r
	}
	roles := []Specialist{role("primary", true), role("secondary", true), role("third", false)}
	options := Options{StatePath: t.TempDir(), ParentRun: "recovery", MaxParallel: 1, MaxDelegations: 3}
	options.ApproveFallback = func(_ context.Context, plan StartRequest) (bool, error) {
		if plan.Agent != "primary" || plan.Task != "Inspect source" || !reflect.DeepEqual(plan.Fallbacks, []string{"secondary", "third"}) || len(calls) != 0 {
			t.Fatal("review must bind the exact plan before work starts", plan, calls)
		}
		plan.Fallbacks[0] = "modified review copy"
		return true, nil
	}
	s, err := NewSupervisor(context.Background(), roles, options)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	task, err := s.Start(StartRequest{Agent: "primary", Task: "Inspect source", Fallbacks: []string{"secondary", "third"}})
	if err != nil {
		t.Fatal(err)
	}
	task, err = s.Await(context.Background(), task.ID)
	if err != nil || task.Status != "completed" || task.Result.SessionID != "" || len(task.RecoveryAttempts) != 3 || len(calls) != 3 || calls[2] != "third" {
		t.Fatal(task, calls, err)
	}
	if _, err = s.Start(StartRequest{Agent: "primary", Task: "Budget exhausted"}); !errors.Is(err, ErrDelegationBudget) {
		t.Fatal(err)
	}
	s.Close()
	reopened, err := NewSupervisor(context.Background(), roles, options)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	if _, err = reopened.Start(StartRequest{Agent: "primary", Task: "Budget exhausted after reopening"}); !errors.Is(err, ErrDelegationBudget) {
		t.Fatal(err)
	}
}

func TestRecoveryRejectsUnsafePlansAndDoesNotReplayUnknownOutcomes(t *testing.T) {
	for _, cause := range []error{context.Canceled, context.DeadlineExceeded, agent.ErrBudget, agent.ErrPolicy, errors.New("unknown outcome"), agent.ProviderRequestError{Diagnostic: agent.ProviderDiagnostic{Transport: "cli", Phase: "model turn"}}} {
		if preExecutionFailure(cause) {
			t.Fatal("unsafe replay allowed", cause)
		}
	}
	called := 0
	primary := HostedSpecialist("primary", "Read-only", func(context.Context, Invocation) (Result, error) { return Result{}, errors.New("unknown outcome") })
	primary.FallbackSafe = true
	other := HostedSpecialist("other", "Read-only", func(context.Context, Invocation) (Result, error) { called++; return Result{}, nil })
	other.FallbackSafe = true
	unsafe := HostedSpecialist("writer", "Mutating", func(context.Context, Invocation) (Result, error) { called++; return Result{}, nil })
	options := Options{StatePath: t.TempDir(), ParentRun: "unsafe-recovery"}
	options.ApproveFallback = func(context.Context, StartRequest) (bool, error) { return true, nil }
	s, err := NewSupervisor(context.Background(), []Specialist{primary, other, unsafe}, options)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for _, r := range []StartRequest{{Agent: "primary", Task: "x", Fallbacks: []string{"missing"}}, {Agent: "primary", Task: "x", Fallbacks: []string{"writer"}}, {Agent: "primary", Task: "x", Fallbacks: []string{"primary"}}, {Agent: "primary", Task: "x", Continue: "retained", Fallbacks: []string{"other"}}} {
		if _, err = s.Start(r); err == nil {
			t.Fatal("unsafe plan accepted", r)
		}
	}
	task, err := s.Start(StartRequest{Agent: "primary", Task: "x", Fallbacks: []string{"other"}})
	if err != nil {
		t.Fatal(err)
	}
	task, err = s.Await(context.Background(), task.ID)
	if err != nil || task.Status != "failed" || called != 0 {
		t.Fatal(task, called, err)
	}
}

func TestFallbackCannotStartWithoutHostApproval(t *testing.T) {
	for _, review := range []func(context.Context, StartRequest) (bool, error){
		nil, func(context.Context, StartRequest) (bool, error) { return false, nil },
	} {
		role := func(name string) Specialist {
			r := HostedSpecialist(name, "Read-only", func(context.Context, Invocation) (Result, error) {
				t.Error("unapproved plan executed")
				return Result{}, nil
			})
			r.FallbackSafe = true
			return r
		}
		s, err := NewSupervisor(context.Background(), []Specialist{role("first"), role("second")}, Options{
			StatePath: t.TempDir(), ParentRun: "review", ApproveFallback: review,
		})
		if err != nil {
			t.Fatal(err)
		}
		request := StartRequest{Agent: "first", Task: "Inspect", Fallbacks: []string{"second"}}
		if _, err = s.Start(request); err == nil || s.used != 0 {
			t.Error("unapproved plan admitted", err)
		}
		if _, err = s.StartBatch([]StartRequest{request}); err == nil {
			t.Error("batch accepted a fallback plan without review")
		}
		s.Close()
	}
}
