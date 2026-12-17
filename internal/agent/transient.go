package agent

import (
	"context"
	"errors"
	"fmt"
	"io"
	"syscall"
	"time"
)

// maxTransientAttempts is one initial Complete plus two retries. Failed
// attempts never enter conversation history: only a successful turn is
// appended. This avoids retry debris amplifying later compaction.
const maxTransientAttempts = 3

// TransientError marks a provider turn that may be retried without mutating
// history. Temporary HTTP 429 and 503 responses may be retried.
type TransientError struct {
	Err error
}

// EmptyModelOutput describes a completed provider response without visible
// text or a tool call. Its reason is normalized by the adapter.
type EmptyModelOutput struct {
	Reason string
}

func (e EmptyModelOutput) Error() string {
	if e.Reason == "" {
		return "model returned no visible text or tool calls"
	}
	return "model returned no visible text or tool calls (" + e.Reason + ")"
}

// ProviderHTTPError retains safe status metadata through runner wrappers. The
// original diagnostic stays available; recovery never parses provider prose.
type ProviderHTTPError struct {
	Status int
	Err    error
}

func (e ProviderHTTPError) Error() string { return e.Err.Error() }
func (e ProviderHTTPError) Unwrap() error { return e.Err }

// RetryAfterError carries a bounded provider-supplied wait for a transient
// response. Runner waits without mutating conversation history.
type RetryAfterError struct {
	Err   error
	Delay time.Duration
}

func (e RetryAfterError) Error() string { return e.Err.Error() }
func (e RetryAfterError) Unwrap() error { return e.Err }

// MalformedToolCallError identifies a provider turn that attempted an invalid
// function call before any tool ran. Callers may retry with a smaller tool set.
type MalformedToolCallError struct {
	Err error
}

func (e MalformedToolCallError) Error() string {
	if e.Err == nil {
		return "model generated a malformed function call"
	}
	return e.Err.Error()
}

func (e MalformedToolCallError) Unwrap() error { return e.Err }

func IsMalformedToolCall(err error) bool {
	var malformed MalformedToolCallError
	return errors.As(err, &malformed)
}

func (e TransientError) Error() string {
	if e.Err == nil {
		return "transient provider error"
	}
	return e.Err.Error()
}

func (e TransientError) Unwrap() error {
	return e.Err
}

// IsTransient reports whether err is a history-safe retry.
func IsTransient(err error) bool {
	var transient TransientError
	return errors.As(err, &transient)
}

// RetryDiagnostic records the host decision to retry inference on the same
// provider. It carries no provider prose or request content.
type RetryDiagnostic struct {
	Decision   string `json:"decision"`
	Reason     string `json:"reason"`
	DelayMS    int64  `json:"delay_ms,omitempty"`
	HTTPStatus int    `json:"http_status,omitempty"`
}

func retryProvider(ctx context.Context, err error, attempt, limit int, partial bool, event Event, sink EventSink) (bool, error) {
	if !IsTransient(err) {
		return false, nil
	}
	var status ProviderHTTPError
	errors.As(err, &status)
	delay := time.Duration(attempt) * 250 * time.Millisecond
	var retryAfter RetryAfterError
	if errors.As(err, &retryAfter) && retryAfter.Delay > 0 {
		delay = retryAfter.Delay
	}
	decision := "scheduled"
	deadline, bounded := ctx.Deadline()
	switch {
	case ctx.Err() != nil:
		decision = "cancelled"
	case partial:
		decision = "partial_response"
	case attempt >= limit:
		decision = "exhausted"
	case delay > time.Minute:
		decision = "delay_limit"
	case bounded && time.Until(deadline) <= delay:
		decision = "deadline"
	}
	if sink != nil {
		event.Kind = EventProviderRetry
		event.Retry = &RetryDiagnostic{Decision: decision, Reason: DescribeFailure(err).Reason, DelayMS: delay.Milliseconds(), HTTPStatus: status.Status}
		sink(event)
	}
	if decision != "scheduled" {
		return false, ctx.Err()
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false, ctx.Err()
	case <-timer.C:
		return ctx.Err() == nil, ctx.Err()
	}
}

// HTTPStatusError preserves diagnostic metadata even for retryable failures.
func HTTPStatusError(status int, err error) error {
	if err == nil {
		return nil
	}
	err = ProviderHTTPError{Status: status, Err: err}
	if diagnostic := ProviderDiagnosticFrom(err); diagnostic != nil && diagnostic.QuotaExhausted() {
		return err
	}
	if status == 429 || status == 503 {
		return TransientError{Err: err}
	}
	return err
}

func HTTPStatusErrorWithRetry(status int, err error, delay time.Duration) error {
	wrapped := HTTPStatusError(status, err)
	if !IsTransient(wrapped) || delay <= 0 {
		return wrapped
	}
	return RetryAfterError{Err: wrapped, Delay: delay}
}

func formatTurnError(step int, err error) error {
	return fmt.Errorf("model turn %d: %w", step, err)
}

// InterruptedTransport marks a request whose connection dropped before any
// response arrived (EOF, reset, broken pipe) as transient, so the same
// provider is retried within the usual bounded attempts. Refused
// connections, timeouts and cancellations are left unchanged.
func InterruptedTransport(err error) error {
	if err == nil || IsTransient(err) || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, syscall.ECONNRESET) || errors.Is(err, syscall.EPIPE) {
		return TransientError{Err: err}
	}
	return err
}
