package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/gongahkia/bag-of-noids/internal/workapp"
	"github.com/gongahkia/bag-of-noids/internal/workrun"
)

func TestAFeatureChangesFromItsPageAndCanBeUndone(t *testing.T) {
	c := pluginProfile(t)
	open := func(action string, args ...string) workapp.ControlScreen {
		t.Helper()
		screen, err := extensionControl(t.Context(), c.stateDir, action, args)
		if err != nil {
			t.Fatal(action, err)
		}
		return screen
	}
	listed, _ := listedPlugin(open("status"), "reply-style")
	page := open(listed.Action, listed.Args...)
	find := func(label string) workapp.ControlAction {
		t.Helper()
		for _, action := range page.Actions {
			if action.Label == label {
				return action
			}
		}
		t.Fatalf("no %q", label)
		return workapp.ControlAction{}
	}
	style := find("What it tells your noid")
	words := style.Fields[0].Value
	if !strings.Contains(words, "text message to a friend") || style.Fields[0].Kind != "multiline" {
		t.Fatalf("%+v", style.Fields)
	}
	page = open(style.Action, append(style.Args, "## How replies read\n\nTalk like a pirate.")...)
	if _, err := extensionControl(t.Context(), c.stateDir, style.Action, append(style.Args, "Older words.")); err == nil {
		t.Fatal("a page that is out of date still saves")
	}
	if text := savedFeatures(c.stateDir).Text("reply-style", "style"); text != "Talk like a pirate." {
		t.Fatalf("the next message would use %q", text)
	}
	undo := find("Undo last change")
	page = open(undo.Action, undo.Args...)
	if savedFeatures(c.stateDir).Changed("reply-style", "style") {
		t.Fatal("undo left the change")
	}
}

func TestChatChangesAFeatureAfterItsWordsAreReviewed(t *testing.T) {
	c := pluginProfile(t)
	inspect := func(id string) map[string]any {
		t.Helper()
		view, err := c.Inspect(t.Context(), workrun.AppQuery{Topic: "extensions", ID: id})
		if err != nil {
			t.Fatal(err)
		}
		data, _ := json.Marshal(view)
		var found struct{ Extensions []map[string]any }
		if json.Unmarshal(data, &found) != nil || len(found.Extensions) != 1 {
			t.Fatalf("%s", data)
		}
		return found.Extensions[0]
	}
	prepare := func(value map[string]any) (workrun.AppMutation, error) {
		data, _ := json.Marshal(value)
		return c.Prepare(t.Context(), workrun.AppChange{Setting: "feature", Value: data})
	}
	digest := inspect("memory")["change_digest"]
	mutation, err := prepare(map[string]any{"action": "change", "id": "memory", "expected_digest": digest, "added": "Never save food."})
	if err != nil || !mutation.Review || savedFeatures(c.stateDir).AddedTo("memory") != "" {
		t.Fatalf("%+v %v", mutation, err)
	}
	if _, err := mutation.Apply(t.Context()); err != nil {
		t.Fatal(err)
	}
	after := inspect("memory")
	if after["added"] != "Never save food." || after["changes_to_undo"] != 1.0 {
		t.Fatalf("%+v", after)
	}
	if mutation, err = prepare(map[string]any{"action": "undo", "id": "memory", "expected_digest": after["change_digest"]}); err != nil || mutation.Review {
		t.Fatalf("%+v %v", mutation, err)
	}
	if _, err := mutation.Apply(t.Context()); err != nil || savedFeatures(c.stateDir).AddedTo("memory") != "" {
		t.Fatal("undo from chat failed", err)
	}
	// A listed setting is a choice, not words, so it applies at once.
	mutation, err = prepare(map[string]any{"action": "change", "id": "app-window", "expected_digest": inspect("app-window")["change_digest"], "settings": map[string]any{"accent": "Ocean"}})
	if err != nil || mutation.Review {
		t.Fatalf("%+v %v", mutation, err)
	}
	if _, err := mutation.Apply(t.Context()); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []map[string]any{{"action": "change", "id": "app-window", "expected_digest": inspect("app-window")["change_digest"], "settings": map[string]any{"accent": "Beige"}},
		{"action": "change", "id": "memory", "expected_digest": "old", "added": "x"}, {"action": "change", "id": "approvals", "added": "x"}} {
		if _, err := prepare(bad); err == nil {
			t.Errorf("%v was accepted", bad)
		}
	}
}
