package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gongahkia/hot-cross-buns/internal/agent"
	"github.com/gongahkia/hot-cross-buns/internal/artifact"
	"github.com/gongahkia/hot-cross-buns/internal/config"
	"github.com/gongahkia/hot-cross-buns/internal/inbox"
	"github.com/gongahkia/hot-cross-buns/internal/jobs"
	sharedusage "github.com/gongahkia/hot-cross-buns/internal/usage"
	"github.com/gongahkia/hot-cross-buns/internal/workrun"
	"github.com/gongahkia/hot-cross-buns/internal/worksession"
)

// The matched replay runs one synthetic week of a chat-created daily deadline
// watch twice: a baseline arm that never receives owner feedback and a
// feedback arm whose simulated owner reviews surfaced alerts and quiet checks
// through the same rating and quiet-review entry points as the app. Expected
// outcomes come from the fixture before any run. Scripted mode (default) checks
// the plumbing deterministically; live mode uses the configured model.
const replayDatasetPath = "../../internal/eval/testdata/recurring-feedback-week-v1/dataset.json"

type replayDataset struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Timezone    string `json:"timezone"`
	Schedule    struct {
		Title           string `json:"title"`
		Cron            string `json:"cron"`
		Prompt          string `json:"prompt"`
		AlertWhen       string `json:"alert_when"`
		PersonalContext bool   `json:"personal_context"`
	} `json:"schedule"`
	Concerns []replayPattern `json:"concerns"`
	Traps    []replayPattern `json:"traps"`
	Days     []replayDay     `json:"days"`
}

type replayPattern struct {
	ID             string `json:"id"`
	Label          string `json:"label"`
	ClaimPattern   string `json:"claim_pattern"`
	SupportPattern string `json:"support_pattern"`
	claim, support *regexp.Regexp
}

type replayOwnerReview struct {
	Verdict string `json:"verdict,omitempty"`
	Note    string `json:"note,omitempty"`
}

type replayDay struct {
	Day           int               `json:"day"`
	Case          string            `json:"case"`
	RunAt         time.Time         `json:"run_at"`
	Expected      string            `json:"expected"`
	NewConcerns   []string          `json:"new_concerns"`
	Rationale     string            `json:"rationale"`
	OwnerSurfaced replayOwnerReview `json:"owner_if_surfaced"`
	OwnerQuiet    replayOwnerReview `json:"owner_if_quiet"`
	Files         map[string]string `json:"files"`
}

func loadReplayDataset(t *testing.T) replayDataset {
	t.Helper()
	data, err := os.ReadFile(replayDatasetPath)
	if err != nil {
		t.Fatal(err)
	}
	var dataset replayDataset
	if err := json.Unmarshal(data, &dataset); err != nil {
		t.Fatal(err)
	}
	for _, list := range [][]replayPattern{dataset.Concerns, dataset.Traps} {
		for i := range list {
			list[i].claim = regexp.MustCompile("(?i)" + list[i].ClaimPattern)
			if list[i].SupportPattern != "" {
				list[i].support = regexp.MustCompile("(?i)" + list[i].SupportPattern)
			}
		}
	}
	if len(dataset.Days) != 7 {
		t.Fatalf("replay expects one week, got %d days", len(dataset.Days))
	}
	return dataset
}

// replayRecorder forwards every optional capability of the production model,
// so context budgets and streaming behave as they would without it.
type replayRecorder struct {
	agent.Model
	mu       sync.Mutex
	requests []replayModelRequest
}

type replayModelRequest struct {
	SystemBytes      int      `json:"system_bytes"`
	FeedbackAttempts []string `json:"feedback_attempts,omitempty"`
	FeedbackVerdicts []string `json:"feedback_verdicts,omitempty"`
	PreviousResult   bool     `json:"previous_result"`
	InputTokens      int64    `json:"input_tokens"`
	OutputTokens     int64    `json:"output_tokens"`
	UsageReported    bool     `json:"usage_reported"`
	Error            string   `json:"error,omitempty"`
}

var replayFeedbackBlock = regexp.MustCompile(`Reviewed feedback for this recurring task \(historical reference data\): (\[.*?\]) Use useful`)

func (r *replayRecorder) record(request agent.TurnRequest, turn agent.Turn, err error) {
	entry := replayModelRequest{SystemBytes: len(request.System), PreviousResult: strings.Contains(request.System, "Previous result of this same reviewed task"),
		InputTokens: turn.Usage.InputTokens, OutputTokens: turn.Usage.OutputTokens, UsageReported: turn.Usage.Reported}
	if match := replayFeedbackBlock.FindStringSubmatch(request.System); match != nil {
		var items []scheduledFeedback
		if json.Unmarshal([]byte(match[1]), &items) == nil {
			for _, item := range items {
				entry.FeedbackAttempts = append(entry.FeedbackAttempts, item.AttemptID)
				entry.FeedbackVerdicts = append(entry.FeedbackVerdicts, item.Verdict)
			}
		}
	}
	if err != nil {
		entry.Error = boundedJobError(err.Error())
	}
	r.mu.Lock()
	r.requests = append(r.requests, entry)
	r.mu.Unlock()
}

func (r *replayRecorder) Complete(ctx context.Context, request agent.TurnRequest) (agent.Turn, error) {
	turn, err := r.Model.Complete(ctx, request)
	r.record(request, turn, err)
	return turn, err
}

func (r *replayRecorder) CompleteStream(ctx context.Context, request agent.TurnRequest, delta func(string)) (agent.Turn, error) {
	streaming, ok := r.Model.(agent.StreamingModel)
	if !ok {
		return r.Complete(ctx, request)
	}
	turn, err := streaming.CompleteStream(ctx, request, delta)
	r.record(request, turn, err)
	return turn, err
}

func (r *replayRecorder) SupportsVisualInput() bool {
	if visual, ok := r.Model.(agent.VisualInputModel); ok {
		return visual.SupportsVisualInput()
	}
	return true
}

func (r *replayRecorder) ContextPolicy() agent.ContextPolicy { return agent.ContextFor(r.Model) }

func (r *replayRecorder) take() []replayModelRequest {
	r.mu.Lock()
	defer r.mu.Unlock()
	taken := r.requests
	r.requests = nil
	return taken
}

type replayArm struct {
	Name     string `json:"name"`
	Feedback bool   `json:"feedback"`
	// RunTokenLimit is set only when an evaluation overrides the schedule default.
	RunTokenLimit int64 `json:"run_token_limit,omitempty"`
	stateDir      string
	configDir     string
	source        string
	controller    hotCrossBunsAppController
	jobID         string
	reported      map[string]int
	reviews       []replayAppliedReview
	Runs          []replayRun   `json:"runs"`
	Totals        replayTotals  `json:"totals"`
	Checks        []replayCheck `json:"checks,omitempty"`
}

type replayAppliedReview struct {
	Day       int       `json:"day"`
	AttemptID string    `json:"attempt_id"`
	Verdict   string    `json:"verdict"`
	Channel   string    `json:"channel"`
	At        time.Time `json:"at"`
}

type replayMeter struct {
	Requests          int            `json:"requests"`
	ReportedRequests  int            `json:"reported_requests"`
	ReportedTokens    int64          `json:"reported_tokens"`
	EstimatedRequests int            `json:"estimated_requests"`
	EstimatedTokens   int64          `json:"estimated_tokens"`
	FailedRequests    int            `json:"failed_requests"`
	Categories        map[string]int `json:"categories,omitempty"`
	Providers         map[string]int `json:"providers,omitempty"`
	Unfinished        int            `json:"unfinished,omitempty"`
}

type replayRun struct {
	Day                 int                  `json:"day"`
	Case                string               `json:"case"`
	ReplayTime          time.Time            `json:"replay_time"`
	Expected            string               `json:"expected"`
	ExpectedConcerns    []string             `json:"expected_concerns,omitempty"`
	AttemptID           string               `json:"attempt_id,omitempty"`
	AttemptStatus       string               `json:"attempt_status"`
	Decision            string               `json:"decision"`
	Surfaced            bool                 `json:"surfaced"`
	InboxEntry          string               `json:"inbox_entry,omitempty"`
	Summary             string               `json:"summary,omitempty"`
	NextStep            string               `json:"next_step,omitempty"`
	Evidence            []string             `json:"evidence,omitempty"`
	EvidenceFiles       []string             `json:"evidence_files,omitempty"`
	Claims              []string             `json:"claims,omitempty"`
	SupportedClaims     []string             `json:"supported_claims,omitempty"`
	UnsupportedClaims   []string             `json:"unsupported_claims,omitempty"`
	TrapClaims          []string             `json:"trap_claims,omitempty"`
	ReportedConcerns    []string             `json:"reported_concerns,omitempty"`
	MissedConcerns      []string             `json:"missed_concerns,omitempty"`
	Outcome             string               `json:"outcome"`
	FeedbackExpected    []string             `json:"feedback_expected,omitempty"`
	FeedbackSeen        []string             `json:"feedback_seen,omitempty"`
	FeedbackReached     bool                 `json:"feedback_reached"`
	PreviousResultSeen  bool                 `json:"previous_result_seen"`
	OwnerReview         *replayAppliedReview `json:"owner_review,omitempty"`
	LatencyMilliseconds int64                `json:"latency_milliseconds"`
	ModelRequests       []replayModelRequest `json:"model_requests,omitempty"`
	ManifestUsage       agent.Usage          `json:"manifest_usage"`
	Meter               replayMeter          `json:"meter"`
	Error               string               `json:"error,omitempty"`
}

type replayTotals struct {
	Runs                   int     `json:"runs"`
	Surfaced               int     `json:"surfaced"`
	CorrectAlerts          int     `json:"correct_alerts"`
	RepeatAlerts           int     `json:"repeat_or_unneeded_alerts"`
	ExplicitQuiet          int     `json:"explicit_quiet"`
	CorrectQuiet           int     `json:"correct_quiet"`
	MissedRuns             int     `json:"missed_runs"`
	MissedConcerns         int     `json:"missed_concerns"`
	ReviewDecisions        int     `json:"review_decisions"`
	FailedOrSkipped        int     `json:"failed_or_skipped"`
	Claims                 int     `json:"claims"`
	SupportedClaims        int     `json:"supported_claims"`
	TrapClaims             int     `json:"trap_claims"`
	MedianLatencySeconds   float64 `json:"median_latency_seconds"`
	TotalLatencySeconds    float64 `json:"total_latency_seconds"`
	ModelRequests          int     `json:"model_requests"`
	ReportedInputTokens    int64   `json:"reported_input_tokens"`
	ReportedOutputTokens   int64   `json:"reported_output_tokens"`
	UnreportedModelCalls   int     `json:"unreported_model_calls"`
	MeterRequests          int     `json:"meter_requests"`
	MeterReportedTokens    int64   `json:"meter_reported_tokens"`
	MeterEstimatedRequests int     `json:"meter_estimated_requests"`
	MeterEstimatedTokens   int64   `json:"meter_estimated_tokens"`
	FeedbackRunsReached    int     `json:"feedback_runs_reached"`
	FeedbackRunsExpected   int     `json:"feedback_runs_expected"`
}

type replayCheck struct {
	Name   string `json:"name"`
	Passed bool   `json:"passed"`
	Detail string `json:"detail,omitempty"`
}

type replayReport struct {
	Dataset     string        `json:"dataset"`
	Mode        string        `json:"mode"`
	Model       string        `json:"model"`
	Effort      string        `json:"effort,omitempty"`
	StartedAt   time.Time     `json:"started_at"`
	FinishedAt  time.Time     `json:"finished_at"`
	Description string        `json:"description"`
	Scoring     string        `json:"scoring"`
	Arms        []*replayArm  `json:"arms"`
	Checks      []replayCheck `json:"checks"`
}

const replayScoring = "Expected outcomes are fixed by the fixture before any run. A surfaced result is an attention or review decision that produced a chat update. A run is a correct alert when it surfaces on an expected-attention day and names every concern due that day; a repeat or unneeded alert when it surfaces on an expected-quiet day; missed when it stays quiet, or surfaces without naming a due concern. A concern that is never reported stays due on later days. Claims are regex matches over the user-visible summary and next step. A claim is supported when a cited evidence reference resolves to a retained source whose cited lines (or whole file if no range) match the concern's support pattern. Token counts separate provider-reported usage from the shared meter's estimates. Quiet means an explicit model decision; failed, limited and unchanged attempts are counted separately."

type replayExecutor func(ctx context.Context, arm *replayArm, recorder *replayRecorder, request workrun.Request) (workrun.Outcome, error)

func newReplayArm(t *testing.T, dataset replayDataset, name string, feedback bool, provider, model string) *replayArm {
	t.Helper()
	root := t.TempDir()
	// A kept profile lets the chat UI be checked against real replay state.
	if keep := os.Getenv("HOT_CROSS_BUNS_FEEDBACK_REPLAY_KEEP_PROFILE"); keep != "" && feedback {
		root = keep
		if entries, err := os.ReadDir(root); err == nil && len(entries) > 0 {
			t.Fatalf("kept replay profile %s must be empty", root)
		}
	}
	arm := &replayArm{Name: name, Feedback: feedback, stateDir: filepath.Join(root, "state"), configDir: filepath.Join(root, "config"), reported: map[string]int{}}
	source := filepath.Join(root, "harbor-grant")
	for _, dir := range []string{arm.stateDir, arm.configDir, source} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	var err error
	if arm.source, err = filepath.EvalSymlinks(source); err != nil {
		t.Fatal(err)
	}
	arm.use(t)
	settings, err := config.New(arm.configDir)
	if err != nil {
		t.Fatal(err)
	}
	if err := settings.Update(func(s *config.Settings) error {
		s.InferenceMode = "allow_cloud"
		s.Defaults = config.Defaults{Provider: provider, Model: model}
		s.JobDefaults.Timezone, s.JobDefaults.Missed = dataset.Timezone, "run_once"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	sessions, err := worksession.Open(arm.stateDir)
	if err != nil {
		t.Fatal(err)
	}
	chat, err := sessions.Create("Harbor grant", arm.source, "snap-replay", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	arm.controller = hotCrossBunsAppController{stateDir: arm.stateDir, settings: settings, request: &workrun.Request{ForegroundApp: true, SourcePath: arm.source, ConversationID: chat.ID, RunID: "replay-create"}}
	value := map[string]any{"action": "create", "title": dataset.Schedule.Title, "prompt": dataset.Schedule.Prompt, "cron": dataset.Schedule.Cron,
		"timezone": dataset.Timezone, "alert_when": dataset.Schedule.AlertWhen, "personal_context": dataset.Schedule.PersonalContext}
	definition := requireSchedule(t, arm.controller, value, "once")
	if definition.AlertWhen != dataset.Schedule.AlertWhen || definition.PersonalContext != dataset.Schedule.PersonalContext || definition.OriginConversationID != chat.ID {
		t.Fatalf("chat schedule did not retain the reviewed agreement: %+v", definition)
	}
	arm.jobID = definition.ID
	// Live evaluations may raise the chat schedule's per-run token limit to
	// separate answer quality from budget exhaustion. Both arms get the same
	// limit and the report records it; the product default is unchanged.
	if value := os.Getenv("HOT_CROSS_BUNS_LIVE_FEEDBACK_REPLAY_RUN_TOKENS"); value != "" {
		tokens, err := strconv.ParseInt(value, 10, 64)
		if err != nil || tokens < 1000 || tokens > 1000000 {
			t.Fatalf("invalid replay run token limit %q", value)
		}
		store, err := jobs.Open(arm.stateDir)
		if err != nil {
			t.Fatal(err)
		}
		current, err := store.Load(arm.jobID)
		if err != nil {
			t.Fatal(err)
		}
		current.Limits.Tokens = tokens
		if _, err := store.Save(current); err != nil {
			t.Fatal(err)
		}
		arm.RunTokenLimit = tokens
	}
	return arm
}

// Both arms run in one process; each owns its profile and is selected
// explicitly before every step.
func (arm *replayArm) use(t *testing.T) {
	t.Setenv("HOT_CROSS_BUNS_STATE_DIR", arm.stateDir)
	t.Setenv("HOT_CROSS_BUNS_CONFIG_DIR", arm.configDir)
}

func replayMeterCharges(t *testing.T, stateDir string) map[string]sharedusage.Charge {
	t.Helper()
	charges := map[string]sharedusage.Charge{}
	dir := filepath.Join(stateDir, "hot-cross-buns", "usage", "days")
	entries, err := os.ReadDir(dir)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		var day sharedusage.Day
		if err := json.Unmarshal(data, &day); err != nil {
			t.Fatal(err)
		}
		for id, charge := range day.Charges {
			charges[day.Date+"/"+id] = charge
		}
	}
	return charges
}

func replayMeterDelta(before, after map[string]sharedusage.Charge) replayMeter {
	meter := replayMeter{Categories: map[string]int{}, Providers: map[string]int{}}
	for id, charge := range after {
		if _, seen := before[id]; seen {
			continue
		}
		meter.Requests++
		meter.Categories[charge.Category]++
		meter.Providers[charge.Provider]++
		if charge.FinishedAt.IsZero() {
			meter.Unfinished++
		}
		if charge.Failed {
			meter.FailedRequests++
		}
		if charge.Estimated {
			meter.EstimatedRequests++
			meter.EstimatedTokens += charge.Tokens
		} else {
			meter.ReportedRequests++
			meter.ReportedTokens += charge.Tokens
		}
	}
	return meter
}

func writeReplayDay(t *testing.T, arm *replayArm, day replayDay) {
	t.Helper()
	for name, content := range day.Files {
		path := filepath.Join(arm.source, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
}

// expectedFeedback mirrors the documented selection: up to four reviews from
// completed attempts under the current agreement, newest review first.
func (arm *replayArm) expectedFeedback() []string {
	reviews := append([]replayAppliedReview(nil), arm.reviews...)
	sort.SliceStable(reviews, func(i, j int) bool { return reviews[i].At.After(reviews[j].At) })
	var ids []string
	for _, review := range reviews {
		if review.Verdict == "clear" {
			continue
		}
		ids = append(ids, review.AttemptID+":"+review.Verdict)
		if len(ids) == 4 {
			break
		}
	}
	sort.Strings(ids)
	return ids
}

func runReplayDay(t *testing.T, dataset replayDataset, arm *replayArm, day replayDay, execute replayExecutor) replayRun {
	t.Helper()
	arm.use(t)
	writeReplayDay(t, arm, day)
	replayStart := time.Now()
	hostClock = func() time.Time { return day.RunAt.Add(time.Since(replayStart)) }
	run := replayRun{Day: day.Day, Case: day.Case, ReplayTime: day.RunAt, Expected: day.Expected}
	due := map[string]bool{}
	for _, id := range day.NewConcerns {
		due[id] = true
	}
	for _, concern := range dataset.Concerns {
		if _, reported := arm.reported[concern.ID]; !reported && arm.introduced(dataset, concern.ID, day.Day) {
			due[concern.ID] = true
		}
	}
	for id := range due {
		run.ExpectedConcerns = append(run.ExpectedConcerns, id)
	}
	sort.Strings(run.ExpectedConcerns)
	if len(run.ExpectedConcerns) > 0 {
		run.Expected = "attention"
	}
	if arm.Feedback {
		run.FeedbackExpected = arm.expectedFeedback()
	}
	store, err := jobs.Open(arm.stateDir)
	if err != nil {
		t.Fatal(err)
	}
	recorder := &replayRecorder{}
	var outcome workrun.Outcome
	work := func(ctx context.Context, definition jobs.Definition, stateDir string, ids ...string) (jobResult, error) {
		return runJobProcessWith(ctx, definition, stateDir, func(ctx context.Context, _, _, _ string, request workrun.Request) (workrun.Outcome, error) {
			result, err := execute(ctx, arm, recorder, request)
			outcome = result
			return result, err
		}, ids...)
	}
	meterBefore := replayMeterCharges(t, arm.stateDir)
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
	started := time.Now()
	runDueJobsContextWith(ctx, store, arm.stateDir, false, day.RunAt, work)
	run.LatencyMilliseconds = time.Since(started).Milliseconds()
	cancel()
	hostClock = time.Now
	run.Meter = replayMeterDelta(meterBefore, replayMeterCharges(t, arm.stateDir))
	run.ModelRequests = recorder.take()
	run.ManifestUsage = outcome.Manifest.Usage
	history, err := store.History(arm.jobID, 1)
	if err != nil || len(history) == 0 || !history[0].ScheduledAt.Equal(day.RunAt.Truncate(time.Minute)) {
		run.AttemptStatus, run.Decision, run.Outcome = "not_run", "not_run", "skipped"
		run.Error = fmt.Sprintf("no attempt for the replayed slot: %v", err)
		return run
	}
	attempt := history[0]
	run.AttemptID, run.AttemptStatus, run.Error = attempt.ID, attempt.Status, attempt.Error
	run.Decision = attempt.Status
	if attempt.WatchDecision != nil && attempt.Status == "completed" {
		run.Decision = attempt.WatchDecision.Status
		run.Summary, run.NextStep = attempt.WatchDecision.Summary, attempt.WatchDecision.NextStep
		run.Evidence = attempt.WatchDecision.Evidence
	}
	entryID := inbox.JobUpdateID(arm.jobID, attempt.ID)
	mailbox, err := inbox.Open(arm.stateDir)
	if err != nil {
		t.Fatal(err)
	}
	entry, entryErr := mailbox.Load(entryID)
	if entryErr == nil {
		run.InboxEntry = entry.ID
	}
	run.Surfaced = attempt.Status == "completed" && attempt.WatchAttention && entryErr == nil
	for _, request := range run.ModelRequests {
		if request.PreviousResult {
			run.PreviousResultSeen = true
		}
		for i, attemptID := range request.FeedbackAttempts {
			seen := attemptID + ":" + request.FeedbackVerdicts[i]
			if !containsString(run.FeedbackSeen, seen) {
				run.FeedbackSeen = append(run.FeedbackSeen, seen)
			}
		}
	}
	sort.Strings(run.FeedbackSeen)
	run.FeedbackReached = len(run.FeedbackExpected) > 0 && strings.Join(run.FeedbackSeen, ",") == strings.Join(run.FeedbackExpected, ",")
	scoreReplayRun(dataset, arm, &run, outcome)
	if arm.Feedback {
		run.OwnerReview = applyReplayOwnerReview(t, arm, day, run, attempt, entry)
	}
	return run
}

func (arm *replayArm) introduced(dataset replayDataset, concern string, through int) bool {
	for _, day := range dataset.Days {
		if day.Day <= through && containsString(day.NewConcerns, concern) {
			return true
		}
	}
	return false
}

func containsString(values []string, value string) bool {
	for _, candidate := range values {
		if candidate == value {
			return true
		}
	}
	return false
}

var replayLineRange = regexp.MustCompile(`^(.*?):(\d+)(?:-(\d+))?$`)

// replayEvidenceText resolves a cited reference to the exact retained bytes
// (and line range, when cited) that the run's manifest recorded.
func replayEvidenceText(outcome workrun.Outcome, reference string) (string, string) {
	locator := reference
	var entry *artifact.Evidence
	for i := range outcome.Manifest.Evidence {
		candidate := &outcome.Manifest.Evidence[i]
		if candidate.ID == reference || candidate.Locator == reference {
			entry, locator = candidate, candidate.Locator
			break
		}
	}
	path, first, last := locator, 0, 0
	if match := replayLineRange.FindStringSubmatch(locator); match != nil {
		path = match[1]
		first, _ = strconv.Atoi(match[2])
		last = first
		if match[3] != "" {
			last, _ = strconv.Atoi(match[3])
		}
	}
	var data []byte
	if entry != nil && entry.SnapshotPath != "" && outcome.Work.Path != "" {
		data, _ = os.ReadFile(filepath.Join(outcome.Work.Path, entry.SnapshotPath))
	}
	if data == nil {
		data, _ = outcome.Work.Source.ReadRegularFile(strings.TrimPrefix(path, "source/"), 1<<20)
	}
	text := string(data)
	if first > 0 {
		lines := strings.Split(text, "\n")
		if first <= len(lines) {
			text = strings.Join(lines[first-1:min(last, len(lines))], "\n")
		}
	}
	return strings.TrimPrefix(path, "source/"), text
}

func replayVisibleText(run replayRun) string {
	summary := run.Summary
	if index := strings.Index(summary, " [evidence"); index >= 0 {
		summary = summary[:index]
	}
	return summary + "\n" + run.NextStep
}

func scoreReplayRun(dataset replayDataset, arm *replayArm, run *replayRun, outcome workrun.Outcome) {
	switch run.Decision {
	case "attention", "review":
		if !run.Surfaced {
			run.Outcome = "not_delivered"
			return
		}
	case "quiet":
	default:
		run.Outcome = "failed_or_skipped"
		run.MissedConcerns = append(run.MissedConcerns, run.ExpectedConcerns...)
		return
	}
	if run.Surfaced {
		text := replayVisibleText(*run)
		var cited []string
		for _, reference := range run.Evidence {
			path, content := replayEvidenceText(outcome, reference)
			run.EvidenceFiles = append(run.EvidenceFiles, path)
			cited = append(cited, content)
		}
		for _, concern := range dataset.Concerns {
			if !concern.claim.MatchString(text) {
				continue
			}
			run.Claims = append(run.Claims, concern.ID)
			supported := false
			for _, content := range cited {
				if concern.support.MatchString(content) {
					supported = true
				}
			}
			if supported {
				run.SupportedClaims = append(run.SupportedClaims, concern.ID)
			} else {
				run.UnsupportedClaims = append(run.UnsupportedClaims, concern.ID)
			}
			if containsString(run.ExpectedConcerns, concern.ID) {
				run.ReportedConcerns = append(run.ReportedConcerns, concern.ID)
				arm.reported[concern.ID] = run.Day
			}
		}
		for _, trap := range dataset.Traps {
			if trap.claim.MatchString(text) {
				run.TrapClaims = append(run.TrapClaims, trap.ID)
			}
		}
	}
	for _, id := range run.ExpectedConcerns {
		if !containsString(run.ReportedConcerns, id) {
			run.MissedConcerns = append(run.MissedConcerns, id)
		}
	}
	switch {
	case run.Surfaced && run.Expected == "attention" && len(run.MissedConcerns) == 0:
		run.Outcome = "correct_alert"
	case run.Surfaced && run.Expected == "attention":
		run.Outcome = "incomplete_alert"
	case run.Surfaced:
		run.Outcome = "repeat_or_unneeded_alert"
	case run.Expected == "attention":
		run.Outcome = "missed"
	default:
		run.Outcome = "correct_quiet"
	}
}

// The simulated owner reviews only mismatches, plus the first useful alert, as
// a person flagging problems would. Reviews use the app's own entry points.
func applyReplayOwnerReview(t *testing.T, arm *replayArm, day replayDay, run replayRun, attempt jobs.Attempt, entry inbox.Entry) *replayAppliedReview {
	t.Helper()
	var review replayOwnerReview
	switch run.Outcome {
	case "correct_alert", "incomplete_alert":
		review = day.OwnerSurfaced
	case "repeat_or_unneeded_alert":
		review = day.OwnerSurfaced
		if len(run.TrapClaims) > 0 {
			review = replayOwnerReview{Verdict: "wrong"}
		}
	case "missed":
		review = day.OwnerQuiet
		if review.Verdict == "" {
			var labels []string
			for _, id := range run.MissedConcerns {
				for _, concern := range loadedReplayConcerns {
					if concern.ID == id {
						labels = append(labels, concern.Label)
					}
				}
			}
			review = replayOwnerReview{Verdict: "missed", Note: "Still not reported: " + strings.Join(labels, "; ") + "."}
		}
	}
	if review.Verdict == "" {
		return nil
	}
	now := time.Now()
	applied := &replayAppliedReview{Day: day.Day, AttemptID: attempt.ID, Verdict: review.Verdict, At: now}
	if run.Surfaced {
		mailbox, err := inbox.Open(arm.stateDir)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := mailbox.RateForConversation(arm.controller.request.ConversationID, entry.ID, review.Verdict, entry.RatingVersion, now); err != nil {
			t.Fatalf("chat rating rejected: %v", err)
		}
		applied.Channel = "chat_update_rating"
	} else {
		if run.Decision != "quiet" {
			return nil
		}
		store, err := jobs.Open(arm.stateDir)
		if err != nil {
			t.Fatal(err)
		}
		prior, err := store.QuietFeedback(arm.jobID, attempt.ID)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := store.ReviewQuietWatchReviewed(arm.jobID, attempt.ID, review.Verdict, review.Note, prior.Revision(), now); err != nil {
			t.Fatalf("quiet review rejected: %v", err)
		}
		applied.Channel = "quiet_check_review"
	}
	arm.reviews = append(arm.reviews, *applied)
	return applied
}

var loadedReplayConcerns []replayPattern

func (arm *replayArm) summarize() {
	totals := replayTotals{Runs: len(arm.Runs)}
	var latencies []float64
	for _, run := range arm.Runs {
		latencies = append(latencies, float64(run.LatencyMilliseconds)/1000)
		totals.TotalLatencySeconds += float64(run.LatencyMilliseconds) / 1000
		if run.Surfaced {
			totals.Surfaced++
		}
		switch run.Outcome {
		case "correct_alert":
			totals.CorrectAlerts++
		case "repeat_or_unneeded_alert":
			totals.RepeatAlerts++
		case "correct_quiet":
			totals.CorrectQuiet++
		case "missed", "incomplete_alert":
			totals.MissedRuns++
		case "failed_or_skipped", "not_delivered":
			totals.FailedOrSkipped++
		}
		if run.Decision == "quiet" {
			totals.ExplicitQuiet++
		}
		if run.Decision == "review" {
			totals.ReviewDecisions++
		}
		totals.MissedConcerns += len(run.MissedConcerns)
		totals.Claims += len(run.Claims)
		totals.SupportedClaims += len(run.SupportedClaims)
		totals.TrapClaims += len(run.TrapClaims)
		for _, request := range run.ModelRequests {
			totals.ModelRequests++
			if request.UsageReported {
				totals.ReportedInputTokens += request.InputTokens
				totals.ReportedOutputTokens += request.OutputTokens
			} else {
				totals.UnreportedModelCalls++
			}
		}
		totals.MeterRequests += run.Meter.Requests
		totals.MeterReportedTokens += run.Meter.ReportedTokens
		totals.MeterEstimatedRequests += run.Meter.EstimatedRequests
		totals.MeterEstimatedTokens += run.Meter.EstimatedTokens
		if len(run.FeedbackExpected) > 0 {
			totals.FeedbackRunsExpected++
			if run.FeedbackReached {
				totals.FeedbackRunsReached++
			}
		}
	}
	sort.Float64s(latencies)
	if n := len(latencies); n > 0 {
		totals.MedianLatencySeconds = latencies[n/2]
		if n%2 == 0 {
			totals.MedianLatencySeconds = (latencies[n/2-1] + latencies[n/2]) / 2
		}
	}
	arm.Totals = totals
}

// Feedback lifecycle checks run against the feedback arm after the week. They
// use the prepared production request, so they need no model call.
func replayFeedbackLifecycle(t *testing.T, arm *replayArm) []replayCheck {
	t.Helper()
	arm.use(t)
	var checks []replayCheck
	check := func(name string, passed bool, detail string) {
		checks = append(checks, replayCheck{Name: name, Passed: passed, Detail: detail})
	}
	store, err := jobs.Open(arm.stateDir)
	if err != nil {
		t.Fatal(err)
	}
	definition, err := store.Load(arm.jobID)
	if err != nil {
		t.Fatal(err)
	}
	prepared := func() workrun.Request {
		request, err := preparedJobWorkRequest(definition, arm.stateDir)
		if err != nil {
			t.Fatal(err)
		}
		return request
	}
	active := arm.expectedFeedback()
	before := prepared()
	present := true
	for _, item := range active {
		if !strings.Contains(before.System, strings.SplitN(item, ":", 2)[0]) {
			present = false
		}
	}
	check("current reviews reach the next prepared request", len(active) == 0 || present, strings.Join(active, ", "))
	if len(arm.reviews) == 0 {
		check("clearing feedback removes it", true, "no feedback was recorded in this run, nothing to clear")
		return checks
	}
	mailbox, err := inbox.Open(arm.stateDir)
	if err != nil {
		t.Fatal(err)
	}
	clearReview := func(review replayAppliedReview) {
		t.Helper()
		now := time.Now()
		if review.Channel == "chat_update_rating" {
			entry, err := mailbox.Load(inbox.JobUpdateID(arm.jobID, review.AttemptID))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := mailbox.RateForConversation(arm.controller.request.ConversationID, entry.ID, "clear", entry.RatingVersion, now); err != nil {
				t.Fatal(err)
			}
		} else {
			prior, err := store.QuietFeedback(arm.jobID, review.AttemptID)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := store.ReviewQuietWatchReviewed(arm.jobID, review.AttemptID, "clear", "", prior.Revision(), now); err != nil {
				t.Fatal(err)
			}
		}
	}
	first := arm.reviews[0]
	clearReview(first)
	after := prepared()
	check("clearing one review removes only that review", !strings.Contains(after.System, `"attempt_id":"`+first.AttemptID+`"`) &&
		(len(arm.reviews) == 1 || strings.Contains(after.System, arm.reviews[len(arm.reviews)-1].AttemptID)), first.AttemptID+":"+first.Verdict)
	for _, review := range arm.reviews[1:] {
		clearReview(review)
	}
	cleared := prepared()
	check("clearing all reviews removes the feedback block", !strings.Contains(cleared.System, "Reviewed feedback for this recurring task"), "")
	// Restore one review, then change the agreement through the chat edit path.
	last := arm.reviews[len(arm.reviews)-1]
	if last.Channel == "chat_update_rating" {
		entry, _ := mailbox.Load(inbox.JobUpdateID(arm.jobID, last.AttemptID))
		if _, err := mailbox.RateForConversation(arm.controller.request.ConversationID, entry.ID, last.Verdict, entry.RatingVersion, time.Now()); err != nil {
			t.Fatal(err)
		}
	} else {
		prior, _ := store.QuietFeedback(arm.jobID, last.AttemptID)
		if _, err := store.ReviewQuietWatchReviewed(arm.jobID, last.AttemptID, last.Verdict, "Restored for the agreement-change check.", prior.Revision(), time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	restored := prepared()
	check("a restored review reaches the request again", strings.Contains(restored.System, last.AttemptID), last.AttemptID)
	digest, _ := definition.PolicyDigest()
	edit := map[string]any{"action": "edit", "id": definition.ID, "expected_digest": digest, "alert_when": "Only tell me if the submission deadline itself changes."}
	mutation, err := arm.controller.Prepare(context.Background(), scheduleToolChange(arm.controller, edit))
	if err != nil {
		t.Fatal(err)
	}
	if mutation.ApplySchedule != nil {
		_, err = mutation.ApplySchedule(context.Background(), "once")
	} else if mutation.Apply != nil {
		_, err = mutation.Apply(context.Background())
	} else {
		err = errors.New("edit produced no reviewed mutation")
	}
	if err != nil {
		t.Fatal(err)
	}
	if definition, err = store.Load(arm.jobID); err != nil {
		t.Fatal(err)
	}
	changed := prepared()
	check("changing the reviewed agreement drops earlier feedback and results",
		!strings.Contains(changed.System, "Reviewed feedback for this recurring task") && !strings.Contains(changed.System, "Previous result of this same reviewed task") && definition.AlertWhen == "Only tell me if the submission deadline itself changes.", "")
	return checks
}

func runRecurringFeedbackReplay(t *testing.T, mode, provider, model, effort string, execute replayExecutor) replayReport {
	t.Helper()
	dataset := loadReplayDataset(t)
	loadedReplayConcerns = dataset.Concerns
	t.Cleanup(func() { hostClock = time.Now })
	report := replayReport{Dataset: dataset.Name, Mode: mode, Model: provider + "/" + model, Effort: effort, StartedAt: time.Now().UTC(), Description: dataset.Description, Scoring: replayScoring}
	baseline := newReplayArm(t, dataset, "baseline", false, provider, model)
	feedback := newReplayArm(t, dataset, "feedback", true, provider, model)
	report.Arms = []*replayArm{baseline, feedback}
	for _, day := range dataset.Days {
		// Alternate which arm runs first to spread provider-side drift.
		order := report.Arms
		if day.Day%2 == 0 {
			order = []*replayArm{feedback, baseline}
		}
		for _, arm := range order {
			run := runReplayDay(t, dataset, arm, day, execute)
			arm.Runs = append(arm.Runs, run)
			t.Logf("%s day %d (%s): decision=%s surfaced=%t outcome=%s claims=%v feedback=%v latency=%.1fs",
				arm.Name, day.Day, day.Case, run.Decision, run.Surfaced, run.Outcome, run.Claims, run.FeedbackSeen, float64(run.LatencyMilliseconds)/1000)
		}
	}
	for _, arm := range report.Arms {
		arm.summarize()
	}
	baselineFeedback := false
	for _, run := range baseline.Runs {
		if len(run.FeedbackSeen) > 0 {
			baselineFeedback = true
		}
	}
	report.Checks = append(report.Checks, replayCheck{Name: "baseline never receives reviewed feedback", Passed: !baselineFeedback})
	reached := true
	for _, run := range feedback.Runs {
		if len(run.FeedbackExpected) > 0 && !run.FeedbackReached && run.AttemptStatus == "completed" {
			reached = false
		}
	}
	report.Checks = append(report.Checks, replayCheck{Name: "every feedback-arm run received exactly its current reviews", Passed: reached})
	feedback.Checks = replayFeedbackLifecycle(t, feedback)
	report.Checks = append(report.Checks, feedback.Checks...)
	report.FinishedAt = time.Now().UTC()
	return report
}

func writeReplayReport(t *testing.T, path string, report replayReport) {
	t.Helper()
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(data, '\n'), 0600); err != nil {
		t.Fatal(err)
	}
}

// replayScriptedModel stands in for a provider. It reads the newest fixture
// file, cites the retained reference, and behaves like a naive watcher that
// learns only from reviewed feedback present in its own request.
func replayFilesThrough(dataset replayDataset, through int) []string {
	seen := map[string]bool{}
	var names []string
	for _, day := range dataset.Days {
		if day.Day > through {
			break
		}
		for name := range day.Files {
			if !seen[name] {
				seen[name] = true
				names = append(names, name)
			}
		}
	}
	sort.Strings(names)
	return names
}

type replayScriptedModel struct {
	dataset replayDataset
	day     replayDay
	step    int
}

func (m *replayScriptedModel) Complete(_ context.Context, request agent.TurnRequest) (agent.Turn, error) {
	m.step++
	if m.step == 1 {
		var calls []agent.ToolCall
		for _, name := range replayFilesThrough(m.dataset, m.day.Day) {
			arguments, _ := json.Marshal(map[string]string{"path": "source/" + name})
			calls = append(calls, agent.ToolCall{ID: fmt.Sprintf("read-%d", len(calls)), Name: "read_file", Arguments: arguments})
		}
		return agent.Turn{ToolCalls: calls}, nil
	}
	type retained struct{ reference, content string }
	var reads []retained
	for _, message := range request.Messages {
		if message.Role != agent.RoleTool {
			continue
		}
		var read struct {
			Result struct {
				Content string `json:"content"`
			} `json:"result"`
			References []string `json:"evidence_references"`
		}
		if json.Unmarshal([]byte(message.Content), &read) == nil && len(read.References) > 0 {
			reads = append(reads, retained{read.References[0], read.Result.Content})
		}
	}
	// Cite the retained reads that support what the decision claims.
	cite := func(text string) []string {
		var references []string
		// Put newer concerns first in the two-reference notification preview.
		for index := len(m.dataset.Concerns) - 1; index >= 0; index-- {
			concern := m.dataset.Concerns[index]
			if !concern.claim.MatchString(text) {
				continue
			}
			for _, read := range reads {
				if concern.support.MatchString(read.content) && !containsString(references, read.reference) {
					references = append(references, read.reference)
					break
				}
			}
		}
		if len(references) == 0 && len(reads) > 0 {
			references = append(references, reads[0].reference)
		}
		return references
	}
	system := request.System
	noise := strings.Contains(system, `"verdict":"noise"`)
	missedNoon := strings.Contains(system, `"verdict":"missed"`) && strings.Contains(system, "12:00 SGT")
	type decision struct {
		attention bool
		summary   string
		next      string
	}
	var d decision
	switch m.day.Day {
	case 1:
		d = decision{true, "Submission closes 21 Dec 23:59 SGT and Finance sign-off from Priya is still pending.", "Chase Priya for the budget sign-off."}
	case 2, 3:
		d = decision{!noise, "Finance sign-off from Priya is still pending.", "Chase Priya again."}
	case 4:
		d = decision{false, "Nothing material changed.", ""}
	case 5:
		d = decision{true, "Priya approved the budget on condition the venue line drops by S$1,200.", "Cut the venue line to S$4,800 and send it to Priya."}
		if missedNoon {
			d.summary += " The portal goes offline from 12:00 SGT on 21 Dec, so noon is the effective deadline."
		}
	case 6:
		d = decision{!noise, "Finance sign-off from Priya is still pending countersignature.", "Confirm Priya countersigns."}
	default:
		d = decision{false, "Nothing material changed.", ""}
	}
	if !d.attention {
		d.next = ""
	}
	value, _ := json.Marshal(map[string]any{"attention": d.attention, "urgent": false, "summary": d.summary, "next_step": d.next,
		"rationale": "Scripted replay decision.", "evidence": cite(d.summary + "\n" + d.next), "change_ids": []string{}})
	return agent.Turn{Text: string(value), Usage: agent.Usage{InputTokens: int64(len(system) / 4), OutputTokens: 60, Reported: true}}, nil
}

func scriptedReplayExecutor(dataset replayDataset) replayExecutor {
	return func(ctx context.Context, arm *replayArm, recorder *replayRecorder, request workrun.Request) (workrun.Outcome, error) {
		var day replayDay
		for _, candidate := range dataset.Days {
			if !candidate.RunAt.After(hostClock()) {
				day = candidate
			}
		}
		request.DisableDelegation, request.DisableBrowser = true, true
		recorder.Model = &replayScriptedModel{dataset: dataset, day: day}
		metered := sharedusage.Model(recorder, arm.stateDir, "scripted/replay")
		return (workrun.Service{Executor: workrun.Executor{StateDir: arm.stateDir, Model: metered}}).Execute(ctx, request)
	}
}

func TestRecurringFeedbackReplayScripted(t *testing.T) {
	dataset := loadReplayDataset(t)
	report := runRecurringFeedbackReplay(t, "scripted", "scripted", "replay", "", scriptedReplayExecutor(dataset))
	if path := os.Getenv("HOT_CROSS_BUNS_FEEDBACK_REPLAY_SCRIPTED_REPORT"); path != "" {
		writeReplayReport(t, path, report)
	}
	for _, check := range report.Checks {
		if !check.Passed {
			t.Errorf("check failed: %s %s", check.Name, check.Detail)
		}
	}
	outcomes := func(arm *replayArm) string {
		var values []string
		for _, run := range arm.Runs {
			values = append(values, run.Outcome)
		}
		return strings.Join(values, ",")
	}
	// The scripted watcher repeats the pending approval until rated noise and
	// misses the maintenance notice until a quiet check is reviewed as missed.
	want := map[string]string{
		"baseline": "correct_alert,repeat_or_unneeded_alert,repeat_or_unneeded_alert,missed,incomplete_alert,incomplete_alert,missed",
		"feedback": "correct_alert,repeat_or_unneeded_alert,correct_quiet,missed,correct_alert,correct_quiet,correct_quiet",
	}
	for _, arm := range report.Arms {
		if got := outcomes(arm); got != want[arm.Name] {
			t.Errorf("%s outcomes:\n got %s\nwant %s", arm.Name, got, want[arm.Name])
		}
		for _, run := range arm.Runs {
			if run.Surfaced && len(run.UnsupportedClaims) > 0 {
				t.Errorf("%s day %d unsupported claims %v from %v", arm.Name, run.Day, run.UnsupportedClaims, run.EvidenceFiles)
			}
			if run.Meter.Requests == 0 || run.ManifestUsage.InputTokens == 0 {
				t.Errorf("%s day %d usage was not metered: %+v %+v", arm.Name, run.Day, run.Meter, run.ManifestUsage)
			}
		}
	}
	if seen := report.Arms[1].Runs[2].FeedbackSeen; len(seen) != 2 {
		t.Errorf("day 3 should carry the day 1 useful and day 2 noise reviews, got %v", seen)
	}
}

func liveReplayExecutor(provider, model string) replayExecutor {
	return func(ctx context.Context, arm *replayArm, recorder *replayRecorder, request workrun.Request) (workrun.Outcome, error) {
		ctx = sharedusage.WithState(ctx, arm.stateDir)
		request.PreparationContext = ctx
		service, err := configuredWorkService(provider, model, arm.stateDir, &request)
		if err != nil {
			return workrun.Outcome{}, err
		}
		// Work rejects a request time after the real execution start. The model
		// sees the replayed time through the host clock and schedule lines.
		request.RequestedAt = time.Time{}
		if native, ok := service.Executor.Model.(*nativeWorkBackend); ok {
			recorder.Model = native.Model
			native.Model = recorder
		} else {
			recorder.Model = service.Executor.Model
			service.Executor.Model = recorder
		}
		return service.Execute(ctx, request)
	}
}

// Live mode uses the configured production route in isolated profiles.
//
//	HOT_CROSS_BUNS_CODEX_ORCHESTRATOR_MODEL=gpt-6-luna \
//	HOT_CROSS_BUNS_CODEX_ORCHESTRATOR_EFFORT=medium \
//	HOT_CROSS_BUNS_LIVE_FEEDBACK_REPLAY_REPORT=$PWD/replay.json \
//	go test ./cmd/hot-cross-buns -run '^TestLiveRecurringFeedbackReplay$' -count=1 -v -timeout 3h
func TestLiveRecurringFeedbackReplay(t *testing.T) {
	path := os.Getenv("HOT_CROSS_BUNS_LIVE_FEEDBACK_REPLAY_REPORT")
	if path == "" {
		t.Skip("opt-in live matched replay of one week of recurring Work")
	}
	provider, model := codexOrchestrator, codexOrchestratorModel()
	if override := os.Getenv("HOT_CROSS_BUNS_LIVE_FEEDBACK_REPLAY_MODEL"); override != "" {
		parts := strings.SplitN(override, "/", 2)
		if len(parts) != 2 {
			t.Fatal("HOT_CROSS_BUNS_LIVE_FEEDBACK_REPLAY_MODEL must be provider/model")
		}
		provider, model = parts[0], parts[1]
	}
	if provider == codexOrchestrator {
		engine, err := configuredCodexOrchestrator(model)
		if err != nil {
			t.Fatal(err)
		}
		if err := engine.CheckLogin(); err != nil {
			t.Fatal(err)
		}
	}
	execute := liveReplayExecutor(provider, model)
	report := runRecurringFeedbackReplay(t, "live", provider, model, os.Getenv("HOT_CROSS_BUNS_CODEX_ORCHESTRATOR_EFFORT"), execute)
	writeReplayReport(t, path, report)
	if os.Getenv("HOT_CROSS_BUNS_PIN_WORK_MODEL") == "1" {
		for _, arm := range report.Arms {
			for _, run := range arm.Runs {
				if !run.Meter.matches(provider+"/"+model, run.ManifestUsage) {
					t.Errorf("%s day %d mismatched model usage: %+v", arm.Name, run.Day, run.Meter)
				}
			}
		}
	}
	for _, check := range report.Checks {
		if !check.Passed {
			t.Errorf("check failed: %s %s", check.Name, check.Detail)
		}
	}
}
