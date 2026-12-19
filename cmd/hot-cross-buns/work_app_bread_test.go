package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gongahkia/hot-cross-buns/internal/workrun"
)

// A throwaway web folder with the options the web app writes at start.
func breadFixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	options := `{"kinds":[{"id":"loaf","label":"Loaf"},{"id":"croissant","label":"Croissant"}],"textures":[{"id":"soft","label":"Soft"}],
		"colors":[{"id":"#e39a48","label":"Golden"}],"limbs":[{"id":"#3b2a1e","label":"Brown"}],
		"extras":{"hat":[{"id":"none","label":"None"},{"id":"beret","label":"Beret"}],"eyewear":[{"id":"none","label":"None"},{"id":"sunglasses","label":"Sunglasses"}]},
		"default":{"kind":"loaf","color":"#e39a48","texture":"soft","hat":"none","eyewear":"none","limbs":"#3b2a1e","name":"Hot Cross Buns"},"name_length":24}`
	if err := os.WriteFile(filepath.Join(dir, "bread-options.json"), []byte(options), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "avatar.json"), []byte(`{"version":2,"look":{"kind":"loaf","hat":"beret","name":"Pip"},"icon":{"for":"x","version":3}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOT_CROSS_BUNS_BREAD_FILE", filepath.Join(dir, "avatar.json"))
	return dir
}

func breadChange(t *testing.T, value string) (workrun.AppMutation, error) {
	t.Helper()
	return hotCrossBunsAppController{}.prepareBread(workrun.AppChange{Setting: "bread", Value: json.RawMessage(value)})
}

func TestBreadTopicShowsTheLookAndEveryOption(t *testing.T) {
	breadFixture(t)
	result, err := hotCrossBunsAppController{}.inspectBread()
	if err != nil {
		t.Fatal(err)
	}
	view := result.(map[string]any)
	current := view["current"].(map[string]string)
	if current["hat"] != "beret" || current["name"] != "Pip" || current["eyewear"] != "none" {
		t.Fatalf("current look %v", current)
	}
	if len(view["options"].(breadOptions).Kinds) != 2 {
		t.Fatal("options missing")
	}
}

func TestBreadChangeSavesTheChosenLookAndKeepsTheIcon(t *testing.T) {
	dir := breadFixture(t)
	mutation, err := breadChange(t, `{"kind":"croissant","eyewear":"sunglasses","color":"#336699","name":"Sir Crumbs"}`)
	if err != nil {
		t.Fatal(err)
	}
	if mutation.Review || !strings.Contains(mutation.Summary, "kind: croissant") {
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
	if saved.Version != 2 || saved.Look["kind"] != "croissant" || saved.Look["eyewear"] != "sunglasses" || saved.Look["hat"] != "beret" || saved.Look["color"] != "#336699" || saved.Look["name"] != "Sir Crumbs" {
		t.Fatalf("saved %+v", saved)
	}
	if saved.Icon["version"] != float64(3) {
		t.Fatal("the icon record was lost")
	}
}

func TestBreadChangeRefusesWhatCannotBeDrawn(t *testing.T) {
	breadFixture(t)
	for _, value := range []string{`{}`, `{"kind":"bagel"}`, `{"wings":"yes"}`, `{"color":"blue"}`, `{"name":"<b>x</b>"}`, `{"name":"a name that is far too long for the bread"}`} {
		if _, err := breadChange(t, value); err == nil {
			t.Fatalf("%s was accepted", value)
		}
	}
	t.Setenv("HOT_CROSS_BUNS_BREAD_FILE", "")
	if _, err := breadChange(t, `{"kind":"loaf"}`); err == nil {
		t.Fatal("a change was accepted outside the app")
	}
}
