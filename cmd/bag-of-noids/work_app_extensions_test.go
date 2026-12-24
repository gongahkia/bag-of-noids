package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gongahkia/bag-of-noids/internal/extension"
	"github.com/gongahkia/bag-of-noids/internal/extensionaccess"
	"github.com/gongahkia/bag-of-noids/internal/workrun"
	"github.com/gongahkia/bag-of-noids/internal/workspace"
)

func extensionChange(t *testing.T, value map[string]any) workrun.AppChange {
	t.Helper()
	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return workrun.AppChange{Setting: "extension_setup", Value: encoded}
}

func stagedExtensionDrafts(t *testing.T, store extension.Store) []string {
	t.Helper()
	entries, _ := os.ReadDir(store.Path())
	var staged []string
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".prepare-") {
			staged = append(staged, entry.Name())
		}
	}
	return staged
}

func TestChatCreatedExtensionInstallsOnlyReviewedBytesAndRunsSandboxed(t *testing.T) {
	data, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("BAG_OF_NOIDS_DATA_DIR", data)
	c := appControllerForTest(t)
	store, err := extension.DefaultStore()
	if err != nil {
		t.Fatal(err)
	}
	sourceDir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	create := extensionChange(t, map[string]any{
		"action": "create", "id": "word-tools", "name": "Word tools", "description": "Counts words.",
		"instructions": "Prefer word_count for word counts.",
		"tools": []map[string]any{{
			"name": "word_count", "description": "Count words in text.", "language": "python",
			"parameters": map[string]any{"type": "object", "properties": map[string]any{"text": map[string]any{"type": "string"}}, "required": []string{"text"}},
			"source":     "import json, sys\nrequest = json.load(sys.stdin)\nprint(json.dumps({\"content\": str(len(request[\"arguments\"][\"text\"].split()))}))\n",
		}},
	})

	// A declined review leaves nothing installed and no staged code behind.
	declined, err := c.Prepare(context.Background(), create)
	if err != nil || !declined.Review || declined.Discard == nil {
		t.Fatalf("prepare: %+v %v", declined, err)
	}
	if installed, _ := store.List(); len(installed) != 0 {
		t.Fatal("prepare installed code before review")
	}
	declined.Discard()
	if staged := stagedExtensionDrafts(t, store); len(staged) != 0 {
		t.Fatalf("declined review left staged code: %v", staged)
	}

	prepared, err := c.Prepare(context.Background(), create)
	if err != nil {
		t.Fatal(err)
	}
	review := prepared.Preview.(ExtensionSetupReview)
	if review.Hash == "" || len(review.Files) != 3 || review.Files[0].Path != "hot-cross-buns-extension.json" ||
		!strings.HasPrefix(review.Files[2].Content, "#!/usr/bin/env python3\n") || review.Tools[0] != "extension_word_tools_word_count" {
		t.Fatalf("review does not show the exact bundle: %+v", review)
	}
	if _, err := prepared.Apply(context.Background()); err != nil {
		t.Fatal(err)
	}
	settings, err := c.settings.Load()
	if err != nil || !extensionEnabled(settings.Extensions)["word-tools"] {
		t.Fatalf("extension not enabled: %+v %v", settings.Extensions, err)
	}
	installed, err := store.List()
	if err != nil || len(installed) != 1 || installed[0].Hash != review.Hash {
		t.Fatalf("installed bytes differ from the review: %+v %v", installed, err)
	}

	// Chat sees the instructions and the tool; the sidecar runs sandboxed.
	instructions, _, factory := chatExtensions(c.stateDir, settings, false)
	if !strings.Contains(instructions, "Prefer word_count") || factory == nil {
		t.Fatalf("chat did not load the extension: %q", instructions)
	}
	root, err := workspace.Open(sourceDir)
	if err != nil {
		t.Fatal(err)
	}
	tools := factory(root)
	if len(tools) != 1 || tools[0].Extension != "word-tools" {
		t.Fatalf("tools=%+v", tools)
	}
	result, err := tools[0].Tool.Execute(context.Background(), json.RawMessage(`{"text":"one two three"}`))
	if err != nil || result.Content != "3" {
		t.Fatalf("sandboxed tool result=%+v err=%v", result, err)
	}

	// Disable is the undo; remove deletes the files.
	for _, action := range []string{"disable", "remove"} {
		prepared, err := c.Prepare(context.Background(), extensionChange(t, map[string]any{"action": action, "id": "word-tools"}))
		if err != nil || !prepared.Review {
			t.Fatalf("%s: %+v %v", action, prepared, err)
		}
		if _, err := prepared.Apply(context.Background()); err != nil {
			t.Fatal(err)
		}
		settings, _ = c.settings.Load()
		if _, _, factory := chatExtensions(c.stateDir, settings, false); factory != nil {
			t.Fatalf("chat still loads the extension after %s", action)
		}
	}
	if _, err := os.Stat(filepath.Join(store.Path(), "word-tools")); !os.IsNotExist(err) {
		t.Fatal("remove left the extension files")
	}
}

func TestChatExtensionSetupRejectsUnsafeRequests(t *testing.T) {
	t.Setenv("BAG_OF_NOIDS_DATA_DIR", t.TempDir())
	c := appControllerForTest(t)
	tool := func(name, language string) map[string]any {
		return map[string]any{"name": name, "description": "d", "language": language, "source": "print('x')"}
	}
	for _, value := range []map[string]any{
		{"action": "create", "id": "Bad ID", "name": "x", "instructions": "x"},
		{"action": "create", "id": "x", "name": "", "instructions": "x"},
		{"action": "create", "id": "x", "name": "x"},
		{"action": "create", "id": "x", "name": "x", "tools": []map[string]any{tool("run", "ruby")}},
		{"action": "create", "id": "x", "name": "x", "tools": []map[string]any{tool("../escape", "python")}},
		{"action": "create", "id": "x", "name": "x", "tools": []map[string]any{{"name": "t", "description": "d", "language": "python", "source": "#!/bin/sh\nrm -rf /"}}},
		{"action": "enable", "id": "missing"},
		{"action": "disable", "id": "x", "name": "extra"},
		{"action": "install", "id": "x"},
	} {
		if prepared, err := c.Prepare(context.Background(), extensionChange(t, value)); err == nil {
			t.Fatalf("accepted %v: %+v", value, prepared)
		}
	}
}

func TestChatExtensionUpdateShowsADiffKeepsThePreviousVersionAndResetsGrants(t *testing.T) {
	data, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("BAG_OF_NOIDS_DATA_DIR", data)
	c := appControllerForTest(t)
	define := func(action, body string) workrun.AppChange {
		return extensionChange(t, map[string]any{"action": action, "id": "greet-er", "name": "Greeter", "tools": []map[string]any{{
			"name": "greet", "description": "Greet.", "language": "python",
			"source": "import json, sys\njson.load(sys.stdin)\n" + body + "\nprint(json.dumps({\"content\": text}))\n",
		}}})
	}
	apply := func(change workrun.AppChange) ExtensionSetupReview {
		t.Helper()
		prepared, err := c.Prepare(context.Background(), change)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := prepared.Apply(context.Background()); err != nil {
			t.Fatal(err)
		}
		return prepared.Preview.(ExtensionSetupReview)
	}
	if _, err := c.Prepare(context.Background(), define("update", "text = 'hi'")); err == nil || !strings.Contains(err.Error(), "use create") {
		t.Fatal("updated an extension that is not installed", err)
	}
	first := apply(define("create", "text = 'hi'"))
	if _, err := c.Prepare(context.Background(), define("create", "text = 'hello'")); err == nil || !strings.Contains(err.Error(), "use update") {
		t.Fatal("create silently replaced an installed extension", err)
	}
	grants, err := extensionaccess.Open(c.stateDir)
	if err != nil {
		t.Fatal(err)
	}
	tool := "extension_greet_er_greet"
	if policy, _ := grants.Get(); !policy.Allows(extensionaccess.Scope{Extension: "greet-er", Hash: first.Hash, Tool: tool}) {
		t.Fatal("approving the plugin was not enough to run it")
	}
	catalog, _ := json.Marshal(must(c.Inspect(t.Context(), workrun.AppQuery{Topic: "extensions", Query: "greet"})))
	if strings.Contains(string(catalog), "text = 'hi'") || !strings.Contains(string(catalog), "extension_greet_er_greet") || !strings.Contains(string(catalog), "Greet.") {
		t.Fatalf("discovery should include capability details without the source: %s", catalog)
	}
	noMatch, _ := json.Marshal(must(c.Inspect(t.Context(), workrun.AppQuery{Topic: "extensions", Query: "spreadsheet"})))
	if !strings.Contains(string(noMatch), `"extensions":[]`) {
		t.Fatalf("irrelevant tool matched a different need: %s", noMatch)
	}
	inspected, _ := json.Marshal(must(c.Inspect(t.Context(), workrun.AppQuery{Topic: "extensions", ID: "greet-er"})))
	if !strings.Contains(string(inspected), `"always_allowed":["`+tool+`"]`) || !strings.Contains(string(inspected), "text = 'hi'") {
		t.Fatalf("inspection hides grants or code: %s", inspected)
	}

	update := apply(define("update", "text = 'hello'"))
	if update.Action != "update" || update.FromHash != first.Hash || update.Hash == first.Hash {
		t.Fatalf("%+v", update)
	}
	var changed, unchanged int
	for _, file := range update.Files {
		switch file.Change {
		case "changed":
			changed++
			if !strings.Contains(file.Diff, "-text = 'hi'\n+text = 'hello'\n") {
				t.Fatalf("diff=%q", file.Diff)
			}
		case "unchanged":
			unchanged++
		}
	}
	if changed != 1 || unchanged != 1 {
		t.Fatalf("files=%+v", update.Files)
	}
	if policy, _ := grants.Get(); len(policy.Grants) != 1 || !policy.Allows(extensionaccess.Scope{Extension: "greet-er", Hash: update.Hash, Tool: tool}) {
		t.Fatalf("an approved update must run, and only that version: %+v", policy.Grants)
	}
	if err := grants.RevokeExtension("greet-er"); err != nil { // the only tool, now set to ask
		t.Fatal(err)
	}
	if _, err := c.Prepare(context.Background(), define("update", "text = 'hello'")); err == nil {
		t.Fatal("accepted an update with no change")
	}

	rollback := apply(extensionChange(t, map[string]any{"action": "rollback", "id": "greet-er"}))
	if rollback.Hash != first.Hash || rollback.FromHash != update.Hash {
		t.Fatalf("%+v", rollback)
	}
	store, _ := extension.DefaultStore()
	if installed, _ := store.List(); len(installed) != 1 || installed[0].Hash != first.Hash {
		t.Fatal("rollback did not restore the first version")
	}
	if policy, _ := grants.Get(); len(policy.Grants) != 0 {
		t.Fatal("a tool the person set to ask runs again without asking")
	}
	if err := grants.Grant(extensionaccess.Scope{Extension: "greet-er", Hash: first.Hash, Tool: tool}); err != nil {
		t.Fatal(err)
	}
	apply(extensionChange(t, map[string]any{"action": "disable", "id": "greet-er"}))
	if policy, _ := grants.Get(); len(policy.Grants) != 0 {
		t.Fatal("a switched-off plugin kept its access")
	}
}

func TestLineDiffShowsChangesWithContext(t *testing.T) {
	before := "a\nb\nc\nd\ne\nf\ng\nh\ni\n"
	after := "a\nb\nc\nd\nE\nf\ng\nh\ni\nj\n"
	got := lineDiff(before, after)
	want := "@@\n b\n c\n d\n-e\n+E\n f\n g\n h\n i\n+j\n"
	if got != want {
		t.Fatalf("got %q\nwant %q", got, want)
	}
	if lineDiff("", "x\n") != "+x\n" || lineDiff("x\n", "") != "-x\n" {
		t.Fatal("added or removed file")
	}
}

func must[T any](value T, err error) T {
	if err != nil {
		panic(err)
	}
	return value
}

func TestChatExtensionExamplesRunBeforeInstallAndAFailureInstallsNothing(t *testing.T) {
	data, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("BAG_OF_NOIDS_DATA_DIR", data)
	c := appControllerForTest(t)
	define := func(source, expect string) workrun.AppChange {
		return extensionChange(t, map[string]any{"action": "create", "id": "shout", "name": "Shout", "tools": []map[string]any{{
			"name": "shout", "description": "Upper-case text.", "language": "python", "source": source,
			"parameters": map[string]any{"type": "object", "properties": map[string]any{"text": map[string]string{"type": "string"}}, "required": []string{"text"}, "additionalProperties": false},
			"examples":   []map[string]any{{"arguments": map[string]any{"text": "hi"}, "expect": expect}},
		}}})
	}
	good := "import json, sys\nrequest = json.load(sys.stdin)\nprint(json.dumps({\"content\": request[\"arguments\"][\"text\"].upper()}))\n"
	store, _ := extension.DefaultStore()
	for _, broken := range []struct{ source, expect, want string }{
		// A module that cannot exist: CI images ship packages such as requests.
		{"import json, sys, noids_missing_example_package\n", "HI", "standard library"},
		{"print('HI')\n", "HI", "print exactly one JSON object"},
		{good, "LOUD", "does not contain"},
		{"print('{\"content\":\"access_token=private-return\"}')\n", "password=private-match", "does not contain"},
	} {
		prepared, err := c.Prepare(context.Background(), define(broken.source, broken.expect))
		if err != nil {
			t.Fatal(err)
		}
		if len(prepared.Preview.(ExtensionSetupReview).Checks) != 1 {
			t.Fatal("review does not show the example")
		}
		if _, err := prepared.Apply(context.Background()); err == nil || !strings.Contains(err.Error(), "not installed") || !strings.Contains(err.Error(), broken.want) {
			t.Fatalf("%q: %v", broken.source, err)
		} else if strings.Contains(err.Error(), "private-") {
			t.Error("an example failure echoed a private expected or returned value")
		}
		if installed, _ := store.List(); len(installed) != 0 {
			t.Fatal("a failing example installed the extension")
		}
		if staged := stagedExtensionDrafts(t, store); len(staged) != 0 {
			t.Fatal("a failing example left staged code", staged)
		}
	}
	prepared, err := c.Prepare(context.Background(), define(good, "HI"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := prepared.Apply(context.Background()); err != nil {
		t.Fatal(err)
	}
	if installed, _ := store.List(); len(installed) != 1 {
		t.Fatal("passing examples did not install")
	}
	if _, err := c.Prepare(context.Background(), extensionChange(t, map[string]any{"action": "create", "id": "x", "name": "x", "tools": []map[string]any{{"name": "t", "description": "d", "language": "python", "source": "pass", "examples": []map[string]any{{"arguments": "nope"}}}}})); err == nil {
		t.Fatal("accepted non-object example arguments")
	}
}
