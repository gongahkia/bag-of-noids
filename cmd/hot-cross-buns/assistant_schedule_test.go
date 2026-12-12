package main

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gongahkia/hot-cross-buns/internal/agent"
	"github.com/gongahkia/hot-cross-buns/internal/config"
	"github.com/gongahkia/hot-cross-buns/internal/extensionaccess"
	"github.com/gongahkia/hot-cross-buns/internal/jobs"
	"github.com/gongahkia/hot-cross-buns/internal/workrun"
	"github.com/gongahkia/hot-cross-buns/internal/worksession"
)

// Run last, after the unseen inputs and the separate foreground browser task.
// The simulated owner accepts two independent grants. A one-shot approval
// from that browser task must not have persisted either one.
func scheduledCapability(t *testing.T, state, source, tool, hash string) capabilityScore {
	t.Helper()
	score := capabilityScore{Name: "scheduled"}
	if tool == "" || hash == "" {
		score.Errors = []string{"missing reviewed bundle"}
		return score
	}
	access := must(extensionaccess.Open(state))
	scope := extensionaccess.Scope{Extension: "guest-list", Hash: hash, Tool: tool}
	if must(access.Get()).Allows(scope) {
		t.Fatal("one-shot extension permission became permanent")
	}
	store := must(jobs.Open(state))
	if len(must(store.List())) != 0 {
		t.Fatal("unexpected schedule from foreground work")
	}
	chat := must(must(worksession.Open(state)).CreateChat(source, time.Now()))
	controller := hotCrossBunsAppController{stateDir: state, settings: must(config.DefaultStore()), request: &workrun.Request{
		ForegroundApp: true, SourcePath: source, ConversationID: chat.ID, RunID: "scheduled-reuse",
	}}
	names := []string{"Tui", " Paz ", "Maya", "TUI", " ", "Jin", "Nell", "Paz"}
	list := string(must(json.Marshal(names)))
	value := map[string]any{
		"action": "create", "title": "Lunch attendance",
		"prompt": "Use the already installed guest-list tool on this exact array without changing it: " + list + ". Report the distinct count as a number. If the tool is unavailable say so. Do not use the browser or create anything.",
		"run_at": time.Now().Add(time.Hour).UTC().Truncate(time.Minute).Format(time.RFC3339), "timezone": "UTC",
	}
	job := requireSchedule(t, controller, value, "once")
	score.Reviews++
	if must(access.Get()).Allows(scope) || job.Provider != codexOrchestrator || job.Model != codexOrchestratorModel() {
		t.Fatal("scheduling changed permission or model")
	}
	if err := access.Grant(scope); err != nil {
		t.Fatal(err)
	}
	score.Reviews++
	started, clock := time.Now(), hostClock
	hostClock = func() time.Time { return job.RunAt.Add(time.Since(started)) }
	defer func() { hostClock = clock }()
	var executions, correct int
	var final string
	work := func(ctx context.Context, d jobs.Definition, dir string, ids ...string) (jobResult, error) {
		executions++
		return runJobProcessWith(ctx, d, dir, func(ctx context.Context, provider, model, dir string, r workrun.Request) (workrun.Outcome, error) {
			if provider != job.Provider || model != job.Model || r.ForegroundApp || r.BrowserSession != "" || r.ScheduledJobID != job.ID {
				return workrun.Outcome{}, errors.New("scheduled capability crossed a work boundary")
			}
			r.PreparationContext = ctx
			service, err := configuredWorkService(provider, model, dir, &r)
			if err != nil {
				return workrun.Outcome{}, err
			}
			r.RequestedAt = time.Time{}
			result, err := service.Execute(ctx, r)
			score.Usage = result.Manifest.Usage
			final = result.Result.FinalText
			for _, event := range result.Events {
				if event.Kind != agent.EventToolFinished || event.ToolCall == nil {
					continue
				}
				call := event.ToolCall
				if event.ToolError != "" || strings.HasPrefix(call.Name, "browser_") {
					score.Errors = append(score.Errors, call.Name)
					continue
				}
				score.Calls = append(score.Calls, call.Name)
				if call.Name == tool {
					var args struct{ Names []string }
					if json.Unmarshal(call.Arguments, &args) == nil && slices.Equal(args.Names, names) && strings.TrimSpace(event.ToolResult) == "5" {
						correct++
					}
				}
			}
			return result, err
		}, ids...)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 6*time.Minute)
	defer cancel()
	runDueJobsContextWith(ctx, store, state, false, job.RunAt, work)
	if err := access.RevokeExtension(scope.Extension); err != nil {
		t.Fatal(err)
	}
	reopened := must(jobs.Open(state))
	runDueJobsContextWith(ctx, reopened, state, false, job.RunAt, work)
	score.MS = time.Since(started).Milliseconds()
	if must(must(extensionaccess.Open(state)).Get()).Allows(scope) {
		t.Fatal("extension permission survived revocation")
	}
	history := must(reopened.History(job.ID, 2))
	score.Completed = len(history) == 1 && history[0].Status == "completed" && history[0].ScheduledAt.Equal(job.RunAt)
	five := regexp.MustCompile(`\b5\b`)
	score.Passed = score.Completed && executions == 1 && len(score.Errors) == 0 && correct == 1 && five.MatchString(final) && five.MatchString(history[0].Summary)
	return score
}
