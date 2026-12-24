package main

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/gongahkia/bag-of-noids/internal/config"
	"github.com/gongahkia/bag-of-noids/internal/extension"
	"github.com/gongahkia/bag-of-noids/internal/extensionaccess"
	"github.com/gongahkia/bag-of-noids/internal/plugins"
	"github.com/gongahkia/bag-of-noids/internal/uisnapshot"
	"github.com/gongahkia/bag-of-noids/internal/workapp"
)

// extensionControl is Settings → Plugins: what is installed, which tools
// run without asking, the kept previous version and recent failures. Every
// change names the exact installed bundle it was shown for.
func extensionControl(ctx context.Context, stateDir, action string, args []string) (workapp.ControlScreen, error) {
	if err := ctx.Err(); err != nil {
		return workapp.ControlScreen{}, err
	}
	store, err := extension.DefaultStore()
	if err != nil {
		return workapp.ControlScreen{}, err
	}
	access, err := extensionaccess.Open(stateDir)
	if err != nil {
		return workapp.ControlScreen{}, err
	}
	settingsStore, err := config.DefaultStore()
	if err != nil {
		return workapp.ControlScreen{}, err
	}
	if action == "remove-broken" {
		return removeBrokenPlugin(stateDir, store, access, settingsStore, args)
	}
	notice := ""
	list := action == "switch-on" || action == "switch-off"
	if action != "status" && action != "inspect" {
		if len(args) < 2 {
			return workapp.ControlScreen{}, errors.New("open the plugin again before changing it")
		}
		current, err := installedExtension(store, args[0])
		if err != nil {
			return workapp.ControlScreen{}, err
		}
		if current.Hash != args[1] {
			return workapp.ControlScreen{}, errors.New("this plugin changed; open it again and review the current version")
		}
		id := args[0]
		switch action {
		case "enable", "disable", "switch-on", "switch-off":
			on := action == "enable" || action == "switch-on"
			if err := settingsStore.Update(func(settings *config.Settings) error {
				settings.Extensions = setExtensionSetting(settings.Extensions, id, on)
				return nil
			}); err != nil {
				return workapp.ControlScreen{}, err
			}
			if !on {
				if err := access.RevokeExtension(id); err != nil {
					return workapp.ControlScreen{}, err
				}
				if err := settlePlugin(stateDir, id, false); err != nil {
					return workapp.ControlScreen{}, err
				}
				notice = current.Manifest.Name + " is off. Its cards are gone, and its checks have stopped."
			} else {
				if !current.Builtin {
					if err := allowPlugin(stateDir, current, pluginLimits{}); err != nil {
						return workapp.ControlScreen{}, err
					}
				}
				notice = current.Manifest.Name + " is on from your next message."
			}
		case "set-setting":
			if len(args) != 4 {
				return workapp.ControlScreen{}, errors.New("choose one setting")
			}
			index := slices.IndexFunc(current.Manifest.Settings, func(item extension.SettingManifest) bool { return item.Name == args[2] })
			if index < 0 {
				return workapp.ControlScreen{}, errors.New("this plugin has no such setting")
			}
			setting := current.Manifest.Settings[index]
			raw, err := settingInput(setting, args[3])
			if err != nil {
				return workapp.ControlScreen{}, fmt.Errorf("%s: %w", setting.Label, err)
			}
			state, err := plugins.OpenState(stateDir)
			if err != nil {
				return workapp.ControlScreen{}, err
			}
			if err := state.SetSetting(id, setting.Name, raw); err != nil {
				return workapp.ControlScreen{}, err
			}
			notice = "Saved."
		case "set-words", "set-added", "undo-change", "reset-changes":
			if notice, err = changeFeature(stateDir, action, current, args); err != nil {
				return workapp.ControlScreen{}, err
			}
		case "check-on", "check-off":
			if len(args) != 3 || !slices.ContainsFunc(current.Manifest.Checks, func(item extension.CheckManifest) bool { return item.Name == args[2] }) {
				return workapp.ControlScreen{}, errors.New("this plugin has no such check")
			}
			state, err := plugins.OpenState(stateDir)
			if err != nil {
				return workapp.ControlScreen{}, err
			}
			if action == "check-off" {
				if err := state.TurnOff(id, args[2]); err != nil {
					return workapp.ControlScreen{}, err
				}
				notice = "That check no longer runs."
				break
			}
			if settings, err := settingsStore.Load(); err != nil {
				return workapp.ControlScreen{}, err
			} else if !pluginEnabled(settings.Extensions, current) {
				return workapp.ControlScreen{}, errors.New("switch the plugin on first")
			}
			event := current.Manifest.Checks[slices.IndexFunc(current.Manifest.Checks, func(item extension.CheckManifest) bool { return item.Name == args[2] })].On
			if err := state.TurnOn(id, args[2], current.Hash, event, time.Now()); err != nil {
				return workapp.ControlScreen{}, err
			}
			if cards, err := plugins.OpenCards(stateDir); err == nil {
				_ = cards.Replace(id, plugins.HostTool, nil, time.Now())
			}
			notice = "That check is on. It runs while Bag of Noids is open."
		case "revoke":
			if len(args) != 3 {
				return workapp.ControlScreen{}, errors.New("choose one tool")
			}
			if err := access.RevokeTool(extensionaccess.Scope{Extension: id, Hash: current.Hash, Tool: args[2]}); err != nil {
				return workapp.ControlScreen{}, err
			}
			notice = args[2] + " asks before each run again."
		case "rollback":
			if current.Builtin {
				return workapp.ControlScreen{}, errors.New("this plugin is part of the app and has no earlier version")
			}
			previous, ok, err := store.Previous(id)
			if err != nil {
				return workapp.ControlScreen{}, err
			}
			if !ok || len(args) != 3 || previous.Hash != args[2] {
				return workapp.ControlScreen{}, errors.New("the previous version changed; open the plugin again")
			}
			if _, err := store.Rollback(id, previous.Hash); err != nil {
				return workapp.ControlScreen{}, err
			}
			if err := access.RevokeExtension(id); err != nil {
				return workapp.ControlScreen{}, err
			}
			settings, err := settingsStore.Load()
			if err != nil {
				return workapp.ControlScreen{}, err
			}
			enabled := pluginEnabled(settings.Extensions, current)
			keep, err := limitsOf(stateDir, current, enabled)
			if err != nil {
				return workapp.ControlScreen{}, err
			}
			if err := settlePlugin(stateDir, id, false); err != nil {
				return workapp.ControlScreen{}, err
			}
			if enabled {
				if err := allowPlugin(stateDir, previous, keep); err != nil {
					return workapp.ControlScreen{}, err
				}
			}
			notice = "Rolled back. The version you replaced is kept, so rolling back again restores it."
			args[1] = previous.Hash
		case "set-secret", "remove-secret":
			if len(args) < 3 || !slices.Contains(current.Manifest.Permissions.Secrets, args[2]) {
				return workapp.ControlScreen{}, errors.New("this plugin does not declare that key")
			}
			if extension.Secrets == nil {
				return workapp.ControlScreen{}, errors.New("saving plugin keys needs the macOS Keychain")
			}
			name := extension.SecretName(id, args[2])
			if action == "remove-secret" {
				if err := extension.Secrets.Delete(name); err != nil {
					return workapp.ControlScreen{}, err
				}
				notice = args[2] + " removed from the Keychain."
				break
			}
			if len(args) != 4 || strings.TrimSpace(args[3]) == "" {
				return workapp.ControlScreen{}, errors.New("paste the key as one line")
			}
			if err := extension.Secrets.Set(name, strings.TrimSpace(args[3])); err != nil {
				return workapp.ControlScreen{}, err
			}
			notice = args[2] + " saved in the Keychain. Its tools receive it when they run."
		case "clear-failures":
			if err := access.ClearFailures(id); err != nil {
				return workapp.ControlScreen{}, err
			}
			notice = "Failure history cleared."
		case "clear-data":
			if err := store.ClearData(id); err != nil {
				return workapp.ControlScreen{}, err
			}
			notice = "Stored data deleted."
		case "remove":
			if current.Builtin {
				return workapp.ControlScreen{}, errors.New("this plugin is part of the app; switch it off instead")
			}
			if err := settlePlugin(stateDir, id, true); err != nil {
				return workapp.ControlScreen{}, err
			}
			if err := access.RevokeExtension(id); err != nil {
				return workapp.ControlScreen{}, err
			}
			if err := access.ClearFailures(id); err != nil {
				return workapp.ControlScreen{}, err
			}
			if err := store.Remove(id); err != nil {
				return workapp.ControlScreen{}, err
			}
			if err := settingsStore.Update(func(settings *config.Settings) error {
				settings.Extensions = removeExtensionSetting(settings.Extensions, id)
				return nil
			}); err != nil {
				return workapp.ControlScreen{}, err
			}
			screen, err := extensionList(stateDir, store, access, settingsStore)
			screen.Panel.Notice = "Removed " + id + " and its previous version."
			return screen, err
		default:
			return workapp.ControlScreen{}, errors.New("unknown plugin action")
		}
		if list {
			screen, err := extensionList(stateDir, store, access, settingsStore)
			screen.Panel.Notice = notice
			return screen, err
		}
		action, args = "inspect", args[:2]
		if action == "inspect" && len(args) == 2 {
			if updated, err := installedExtension(store, id); err == nil {
				args[1] = updated.Hash
			}
		}
	}
	if action == "inspect" {
		if len(args) != 2 {
			return workapp.ControlScreen{}, errors.New("choose an installed plugin")
		}
		screen, err := extensionDetail(stateDir, store, access, settingsStore, args[0], args[1])
		if err == nil && notice != "" {
			screen.Panel.Notice = notice
		}
		return screen, err
	}
	if action != "status" || len(args) != 0 {
		return workapp.ControlScreen{}, errors.New("unknown plugin action")
	}
	return extensionList(stateDir, store, access, settingsStore)
}

func extensionList(stateDir string, store extension.Store, access extensionaccess.Store, settingsStore config.Store) (workapp.ControlScreen, error) {
	installed, broken, err := store.ListUsable()
	if err != nil {
		return workapp.ControlScreen{}, err
	}
	builtins, err := extension.Builtins()
	if err != nil {
		return workapp.ControlScreen{}, err
	}
	settings, err := settingsStore.Load()
	if err != nil {
		return workapp.ControlScreen{}, err
	}
	grants, err := access.Get()
	if err != nil {
		return workapp.ControlScreen{}, err
	}
	screen := workapp.ControlScreen{Panel: uisnapshot.Panel{Kind: "extensions", Title: "Plugins", Subtitle: "Features you can switch on or off: ours, and ones you add.",
		Blocks: []uisnapshot.Block{{Lines: []string{"Ask in chat to make or change a plugin; you review the exact code first. Once a plugin is on, it runs without asking each time, in chats, scheduled tasks and its own checks. Its page says what it can reach. No plugin can reach your saved passwords or approve anything for you."}}}}}
	if len(installed) == 0 {
		screen.Panel.Blocks = append(screen.Panel.Blocks, uisnapshot.Block{Lines: []string{"None added yet. Try asking: “make yourself a plugin that shows tomorrow’s weather as a card each evening”."}})
	}
	tweaks := map[string]extension.Tweak{}
	if state, err := plugins.OpenState(stateDir); err == nil {
		tweaks, _ = state.Tweaks()
	}
	for i, item := range append(builtins, installed...) {
		on := pluginEnabled(settings.Extensions, item)
		group := "Added by you"
		if item.Builtin {
			group = "Built in"
		}
		allowed := 0
		for _, tool := range item.Manifest.Tools {
			if grants.Allows(extensionaccess.Scope{Extension: item.Manifest.ID, Hash: item.Hash, Tool: extension.ToolName(item.Manifest.ID, tool.Name)}) {
				allowed++
			}
		}
		detail := item.Manifest.Description
		if !tweaks[item.Manifest.ID].Empty() {
			detail += " · changed by you"
		}
		if detail == "" {
			detail = plural(len(item.Manifest.Tools), "tool")
		}
		if asks := programTools(item) - allowed; on && asks > 0 {
			detail += fmt.Sprintf(" · %s", plural(asks, "tool")+" set to ask")
		}
		if failures, err := access.Failures(item.Manifest.ID); err == nil && len(failures) > 0 {
			detail += " · " + plural(len(failures), "recent failure")
		}
		screen.Actions = append(screen.Actions, workapp.ControlAction{Key: fmt.Sprint(i + 1), Label: item.Manifest.Name, Detail: detail, Action: "inspect", Args: []string{item.Manifest.ID, item.Hash}, Group: group, Identity: item.Manifest.ID})
		screen.Actions = append(screen.Actions, pluginSwitch(item, on))
	}
	for _, item := range broken {
		screen.Actions = append(screen.Actions, workapp.ControlAction{Label: "Remove " + item.ID, Detail: "Switched off because its files can’t be read: " + item.Problem, Action: "remove-broken", Args: []string{item.ID}, Group: "Needs attention", Identity: item.ID, Review: true,
			Description: "This plugin's files are damaged or were changed outside the app, so it is not used. Delete its files and settings."})
	}
	screen.Actions = append(screen.Actions, workapp.ControlAction{Key: "R", Label: "Refresh", Action: "status"})
	return screen, nil
}

func extensionDetail(stateDir string, store extension.Store, access extensionaccess.Store, settingsStore config.Store, id, hash string) (workapp.ControlScreen, error) {
	item, err := installedExtension(store, id)
	if err != nil {
		return workapp.ControlScreen{}, err
	}
	if item.Hash != hash {
		return workapp.ControlScreen{}, errors.New("this plugin changed; go back to the list and open it again")
	}
	settings, err := settingsStore.Load()
	if err != nil {
		return workapp.ControlScreen{}, err
	}
	grants, err := access.Get()
	if err != nil {
		return workapp.ControlScreen{}, err
	}
	enabled := pluginEnabled(settings.Extensions, item)
	pin := []string{id, item.Hash}
	toggle := workapp.ControlAction{Key: "E", Label: "Enable", Action: "enable", Args: pin, State: "off"}
	if enabled {
		toggle.Label, toggle.Action, toggle.State = "Disable", "disable", "on"
	}
	actions := []workapp.ControlAction{{Key: "B", Label: "All plugins", Action: "status"}, toggle}
	more, err := pluginControls(stateDir, item, enabled)
	if err != nil {
		return workapp.ControlScreen{}, err
	}
	actions = append(actions, more...)
	var toolLines []string
	for _, tool := range item.Manifest.Tools {
		name := extension.ToolName(id, tool.Name)
		mode := "asks before each run"
		if tool.CardOnly() {
			mode = "shows a card"
		}
		if tool.Screen {
			mode = "runs when you open its page or press its button"
		}
		if grants.Allows(extensionaccess.Scope{Extension: id, Hash: item.Hash, Tool: name}) {
			mode = "runs without asking"
			actions = append(actions, workapp.ControlAction{Label: "Ask before each use of " + tool.Name, Action: "revoke", Args: append(append([]string{}, pin...), name), Review: true,
				Description: "Chats ask you before each use of this tool, and scheduled tasks stop using it. Switching the plugin off and on again undoes this."})
		}
		toolLines = append(toolLines, fmt.Sprintf("%s — %s. %s", tool.Name, mode, tool.Description))
	}
	if len(toolLines) == 0 {
		toolLines = []string{"No tools; this plugin only adds instructions."}
		if len(item.Manifest.Covers) > 0 {
			toolLines = []string{"Built into the app: " + strings.Join(item.Manifest.Covers, ", ") + ". They go when you switch this off."}
		}
	}
	blocks := []uisnapshot.Block{{Title: "Tools", Lines: toolLines}}
	var places []string
	for _, page := range item.Manifest.Pages {
		places = append(places, "Page in the menu: "+page.Title)
	}
	for _, button := range item.Manifest.Buttons {
		where := "message box"
		if button.Place == "reply" {
			where = "reply"
		}
		places = append(places, "Button by the "+where+": "+button.Label)
	}
	if len(places) > 0 {
		blocks = append(blocks, uisnapshot.Block{Title: "In the app", Lines: places})
	}
	version := []string{"Installed: " + shortHash(item.Hash)}
	if item.Builtin {
		version = []string{"Part of Bag of Noids; it updates with the app."}
	}
	if previous, ok, err := store.Previous(id); err == nil && ok {
		version = append(version, "Previous version kept: "+shortHash(previous.Hash))
		if from, err := extensionFiles(item.Root); err == nil {
			if to, err := extensionFiles(previous.Root); err == nil {
				var differs []string
				for _, file := range extensionFileChanges(from, to) {
					switch file.Change {
					case "changed":
						differs = append(differs, file.Path)
					case "added":
						differs = append(differs, file.Path+" (only in the previous version)")
					case "removed":
						differs = append(differs, file.Path+" (not in the previous version)")
					}
				}
				if len(differs) > 0 {
					version = append(version, "Files that differ: "+strings.Join(differs, ", "))
				}
			}
		}
		actions = append(actions, workapp.ControlAction{Label: "Roll back to previous version", Action: "rollback", Args: append(append([]string{}, pin...), previous.Hash), Review: true,
			Description: fmt.Sprintf("Replace version %s with the kept version %s. Rolling back again restores this one.", shortHash(item.Hash), shortHash(previous.Hash))})
	}
	permissions := item.Manifest.Permissions
	if !item.Builtin && len(item.Manifest.Tools) > 0 {
		network := "Network: none"
		if len(permissions.Network) > 0 {
			network = "Network: " + strings.Join(permissions.Network, ", ") + " only"
		}
		if permissions.AnyWebsite() {
			network = "Network: any website"
		}
		files := map[string]string{"": "Your files: none", "read": "Your files: can read your home folder", "write": "Your files: can read, change and delete in your home folder"}[permissions.Files]
		storage := "Storage: none"
		if permissions.Storage {
			size, _ := extension.DirectorySize(store.DataPath(id))
			storage = fmt.Sprintf("Storage: private data folder, %s of %d MiB used", byteSize(size), extension.MaximumStorageBytes>>20)
			if size > 0 {
				actions = append(actions, workapp.ControlAction{Label: "Delete stored data", Action: "clear-data", Args: pin, Review: true,
					Description: "Delete everything this plugin saved in its data folder. Its files and settings stay."})
			}
		}
		accessLines := []string{network, files, storage}
		for _, name := range permissions.Secrets {
			state := "not saved yet; its tools fail until you paste it"
			label := "Paste key " + name
			if extension.SecretSaved(id, name) {
				state, label = "saved in the Keychain", "Replace key "+name
				actions = append(actions, workapp.ControlAction{Label: "Remove key " + name, Action: "remove-secret", Args: append(append([]string{}, pin...), name), Review: true,
					Description: "Delete " + name + " from the Keychain. Tools that need it fail until you paste it again."})
			}
			accessLines = append(accessLines, "Key "+name+": "+state)
			actions = append(actions, workapp.ControlAction{Label: label, Action: "set-secret", Args: append(append([]string{}, pin...), name),
				Description: "Kept in the macOS Keychain and given to this plugin's tools as " + name + " when they run. It is never shown to the model or saved in chats, and is removed from anything a tool prints.",
				Fields:      []workapp.ControlField{{Label: name, Secret: true, Help: "Paste the key as one line."}}})
		}
		blocks = append(blocks, uisnapshot.Block{Title: "Access", Lines: append(accessLines, "Changing access means sending a new version for review.")})
	}
	blocks = append(blocks, uisnapshot.Block{Title: "Version", Lines: version})
	if instructions, err := extensionInstructions(item); err == nil && instructions != "" && !item.Builtin {
		blocks = append(blocks, uisnapshot.Block{Title: "Instructions", Lines: strings.Split(instructions, "\n"), Collapsible: true})
	}
	failures, err := access.Failures(id)
	if err != nil {
		return workapp.ControlScreen{}, err
	}
	if len(failures) > 0 {
		var lines []string
		for index, failure := range failures {
			if index == 5 {
				lines = append(lines, fmt.Sprintf("…and %d earlier", len(failures)-5))
				break
			}
			version := ""
			if failure.Hash != item.Hash {
				version = " (older version)"
			}
			lines = append(lines, failure.At.Local().Format("2 Jan 15:04")+" · "+failure.Tool+version)
			for _, line := range strings.Split(failure.Error, "\n") {
				lines = append(lines, "    "+line)
			}
		}
		blocks = append(blocks, uisnapshot.Block{Title: "Recent failures", Lines: lines, Collapsible: true})
		actions = append(actions, workapp.ControlAction{Label: "Clear failure history", Action: "clear-failures", Args: pin})
	}
	if !item.Builtin {
		actions = append(actions, workapp.ControlAction{Key: "X", Label: "Remove plugin", Action: "remove", Args: pin, Review: true,
			Description: "Delete this plugin's files, its previous version and its failure history."})
	}
	subtitle := item.Manifest.Description
	return workapp.ControlScreen{Location: "extension:" + id, Panel: uisnapshot.Panel{Kind: "extensions", Title: item.Manifest.Name, Subtitle: subtitle, Blocks: blocks}, Actions: actions}, nil
}

// programTools counts the tools that run a plugin's own code in chats.
func programTools(item extension.Installed) int {
	count := 0
	for _, tool := range item.Manifest.Tools {
		if len(tool.Command) > 0 && !tool.Screen {
			count++
		}
	}
	return count
}

func extensionInstructions(item extension.Installed) (string, error) {
	return extension.NewSet(item).Instructions()
}

func byteSize(size int64) string {
	switch {
	case size >= 1<<20:
		return fmt.Sprintf("%.1f MiB", float64(size)/(1<<20))
	case size >= 1<<10:
		return fmt.Sprintf("%.1f KiB", float64(size)/(1<<10))
	}
	return fmt.Sprintf("%d bytes", size)
}

func shortHash(hash string) string {
	if len(hash) > 12 {
		return hash[:12]
	}
	return hash
}

func plural(count int, noun string) string {
	if count == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", count, noun)
}
