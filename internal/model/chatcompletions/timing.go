package chatcompletions

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http/httptrace"
	"sync"
	"time"

	"github.com/gongahkia/bag-of-noids/internal/agent"
)

// The HTTP trace observes client boundaries. Waiting for a response can include
// the server queue, model loading, prompt processing, and nonstreaming output.
type requestTiming struct {
	mu                         sync.Mutex
	connection, written, first time.Time
}

func (t *requestTiming) hooks() *httptrace.ClientTrace {
	return &httptrace.ClientTrace{
		GotConn: func(httptrace.GotConnInfo) {
			t.mu.Lock()
			defer t.mu.Unlock()
			t.connection, t.written, t.first = time.Now(), time.Time{}, time.Time{}
		},
		WroteRequest: func(info httptrace.WroteRequestInfo) {
			if info.Err == nil {
				t.mu.Lock()
				defer t.mu.Unlock()
				t.written = time.Now()
			}
		},
		GotFirstResponseByte: func() {
			t.mu.Lock()
			defer t.mu.Unlock()
			t.first = time.Now()
		},
	}
}

func (t *requestTiming) observe(ctx context.Context, turn *agent.Turn, start, headers, body time.Time, err error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	turn.ObserveHTTP(start, headers)
	timing := turn.Timing
	if deadline, ok := ctx.Deadline(); ok {
		timing.DeadlineRemainingMS = agent.Milliseconds(max(0, deadline.Sub(start)))
	}
	for _, milestone := range []struct {
		at    time.Time
		field **float64
	}{
		{t.connection, &timing.ConnectionMS}, {t.written, &timing.RequestWrittenMS},
		{t.first, &timing.FirstResponseByteMS}, {body, &timing.ResponseBodyMS},
	} {
		if !milestone.at.IsZero() {
			*milestone.field = agent.Milliseconds(milestone.at.Sub(start))
		}
	}
	switch {
	case !body.IsZero():
		timing.HTTPPhase = "response_received"
	case !headers.IsZero():
		timing.HTTPPhase = "reading_response_body"
	case !t.first.IsZero():
		timing.HTTPPhase = "reading_response_headers"
	case !t.written.IsZero():
		timing.HTTPPhase = "waiting_for_response"
	case !t.connection.IsZero():
		timing.HTTPPhase = "writing_request"
	default:
		timing.HTTPPhase = "before_connection"
	}
	var timeout net.Error
	switch {
	case errors.Is(err, context.DeadlineExceeded) && errors.Is(ctx.Err(), context.DeadlineExceeded):
		timing.HTTPFailure = "context_deadline"
	case errors.Is(err, context.Canceled):
		timing.HTTPFailure = "cancelled"
	case errors.As(err, &timeout) && timeout.Timeout():
		timing.HTTPFailure = "http_timeout"
	}
}

type responseTiming struct {
	Timings    json.RawMessage `json:"timings"`
	Total      json.RawMessage `json:"total_duration"`
	Load       json.RawMessage `json:"load_duration"`
	Prompt     json.RawMessage `json:"prompt_eval_duration"`
	Generation json.RawMessage `json:"eval_duration"`
}

func (payload responseTiming) timing() *agent.ModelTiming {
	var compatible struct {
		Prompt     json.RawMessage `json:"prompt_ms"`
		Generation json.RawMessage `json:"predicted_ms"`
	}
	_ = json.Unmarshal(payload.Timings, &compatible)
	duration := func(raw json.RawMessage, scale float64) *float64 {
		var number *float64
		if len(raw) == 0 || json.Unmarshal(raw, &number) != nil || number == nil || *number < 0 {
			return nil
		}
		value := *number / scale
		if value > float64(24*time.Hour/time.Millisecond) {
			return nil
		}
		return &value
	}
	timing := &agent.ModelTiming{
		ProviderTotalMS: duration(payload.Total, 1e6), ModelLoadMS: duration(payload.Load, 1e6),
		PromptProcessingMS: duration(payload.Prompt, 1e6), GenerationMS: duration(payload.Generation, 1e6),
	}
	if timing.PromptProcessingMS == nil {
		timing.PromptProcessingMS = duration(compatible.Prompt, 1)
	}
	if timing.GenerationMS == nil {
		timing.GenerationMS = duration(compatible.Generation, 1)
	}
	if timing.ProviderTotalMS == nil && timing.ModelLoadMS == nil && timing.PromptProcessingMS == nil && timing.GenerationMS == nil {
		return nil
	}
	return timing
}
