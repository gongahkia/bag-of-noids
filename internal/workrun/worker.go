package workrun

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/gongahkia/bag-of-noids/internal/names"
	"path/filepath"
	"slices"
	"time"

	"github.com/gongahkia/bag-of-noids/internal/agent"
	"github.com/gongahkia/bag-of-noids/internal/attachment"
	"github.com/gongahkia/bag-of-noids/internal/orchestrator"
)

// WorkerModel is a host-configured candidate. The router only sees its name.
type WorkerModel struct {
	Provider string
	Model    agent.Model
}

func chooseWorkWorker(ctx context.Context, router agent.Model, candidates []WorkerModel, request Request, retained string, originals []attachment.OriginalMetadata) (WorkerModel, error) {
	candidates = slices.DeleteFunc(slices.Clone(candidates), func(worker WorkerModel) bool {
		return !workerCanRun(worker, request, originals)
	})
	if retained != "" {
		at := slices.IndexFunc(candidates, func(worker WorkerModel) bool { return worker.Provider == retained })
		if at < 0 {
			return WorkerModel{}, errors.New("the worker model used by the saved run is unavailable")
		}
		return candidates[at], nil
	}
	if len(candidates) == 0 {
		return WorkerModel{}, errors.New("no configured Work worker can handle the required inputs within its context budget")
	}
	if len(candidates) == 1 {
		return candidates[0], nil
	}
	type capacity struct {
		ID         string `json:"id"`
		InputLimit int    `json:"input_limit"`
	}
	names := make([]string, 0, len(candidates))
	capacities := make([]capacity, 0, len(candidates))
	for _, candidate := range candidates {
		names = append(names, candidate.Provider)
		capacities = append(capacities, capacity{candidate.Provider, agent.ContextFor(candidate.Model).InputLimit()})
	}
	inventory, _ := json.Marshal(capacities)
	models, _ := json.Marshal(names)
	schema := json.RawMessage(`{"type":"object","properties":{"complexity":{"type":"string","enum":["simple","standard","complex"]},"model":{"type":"string","enum":` + string(models) + `}},"required":["complexity","model"],"additionalProperties":false}`)
	type route struct {
		Complexity string
		Model      string
	}
	routeCtx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	decision, err := agent.CompleteStructured(routeCtx, router, agent.TurnRequest{
		System:   fmt.Sprintf("Classify complexity and select a configured worker. Noids has checked the candidates for the required inputs. Prefer a lightweight model for routine work and stronger reasoning or more context for complex work. The host handles permissions and execution. Eligible models and input limits: %s", inventory),
		Messages: []agent.Message{{Role: agent.RoleUser, Content: request.Objective}},
	}, agent.OutputContract{Name: "work_worker_route", Schema: schema, MaxAttempts: 1, MaxBytes: 2048}, func(value route) error {
		if !slices.Contains(names, value.Model) || !slices.Contains([]string{"simple", "standard", "complex"}, value.Complexity) {
			return errors.New("invalid worker selection")
		}
		return nil
	})
	if err != nil {
		if ctx.Err() != nil {
			return WorkerModel{}, ctx.Err()
		}
		return candidates[0], nil
	}
	return candidates[slices.Index(names, decision.Model)], nil
}

func workerCanRun(worker WorkerModel, request Request, originals []attachment.OriginalMetadata) bool {
	if worker.Model == nil {
		return false
	}
	if visual, known := worker.Model.(agent.VisualInputModel); len(request.Images) > 0 && known && !visual.SupportsVisualInput() {
		return false
	}
	policy := agent.ContextFor(worker.Model)
	input := agent.Message{Role: agent.RoleUser, Content: request.Objective, Images: request.Images, Attachments: request.Attachments}
	// Selected originals can be loaded on demand on compact profiles.
	if len(originals) > 0 {
		onDemandInputs(&input, originals, policy, worker.Model)
	}
	// The final budget check includes the actual system and discovered schemas.
	// This admission check rejects models that cannot fit the irreducible input.
	return policy.RequestTokens(agent.TurnRequest{System: request.System, Messages: []agent.Message{input}}) <= policy.InputLimit()
}

func runWorkWorker(ctx context.Context, request Request, policy string, now func() time.Time, onEvent agent.EventSink,
	run func(context.Context) (agent.Result, error), onRecord func(orchestrator.Record)) (agent.Result, error) {
	var result agent.Result
	var runErr error
	worker := orchestrator.HostedSpecialist("work_worker", "Execute this Work request with the host's tools and approval checks.",
		func(ctx context.Context, _ orchestrator.Invocation) (orchestrator.Result, error) {
			result, runErr = run(ctx)
			return orchestrator.Result{Summary: result.FinalText, Steps: result.Steps}, runErr
		})
	worker.Configuration = orchestrator.RoleConfiguration{Version: 1, Provider: request.workerProvider, MaxSteps: request.MaxSteps}
	supervisor, err := orchestrator.NewSupervisor(ctx, []orchestrator.Specialist{worker}, orchestrator.Options{
		StatePath: filepath.Join(request.StateDir, names.Data(request.StateDir), "tasks", request.RunID, "worker"),
		ParentRun: request.RunID + "-worker", Source: request.SourcePath, PolicySHA256: policy, Limits: request.Limits,
		Now: now, OnEvent: onEvent, MaxParallel: 1,
		OnRecord: func(record orchestrator.Record) {
			record.ID = "worker-" + record.ID
			onRecord(record)
		},
	})
	if err != nil {
		return agent.Result{}, err
	}
	defer supervisor.Close()
	task, err := supervisor.Start(orchestrator.StartRequest{Agent: worker.Name, Task: "Execute the current authorized Work request."})
	if err != nil {
		return agent.Result{}, err
	}
	finished, err := supervisor.Await(ctx, task.ID)
	if err != nil {
		return agent.Result{}, err
	}
	if finished.Status != "completed" && runErr == nil {
		runErr = errors.New("the Work worker stopped before returning a result")
		if finished.Error != "" {
			runErr = fmt.Errorf("%w: %s", runErr, finished.Error)
		}
	}
	return result, runErr
}
