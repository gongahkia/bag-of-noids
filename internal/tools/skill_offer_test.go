package tools

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/gongahkia/hot-cross-buns/internal/knowledge"
	"github.com/gongahkia/hot-cross-buns/internal/suggestion"
)

func TestConversationalSkillUsesOneScopedQuestion(t *testing.T) {
	for _, outcome := range []string{"yes", "no", "cancel", "interrupted", "conflicting"} {
		t.Run(outcome, func(t *testing.T) {
			state := t.TempDir()
			store, _ := knowledge.Open(state)
			queue, _ := suggestion.Open(state)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			calls := 0
			offer := &SkillOffer{UserMessage: "Make that a reusable skill.", Review: func(_ context.Context, v any) (bool, error) {
				calls++
				question := v.(map[string]string)
				if question["name"] != "Brief" || question["instructions"] != "Find the release dates." || question["action"] != "save_skill" || question["setting"] != "memory" {
					t.Fatal(question)
				}
				if list, err := store.ListSkills(false); err != nil || len(list) > 0 {
					t.Fatal("saved before answer")
				}
				switch outcome {
				case "cancel":
					cancel()
				case "interrupted":
					return true, errors.New("owner gone")
				case "conflicting":
					if _, err := store.ReviewTextSkill("create", "", "", "Brief", "Owner version"); err != nil {
						t.Fatal(err)
					}
				}
				return outcome != "no", nil
			}}
			tool := SuggestChange{SkillOffer: offer, Notes: &store, Store: queue, WorkID: "run-offer"}
			args := json.RawMessage(`{"kind":"skill","title":"Brief","body":"Find the release dates."}`)
			got, err := tool.Execute(ctx, args)
			if calls != 1 || (err == nil) != (outcome == "yes" || outcome == "no") {
				t.Fatal(calls, err)
			}
			if outcome == "no" && !strings.Contains(got.Content, "declined") {
				t.Fatal(got)
			}
			if outcome == "yes" && !strings.Contains(got.Content, `"status":"saved"`) {
				t.Fatal(got)
			}
			if _, err := tool.Execute(t.Context(), json.RawMessage(`{"kind":"skill","title":"Second try","body":"Try again."}`)); err == nil || calls != 1 {
				t.Fatal("offered twice")
			}
			list, err := store.ListSkills(false)
			if err != nil || (len(list) == 1) != (outcome == "yes" || outcome == "conflicting") {
				t.Fatal(list, err)
			}
			if len(list) == 1 {
				d, err := store.LoadSkill(list[0].ID)
				if err != nil || !d.StandaloneSkill() || !d.Enabled || (d.Body == "Owner version") != (outcome == "conflicting") {
					t.Fatal(d, err)
				}
			}
		})
	}
}

func TestConversationalSkillRefusesSecretsCommandsAndRefusals(t *testing.T) {
	store, _ := knowledge.Open(t.TempDir())
	o := &SkillOffer{UserMessage: "save this", Review: func(context.Context, any) (bool, error) { t.Fatal("unexpected review"); return true, nil }}
	for _, body := range []string{"password=fixture", "Authorization: bearer credential", "/approve", "load\u202eme", "", strings.Repeat("a", 4001)} {
		if _, err := o.ask(t.Context(), store, "Helpful skill", body); err == nil {
			t.Fatal("unsafe skill offered")
		}
	}
	o.UserMessage = "Please don't save this."
	if _, err := o.ask(t.Context(), store, "Summary", "Find the dates."); err == nil {
		t.Fatal("ignored refusal")
	}
}
