package memorysynthesis

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/gongahkia/bag-of-noids/internal/agent"
	"github.com/gongahkia/bag-of-noids/internal/knowledge"
	"github.com/gongahkia/bag-of-noids/internal/memory"
	"github.com/gongahkia/bag-of-noids/internal/suggestion"
)

type synthesisModel struct {
	calls       int
	requests    []agent.TurnRequest
	kind        string
	hook        func()
	invalid     bool
	badQuote    bool
	unsupported bool
}

func (m *synthesisModel) Complete(_ context.Context, r agent.TurnRequest) (agent.Turn, error) {
	m.calls++
	m.requests = append(m.requests, r)
	if m.hook != nil {
		m.hook()
	}
	var input struct {
		Sources   []source  `json:"saved_sources"`
		Proposals []insight `json:"proposed_notes"`
	}
	if e := json.Unmarshal([]byte(r.Messages[0].Content), &input); e != nil {
		return agent.Turn{}, e
	}
	if r.System == verificationPrompt {
		if m.unsupported {
			return agent.Turn{Text: `{"supported":[]}`}, nil
		}
		quotes := []map[string]string{}
		for _, id := range input.Proposals[0].Sources {
			for _, source := range input.Sources {
				if source.ID == id {
					quote := source.Text[:min(len(source.Text), 60)]
					if m.badQuote {
						quote = "This text does not exist in the saved source."
					}
					quotes = append(quotes, map[string]string{"source": id, "text": quote})
				}
			}
		}
		data, _ := json.Marshal(map[string]any{"supported": []any{map[string]any{"index": 0, "quotes": quotes}}})
		return agent.Turn{Text: string(data)}, nil
	}
	ids := sourceIDs(input.Sources)
	if len(ids) > 8 {
		ids = ids[:8]
	}
	if m.invalid {
		ids = []string{"mem-unknown"}
	}
	kind := m.kind
	if kind == "" {
		kind = "summary"
	}
	data, _ := json.Marshal(map[string]any{"notes": []insight{{Kind: kind, Title: "Reusable fixture synthesis", Body: "Fixture saved context remains useful.", Sources: ids}}})
	return agent.Turn{Text: string(data)}, nil
}
func (m *synthesisModel) SupportsVisualInput() bool { return false }
func seed(t *testing.T, state string, count int, scope string) []memory.Record {
	t.Helper()
	store, e := memory.Open(state)
	if e != nil {
		t.Fatal(e)
	}
	records := []memory.Record{}
	for i := 0; i < count; i++ {
		r, e := store.Add("note", fmt.Sprintf("Project fixture detail %d has verified user context.", i), scope, "User", time.Time{})
		if e != nil {
			t.Fatal(e)
		}
		records = append(records, r)
	}
	return records
}
func options(m *synthesisModel) Options {
	return Options{Mode: "auto", Now: time.Now().UTC(), Model: func() (agent.Model, error) { return m, nil }}
}

func TestThresholdDoesNotCallModelAndOffDoesNotScan(t *testing.T) {
	state := t.TempDir()
	seed(t, state, MinItems-1, "")
	s, _ := Open(state)
	model := &synthesisModel{}
	r, e := s.Run(context.Background(), options(model))
	if e != nil || model.calls != 0 || r.Status != "below threshold" {
		t.Fatal(r, e, model.calls)
	}
	o := options(model)
	o.Mode = "off"
	o.Check = func(context.Context) error { t.Fatal("disabled synthesis inspected sources"); return nil }
	if _, e = s.Run(context.Background(), o); e != nil {
		t.Fatal(e)
	}
}
func TestAutomaticSynthesisPreservesOriginalsAndIsRecallableUntilSourceChanges(t *testing.T) {
	state := t.TempDir()
	original := seed(t, state, MinItems, "")
	s, _ := Open(state)
	model := &synthesisModel{}
	o := options(model)
	r, e := s.Run(context.Background(), o)
	if e != nil || model.calls != 6 || len(r.Notes) != 3 || r.Status != "completed" {
		t.Fatal(r, e, model.calls)
	}
	mem, _ := memory.Open(state)
	after, _ := mem.ListAll(false)
	if len(after) != len(original) {
		t.Fatal("original memories changed")
	}
	notes, _ := knowledge.Open(state)
	hits, e := notes.SearchNotes("fixture synthesis", "", 8)
	if e != nil || len(hits) == 0 {
		t.Fatal("automatic notes not recalled", hits, e)
	}
	note, e := notes.LoadNote(r.Notes[0])
	if e != nil || len(note.Dependencies) == 0 {
		t.Fatal(note, e)
	}
	dep := note.Dependencies[0]
	prior, e := mem.Inspect(dep.ID)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = mem.Correct(prior.ID, "The user corrected the saved detail.", "User"); e != nil {
		t.Fatal(e)
	}
	invalid, e := notes.LoadNote(note.ID)
	if e != nil || invalid.SourceIssue == "" {
		t.Fatal("stale synthesis remained valid", invalid, e)
	}
	if _, e = s.Run(context.Background(), o); e != nil || model.calls != 6 {
		t.Fatal("daily cooldown bypassed", e, model.calls)
	}
}
func TestReviewModeKeepsDraftsOutOfRecallAndDoesNotRepeatUnchangedInputs(t *testing.T) {
	state := t.TempDir()
	seed(t, state, MinItems, "")
	s, _ := Open(state)
	m := &synthesisModel{}
	o := options(m)
	o.Mode = "review"
	r, e := s.Run(context.Background(), o)
	if e != nil || len(r.Suggestions) != 3 || len(r.Notes) != 0 {
		t.Fatal(r, e)
	}
	notes, _ := knowledge.Open(state)
	all, _ := notes.ListAllNotes()
	if len(all) != 0 {
		t.Fatal("draft became active")
	}
	queue, _ := suggestion.Open(state)
	for _, id := range r.Suggestions {
		if _, e = queue.Resolve(id, "reject", nil); e != nil {
			t.Fatal(e)
		}
	}
	o.Now = o.Now.Add(Interval + time.Minute)
	if _, e = s.Run(context.Background(), o); e != nil || m.calls != 3 {
		t.Fatal("unchanged sources reprocessed", e, m.calls)
	}
	q, e := queue.List("pending")
	if e != nil || len(q) != 0 {
		t.Fatal("rejected drafts recreated", q, e)
	}
}
func TestSynthesisDiscardsChangedSourcesAndOptOutBeforePublication(t *testing.T) {
	for _, change := range []string{"memory", "optout", "citation"} {
		t.Run(change, func(t *testing.T) {
			state := t.TempDir()
			seed(t, state, MinItems, "")
			s, _ := Open(state)
			m := &synthesisModel{}
			o := options(m)
			disabled := false
			m.hook = func() {
				if m.requests[len(m.requests)-1].System != verificationPrompt {
					return
				}
				if change == "memory" {
					mem, _ := memory.Open(state)
					var input struct {
						Sources []source `json:"saved_sources"`
					}
					json.Unmarshal([]byte(m.requests[len(m.requests)-1].Messages[0].Content), &input)
					if e := mem.Forget(input.Sources[0].ID); e != nil {
						t.Fatal(e)
					}
				} else if change == "optout" {
					disabled = true
				}
			}
			if change == "citation" {
				m.invalid = true
			}
			o.Check = func(context.Context) error {
				if disabled {
					return errors.New("disabled")
				}
				return nil
			}
			r, e := s.Run(context.Background(), o)
			if e == nil || r.Status != "deferred" {
				t.Fatal("unsafe result published", r, e)
			}
			notes, _ := knowledge.Open(state)
			all, _ := notes.ListAllNotes()
			if len(all) != 0 {
				t.Fatal("result published after invalidation")
			}
			if r.NextAttempt.IsZero() {
				t.Fatal("failure lost cooldown")
			}
		})
	}
}
func TestByteThresholdAndGoalsStaySeparate(t *testing.T) {
	state := t.TempDir()
	mem, _ := memory.Open(state)
	scope := "goal-" + strings.Repeat("a", 24)
	for i := 0; i < 10; i++ {
		goal := ""
		if i >= 5 {
			goal = scope
		}
		if _, e := mem.Add("note", fmt.Sprintf("Detail %d: ", i)+strings.Repeat("x", 3500), goal, "User", time.Time{}); e != nil {
			t.Fatal(e)
		}
	}
	s, _ := Open(state)
	m := &synthesisModel{}
	r, e := s.Run(context.Background(), options(m))
	if e != nil || m.calls != 4 || r.EligibleBytes < MinBytes {
		t.Fatal(r, e, m.calls)
	}
	for _, request := range m.requests {
		var data struct {
			Sources []source `json:"saved_sources"`
		}
		json.Unmarshal([]byte(request.Messages[0].Content), &data)
		for _, v := range data.Sources {
			if v.Scope != data.Sources[0].Scope {
				t.Fatal("goals mixed")
			}
		}
	}
}

func TestAutomaticSynthesisKeepsUnsupportedClaimsAndFabricatedQuotesOutOfRecall(t *testing.T) {
	for _, test := range []struct {
		name  string
		model synthesisModel
	}{
		{name: "unsupported", model: synthesisModel{unsupported: true}},
		{name: "fabricated quotation", model: synthesisModel{badQuote: true}},
	} {
		t.Run(test.name, func(t *testing.T) {
			state := t.TempDir()
			seed(t, state, MinItems, "")
			s, err := Open(state)
			if err != nil {
				t.Fatal(err)
			}
			report, err := s.Run(context.Background(), options(&test.model))
			if err != nil || len(report.Notes) != 0 || len(report.Suggestions) != 3 || test.model.calls != 6 {
				t.Fatal("unverified notes became active", report, err)
			}
		})
	}
}
func TestConflictsStillNeedReviewInAutomaticMode(t *testing.T) {
	state := t.TempDir()
	seed(t, state, MinItems, "")
	s, _ := Open(state)
	m := &synthesisModel{kind: "conflict"}
	r, e := s.Run(context.Background(), options(m))
	if e != nil || len(r.Notes) != 0 || len(r.Suggestions) == 0 {
		t.Fatal("conflict became active", r, e)
	}
}
func TestSynthesisCallAndEstimatedTokenLimits(t *testing.T) {
	m := &synthesisModel{}
	b := &synthesisBudget{Model: m, remaining: 1}
	if _, e := b.Complete(context.Background(), agent.TurnRequest{}); !errors.Is(e, agent.ErrBudget) || m.calls != 0 {
		t.Fatal("token budget bypassed", e)
	}
	b.remaining = 200000
	b.calls = 8
	if _, e := b.Complete(context.Background(), agent.TurnRequest{}); !errors.Is(e, agent.ErrBudget) {
		t.Fatal("request budget bypassed")
	}
}

func TestLargeSavedNoteTriggersSynthesisWithoutFortyItems(t *testing.T) {
	state := t.TempDir()
	notes, e := knowledge.Open(state)
	if e != nil {
		t.Fatal(e)
	}
	original, e := notes.AddNote("Large original note", strings.Repeat("Recorded project context. ", 1600), "")
	if e != nil {
		t.Fatal(e)
	}
	s, e := Open(state)
	if e != nil {
		t.Fatal(e)
	}
	model := &synthesisModel{}
	r, e := s.Run(context.Background(), options(model))
	if e != nil || len(r.Notes) != 1 || r.EligibleItems != 1 || r.EligibleBytes < MinBytes {
		t.Fatal("large note did not trigger", r, e)
	}
	derived, e := notes.LoadNote(r.Notes[0])
	if e != nil || derived.Dependencies[0].Revision != original.SourceRevision() {
		t.Fatal("large source revision not pinned", derived, e)
	}
	current, e := notes.LoadNote(original.ID)
	if e != nil || current.Body != original.Body {
		t.Fatal("original note changed", e)
	}
}

func TestOversizedSourceDoesNotBlockFittingSavedNotes(t *testing.T) {
	state := t.TempDir()
	notes, err := knowledge.Open(state)
	if err != nil {
		t.Fatal(err)
	}
	large, err := notes.AddNote("An oversized note", strings.Repeat("Recorded context. ", 2200), "")
	if err != nil {
		t.Fatal(err)
	}
	small, err := notes.AddNote("A small note", "A short original fact.", "")
	if err != nil {
		t.Fatal(err)
	}
	store, err := Open(state)
	if err != nil {
		t.Fatal(err)
	}
	model := &synthesisModel{}
	config := options(model)
	config.Model = func() (agent.Model, error) {
		return agent.WithContextPolicy(model, agent.ContextPolicy{Window: 8192, OutputReserve: 1024}), nil
	}
	report, err := store.Run(context.Background(), config)
	if err != nil || len(report.Notes) != 1 || report.OversizedSources != 1 || report.Status != "needs larger context" {
		t.Fatal("large source starved fitting sources", report, err)
	}
	derived, err := notes.LoadNote(report.Notes[0])
	if err != nil || len(derived.Dependencies) != 1 || derived.Dependencies[0].ID != small.ID {
		t.Fatal(derived, err)
	}
	original, err := notes.LoadNote(large.ID)
	if err != nil || original.SourceRevision() != large.SourceRevision() {
		t.Fatal("oversized source was changed", err)
	}
}
