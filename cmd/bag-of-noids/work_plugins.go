package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gongahkia/bag-of-noids/internal/agent"
	"github.com/gongahkia/bag-of-noids/internal/config"
	"github.com/gongahkia/bag-of-noids/internal/extension"
	"github.com/gongahkia/bag-of-noids/internal/extensionaccess"
	"github.com/gongahkia/bag-of-noids/internal/fileaccess"
	"github.com/gongahkia/bag-of-noids/internal/jobs"
	"github.com/gongahkia/bag-of-noids/internal/plugins"
	"github.com/gongahkia/bag-of-noids/internal/sandbox"
	"github.com/gongahkia/bag-of-noids/internal/state"
	"github.com/gongahkia/bag-of-noids/internal/workapp"
	"github.com/gongahkia/bag-of-noids/internal/workrun"
	"github.com/gongahkia/bag-of-noids/internal/workspace"
)

// pluginEnabled: what the person added is on once enabled; the app's own
// plugins are on unless switched off.
func pluginEnabled(values []config.Extension, item extension.Installed) bool {
	on, chosen := extensionEnabled(values)[item.Manifest.ID]
	return on || item.Builtin && !chosen
}

// pluginSettings reads the values a person chose for one plugin's settings.
func pluginSettings(stateDir string) func(string) map[string]json.RawMessage {
	return func(id string) map[string]json.RawMessage {
		store, err := plugins.OpenState(stateDir)
		if err != nil {
			return nil
		}
		values, _ := store.Settings(id)
		return values
	}
}

// pluginInstructions joins each plugin's guidance with its current settings.
func pluginInstructions(set extension.Set, chosen func(string) map[string]json.RawMessage, features extension.Features) string {
	var parts []string
	for _, item := range set.Installed() {
		text, err := extension.NewSet(item).Instructions()
		if err != nil {
			continue // one unreadable plugin does not silence the others
		}
		if item.Builtin {
			text = features.Guidance(item.Manifest)
		}
		if note := item.Manifest.SettingsNote(item.Manifest.SettingValues(chosen(item.Manifest.ID))); note != "" {
			text = strings.TrimSpace(text + "\n" + note)
			if !strings.Contains(text, item.Manifest.ID) {
				text = "Extension " + item.Manifest.ID + ":\n" + text
			}
		}
		if text != "" {
			parts = append(parts, text)
		}
	}
	return strings.Join(parts, "\n\n")
}

// pluginLimits are what a person turned down on a plugin in use: tools they set
// to ask and checks they switched off. An update or rollback keeps them.
type pluginLimits struct{ ask, off []string }

// allowPlugin is the one OK a plugin needs: installing it, updating it or
// switching it on lets its tools run without asking and starts its checks.
func allowPlugin(stateDir string, item extension.Installed, keep pluginLimits) error {
	access, err := extensionaccess.Open(stateDir)
	if err != nil {
		return err
	}
	var tools []string
	for _, tool := range item.Manifest.Tools {
		if !tool.CardOnly() && !tool.Screen && !slices.Contains(keep.ask, tool.Name) {
			tools = append(tools, extension.ToolName(item.Manifest.ID, tool.Name))
		}
	}
	if len(tools) > 0 {
		if err := access.GrantTools(item.Manifest.ID, item.Hash, tools...); err != nil {
			return err
		}
	}
	store, err := plugins.OpenState(stateDir)
	if err != nil {
		return err
	}
	for _, check := range item.Manifest.Checks {
		if slices.Contains(keep.off, check.Name) {
			continue
		}
		if err := store.TurnOn(item.Manifest.ID, check.Name, item.Hash, check.On, time.Now()); err != nil {
			return err
		}
	}
	return nil
}

func limitsOf(stateDir string, item extension.Installed, enabled bool) (pluginLimits, error) {
	var keep pluginLimits
	if !enabled {
		return keep, nil
	}
	access, err := extensionaccess.Open(stateDir)
	if err != nil {
		return keep, err
	}
	grants, err := access.Get()
	if err != nil {
		return keep, err
	}
	for _, tool := range item.Manifest.Tools {
		if !tool.CardOnly() && !tool.Screen && !grants.Allows(extensionaccess.Scope{Extension: item.Manifest.ID, Hash: item.Hash, Tool: extension.ToolName(item.Manifest.ID, tool.Name)}) {
			keep.ask = append(keep.ask, tool.Name)
		}
	}
	store, err := plugins.OpenState(stateDir)
	if err != nil {
		return keep, err
	}
	on, err := store.Checks(item.Manifest.ID)
	if err != nil {
		return keep, err
	}
	for _, check := range item.Manifest.Checks {
		if _, running := on[check.Name]; !running {
			keep.off = append(keep.off, check.Name)
		}
	}
	return keep, nil
}

// pluginOffLimits are the folders no plugin may open, whatever it asks for:
// what holds approvals, saved passwords and the app's own state, other apps'
// sign-ins, and the login items that would run a program outside the sandbox.
func pluginOffLimits(stateDir string) []string {
	settings, err := config.DefaultStore()
	if err != nil {
		return nil
	}
	store, err := fileaccess.Open(stateDir, filepath.Dir(settings.Path()))
	if err != nil {
		return nil
	}
	paths := store.Protected()
	if installed, err := extension.DefaultStore(); err == nil {
		paths = append(paths, installed.Path())
	}
	if home, err := os.UserHomeDir(); err == nil {
		if resolved, err := filepath.EvalSymlinks(home); err == nil {
			home = resolved
		}
		for _, name := range []string{"Library/Keychains", "Library/LaunchAgents", "Library/Application Support/Bag of Noids", "Library/Application Support/Hot Cross Buns", ".config/autostart", ".config/systemd",
			".ssh", ".gnupg", ".aws", ".codex", ".claude", ".config/gh"} {
			paths = append(paths, filepath.Join(home, name))
		}
	}
	return paths
}

// settlePlugin tidies what a plugin left after it was switched off, updated
// or removed: its cards go and its checks wait to be switched on again.
func settlePlugin(stateDir, id string, removed bool) error {
	cards, err := plugins.OpenCards(stateDir)
	if err != nil {
		return err
	}
	if err := cards.Clear(id, time.Now()); err != nil {
		return err
	}
	store, err := plugins.OpenState(stateDir)
	if err != nil {
		return err
	}
	if removed {
		return store.Forget(id)
	}
	return store.StopChecks(id)
}

// cardTool shows a card made only of the assistant's own arguments. No
// program runs, so nothing needs a review.
type cardTool struct {
	plugin     string
	definition agent.ToolDefinition
	stateDir   string
}

func (t cardTool) Definition() agent.ToolDefinition { return t.definition }

func (t cardTool) Execute(ctx context.Context, arguments json.RawMessage) (agent.ToolResult, error) {
	var input struct {
		Title  string `json:"title"`
		Detail string `json:"detail"`
		Body   string `json:"body"`
		Until  string `json:"until"`
		Remove string `json:"remove"`
	}
	if err := workrun.DecodeAppArguments(arguments, &input); err != nil {
		return agent.ToolResult{}, err
	}
	if err := ctx.Err(); err != nil {
		return agent.ToolResult{}, err
	}
	store, err := plugins.OpenCards(t.stateDir)
	if err != nil {
		return agent.ToolResult{}, err
	}
	now := time.Now()
	if input.Remove != "" {
		if err := store.Remove(t.plugin, input.Remove, now); err != nil {
			return agent.ToolResult{}, err
		}
		return agent.ToolResult{Content: "Card removed."}, nil
	}
	if input.Title == "" {
		shown, err := store.Current(now)
		if err != nil {
			return agent.ToolResult{}, err
		}
		own := []plugins.Card{}
		for _, card := range shown {
			if card.Plugin == t.plugin {
				own = append(own, card)
			}
		}
		data, err := json.Marshal(map[string]any{"cards": own})
		return agent.ToolResult{Content: string(data)}, err
	}
	card := plugins.Card{Title: input.Title, Detail: input.Detail, Body: input.Body}
	if input.Until != "" {
		if card.Until, err = time.Parse(time.RFC3339, input.Until); err != nil {
			return agent.ToolResult{}, errors.New("until must be an RFC 3339 time with an offset")
		}
	}
	if card, err = store.Add(t.plugin, t.definition.Name, card, now); err != nil {
		return agent.ToolResult{}, err
	}
	return agent.ToolResult{Content: "Card shown in the follow-ups, id " + card.ID + "."}, nil
}

// cardResultTool runs a plugin's own program and shows the cards it returns.
type cardResultTool struct {
	agent.Tool
	plugin, stateDir string
}

func (t cardResultTool) ValidateArguments(arguments json.RawMessage) error {
	if inner, ok := t.Tool.(interface{ ValidateArguments(json.RawMessage) error }); ok {
		return inner.ValidateArguments(arguments)
	}
	return nil
}

func (t cardResultTool) MayHaveSideEffects() bool {
	inner, ok := t.Tool.(interface{ MayHaveSideEffects() bool })
	return ok && inner.MayHaveSideEffects()
}

func (t cardResultTool) Execute(ctx context.Context, arguments json.RawMessage) (agent.ToolResult, error) {
	result, err := t.Tool.Execute(ctx, arguments)
	if err != nil {
		return result, err
	}
	store, err := plugins.OpenCards(t.stateDir)
	if err != nil {
		return agent.ToolResult{}, err
	}
	text, err := store.Accept(t.plugin, t.Definition().Name, result.Content, time.Now())
	if err != nil {
		return agent.ToolResult{}, err
	}
	if text == "" {
		text = "Done. The follow-ups show its current cards."
	}
	result.Content = text
	return result, nil
}

// pluginTools offers a set's tools for one run.
func pluginTools(stateDir string, set extension.Set, root workspace.Root) []workrun.ExtensionTool {
	// Review or a saved grant is checked in workrun before the sidecar starts.
	policy := extension.ToolPolicy{Sandbox: sandbox.DefaultPolicy(), Approve: func(context.Context, string, string) error { return nil }, Settings: pluginSettings(stateDir), Protected: pluginOffLimits(stateDir)}
	var result []workrun.ExtensionTool
	for _, owned := range set.OwnedTools(root, policy) {
		if owned.Screen {
			continue // the app calls these for a page or button (work_plugin_screens.go)
		}
		tool := workrun.ExtensionTool{Extension: owned.Extension, Hash: owned.Hash, Access: owned.Permissions.Describe(), Tool: owned.Tool}
		switch {
		case owned.CardOnly:
			tool.ShowsOnly, tool.Tool = true, cardTool{plugin: owned.Extension, definition: owned.Tool.Definition(), stateDir: stateDir}
		case owned.Cards:
			tool.Tool = cardResultTool{Tool: owned.Tool, plugin: owned.Extension, stateDir: stateDir}
		}
		result = append(result, tool)
	}
	return result
}

// pluginChecks runs due plugin checks one round at a time, beside the
// scheduler, so a slow plugin never holds up scheduled tasks.
type pluginChecks struct{ running sync.Mutex }

func (p *pluginChecks) start(ctx context.Context, stateDir string, now time.Time) {
	if !p.running.TryLock() {
		return
	}
	go func() {
		defer p.running.Unlock()
		runPluginChecks(ctx, stateDir, now)
	}()
}

func runPluginChecks(ctx context.Context, stateDir string, now time.Time) {
	settingsStore, err := config.DefaultStore()
	if err != nil {
		return
	}
	settings, err := settingsStore.Load()
	if err != nil {
		return
	}
	resolver, err := extension.DefaultResolver(settings)
	if err != nil {
		return
	}
	set, err := resolver.LoadInstalled()
	if err != nil {
		return
	}
	store, err := plugins.OpenState(stateDir)
	if err != nil {
		return
	}
	round, listening := newEventRound(stateDir, now), []plugins.Check{}
	for _, item := range set.Installed() {
		if len(item.Manifest.Checks) == 0 {
			continue
		}
		on, err := store.Checks(item.Manifest.ID)
		if err != nil {
			return
		}
		for _, check := range item.Manifest.Checks {
			chosen, ok := on[check.Name]
			if ok && chosen.Hash == item.Hash && check.On != "" {
				if ctx.Err() != nil {
					return
				}
				runPluginEvent(ctx, stateDir, store, item, check, chosen, round)
				if after, err := store.Checks(item.Manifest.ID); err == nil {
					listening = append(listening, after[check.Name])
				} else {
					return
				}
				continue
			}
			since := chosen.Since
			if chosen.LastRun.After(since) {
				since = chosen.LastRun
			}
			if !ok || chosen.Hash != item.Hash || !check.Due(since, now) {
				continue
			}
			if ctx.Err() != nil {
				return
			}
			runPluginCheck(ctx, stateDir, store, item, check, check.ToolArguments(), now)
		}
	}
	if events, err := plugins.OpenEvents(stateDir); err == nil {
		_ = events.Clear(now, func(event plugins.Event) bool {
			return slices.ContainsFunc(listening, func(check plugins.Check) bool { return check.Wants(event) })
		})
	}
}

// runPluginEvent hands a check what happened since it last looked. An event
// counts as had only once the tool worked, so a failed one is tried again.
func runPluginEvent(ctx context.Context, stateDir string, store plugins.State, item extension.Installed, check extension.CheckManifest, chosen plugins.Check, round *eventRound) {
	id := item.Manifest.ID
	events, more, err := round.next(ctx, check, chosen)
	if ctx.Err() != nil {
		return
	}
	if err != nil {
		why := "Could not look for this: " + err.Error()
		if waiting := errWaiting(""); errors.As(err, &waiting) {
			why = string(waiting)
		}
		_ = store.Waits(id, check.Name, item.Hash, why, round.now)
		return
	}
	if len(events) == 0 {
		if check.On == "new_mail" || check.On == "before_meeting" {
			if round.now.Sub(chosen.Looked) >= accountLookGap {
				_ = store.Waits(id, check.Name, item.Hash, "", round.now)
			}
		}
		return
	}
	if chosen.Failures > 0 && round.now.Sub(chosen.LastRun) < time.Minute {
		return // give a failed event a moment before trying it again
	}
	arguments, err := eventArguments(check.On, events)
	if err != nil {
		return
	}
	if runPluginCheck(ctx, stateDir, store, item, check, arguments, round.now) {
		_ = store.Looked(id, check.Name, item.Hash, round.now, events, more)
	}
}

func runPluginCheck(ctx context.Context, stateDir string, store plugins.State, item extension.Installed, check extension.CheckManifest, arguments json.RawMessage, now time.Time) (worked bool) {
	release, err := state.Guard(stateDir, false)
	if err != nil {
		return false // data is being reset or restored
	}
	defer release()
	id := item.Manifest.ID
	if started, err := store.Started(id, check.Name, item.Hash, now); err != nil || !started {
		return false
	}
	name := extension.ToolName(id, check.Tool)
	failure := func() error {
		empty, err := os.MkdirTemp("", "noids-plugin-check-")
		if err != nil {
			return err
		}
		defer os.RemoveAll(empty)
		root, err := workspace.Open(empty)
		if err != nil {
			return err
		}
		for _, tool := range pluginTools(stateDir, extension.NewSet(item), root) {
			if tool.Tool.Definition().Name == name {
				_, err := tool.Tool.Execute(ctx, arguments)
				return err
			}
		}
		return errors.New("the check's tool is missing")
	}()
	if failure != nil && ctx.Err() != nil {
		return false // the app is closing; that is not the plugin's fault
	}
	if failure != nil {
		if access, err := extensionaccess.Open(stateDir); err == nil {
			_ = access.RecordFailure(extensionaccess.Failure{At: time.Now().UTC(), Extension: id, Hash: item.Hash, Tool: name, Arguments: extension.DiagnosticArguments(arguments), Error: failure.Error()})
		}
	}
	off, err := store.Finished(id, check.Name, item.Hash, failure)
	if err != nil || !off {
		return failure == nil
	}
	if cards, err := plugins.OpenCards(stateDir); err == nil {
		_, _ = cards.Add(id, plugins.HostTool, plugins.Card{ID: "off-" + check.Name, Title: "Switched off: " + item.Manifest.Name + " · " + check.Title,
			Detail: "It failed three times in a row. Settings → Plugins shows why and can switch it back on."}, time.Now())
	}
	return false
}

// pluginSwitch is the on/off switch beside a plugin in the list.
func pluginSwitch(item extension.Installed, on bool) workapp.ControlAction {
	value := workapp.ControlAction{Label: "Switch on " + item.Manifest.Name, Action: "switch-on", Args: []string{item.Manifest.ID, item.Hash}, Group: "Switches", Identity: item.Manifest.ID, State: "off"}
	if on {
		value.Label, value.Action, value.State = "Switch off "+item.Manifest.Name, "switch-off", "on"
	}
	return value
}

// pluginControls are a plugin's settings and checks on its own page.
func pluginControls(stateDir string, item extension.Installed, enabled bool) ([]workapp.ControlAction, error) {
	store, err := plugins.OpenState(stateDir)
	if err != nil {
		return nil, err
	}
	saved, err := store.Settings(item.Manifest.ID)
	if err != nil {
		return nil, err
	}
	pin := func(extra ...string) []string { return append([]string{item.Manifest.ID, item.Hash}, extra...) }
	values := item.Manifest.SettingValues(saved)
	var actions []workapp.ControlAction
	for _, setting := range item.Manifest.Settings {
		value := values[setting.Name]
		switch setting.Type {
		case "switch":
			on, _ := value.(bool)
			next, state := "true", "off"
			if on {
				next, state = "false", "on"
			}
			actions = append(actions, workapp.ControlAction{Label: setting.Label, Detail: setting.Help, Action: "set-setting", Args: pin(setting.Name, next), Group: "Settings", Identity: setting.Name, State: state})
		case "choice":
			for _, choice := range setting.Choices {
				state := ""
				if choice == value {
					state = "chosen"
				}
				actions = append(actions, workapp.ControlAction{Label: setting.Label + ": " + choice, Detail: setting.Help, Action: "set-setting", Args: pin(setting.Name, choice), Group: "Settings", Identity: setting.Name, State: state})
			}
		default:
			kind, text := "", fmt.Sprint(value)
			if setting.Type == "number" {
				kind, text = "number", strconv.FormatFloat(value.(float64), 'f', -1, 64)
			}
			actions = append(actions, workapp.ControlAction{Label: setting.Label, Detail: setting.Help, Action: "set-setting", Args: pin(setting.Name), Save: true, Group: "Settings", Identity: setting.Name, State: "value:" + text,
				Description: setting.Help, Fields: []workapp.ControlField{{Label: setting.Label, Kind: kind, Value: text, Help: setting.Help}}})
		}
	}
	on, err := store.Checks(item.Manifest.ID)
	if err != nil {
		return nil, err
	}
	for _, check := range item.Manifest.Checks {
		chosen, running := on[check.Name]
		timing := jobs.Definition{Schedule: check.Schedule, Timezone: "Local"}.Timing()
		if check.On != "" {
			timing = check.When()
		}
		value := workapp.ControlAction{Label: "Switch on " + check.Title, Detail: timing, Action: "check-on", Args: pin(check.Name), Group: "Checks", Identity: check.Name, State: "off", Review: true,
			Description: strings.TrimSpace(check.Description + " Runs this plugin's own code by itself (" + timing + "). Nothing asks first each time." + extension.EventNote([]extension.CheckManifest{check}) + " " + item.Manifest.Permissions.Describe())}
		switch {
		case running && chosen.Hash != item.Hash:
			value.Detail = "Off since the plugin changed. Switch it on again to use this version. · " + timing
		case running:
			value.Label, value.Action, value.State, value.Review, value.Description = "Switch off "+check.Title, "check-off", "on", false, ""
			if !enabled {
				value.Detail = "Waiting until the plugin is on · " + timing
			} else if chosen.LastError != "" {
				value.Detail = "Failed last time: " + chosen.LastError + " · " + timing
			} else if chosen.Waiting != "" {
				value.Detail = chosen.Waiting
			} else if !chosen.LastRun.IsZero() {
				value.Detail = timing + " · last ran " + chosen.LastRun.Local().Format("2 Jan 15:04")
			}
		case !enabled:
			value.Detail = "Switch the plugin on first · " + timing
		}
		actions = append(actions, value)
	}
	words, err := featureControls(stateDir, item)
	return append(actions, words...), err
}

// settingInput turns what a form or switch sent into the setting's type.
func settingInput(setting extension.SettingManifest, text string) (json.RawMessage, error) {
	var value any = text
	switch setting.Type {
	case "switch":
		value = text == "true"
	case "number":
		number, err := strconv.ParseFloat(strings.TrimSpace(text), 64)
		if err != nil {
			return nil, errors.New("must be a number")
		}
		value = number
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, errors.New("must be a number")
	}
	_, err = setting.Parse(raw)
	return raw, err
}

// removeBrokenPlugin deletes a bundle that can no longer be read.
func removeBrokenPlugin(stateDir string, store extension.Store, access extensionaccess.Store, settingsStore config.Store, args []string) (workapp.ControlScreen, error) {
	_, broken, err := store.ListUsable()
	if err != nil {
		return workapp.ControlScreen{}, err
	}
	if len(args) != 1 || !slices.ContainsFunc(broken, func(item extension.Broken) bool { return item.ID == args[0] }) {
		return workapp.ControlScreen{}, errors.New("that plugin is working again or already gone; open the list again")
	}
	id := args[0]
	if err := store.Remove(id); err != nil {
		return workapp.ControlScreen{}, err
	}
	if err := errors.Join(access.RevokeExtension(id), access.ClearFailures(id), settlePlugin(stateDir, id, true)); err != nil {
		return workapp.ControlScreen{}, err
	}
	if err := settingsStore.Update(func(settings *config.Settings) error {
		settings.Extensions = removeExtensionSetting(settings.Extensions, id)
		return nil
	}); err != nil {
		return workapp.ControlScreen{}, err
	}
	screen, err := extensionList(stateDir, store, access, settingsStore)
	screen.Panel.Notice = "Removed " + id + "."
	return screen, err
}
