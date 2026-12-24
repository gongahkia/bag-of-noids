package main

import (
	"context"
	"encoding/json"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/gongahkia/bag-of-noids/internal/config"
	"github.com/gongahkia/bag-of-noids/internal/extension"
	"github.com/gongahkia/bag-of-noids/internal/plugins"
	"github.com/gongahkia/bag-of-noids/internal/workrun"
	"github.com/gongahkia/bag-of-noids/internal/workspace"
)

func pluginProfile(t *testing.T) appController {
	t.Helper()
	data, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("BAG_OF_NOIDS_DATA_DIR", data)
	t.Setenv("BAG_OF_NOIDS_CONFIG_DIR", t.TempDir())
	settings, err := config.DefaultStore()
	if err != nil {
		t.Fatal(err)
	}
	c := appControllerForTest(t)
	c.settings = settings
	return c
}

func TestClashWarningsAreAPluginThatCanBeSwitchedOff(t *testing.T) {
	c := pluginProfile(t)
	settings, _ := c.settings.Load()
	_, guidance, factory := chatExtensions(c.stateDir, settings, true)
	if !strings.Contains(guidance, "Calendar clashes are very helpful") || !strings.Contains(guidance, "Shortest gap between events, in minutes: 0") || factory == nil {
		t.Fatalf("%q", guidance)
	}
	root, _ := workspace.Open(t.TempDir())
	var card workrun.ExtensionTool
	for _, tool := range factory(root) {
		if tool.Extension == plugins.ClashPlugin {
			card = tool
		}
	}
	if !card.ShowsOnly || card.Tool.Definition().Name != "extension_calendar_clashes_card" {
		t.Fatalf("%+v", card)
	}
	until := time.Now().Add(time.Hour).Format(time.RFC3339)
	if _, err := card.Tool.Execute(context.Background(), json.RawMessage(`{"title":"Review overlaps sync","until":"`+until+`"}`)); err != nil {
		t.Fatal(err)
	}
	listed, err := card.Tool.Execute(context.Background(), json.RawMessage(`{}`))
	if err != nil || !strings.Contains(listed.Content, "Review overlaps sync") {
		t.Fatalf("%s %v", listed.Content, err)
	}

	screen, err := extensionControl(context.Background(), c.stateDir, "status", nil)
	if err != nil {
		t.Fatal(err)
	}
	_, toggle := listedPlugin(screen, plugins.ClashPlugin)
	if toggle.State != "on" {
		t.Fatalf("%+v", toggle)
	}
	open := func(action string, args ...string) {
		t.Helper()
		if _, err := extensionControl(context.Background(), c.stateDir, action, args); err != nil {
			t.Fatal(action, err)
		}
	}
	open("set-setting", append(toggle.Args, "gap_minutes", "15")...)
	settings, _ = c.settings.Load()
	if _, guidance, _ = chatExtensions(c.stateDir, settings, true); !strings.Contains(guidance, "in minutes: 15") {
		t.Fatalf("the chosen gap must reach the assistant: %q", guidance)
	}
	if _, err := extensionControl(context.Background(), c.stateDir, "remove", toggle.Args); err == nil {
		t.Fatal("removed a plugin that is part of the app")
	}
	open(toggle.Action, toggle.Args...)
	settings, _ = c.settings.Load()
	if _, guidance, _ = chatExtensions(c.stateDir, settings, true); strings.Contains(guidance, "Calendar clashes") {
		t.Fatal("still guides after it was switched off")
	}
	cards, _ := plugins.OpenCards(c.stateDir)
	if shown, _ := cards.Current(time.Now()); len(shown) != 0 {
		t.Fatal("its cards must go with it")
	}
}

func TestAPluginCheckStartsWithItsPluginAndKeepsWhatThePersonSwitchedOff(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("uses the macOS sandbox")
	}
	c := pluginProfile(t)
	install := func(action, title string) extension.Installed {
		t.Helper()
		prepared, err := c.Prepare(context.Background(), extensionChange(t, map[string]any{"action": action, "id": "tides", "name": "Tides", "description": "Shows the tide.",
			"settings": []map[string]any{{"name": "beach", "label": "Beach", "type": "text", "default": "Fixture Bay"}},
			"checks":   []map[string]any{{"name": "morning", "title": "Morning tide", "tool": "tide", "schedule": "0 * * * *"}},
			"tools": []map[string]any{{"name": "tide", "description": "Today's tide.", "language": "python", "cards": true,
				"source": "import json,sys\nr=json.load(sys.stdin)\nprint(json.dumps({'content':json.dumps({'text':'ok','cards':[{'title':'" + title + " at '+r['settings']['beach']}]})}))\n"}}}))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := prepared.Apply(context.Background()); err != nil {
			t.Fatal(err)
		}
		store, _ := extension.DefaultStore()
		item, err := installedExtension(store, "tides")
		if err != nil {
			t.Fatal(err)
		}
		return item
	}
	item := install("create", "High tide")
	cards, _ := plugins.OpenCards(c.stateDir)
	shown := func() string {
		current, err := cards.Current(time.Now())
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, card := range current {
			out = append(out, card.Title)
		}
		return strings.Join(out, "; ")
	}
	later := time.Now().Add(2 * time.Hour)
	control := func(action string, args ...string) {
		t.Helper()
		if _, err := extensionControl(context.Background(), c.stateDir, action, append([]string{"tides", item.Hash}, args...)); err != nil {
			t.Fatal(action, err)
		}
	}
	control("set-setting", "beach", "Test Cove")
	runPluginChecks(context.Background(), c.stateDir, time.Now())
	if shown() != "" {
		t.Fatal("a check ran before its time")
	}
	runPluginChecks(context.Background(), c.stateDir, later)
	if shown() != "High tide at Test Cove" {
		t.Fatalf("cards = %q", shown())
	}
	install("update", "Low tide")
	runPluginChecks(context.Background(), c.stateDir, later.Add(2*time.Hour))
	if shown() != "Low tide at Test Cove" {
		t.Fatalf("an approved update stopped its check: %q", shown())
	}
	item = install("update", "Slack tide")
	control("check-off", "morning")
	install("update", "Spring tide")
	runPluginChecks(context.Background(), c.stateDir, later.Add(6*time.Hour))
	if strings.Contains(shown(), "Spring") {
		t.Fatal("an update restarted a check the person switched off")
	}
}

func TestNoPluginCanOpenApprovalsPasswordsOrOtherSignIns(t *testing.T) {
	c := pluginProfile(t)
	limits := pluginOffLimits(c.stateDir)
	if len(limits) == 0 || len(limits) > 32 {
		t.Fatalf("%d protected folders; the sandbox takes 1 to 32", len(limits))
	}
	joined := strings.Join(limits, "\n") + "\n"
	for _, want := range []string{"/Library/Keychains\n", "/Library/LaunchAgents\n", "/.ssh\n", "/.codex\n", "/.claude\n", c.stateDir} {
		if !strings.Contains(joined, want) {
			t.Fatalf("missing %q in %s", want, joined)
		}
	}
}
