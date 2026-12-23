package chatcompletions

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gongahkia/bag-of-noids/internal/agent"
)

func TestResponseTimingKeepsOptionalProviderPhasesSeparate(t *testing.T) {
	for _, tc := range []struct {
		name, metadata           string
		load, prompt, generation *float64
	}{
		{"ollama", `"load_duration":23000000,"prompt_eval_duration":45000000,"eval_duration":67000000`, milliseconds(23), milliseconds(45), milliseconds(67)},
		{"compatible", `"timings":{"prompt_ms":12.5,"predicted_ms":37.75}`, nil, milliseconds(12.5), milliseconds(37.75)},
		{"invalid or unavailable", `"load_duration":-1,"timings":{"predicted_ms":"bad"}`, nil, nil, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				fmt.Fprintf(w, `{"choices":[{"message":{"content":"result"}}],%s}`, tc.metadata)
			}))
			defer server.Close()
			model := Model{Config: Config{BaseURL: server.URL, AllowEmptyAPIKey: true, Model: "fixture"}}
			turn, err := model.Complete(context.Background(), agent.TurnRequest{Messages: []agent.Message{{Role: agent.RoleUser, Content: "fixture"}}})
			if err != nil || calls != 1 || turn.Text != "result" || turn.Timing == nil || turn.Timing.HTTPMS == nil || turn.Timing.ResponseHeadersMS == nil {
				t.Fatalf("request/timing: %+v %v (%d)", turn, err, calls)
			}
			for _, pair := range [][2]*float64{{turn.Timing.ModelLoadMS, tc.load}, {turn.Timing.PromptProcessingMS, tc.prompt}, {turn.Timing.GenerationMS, tc.generation}} {
				if (pair[0] == nil) != (pair[1] == nil) || pair[0] != nil && *pair[0] != *pair[1] {
					t.Fatalf("provider metadata mismatched: %+v", turn.Timing)
				}
			}
		})
	}
}

func milliseconds(value float64) *float64 { return &value }

func TestRequestTimingIdentifiesWhereDeadlineExpired(t *testing.T) {
	for _, test := range []struct {
		name           string
		flush          bool
		deadline       time.Duration
		clientLimit    time.Duration
		phase, failure string
	}{
		{"run deadline before headers", false, 500 * time.Millisecond, 0, "waiting_for_response", "context_deadline"},
		{"client timeout reading body", true, 5 * time.Second, 500 * time.Millisecond, "reading_response_body", "http_timeout"},
	} {
		t.Run(test.name, func(t *testing.T) {
			release := make(chan struct{})
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if test.flush {
					_, _ = w.Write([]byte(`{"choices":`))
					w.(http.Flusher).Flush()
				}
				select {
				case <-r.Context().Done():
				case <-release:
				}
			}))
			defer server.Close()
			defer close(release)
			ctx, cancel := context.WithTimeout(context.Background(), test.deadline)
			defer cancel()
			model := Model{Config: Config{BaseURL: server.URL, AllowEmptyAPIKey: true, Model: "fixture", Client: &http.Client{Timeout: test.clientLimit}}}
			turn, err := model.Complete(ctx, agent.TurnRequest{})
			timing := turn.Timing
			if !errors.Is(err, context.DeadlineExceeded) || timing == nil || timing.HTTPPhase != test.phase || timing.HTTPFailure != test.failure {
				t.Fatalf("timing = %+v, error = %v", timing, err)
			}
			if timing.ConnectionMS == nil || timing.RequestWrittenMS == nil || timing.DeadlineRemainingMS == nil || timing.ResponseBodyMS != nil ||
				(timing.FirstResponseByteMS != nil) != test.flush || (timing.ResponseHeadersMS != nil) != test.flush {
				t.Fatalf("wrong observed milestones: %+v", timing)
			}
		})
	}
}
