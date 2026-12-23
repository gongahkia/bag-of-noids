package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gongahkia/bag-of-noids/internal/noids"
	"github.com/gongahkia/bag-of-noids/internal/workapp"
	"github.com/gongahkia/bag-of-noids/internal/workrun"
)

func noidFixture(t *testing.T) (string, noids.Store) {
	t.Helper()
	look := t.TempDir()
	options := `{"choices":{"shape":[{"id":"pebble","label":"Pebble"},{"id":"star","label":"Star"}],"eyes":[{"id":"bars","label":"Bars"}]},"colors":[{"id":"#ff6a3d","label":"Persimmon","goes_with":"#ffc145"},{"id":"#3d6bff","label":"Cobalt","goes_with":"#62d6ff"}],"default":{"shape":"pebble"},"name_length":24}`
	if err := os.WriteFile(filepath.Join(look, "look-options.json"), []byte(options), 0600); err != nil {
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
	if research.Group != "Your noids" || research.Look["shape"] == "" || research.Look["color"] == "" {
		t.Fatalf("research = %+v", research)
	}
	page = press(noidAction(t, page, "Make a noid"), "Chef", "Plans meals.", "")
	if page.Panel.Title != "Chef" {
		t.Fatalf("a new noid does not open: %q", page.Panel.Title)
	}
	page = press(noidAction(t, page, "Name"), "Cook")
	page = press(noidAction(t, page, "Shape: Star"))
	page = press(noidAction(t, page, "Colour: Cobalt"))
	saved := store.Find("noid_chef")
	if saved == nil || saved.Name != "Cook" || saved.Look["shape"] != "star" || saved.Look["color"] != "#3d6bff" || saved.Look["accent"] != "#62d6ff" {
		t.Fatalf("saved = %+v", saved)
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
	mutation, err := prepare(`{"action":"create","name":"Scout","purpose":"Looks things up.","instructions":"Compare sources.","look":{"shape":"star"}}`)
	if err != nil || !mutation.Review || store.Find("noid_scout") != nil {
		t.Fatalf("create = %+v %v", mutation, err)
	}
	if _, err := mutation.Apply(t.Context()); err != nil {
		t.Fatal(err)
	}
	scout := store.Find("noid_scout")
	if scout == nil || scout.Look["shape"] != "star" || scout.Look["color"] == "" {
		t.Fatalf("scout = %+v", scout)
	}
	color := "#3d6bff"
	if scout.Look["color"] == color {
		color = "#ff6a3d"
	}
	mutation, err = prepare(`{"action":"update","id":"noid_scout","expected_digest":"` + scout.Digest() + `","look":{"color":"` + color + `"}}`)
	if err != nil || mutation.Review {
		t.Fatalf("a look needs no review: %+v %v", mutation, err)
	}
	if _, err := mutation.Apply(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := prepare(`{"action":"remove","id":"noid_scout","expected_digest":"` + scout.Digest() + `"}`); err == nil {
		t.Fatal("an old digest removes a changed noid")
	}
	for _, value := range []string{`{"action":"create","name":"x"}`, `{"action":"create","name":"x","purpose":"y","look":{"shape":"pizza"}}`, `{"action":"create","name":"x","purpose":"y","tools":["shell"]}`} {
		if _, err := prepare(value); err == nil {
			t.Errorf("%s was accepted", value)
		}
	}
	view, err := controller.inspectNoids()
	data, _ := json.Marshal(view)
	if err != nil || !strings.Contains(string(data), "noid_scout") || !strings.Contains(string(data), "look_options") {
		t.Fatalf("topic = %s %v", data, err)
	}
}
