package agent

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"
)

type fallbackStub struct {
	name     string
	errs     []error
	calls    int
	seen     []TurnRequest
	stream   string
	noImages bool
}

func (s *fallbackStub) Complete(_ context.Context, r TurnRequest) (Turn, error) {
	s.calls++
	s.seen = append(s.seen, r)
	if len(s.errs) > 0 {
		err := s.errs[0]
		s.errs = s.errs[1:]
		if err != nil {
			return Turn{}, err
		}
	}
	return Turn{Text: s.name, ProviderData: json.RawMessage(`{"from":"` + s.name + `"}`)}, nil
}

func (s *fallbackStub) CompleteStream(ctx context.Context, r TurnRequest, delta func(string)) (Turn, error) {
	if s.stream != "" {
		delta(s.stream)
	}
	return s.Complete(ctx, r)
}

func (s *fallbackStub) SupportsVisualInput() bool { return !s.noImages }

type stubUnavailable struct{}

func (stubUnavailable) Error() string             { return "plan exhausted" }
func (stubUnavailable) ProviderUnavailable() bool { return true }

func fallbackSetup(primaryErrs ...error) (*FallbackModel, *fallbackStub, *fallbackStub, *time.Time) {
	clock := time.Unix(1_800_000_000, 0)
	primary, backup := &fallbackStub{name: "primary", errs: primaryErrs}, &fallbackStub{name: "backup"}
	return &FallbackModel{Primary: NamedModel{"Primary", primary}, Fallbacks: []NamedModel{{"Backup", backup}}, Now: func() time.Time { return clock }}, primary, backup, &clock
}

func TestFallbackSwitchesAtOnceForAnExhaustedPlanAndReportsIt(t *testing.T) {
	model, primary, backup, clock := fallbackSetup(stubUnavailable{})
	var notices []string
	ctx := WithFallbackReporter(context.Background(), func(text string) { notices = append(notices, text) })
	history := TurnRequest{Messages: []Message{{Role: RoleUser, Content: "hi"}, {Role: RoleAgent, Content: "earlier", ProviderData: json.RawMessage(`{"response_id":"r1"}`)}}}
	turn, err := model.Complete(ctx, history)
	if err != nil || turn.Text != "backup" || len(turn.ProviderData) != 0 {
		t.Fatalf("turn=%+v err=%v", turn, err)
	}
	if len(notices) != 1 || notices[0] != "Used Backup because Primary was unavailable" {
		t.Fatalf("notices=%q", notices)
	}
	if backup.seen[0].Messages[1].ProviderData != nil || history.Messages[1].ProviderData == nil {
		t.Fatal("the backup must not read the primary's provider state, and the caller's history stays unchanged")
	}
	if _, err := model.Complete(ctx, history); err != nil || primary.calls != 1 || backup.calls != 2 {
		t.Fatalf("an unavailable primary should rest during the cooldown: primary=%d backup=%d err=%v", primary.calls, backup.calls, err)
	}
	*clock = clock.Add(fallbackCooldown + time.Second)
	if turn, _ := model.Complete(ctx, history); turn.Text != "primary" {
		t.Fatalf("after the cooldown the chosen model serves again, got %q", turn.Text)
	}
}

func TestFallbackWaitsForATransientFailureToRepeat(t *testing.T) {
	limited := ProviderHTTPError{Status: 429, Err: errors.New("rate limited")}
	model, primary, backup, _ := fallbackSetup(limited, limited)
	if _, err := model.Complete(context.Background(), TurnRequest{}); err == nil || backup.calls != 0 {
		t.Fatalf("a first rate limit goes back to the runner's own retry: err=%v backup=%d", err, backup.calls)
	}
	if turn, err := model.Complete(context.Background(), TurnRequest{}); err != nil || turn.Text != "backup" || primary.calls != 2 {
		t.Fatalf("a repeated rate limit uses the backup: turn=%+v err=%v", turn, err)
	}
}

func TestFallbackLeavesRequestErrorsCancellationAndStreamedTextAlone(t *testing.T) {
	for name, err := range map[string]error{
		"bad request": ProviderHTTPError{Status: 400, Err: errors.New("bad")},
		"malformed":   MalformedToolCallError{Err: errors.New("bad json")},
		"empty":       EmptyModelOutput{Reason: "stop"},
	} {
		model, _, backup, _ := fallbackSetup(err)
		if _, got := model.Complete(context.Background(), TurnRequest{}); got == nil || backup.calls != 0 {
			t.Errorf("%s: a different model would repeat this error; backup calls=%d", name, backup.calls)
		}
	}
	model, _, backup, _ := fallbackSetup(stubUnavailable{})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := model.Complete(ctx, TurnRequest{}); err == nil || backup.calls != 0 {
		t.Fatal("a cancelled step never moves to a backup")
	}
	model, primary, backup, _ := fallbackSetup(stubUnavailable{})
	primary.stream = "partial"
	if _, err := model.CompleteStream(context.Background(), TurnRequest{}, func(string) {}); err == nil || backup.calls != 0 {
		t.Fatal("after text has streamed, a backup would duplicate it")
	}
}

func TestFallbackKeepsComputerUseAndImagesOnCapableModels(t *testing.T) {
	model, _, backup, _ := fallbackSetup(stubUnavailable{})
	if _, err := model.Complete(context.Background(), TurnRequest{Computer: &ComputerUse{}}); err == nil || backup.calls != 0 {
		t.Fatal("computer control never moves to a backup")
	}
	model, _, backup, _ = fallbackSetup(stubUnavailable{})
	backup.noImages = true
	images := TurnRequest{Messages: []Message{{Role: RoleUser, Images: []Image{{MediaType: "image/png"}}}}}
	if _, err := model.Complete(context.Background(), images); err == nil || backup.calls != 0 {
		t.Fatal("a backup without image input is skipped for a step with images")
	}
}
