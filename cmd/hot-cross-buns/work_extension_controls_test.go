package main

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/gongahkia/hot-cross-buns/internal/config"
	"github.com/gongahkia/hot-cross-buns/internal/extension"
	"github.com/gongahkia/hot-cross-buns/internal/extensionaccess"
	"github.com/gongahkia/hot-cross-buns/internal/workapp"
	"github.com/gongahkia/hot-cross-buns/internal/workrun"
)

func TestExtensionSettingsPageShowsStateAndPinsEveryChangeToTheShownVersion(t *testing.T) {
	data, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOT_CROSS_BUNS_DATA_DIR", data)
	t.Setenv("HOT_CROSS_BUNS_CONFIG_DIR", t.TempDir())
	settingsStore, err := config.DefaultStore()
	if err != nil {
		t.Fatal(err)
	}
	c := appControllerForTest(t)
	c.settings = settingsStore
	state := c.stateDir
	install := func(action, text string) {
		t.Helper()
		prepared, err := c.Prepare(context.Background(), extensionChange(t, map[string]any{"action": action, "id": "say-it", "name": "Say it", "description": "Says a word.",
			"instructions": "Use say when asked.", "tools": []map[string]any{{"name": "say", "description": "Say a word.", "language": "shell", "source": "printf '{\"content\":\"" + text + "\"}'\n"}}}))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := prepared.Apply(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	install("create", "one")
	install("update", "two")
	store, _ := extension.DefaultStore()
	current, _ := installedExtension(store, "say-it")
	previous, _, _ := store.Previous("say-it")
	access, _ := extensionaccess.Open(state)
	tool := extension.ToolName("say-it", "say")
	access.Grant(extensionaccess.Scope{Extension: "say-it", Hash: current.Hash, Tool: tool})
	access.RecordFailure(extensionaccess.Failure{At: time.Now(), Extension: "say-it", Hash: current.Hash, Tool: tool, Error: "extension \"say-it\" tool \"say\" failed\nhint: something"})

	control := func(action string, args ...string) workapp.ControlScreen {
		t.Helper()
		screen, err := extensionControl(context.Background(), state, action, args)
		if err != nil {
			t.Fatal(action, err)
		}
		return screen
	}
	list := control("status")
	row, toggle := listedPlugin(list, "say-it")
	if row.Label != "Say it" || row.Group != "Added by you" || !strings.Contains(row.Detail, "1 always allowed · 1 recent failure") || toggle.State != "on" || toggle.Action != "switch-off" {
		t.Fatalf("%+v %+v", row, toggle)
	}
	detail := control("inspect", "say-it", current.Hash)
	text := panelText(detail)
	for _, want := range []string{"always allowed", "Previous version kept: " + shortHash(previous.Hash), "Recent failures", "hint: something", "Use say when asked."} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %q in %s", want, text)
		}
	}
	labels := actionLabels(detail)
	for _, want := range []string{"Disable", "Stop always allowing say", "Roll back to previous version", "Clear failure history", "Remove plugin"} {
		if !strings.Contains(labels, want) {
			t.Fatalf("missing action %q in %s", want, labels)
		}
	}
	if _, err := extensionControl(context.Background(), state, "disable", []string{"say-it", previous.Hash}); err == nil {
		t.Fatal("acted on a version the user was not shown")
	}
	detail = control("revoke", "say-it", current.Hash, tool)
	if policy, _ := access.Get(); len(policy.Grants) != 0 || !strings.Contains(panelText(detail), "asks before each run") {
		t.Fatal("revoke")
	}
	detail = control("rollback", "say-it", current.Hash, previous.Hash)
	if restored, _ := installedExtension(store, "say-it"); restored.Hash != previous.Hash || !strings.Contains(detail.Panel.Notice, "Rolled back") {
		t.Fatal("rollback")
	}
	control("disable", "say-it", previous.Hash)
	if settings, _ := settingsStore.Load(); extensionEnabled(settings.Extensions)["say-it"] {
		t.Fatal("disable")
	}
	list = control("remove", "say-it", previous.Hash)
	if installed, _ := store.List(); len(installed) != 0 || strings.Contains(actionLabels(list), "Say it") {
		t.Fatal("remove")
	}
	if failures, _ := access.Failures("say-it"); len(failures) != 0 {
		t.Fatal("remove kept the failure history")
	}
}

func listedPlugin(screen workapp.ControlScreen, id string) (row, toggle workapp.ControlAction) {
	for _, action := range screen.Actions {
		if action.Identity == id && action.Group == "Switches" {
			toggle = action
		} else if action.Identity == id {
			row = action
		}
	}
	return row, toggle
}

func panelText(screen workapp.ControlScreen) string {
	var b strings.Builder
	b.WriteString(screen.Panel.Title + "\n" + screen.Panel.Subtitle + "\n" + screen.Panel.Notice + "\n")
	for _, block := range screen.Panel.Blocks {
		b.WriteString(block.Title + "\n" + strings.Join(block.Lines, "\n") + "\n")
	}
	return b.String()
}

func actionLabels(screen workapp.ControlScreen) string {
	var labels []string
	for _, action := range screen.Actions {
		labels = append(labels, action.Label)
	}
	return strings.Join(labels, " | ")
}

func TestChatExtensionNetworkAndStorageAreReviewedAndShownInSettings(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("filtered network access for extensions is available on macOS only")
	}
	data, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOT_CROSS_BUNS_DATA_DIR", data)
	t.Setenv("HOT_CROSS_BUNS_CONFIG_DIR", t.TempDir())
	settingsStore, err := config.DefaultStore()
	if err != nil {
		t.Fatal(err)
	}
	c := appControllerForTest(t)
	c.settings = settingsStore
	source := "import json, os, sys\nrequest = json.load(sys.stdin)\npath = os.path.join(request['data_dir'], 'notes.txt')\nwith open(path, 'a') as f:\n    f.write(request['arguments']['text'] + '\\n')\nprint(json.dumps({'content': 'saved ' + str(len(open(path).read().splitlines()))}))\n"
	define := func(network []string) workrun.AppChange {
		return extensionChange(t, map[string]any{"action": "create", "id": "notes", "name": "Notes", "network": network, "storage": true, "replace": true, "tools": []map[string]any{{
			"name": "save", "description": "Save a note.", "language": "python", "source": source,
			"parameters": map[string]any{"type": "object", "properties": map[string]any{"text": map[string]string{"type": "string"}}, "required": []string{"text"}},
			"examples":   []map[string]any{{"arguments": map[string]any{"text": "example"}, "expect": "saved 1"}},
		}}})
	}
	if _, err := c.Prepare(context.Background(), define([]string{"localhost"})); err == nil || !strings.Contains(err.Error(), "domain name") {
		t.Fatalf("accepted localhost: %v", err)
	}
	prepared, err := c.Prepare(context.Background(), define([]string{"api.example.com"}))
	if err != nil {
		t.Fatal(err)
	}
	review := prepared.Preview.(ExtensionSetupReview)
	if !review.Storage || len(review.Network) != 1 || !strings.Contains(review.Effect, "network access to api.example.com only and a private data folder") {
		t.Fatalf("review: %+v", review)
	}
	if _, err := prepared.Apply(context.Background()); err != nil {
		t.Fatal(err)
	}
	store, _ := extension.DefaultStore()
	if _, err := os.Stat(store.DataPath("notes")); !os.IsNotExist(err) {
		t.Fatalf("example calls wrote to the installed extension's data: %v", err)
	}
	if err := os.MkdirAll(store.DataPath("notes"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(store.DataPath("notes"), "notes.txt"), []byte("kept\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	installed, _ := store.List()
	detail, err := extensionControl(context.Background(), c.stateDir, "inspect", []string{"notes", installed[0].Hash})
	if err != nil {
		t.Fatal(err)
	}
	text := panelText(detail)
	if !strings.Contains(text, "Network: api.example.com only") || !strings.Contains(text, "Storage: private data folder, 5 bytes of 64 MiB used") || !strings.Contains(actionLabels(detail), "Delete stored data") {
		t.Fatalf("settings page: %s / %s", text, actionLabels(detail))
	}
	if _, err := extensionControl(context.Background(), c.stateDir, "clear-data", []string{"notes", installed[0].Hash}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(store.DataPath("notes")); !os.IsNotExist(err) {
		t.Fatal("stored data was not deleted")
	}
	prepared, err = c.Prepare(context.Background(), define([]string{"api.example.com", "*.example.org"}))
	if err != nil {
		t.Fatal(err)
	}
	if review := prepared.Preview.(ExtensionSetupReview); review.Action != "update" || !strings.Contains(review.FromAccess, "api.example.com only") {
		t.Fatalf("update does not show the access change: %+v", review)
	}
}
