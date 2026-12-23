package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gongahkia/bag-of-noids/internal/workrun"
)

// A throwaway web folder with the options the web app writes at start.
func lookFixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	options := `{"choices":{"shape":[{"id":"pebble","label":"Pebble"},{"id":"star","label":"Star"}],"finish":[{"id":"soft","label":"Soft"}],"eyes":[{"id":"bars","label":"Bars"},{"id":"happy","label":"Smiling"}]},
		"colors":[{"id":"#ff6a3d","label":"Persimmon","goes_with":"#ffc145"}],
		"default":{"shape":"pebble","color":"#ff6a3d","accent":"#ffc145","finish":"soft","eyes":"bars","name":"Bag of Noids"},"name_length":24}`
	if err := os.WriteFile(filepath.Join(dir, "look-options.json"), []byte(options), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "avatar.json"), []byte(`{"version":3,"look":{"shape":"pebble","eyes":"happy","name":"Pip"},"icon":{"for":"x","version":3}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("BAG_OF_NOIDS_LOOK_FILE", filepath.Join(dir, "avatar.json"))
	return dir
}

func lookChange(t *testing.T, value string) (workrun.AppMutation, error) {
	t.Helper()
	return appController{}.prepareLook(workrun.AppChange{Setting: "look", Value: json.RawMessage(value)})
}

func TestLookTopicShowsTheLookAndEveryOption(t *testing.T) {
	lookFixture(t)
	result, err := appController{}.inspectLook()
	if err != nil {
		t.Fatal(err)
	}
	view := result.(map[string]any)
	current := view["current"].(map[string]string)
	if current["eyes"] != "happy" || current["name"] != "Pip" || current["finish"] != "soft" {
		t.Fatalf("current look %v", current)
	}
	if len(view["options"].(lookOptions).Choices["shape"]) != 2 {
		t.Fatal("options missing")
	}
}

func TestLookChangeSavesTheChosenLookAndKeepsTheIcon(t *testing.T) {
	dir := lookFixture(t)
	mutation, err := lookChange(t, `{"shape":"star","color":"#336699","name":"Sir Wobble"}`)
	if err != nil {
		t.Fatal(err)
	}
	if mutation.Review || !strings.Contains(mutation.Summary, "shape: star") {
		t.Fatalf("mutation %+v", mutation)
	}
	if _, err := mutation.Apply(context.Background()); err != nil {
		t.Fatal(err)
	}
	var saved struct {
		Version int               `json:"version"`
		Look    map[string]string `json:"look"`
		Icon    map[string]any    `json:"icon"`
	}
	data, _ := os.ReadFile(filepath.Join(dir, "avatar.json"))
	if err := json.Unmarshal(data, &saved); err != nil {
		t.Fatal(err)
	}
	if saved.Version != 3 || saved.Look["shape"] != "star" || saved.Look["eyes"] != "happy" || saved.Look["color"] != "#336699" || saved.Look["name"] != "Sir Wobble" {
		t.Fatalf("saved %+v", saved)
	}
	if saved.Icon["version"] != float64(3) {
		t.Fatal("the icon record was lost")
	}
}

func TestLookChangeRefusesWhatCannotBeDrawn(t *testing.T) {
	lookFixture(t)
	for _, value := range []string{`{}`, `{"shape":"bagel"}`, `{"wings":"yes"}`, `{"color":"blue"}`, `{"name":"<b>x</b>"}`, `{"name":"a name that is far too long for the noid"}`} {
		if _, err := lookChange(t, value); err == nil {
			t.Fatalf("%s was accepted", value)
		}
	}
	t.Setenv("BAG_OF_NOIDS_LOOK_FILE", "")
	if _, err := lookChange(t, `{"shape":"star"}`); err == nil {
		t.Fatal("a change was accepted outside the app")
	}
}
