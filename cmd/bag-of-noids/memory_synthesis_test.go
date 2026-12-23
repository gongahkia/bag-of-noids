package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gongahkia/bag-of-noids/internal/config"
	"github.com/gongahkia/bag-of-noids/internal/knowledge"
	"github.com/gongahkia/bag-of-noids/internal/memory"
	"github.com/gongahkia/bag-of-noids/internal/memorysynthesis"
	sharedusage "github.com/gongahkia/bag-of-noids/internal/usage"
	"github.com/gongahkia/bag-of-noids/internal/workrun"
)

func TestSynthesisUsesConfiguredProviderAndSharedBudgetAndRespectsOptOut(t *testing.T) {
	for _, mode := range []string{"auto", "off", "paused"} {
		t.Run(mode, func(t *testing.T) {
			state := t.TempDir()
			t.Setenv("BAG_OF_NOIDS_STATE_DIR", state)
			t.Setenv("BAG_OF_NOIDS_CONFIG_DIR", t.TempDir())
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				var request struct {
					Messages []struct{ Role, Content string }
					Tools    []any
				}
				if e := json.NewDecoder(r.Body).Decode(&request); e != nil {
					t.Error(e)
					w.WriteHeader(400)
					return
				}
				if len(request.Tools) != 0 {
					t.Error("background synthesis exposed tools")
				}
				var input struct {
					Sources   []struct{ ID, Text string } `json:"saved_sources"`
					Proposals []json.RawMessage           `json:"proposed_notes"`
				}
				for _, m := range request.Messages {
					if m.Role == "user" {
						_ = json.Unmarshal([]byte(m.Content), &input)
					}
				}
				if len(input.Sources) == 0 {
					t.Error("provider did not receive saved sources")
					w.WriteHeader(400)
					return
				}
				src := input.Sources[0]
				var output map[string]any
				if len(input.Proposals) > 0 {
					output = map[string]any{"supported": []any{map[string]any{"index": 0, "quotes": []any{map[string]string{"source": src.ID, "text": src.Text}}}}}
				} else {
					output = map[string]any{"notes": []any{map[string]any{"kind": "summary", "title": "Fixture memory synthesis", "body": "Saved fixture context is useful.", "sources": []string{src.ID}}}}
				}
				content, _ := json.Marshal(output)
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"role": "assistant", "content": string(content)}, "finish_reason": "stop"}}, "usage": map[string]int{"prompt_tokens": 100, "completion_tokens": 30}})
			}))
			defer server.Close()
			settings := config.Default()
			settings.Defaults = config.Defaults{Provider: "fixture", Model: "fixture"}
			settings.CustomProviders = []config.CustomProvider{{ID: "fixture", BaseURL: server.URL, Models: []string{"fixture"}, DefaultModel: "fixture"}}
			if mode == "off" {
				settings.Desktop.MemorySynthesis = "off"
			}
			store, _ := config.DefaultStore()
			if e := store.Save(settings); e != nil {
				t.Fatal(e)
			}
			mem, _ := memory.Open(state)
			for i := 0; i < memorysynthesis.MinItems; i++ {
				if _, e := mem.Add("note", fmt.Sprintf("Saved fixture detail %d.", i), "", "User", time.Time{}); e != nil {
					t.Fatal(e)
				}
			}
			ledger, _ := sharedusage.Open(state)
			if mode == "paused" {
				if e := ledger.SavePolicy(sharedusage.Policy{Paused: true}); e != nil {
					t.Fatal(e)
				}
			}
			e := runDueMemorySynthesis(context.Background(), state, time.Now())
			if mode == "auto" {
				if e != nil || calls.Load() != 6 {
					t.Fatal("automatic threshold did not invoke selected provider", e, calls.Load())
				}
				notes, _ := knowledge.Open(state)
				all, _ := notes.ListAllNotes()
				if len(all) != 3 {
					t.Fatal("automatic notes not saved", len(all))
				}
				snapshot, e := ledger.Snapshot(time.Now())
				if e != nil || snapshot.Categories["memory_synthesis"] != 6 {
					t.Fatal("background calls escaped shared usage", snapshot, e)
				}
			} else if calls.Load() != 0 {
				t.Fatal("disabled or paused synthesis contacted provider", calls.Load())
			} else if mode == "paused" && e == nil {
				t.Fatal("paused usage was ignored")
			}
		})
	}
}

func TestSynthesisCanBeInspectedAndTurnedOffInChat(t *testing.T) {
	c := followupControllerForTest(t)
	if _, e := c.Inspect(context.Background(), workrun.AppQuery{Topic: "memory_synthesis"}); e != nil {
		t.Fatal(e)
	}
	change, e := c.Prepare(context.Background(), workrun.AppChange{Setting: "memory_synthesis", Value: json.RawMessage(`{"mode":"off","expected_mode":"auto"}`)})
	if e != nil {
		t.Fatal(e)
	}
	if change.Review {
		t.Fatal("turning off requires approval")
	}
	if _, e = change.Apply(context.Background()); e != nil {
		t.Fatal(e)
	}
	s, e := c.settings.Load()
	if e != nil || s.Desktop.SynthesisMode() != "off" {
		t.Fatal("mode not saved", s, e)
	}
	if _, e = change.Apply(context.Background()); e == nil {
		t.Fatal("stale settings update allowed")
	}
}
