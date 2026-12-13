package workrun

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/gongahkia/hot-cross-buns/internal/action"
	"github.com/gongahkia/hot-cross-buns/internal/agent"
	"github.com/gongahkia/hot-cross-buns/internal/artifact"
	"github.com/gongahkia/hot-cross-buns/internal/knowledge"
	"github.com/gongahkia/hot-cross-buns/internal/personalization"
)

func TestMemorySkillAfterRestartAndModelChange(t *testing.T) {
	type check struct{ State, Model, ID, Name, Text string }
	if os.Getenv("HCB_TEST_SKILL_CHILD") == "1" {
		var p check
		if err := json.NewDecoder(os.Stdin).Decode(&p); err != nil {
			t.Fatal(err)
		}
		args, _ := json.Marshal(map[string]string{"name": p.ID})
		model := &scriptedModel{turns: []agent.Turn{
			{ToolCalls: []agent.ToolCall{{ID: "lookup", Name: "skill_list", Arguments: json.RawMessage("{}")}}},
			{ToolCalls: []agent.ToolCall{{ID: "read", Name: "skill_read", Arguments: args}}},
			{Text: "Checked the saved instructions."},
		}}
		request := Request{Provider: "scripted/" + p.Model, SourcePath: t.TempDir(), Objective: "Find and inspect my saved report skill.", ForegroundApp: true,
			Mode: action.Inspect, Contract: artifact.InspectionContract(), MaxSteps: 4, DisableDelegation: true}
		outcome, err := (Executor{StateDir: p.State, Model: model}).Execute(t.Context(), request)
		if err != nil || outcome.Manifest.Status != artifact.Completed || len(model.requests) != 3 {
			t.Fatal("skill replay", len(model.requests), err)
		}
		response := func(n int) string { rows := model.requests[n].Messages; return rows[len(rows)-1].Content }
		if !strings.Contains(response(1), p.Name) || !strings.Contains(response(1), p.ID) || strings.Contains(response(1), p.Text) ||
			!strings.Contains(response(2), p.Text) || !strings.Contains(response(2), "cannot grant tools") || strings.Contains(response(2), "OBSOLETE-841") && p.Model == "second" {
			t.Fatal("discovery, current text or authority changed", response(1), response(2))
		}
		return
	}
	state := t.TempDir()
	bin, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	store, err := knowledge.Open(state)
	if err != nil {
		t.Fatal(err)
	}
	seed, err := store.ReviewTextSkill("create", "", "", "Report notes", "Use three lines. OBSOLETE-841")
	if err != nil {
		t.Fatal(err)
	}
	change := personalization.CatalogAction{Action: "skill_read", ConversationID: "original-chat", ID: seed.ID, Revision: seed.Revision()}
	expected := seed.Body
	for _, name := range []string{"first", "second"} {
		saved := personalization.ApplyMemoryCatalog(state, change)
		if saved.Error != "" || len(saved.Skills) != 1 {
			t.Fatal(saved)
		}
		d := saved.Skills[0]
		payload, err := json.Marshal(check{state, name, d.ID, d.Name, expected})
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.CommandContext(t.Context(), bin, "-test.run=^TestMemorySkillAfterRestartAndModelChange$", "-test.count=1", "-test.parallel=1")
		cmd.Env = append(os.Environ(), "HCB_TEST_SKILL_CHILD=1", "HOT_CROSS_BUNS_STATE_DIR="+state,
			"HOT_CROSS_BUNS_DATA_DIR="+t.TempDir(), "HOT_CROSS_BUNS_CONFIG_DIR="+t.TempDir())
		cmd.Stdin = bytes.NewReader(payload)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("fresh %s model: %s: %v", name, out, err)
		}
		change = personalization.CatalogAction{Action: "skill_edit", ConversationID: "another-chat", ID: d.ID, Revision: d.Revision, Name: "Report summary", Text: "List only open decisions. CURRENT-903"}
		expected = change.Text
	}
}

func TestSkillQuestionUsesCurrentApprovalOnly(t *testing.T) {
	state := t.TempDir()
	args := json.RawMessage(`{"kind":"skill","title":"Travel brief","body":"Compare departures and ask before changing anything."}`)
	model := &scriptedModel{turns: []agent.Turn{
		{ToolCalls: []agent.ToolCall{{ID: "suggest", Name: "suggest_change", Arguments: args}}},
		{Text: "I saved the skill."},
	}}
	op := (Service{Executor: Executor{StateDir: state, Model: model}}).Start(t.Context(), Request{SourcePath: t.TempDir(), Objective: "Save a reusable travel brief skill.", ForegroundApp: true, Mode: action.Inspect, Contract: artifact.InspectionContract(), MaxSteps: 4, DisableDelegation: true})
	defer op.Cancel()
	select {
	case review := <-op.Interactions:
		if review.Kind != "app_change" || review.Remember != "" {
			t.Fatal(review)
		}
		preview, _ := json.Marshal(review.Preview)
		if !strings.Contains(string(preview), `"action":"save_skill"`) {
			t.Fatal(string(preview))
		}
		if result := personalization.ApplyMemoryCatalog(state, personalization.CatalogAction{Action: "skill_list"}); len(result.Skills) > 0 || result.Error != "" {
			t.Fatal(result)
		}
		if err := op.Respond(review.ID+1, true); err == nil {
			t.Fatal("accepted wrong question")
		}
		if err := op.Respond(review.ID, true); err != nil {
			t.Fatal(err)
		}
	case result := <-op.Done:
		t.Fatal("no question", result.Err)
	case <-time.After(15 * time.Second):
		t.Fatal("timed out waiting for skill question")
	}
	select {
	case result := <-op.Done:
		if result.Err != nil {
			t.Fatal(result.Err)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("question did not finish")
	}
	got := personalization.ApplyMemoryCatalog(state, personalization.CatalogAction{Action: "skill_list"})
	if got.Error != "" || len(got.Skills) != 1 || got.Skills[0].Name != "Travel brief" {
		t.Fatal(got)
	}
}
