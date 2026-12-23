package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gongahkia/bag-of-noids/internal/agent"
	"github.com/gongahkia/bag-of-noids/internal/eval"
	"github.com/gongahkia/bag-of-noids/internal/noids"
	"github.com/gongahkia/bag-of-noids/internal/workapp"
	"github.com/gongahkia/bag-of-noids/internal/workrun"
)

// drawnFor stands in for the model: every purpose gets a line that names it.
func drawnFor(t *testing.T) {
	artist := noidArtist
	t.Cleanup(func() { noidArtist = artist })
	noidArtist = func(_ context.Context, _ string, _ lookOptions, noid noids.Noid, _ []noids.Noid) (noidLine, error) {
		return noidLine{Points: "10 10, 90 90, 10 90", Reason: "for " + noid.Purpose}, nil
	}
}

func noidFixture(t *testing.T) (string, noids.Store) {
	t.Helper()
	drawnFor(t)
	look := t.TempDir()
	if err := os.WriteFile(filepath.Join(look, "look-options.json"), []byte(lookOptionsFixture), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("BAG_OF_NOIDS_LOOK_FILE", filepath.Join(look, "avatar.json"))
	state := t.TempDir()
	store, err := noids.Open(state)
	if err != nil {
		t.Fatal(err)
	}
	return state, store
}

func noidAction(t *testing.T, screen workapp.ControlScreen, label string) workapp.ControlAction {
	t.Helper()
	for _, action := range screen.Actions {
		if action.Label == label {
			return action
		}
	}
	t.Fatalf("no %q on the page", label)
	return workapp.ControlAction{}
}

func TestNoidsPageAddsChangesAndRemoves(t *testing.T) {
	state, store := noidFixture(t)
	press := func(action workapp.ControlAction, typed ...string) workapp.ControlScreen {
		t.Helper()
		screen, err := noidsControl(t.Context(), state, action.Action, append(append([]string{}, action.Args...), typed...))
		if err != nil {
			t.Fatal(action.Label, err)
		}
		return screen
	}
	page := press(workapp.ControlAction{Action: "status"})
	page = press(noidAction(t, page, "Add Research"))
	research := noidAction(t, page, "Research")
	if research.Group != "Your noids" || research.Look["line"] != "magnifier" || research.Look["reason"] == "" || research.Look["color"] == "" {
		t.Fatalf("research = %+v", research)
	}
	page = press(noidAction(t, page, "Make a noid"), "Chef", "Plans meals.", "")
	if page.Panel.Title != "Chef" {
		t.Fatalf("a new noid does not open: %q", page.Panel.Title)
	}
	page = press(noidAction(t, page, "Name"), "Cook")
	saved := store.Find("noid_chef")
	if saved == nil || saved.Name != "Cook" || saved.Look["reason"] != "for Plans meals." || saved.Look["line"] != "" || saved.Look["color"] == research.Look["color"] {
		t.Fatalf("saved = %+v", saved)
	}
	color := saved.Look["color"]
	page = press(noidAction(t, page, "What it’s for"), "Bakes sourdough.")
	if saved = store.Find("noid_chef"); saved.Look["reason"] != "for Bakes sourdough." || saved.Look["color"] != color {
		t.Fatalf("a new purpose keeps the old line: %+v", saved.Look)
	}
	noidArtist = func(context.Context, string, lookOptions, noids.Noid, []noids.Noid) (noidLine, error) {
		return noidLine{}, errors.New("no model")
	}
	again := noidAction(t, page, "Draw it again")
	if _, err := noidsControl(t.Context(), state, again.Action, again.Args); err == nil || store.Find("noid_chef").Look["points"] == "" {
		t.Fatal("a failed drawing is not said, or lost the old line")
	}
	press(workapp.ControlAction{Action: "add"}, "Plain", "Does things.", "")
	if plain := store.Find("noid_plain"); plain == nil || plain.Look["line"] == "" {
		t.Fatalf("a noid is lost for want of a drawing: %+v", plain)
	}
	remove := noidAction(t, page, "Remove noid")
	if !remove.Review {
		t.Fatal("removing asks nothing")
	}
	press(remove)
	if store.Find("noid_chef") != nil || store.Find("noid_research") == nil {
		t.Fatal("the wrong noid was removed")
	}
	if _, err := noidsControl(t.Context(), state, "set", []string{"noid_research", "stale", "name", "x"}); err == nil {
		t.Fatal("a page that is out of date still saves")
	}
}

func TestChatMakesANoidAfterItsWordsAreReviewed(t *testing.T) {
	state, store := noidFixture(t)
	controller := appController{stateDir: state}
	prepare := func(value string) (workrun.AppMutation, error) {
		return controller.Prepare(t.Context(), workrun.AppChange{Setting: "noid", Value: json.RawMessage(value)})
	}
	mutation, err := prepare(`{"action":"create","name":"Scout","purpose":"Looks things up.","instructions":"Compare sources."}`)
	if err != nil || !mutation.Review || store.Find("noid_scout") != nil {
		t.Fatalf("create = %+v %v", mutation, err)
	}
	if _, err := mutation.Apply(t.Context()); err != nil {
		t.Fatal(err)
	}
	scout := store.Find("noid_scout")
	if scout == nil || scout.Look["reason"] != "for Looks things up." || scout.Look["color"] == "" {
		t.Fatalf("scout = %+v", scout)
	}
	if _, err := prepare(`{"action":"update","id":"noid_scout","expected_digest":"` + scout.Digest() + `","look":{"color":"#ff0000"}}`); err == nil || err.Error() != lookFixed {
		t.Fatalf("a look can be changed: %v", err)
	}
	mutation, err = prepare(`{"action":"update","id":"noid_scout","expected_digest":"` + scout.Digest() + `","purpose":"Watches prices."}`)
	if err != nil || !mutation.Review {
		t.Fatalf("update = %+v %v", mutation, err)
	}
	if _, err := mutation.Apply(t.Context()); err != nil || store.Find("noid_scout").Look["reason"] != "for Watches prices." {
		t.Fatalf("a new purpose keeps the old line: %v", err)
	}
	if _, err := prepare(`{"action":"remove","id":"noid_scout","expected_digest":"` + scout.Digest() + `"}`); err == nil {
		t.Fatal("an old digest removes a changed noid")
	}
	for _, value := range []string{`{"action":"create","name":"x"}`, `{"action":"create","name":"x","purpose":"y","look":{"line":"wave"}}`, `{"action":"create","name":"x","purpose":"y","tools":["shell"]}`} {
		if _, err := prepare(value); err == nil {
			t.Errorf("%s was accepted", value)
		}
	}
	view, err := controller.inspectNoids()
	data, _ := json.Marshal(view)
	if err != nil || !strings.Contains(string(data), "noid_scout") || !strings.Contains(string(data), "can't be changed") {
		t.Fatalf("topic = %s %v", data, err)
	}
}

func TestALineIsCheckedBeforeItIsKept(t *testing.T) {
	var options lookOptions
	if err := json.Unmarshal([]byte(lookOptionsFixture), &options); err != nil {
		t.Fatal(err)
	}
	noid := noids.Noid{ID: "noid_vet", Name: "Vet", Purpose: "Keeps up with Biscuit's vet visits."}
	for _, test := range []struct {
		answer string
		good   bool
	}{
		{`{"line":"","points":"10 80, 50 10!, 90 80, 10 80","reason":"This line is a paw print, for Biscuit."}`, true},
		{`{"line":"clock","points":"","reason":"a clock"}`, true},
		{`{"line":"clock","points":"10 80, 50 10!, 90 80","reason":"both"}`, false},
		{`{"line":"","points":"","reason":"neither"}`, false},
		{`{"line":"","points":"10 80, 500 10, 90 80","reason":"outside"}`, false},
		{`{"line":"","points":"10 10, 12 12, 14 10","reason":"tiny"}`, false},
		{`{"line":"","points":"10 80, <script>, 90 80","reason":"not a point"}`, false},
		{`{"line":"knot","points":"","reason":"stands for no job"}`, false},
		{`{"line":"clock","points":"","reason":""}`, false},
	} {
		model := &eval.ScriptedModel{Turns: []agent.Turn{{Text: test.answer}, {Text: test.answer}}}
		line, err := completeLine(t.Context(), model, options, noid, nil)
		if (err == nil) != test.good {
			t.Errorf("%s = %+v %v", test.answer, line, err)
		}
		if test.good && (strings.HasSuffix(line.Reason, ".") || strings.HasPrefix(line.Reason, "This")) {
			t.Errorf("reason = %q", line.Reason)
		}
	}
}

func TestThePersonsNoidBecomesWhatItIsCalled(t *testing.T) {
	var options lookOptions
	if err := json.Unmarshal([]byte(lookOptionsFixture), &options); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct{ answer, points string }{
		{`{"line":"","points":"10 80, 50 10!, 90 80, 10 80","reason":"a loaf","color":"#c4460b"}`, "10 80, 50 10!, 90 80, 10 80"},
		{`{"line":"clock","points":"","reason":"a clock","color":"#c4460b"}`, "10 10, 90 90, 10 90"},
		{`{"line":"clock","points":"","reason":"a clock","color":"#ffffff"}`, ""},
	} {
		model := &eval.ScriptedModel{Turns: []agent.Turn{{Text: test.answer}, {Text: test.answer}}}
		line, err := completeOwnLine(t.Context(), model, options, "Loafy", "")
		if (err == nil) != (test.points != "") || line.Points != test.points || line.Line != "" {
			t.Errorf("%s = %+v %v", test.answer, line, err)
		}
	}
}
