package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"time"

	"github.com/gongahkia/bag-of-noids/internal/config"
	"github.com/gongahkia/bag-of-noids/internal/extension"
	"github.com/gongahkia/bag-of-noids/internal/extensionaccess"
	"github.com/gongahkia/bag-of-noids/internal/plugins"
	"github.com/gongahkia/bag-of-noids/internal/sandbox"
	"github.com/gongahkia/bag-of-noids/internal/state"
	"github.com/gongahkia/bag-of-noids/internal/workspace"
)

// screenEntry is one page or button the app offers. Hash pins the plugin
// version it was listed for.
type screenEntry struct {
	Plugin      string `json:"plugin"`
	PluginName  string `json:"plugin_name"`
	Hash        string `json:"hash"`
	Kind        string `json:"kind"` // page or button
	Name        string `json:"name"`
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`
	Icon        string `json:"icon"`
	Place       string `json:"place"` // menu, composer or reply
}

// screenRequest is one thing the person did on a plugin's page or button.
type screenRequest struct {
	Plugin string `json:"plugin"`
	Hash   string `json:"hash"`
	Kind   string `json:"kind"`
	Name   string `json:"name"`
	Event  string `json:"event"`
	Item   string `json:"item"`
	Value  any    `json:"value"`
	Draft  string `json:"draft"`
	Reply  string `json:"reply"`
}

// pluginScreenCommand serves the web app: `list` prints what switched-on
// plugins add, `run` reads one screenRequest on stdin and prints the checked
// answer. The person's own press is the go-ahead; the assistant can't reach it.
func pluginScreenCommand(ctx context.Context, args []string, in io.Reader, out io.Writer) error {
	if len(args) != 1 || args[0] != "list" && args[0] != "run" {
		return errors.New("usage: bag-of-noids plugin-screen list|run")
	}
	installed, err := screenPlugins()
	if err != nil {
		return err
	}
	if args[0] == "list" {
		return json.NewEncoder(out).Encode(map[string]any{"entries": screenEntries(installed), "window": windowSettings()})
	}
	var request screenRequest
	decoder := json.NewDecoder(io.LimitReader(in, 4*extension.MaximumScreenText))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&request); err != nil {
		return errors.New("that press could not be read")
	}
	stateDir, err := state.ResolveDir("")
	if err != nil {
		return err
	}
	screen, err := runScreen(ctx, stateDir, installed, request)
	if err != nil {
		return err
	}
	return json.NewEncoder(out).Encode(screen)
}

// screenPlugins are the installed plugins switched on now.
func screenPlugins() ([]extension.Installed, error) {
	store, err := config.DefaultStore()
	if err != nil {
		return nil, err
	}
	settings, err := store.Load()
	if err != nil {
		return nil, err
	}
	resolver, err := extension.DefaultResolver(settings)
	if err != nil {
		return nil, err
	}
	set, err := resolver.LoadInstalled()
	if err != nil {
		return nil, err
	}
	return set.Installed(), nil
}

// windowSettings is how the App window plugin wants the page drawn, or nil
// when it is off.
func windowSettings() map[string]any {
	stateDir, err := state.ResolveDir("")
	if err != nil || !savedFeatures(stateDir).On("app-window") {
		return nil
	}
	builtins, _ := extension.Builtins()
	for _, item := range builtins {
		if item.Manifest.ID == "app-window" {
			return item.Manifest.SettingValues(pluginSettings(stateDir)(item.Manifest.ID))
		}
	}
	return nil
}

func screenEntries(installed []extension.Installed) []screenEntry {
	entries := []screenEntry{}
	for _, item := range installed {
		add := func(entry screenEntry) {
			entry.Plugin, entry.PluginName, entry.Hash = item.Manifest.ID, item.Manifest.Name, item.Hash
			if entry.Icon == "" {
				entry.Icon = "puzzle"
			}
			entries = append(entries, entry)
		}
		for _, page := range item.Manifest.Pages {
			add(screenEntry{Kind: "page", Name: page.Name, Title: page.Title, Description: page.Description, Icon: page.Icon, Place: "menu"})
		}
		for _, button := range item.Manifest.Buttons {
			add(screenEntry{Kind: "button", Name: button.Name, Title: button.Label, Icon: button.Icon, Place: button.Place})
		}
	}
	return entries
}

func runScreen(ctx context.Context, stateDir string, installed []extension.Installed, request screenRequest) (plugins.Screen, error) {
	index := slices.IndexFunc(installed, func(item extension.Installed) bool { return item.Manifest.ID == request.Plugin })
	if index < 0 {
		return plugins.Screen{}, errors.New("this plugin is switched off or gone")
	}
	item := installed[index]
	if item.Hash != request.Hash {
		return plugins.Screen{}, errors.New("this plugin changed; open it again")
	}
	arguments, tool := map[string]any{"event": request.Event, "name": request.Name}, ""
	switch request.Kind {
	case "page":
		for _, page := range item.Manifest.Pages {
			if page.Name == request.Name {
				tool = page.Tool
			}
		}
		if request.Event != "open" && request.Item == "" {
			return plugins.Screen{}, errors.New("choose something on the page")
		}
	case "button":
		for _, button := range item.Manifest.Buttons {
			if button.Name != request.Name {
				continue
			}
			tool = button.Tool
			// A button is given only what the review said it would be.
			text := request.Draft
			if button.Place == "reply" {
				text = request.Reply
			}
			if len(text) > extension.MaximumScreenText {
				return plugins.Screen{}, errors.New("that text is too long for a plugin button (32 KiB at most)")
			}
			arguments[map[string]string{"composer": "draft", "reply": "reply"}[button.Place]] = text
		}
	}
	if tool == "" {
		return plugins.Screen{}, errors.New("this plugin no longer has that page or button")
	}
	if request.Item != "" {
		arguments["item"] = request.Item
	}
	if request.Value != nil {
		arguments["value"] = request.Value
	}
	raw, err := json.Marshal(arguments)
	if err != nil {
		return plugins.Screen{}, err
	}
	release, err := state.Guard(stateDir, false)
	if err != nil {
		return plugins.Screen{}, err
	}
	defer release()
	screen, err := callScreen(ctx, stateDir, item, tool, raw)
	if err != nil {
		if access, openErr := extensionaccess.Open(stateDir); openErr == nil && ctx.Err() == nil {
			// The draft or reply stays out of the failure record.
			delete(arguments, "draft")
			delete(arguments, "reply")
			delete(arguments, "value")
			noted, _ := json.Marshal(arguments)
			_ = access.RecordFailure(extensionaccess.Failure{At: time.Now().UTC(), Extension: request.Plugin, Hash: item.Hash, Tool: extension.ToolName(request.Plugin, tool), Arguments: extension.DiagnosticArguments(noted), Error: err.Error()})
		}
		return plugins.Screen{}, fmt.Errorf("%s couldn’t do that. Ask in chat to fix it, or see Settings → Plugins for the reason", item.Manifest.Name)
	}
	return screen, nil
}

func callScreen(ctx context.Context, stateDir string, item extension.Installed, name string, arguments json.RawMessage) (plugins.Screen, error) {
	empty, err := os.MkdirTemp("", "noids-plugin-screen-")
	if err != nil {
		return plugins.Screen{}, err
	}
	defer os.RemoveAll(empty)
	root, err := workspace.Open(empty)
	if err != nil {
		return plugins.Screen{}, err
	}
	policy := extension.ToolPolicy{Sandbox: sandbox.DefaultPolicy(), Approve: func(context.Context, string, string) error { return nil }, Settings: pluginSettings(stateDir), Protected: pluginOffLimits(stateDir)}
	for _, owned := range extension.NewSet(item).OwnedTools(root, policy) {
		if !owned.Screen || owned.Tool.Definition().Name != extension.ToolName(item.Manifest.ID, name) {
			continue
		}
		result, err := owned.Tool.Execute(ctx, arguments)
		if err != nil {
			return plugins.Screen{}, err
		}
		now := time.Now()
		screen, err := plugins.ParseScreen(result.Content, extension.ScreenIcons, now)
		if err != nil || screen.Cards == nil {
			return screen, err
		}
		cards := make([]plugins.Card, 0, len(screen.Cards))
		for _, card := range screen.Cards {
			if card.Until.IsZero() || card.Until.After(now) {
				cards = append(cards, plugins.Card{ID: card.ID, Title: card.Title, Detail: card.Detail, Body: card.Body, Until: card.Until})
			}
		}
		store, err := plugins.OpenCards(stateDir)
		if err != nil {
			return plugins.Screen{}, err
		}
		screen.Cards = nil
		return screen, store.Replace(item.Manifest.ID, extension.ToolName(item.Manifest.ID, name), cards, now)
	}
	return plugins.Screen{}, errors.New("the screen's tool is missing")
}
