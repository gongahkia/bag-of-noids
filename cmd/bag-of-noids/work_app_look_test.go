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

const lookOptionsFixture = `{"lines":[{"id":"knot","label":"Knot","reason":"three loops","points":"10 80, 50 10!, 90 80 / @ 42 58, 58 58","plain":true},{"id":"wave","label":"Wave","reason":"a wave","points":"10 80, 50 10!, 90 80 / @ 42 58, 58 58","plain":true},
	{"id":"magnifier","label":"Magnifier","reason":"a magnifying glass","points":"10 80, 50 10!, 90 80 / @ 42 58, 58 58"},{"id":"check","label":"Tick","reason":"a tick","points":"10 80, 50 10!, 90 80 / @ 42 58, 58 58"},{"id":"clock","label":"Clock","reason":"a clock","points":"10 80, 50 10!, 90 80 / @ 42 58, 58 58"}],
	"colors":[{"id":"#1d3bd1","label":"Blue"},{"id":"#c4460b","label":"Rust"},{"id":"#0b7a4b","label":"Green"}],"most_points":90,"points_length":900,"reason_length":120,"name_length":24,"about_length":200}`

// A throwaway web folder with the options the web app writes at start.
func lookFixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "look-options.json"), []byte(lookOptionsFixture), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "avatar.json"), []byte(`{"version":3,"look":{"name":"Pip","points":"10 80, 50 10!, 90 80 / @ 42 58, 58 58","color":"#c4460b"},"drawn":"Pip","icon":{"for":"x","version":3}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("BAG_OF_NOIDS_LOOK_FILE", filepath.Join(dir, "avatar.json"))
	return dir
}

func lookChange(t *testing.T, value string) (workrun.AppMutation, error) {
	t.Helper()
	return appController{}.prepareLook(workrun.AppChange{Setting: "look", Value: json.RawMessage(value)})
}

func TestTheNoidCanBeNamedAndDescribedAndKeepsItsDrawing(t *testing.T) {
	dir := lookFixture(t)
	view, err := appController{}.inspectLook()
	if err != nil || view.(map[string]any)["name"] != "Pip" || view.(map[string]any)["note"] != ownLook {
		t.Fatalf("topic = %v %v", view, err)
	}
	mutation, err := lookChange(t, `{"name":"Sir  Wobble","about":"a red fox"}`)
	if err != nil || mutation.Review || !strings.Contains(mutation.Summary, "Sir Wobble") || !strings.Contains(mutation.Summary, "a red fox") {
		t.Fatalf("mutation %+v %v", mutation, err)
	}
	if _, err := mutation.Apply(context.Background()); err != nil {
		t.Fatal(err)
	}
	var saved struct {
		Look  map[string]string `json:"look"`
		Drawn string            `json:"drawn"`
		Icon  map[string]any    `json:"icon"`
	}
	data, _ := os.ReadFile(filepath.Join(dir, "avatar.json"))
	if err := json.Unmarshal(data, &saved); err != nil {
		t.Fatal(err)
	}
	if saved.Look["points"] == "" || saved.Look["about"] != "a red fox" || saved.Drawn != "Pip" || saved.Look["name"] != "Sir Wobble" || saved.Icon["version"] != float64(3) {
		t.Fatalf("saved %+v", saved)
	}
}

func TestHowNoidsAreDrawnCannotBeChanged(t *testing.T) {
	lookFixture(t)
	for _, value := range []string{`{"shape":"star"}`, `{"color":"#336699"}`, `{"points":"1 1, 50 50, 99 1"}`, `{"name":"Pip","line":"wave"}`} {
		if _, err := lookChange(t, value); err == nil || err.Error() != ownLook {
			t.Errorf("%s = %v", value, err)
		}
	}
	for _, value := range []string{`{}`, `{"name":"<b>x</b>"}`, `{"name":""}`, `{"about":"<i>"}`, `{"name":"a name that is far too long for the noid"}`} {
		if _, err := lookChange(t, value); err == nil {
			t.Errorf("%s was accepted", value)
		}
	}
	t.Setenv("BAG_OF_NOIDS_LOOK_FILE", "")
	if _, err := lookChange(t, `{"name":"Pip"}`); err == nil {
		t.Fatal("a change was accepted outside the app")
	}
}
