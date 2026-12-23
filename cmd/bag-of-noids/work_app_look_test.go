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

const lookOptionsFixture = `{"lines":[{"id":"knot","label":"Knot","reason":"three loops","points":"10 10, 90 90, 10 90","plain":true},{"id":"wave","label":"Wave","reason":"a wave","points":"10 10, 90 90, 10 90","plain":true},
	{"id":"magnifier","label":"Magnifier","reason":"a magnifying glass","points":"10 10, 90 90, 10 90"},{"id":"check","label":"Tick","reason":"a tick","points":"10 10, 90 90, 10 90"},{"id":"clock","label":"Clock","reason":"a clock","points":"10 10, 90 90, 10 90"}],
	"colors":["#1d3bd1","#c4460b","#0b7a4b"],"most_points":64,"points_length":700,"reason_length":120,"name_length":24}`

// A throwaway web folder with the options the web app writes at start.
func lookFixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "look-options.json"), []byte(lookOptionsFixture), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "avatar.json"), []byte(`{"version":3,"look":{"shape":"pebble","name":"Pip"},"icon":{"for":"x","version":3}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("BAG_OF_NOIDS_LOOK_FILE", filepath.Join(dir, "avatar.json"))
	return dir
}

func lookChange(t *testing.T, value string) (workrun.AppMutation, error) {
	t.Helper()
	return appController{}.prepareLook(workrun.AppChange{Setting: "look", Value: json.RawMessage(value)})
}

func TestTheNoidCanBeRenamedAndKeepsItsIcon(t *testing.T) {
	dir := lookFixture(t)
	view, err := appController{}.inspectLook()
	if err != nil || view.(map[string]any)["name"] != "Pip" || view.(map[string]any)["note"] != lookFixed {
		t.Fatalf("topic = %v %v", view, err)
	}
	mutation, err := lookChange(t, `{"name":"Sir  Wobble"}`)
	if err != nil || mutation.Review || !strings.Contains(mutation.Summary, "Sir Wobble") {
		t.Fatalf("mutation %+v %v", mutation, err)
	}
	if _, err := mutation.Apply(context.Background()); err != nil {
		t.Fatal(err)
	}
	var saved struct {
		Look map[string]string `json:"look"`
		Icon map[string]any    `json:"icon"`
	}
	data, _ := os.ReadFile(filepath.Join(dir, "avatar.json"))
	if err := json.Unmarshal(data, &saved); err != nil {
		t.Fatal(err)
	}
	if len(saved.Look) != 1 || saved.Look["name"] != "Sir Wobble" || saved.Icon["version"] != float64(3) {
		t.Fatalf("saved %+v", saved)
	}
}

func TestHowNoidsAreDrawnCannotBeChanged(t *testing.T) {
	lookFixture(t)
	for _, value := range []string{`{"shape":"star"}`, `{"color":"#336699"}`, `{"points":"1 1, 50 50, 99 1"}`, `{"name":"Pip","line":"wave"}`} {
		if _, err := lookChange(t, value); err == nil || err.Error() != lookFixed {
			t.Errorf("%s = %v", value, err)
		}
	}
	for _, value := range []string{`{}`, `{"name":"<b>x</b>"}`, `{"name":"a name that is far too long for the noid"}`} {
		if _, err := lookChange(t, value); err == nil {
			t.Errorf("%s was accepted", value)
		}
	}
	t.Setenv("BAG_OF_NOIDS_LOOK_FILE", "")
	if _, err := lookChange(t, `{"name":"Pip"}`); err == nil {
		t.Fatal("a change was accepted outside the app")
	}
}
