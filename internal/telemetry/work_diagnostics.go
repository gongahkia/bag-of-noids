package telemetry

import (
	"fmt"
	"strings"
	"time"

	"github.com/gongahkia/bag-of-noids/internal/agent"
)

// WorkDiagnostics summarizes timing and host-defined reasons. Raw errors,
// prompts, arguments, paths and tool results stay out of feedback.
type WorkDiagnostics struct {
	Attempts, FailedAttempts, FailedTools, BlockedCompletions  int
	ValidationRejections, GuidedFallbacks                      int
	ProviderRetries                                            int
	ScheduledRetryWait                                         time.Duration
	ModelTime, ToolTime, Loading, PromptProcessing, Generation time.Duration
	PreparationTime, ApprovalTime                              time.Duration
	lastModel, lastFailure, lastFallback, lastValidation       Span
	latestAttemptTime                                          time.Duration
	loadingReported, promptReported, generationReported        bool
	lastReconcileFailure                                       int
	lastReadFailure, lastBlock, lastStep                       int
	lastRetry                                                  *agent.RetryDiagnostic
}

func (t *Trace) WorkDiagnostics() WorkDiagnostics {
	t.mu.Lock()
	defer t.mu.Unlock()
	return SummarizeWork(t.Spans)
}

// SummarizeWork uses the same observations for live recovery and saved evals.
func SummarizeWork(spans []Span) WorkDiagnostics {
	var d WorkDiagnostics
	for _, span := range spans {
		if span.Task != "" {
			continue
		}
		d.lastStep = max(d.lastStep, span.Step)
		if span.Failure != nil && span.Name != "work" && !span.End.Before(d.lastFailure.End) {
			d.lastFailure = span
		}
		elapsed := max(0, span.End.Sub(span.Start))
		switch {
		case span.Name == "model_attempt" && span.Outcome != "":
			d.Attempts++
			if !span.End.Before(d.lastModel.End) {
				d.lastModel, d.latestAttemptTime = span, elapsed
			}
			d.ModelTime += elapsed
			if span.Outcome == "failed" {
				d.FailedAttempts++
			}
			if span.Failure != nil {
				switch span.Failure.Reason {
				case "structured_format", "structured_validation", "structured_output", "unexpected_structured_tool_call":
					d.ValidationRejections++
					d.lastValidation = span
				}
			}
			if timing := span.Timing; timing != nil {
				for _, phase := range []struct {
					value *float64
					total *time.Duration
					seen  *bool
				}{
					{timing.ModelLoadMS, &d.Loading, &d.loadingReported},
					{timing.PromptProcessingMS, &d.PromptProcessing, &d.promptReported},
					{timing.GenerationMS, &d.Generation, &d.generationReported},
				} {
					if phase.value != nil && *phase.value >= 0 && *phase.value <= float64((24*time.Hour)/time.Millisecond) {
						*phase.total += time.Duration(*phase.value * float64(time.Millisecond))
						*phase.seen = true
					}
				}
			}
		case span.Name == "completion_blocked":
			d.BlockedCompletions++
			d.lastBlock = max(d.lastBlock, span.Step)
		case span.Name == "guided_fallback":
			d.GuidedFallbacks++
			d.lastFallback = span
		case span.Name == string(agent.EventProviderRetry) && span.Retry != nil:
			d.lastRetry = span.Retry
			if span.Retry.Decision == "scheduled" {
				d.ProviderRetries++
				d.ScheduledRetryWait += time.Duration(span.Retry.DelayMS) * time.Millisecond
			}
		case span.Name == "work_preparation":
			d.PreparationTime += elapsed
		case span.Name == "approval":
			d.ApprovalTime += elapsed
		case strings.HasPrefix(span.Name, "tool/") && span.Outcome != "":
			d.ToolTime += elapsed
			if span.Outcome != "failed" {
				continue
			}
			d.FailedTools++
			switch span.Name {
			case "tool/read_file", "tool/extract_document", "tool/inspect_table", "tool/read_evidence":
				d.lastReadFailure = max(d.lastReadFailure, span.Step)
			case "tool/reconcile_tables":
				d.lastReconcileFailure = max(d.lastReconcileFailure, span.Step)
			}
		}
	}
	if d.lastFailure.Failure == nil && len(spans) > 0 {
		d.lastFailure = spans[0]
	}
	return d
}

func (d WorkDiagnostics) Feedback() string {
	var feedback string
	switch {
	case d.lastBlock > 0 && d.lastBlock >= d.lastStep-1:
		feedback = "The host rejected completion. Address the outstanding verification evidence or artifact check before trying to finish again."
	case d.lastReconcileFailure > 0 && d.lastReconcileFailure >= d.lastStep-1:
		feedback = "Reconciliation failed. Use source path objects for both inputs, exact column names for key and amount, and filenames for the workbook and memo. Check the tool result before retrying."
	case d.lastReadFailure > 0 && d.lastReadFailure >= d.lastStep-1:
		feedback = "A source read failed. Check its exact path and file type before trying another read. Use document extraction for supported documents and table inspection for spreadsheets."
	}
	if feedback != "" && d.latestAttemptTime >= time.Second {
		feedback += " The most recent model attempt took " + d.latestAttemptTime.Round(time.Second).String() + "."
	}
	return feedback
}

func (d WorkDiagnostics) Summary() string {
	if d.Attempts == 0 && d.ToolTime == 0 && d.FailedTools == 0 && d.BlockedCompletions == 0 && d.lastFailure.Failure == nil && d.lastRetry == nil {
		return ""
	}
	summary := fmt.Sprintf("Main task recorded %d model attempts (%d failed, %s total), %s summed across tool spans, %d tool failures, and %d blocked completion checks.",
		d.Attempts, d.FailedAttempts, d.ModelTime.Round(time.Millisecond), d.ToolTime.Round(time.Millisecond), d.FailedTools, d.BlockedCompletions)
	if d.PreparationTime >= time.Millisecond {
		summary += fmt.Sprintf(" Work preparation took %s.", d.PreparationTime.Round(time.Millisecond))
	}
	if d.ApprovalTime >= time.Millisecond {
		summary += fmt.Sprintf(" Approval spans totaled %s.", d.ApprovalTime.Round(time.Millisecond))
	}
	if d.ValidationRejections > 0 {
		summary += fmt.Sprintf(" The latest structured output rejection occurred after %s (%s, %d total).",
			max(0, d.lastValidation.End.Sub(d.lastValidation.Start)).Round(time.Millisecond), readable(d.lastValidation.Failure.Reason), d.ValidationRejections)
	}
	if d.lastFallback.Failure != nil {
		summary += fmt.Sprintf(" The latest guided extraction fallback was due to %s (%d total).", readable(d.lastFallback.Failure.Reason), d.GuidedFallbacks)
	}
	if d.lastRetry != nil {
		summary += fmt.Sprintf(" Scheduled %d provider retries with %s in backoff. Latest retry decision was %s (%s).",
			d.ProviderRetries, d.ScheduledRetryWait, readable(d.lastRetry.Decision), readable(d.lastRetry.Reason))
	}
	if timing := d.lastModel.Timing; timing != nil && timing.HTTPMS != nil {
		phase := readable(timing.HTTPPhase)
		if phase == "" && timing.ResponseHeadersMS == nil {
			phase = "before response headers were observed"
		}
		summary += fmt.Sprintf(" Recorded model request %d (step %d attempt %d) took %s over HTTP", d.Attempts, d.lastModel.Step, d.lastModel.Attempt, asDuration(*timing.HTTPMS))
		if phase != "" {
			summary += ", " + phase
		}
		if timing.DeadlineRemainingMS != nil {
			summary += ", " + asDuration(*timing.DeadlineRemainingMS).String() + " left at dispatch"
		}
		summary += "."
	}
	if failure := d.lastFailure.Failure; failure != nil {
		summary += fmt.Sprintf(" Last recorded issue was %s during %s", readable(failure.Reason), readable(d.lastFailure.Name))
		if bounds := failure.Context; bounds != nil {
			summary += fmt.Sprintf(" (estimated %d input tokens, %d available)", bounds.EstimatedInput, bounds.AvailableInput)
		}
		summary += "."
	}
	var phases []string
	if d.loadingReported {
		phases = append(phases, "loading "+d.Loading.Round(time.Millisecond).String())
	}
	if d.promptReported {
		phases = append(phases, "prompt processing "+d.PromptProcessing.Round(time.Millisecond).String())
	}
	if d.generationReported {
		phases = append(phases, "generation "+d.Generation.Round(time.Millisecond).String())
	}
	if len(phases) > 0 {
		summary += " Provider-reported phases when available include " + strings.Join(phases, ", ") + "."
	}
	return summary
}

func readable(value string) string { return strings.ReplaceAll(value, "_", " ") }

func asDuration(ms float64) time.Duration {
	return time.Duration(ms * float64(time.Millisecond)).Round(time.Millisecond)
}
