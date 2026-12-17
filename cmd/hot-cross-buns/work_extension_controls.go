package main

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/gongahkia/hot-cross-buns/internal/config"
	"github.com/gongahkia/hot-cross-buns/internal/extension"
	"github.com/gongahkia/hot-cross-buns/internal/extensionaccess"
	"github.com/gongahkia/hot-cross-buns/internal/uisnapshot"
	"github.com/gongahkia/hot-cross-buns/internal/workapp"
)

// extensionControl is Settings → Extensions: what is installed, which tools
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
	notice := ""
	if action != "status" && action != "inspect" {
		if len(args) < 2 {
			return workapp.ControlScreen{}, errors.New("open the extension again before changing it")
		}
		current, err := installedExtension(store, args[0])
		if err != nil {
			return workapp.ControlScreen{}, err
		}
		if current.Hash != args[1] {
			return workapp.ControlScreen{}, errors.New("this extension changed; open it again and review the current version")
		}
		id := args[0]
		switch action {
		case "enable", "disable":
			if err := settingsStore.Update(func(settings *config.Settings) error {
				settings.Extensions = setExtensionSetting(settings.Extensions, id, action == "enable")
				return nil
			}); err != nil {
				return workapp.ControlScreen{}, err
			}
			if action == "disable" {
				if err := access.RevokeExtension(id); err != nil {
					return workapp.ControlScreen{}, err
				}
				notice = "Disabled for future chats and scheduled tasks. Its always-allowed tools were forgotten."
			} else {
				notice = "Enabled for future chats. Each tool asks before it runs."
			}
		case "revoke":
			if len(args) != 3 {
				return workapp.ControlScreen{}, errors.New("choose one tool")
			}
			if err := access.RevokeTool(extensionaccess.Scope{Extension: id, Hash: current.Hash, Tool: args[2]}); err != nil {
				return workapp.ControlScreen{}, err
			}
			notice = args[2] + " asks before each run again."
		case "rollback":
			previous, ok, err := store.Previous(id)
			if err != nil {
				return workapp.ControlScreen{}, err
			}
			if !ok || len(args) != 3 || previous.Hash != args[2] {
				return workapp.ControlScreen{}, errors.New("the previous version changed; open the extension again")
			}
			if _, err := store.Rollback(id, previous.Hash); err != nil {
				return workapp.ControlScreen{}, err
			}
			if err := access.RevokeExtension(id); err != nil {
				return workapp.ControlScreen{}, err
			}
			notice = "Rolled back. The version you replaced is kept, so rolling back again restores it."
			args[1] = previous.Hash
		case "set-secret", "remove-secret":
			if len(args) < 3 || !slices.Contains(current.Manifest.Permissions.Secrets, args[2]) {
				return workapp.ControlScreen{}, errors.New("this extension does not declare that key")
			}
			if extension.Secrets == nil {
				return workapp.ControlScreen{}, errors.New("saving extension keys needs the macOS Keychain")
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
			screen, err := extensionList(store, access, settingsStore)
			screen.Panel.Notice = "Removed " + id + ", its previous version and its always-allowed tools."
			return screen, err
		default:
			return workapp.ControlScreen{}, errors.New("unknown extension action")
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
			return workapp.ControlScreen{}, errors.New("choose an installed extension")
		}
		screen, err := extensionDetail(store, access, settingsStore, args[0], args[1])
		if err == nil && notice != "" {
			screen.Panel.Notice = notice
		}
		return screen, err
	}
	if action != "status" || len(args) != 0 {
		return workapp.ControlScreen{}, errors.New("unknown extension action")
	}
	return extensionList(store, access, settingsStore)
}

func extensionList(store extension.Store, access extensionaccess.Store, settingsStore config.Store) (workapp.ControlScreen, error) {
	installed, err := store.List()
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
	enabled := extensionEnabled(settings.Extensions)
	screen := workapp.ControlScreen{Panel: uisnapshot.Panel{Kind: "extensions", Title: "Extensions", Subtitle: "Instructions and small tools you added to Hot Cross Buns.",
		Blocks: []uisnapshot.Block{{Lines: []string{"Ask in chat to create or change an extension; you review the exact code first. Tools run sandboxed: they reach only the hosts an extension declares and keep files only in its own data folder. Scheduled tasks use only tools you always allowed."}}}}}
	if len(installed) == 0 {
		screen.Panel.Blocks = append(screen.Panel.Blocks, uisnapshot.Block{Lines: []string{"No extensions yet. Try asking: “make yourself an extension that counts words in text”."}})
	}
	for i, item := range installed {
		state := "Disabled"
		if enabled[item.Manifest.ID] {
			state = "Enabled"
		}
		allowed := 0
		for _, tool := range item.Manifest.Tools {
			if grants.Allows(extensionaccess.Scope{Extension: item.Manifest.ID, Hash: item.Hash, Tool: extension.ToolName(item.Manifest.ID, tool.Name)}) {
				allowed++
			}
		}
		detail := fmt.Sprintf("%s · %s", state, plural(len(item.Manifest.Tools), "tool"))
		if allowed > 0 {
			detail += fmt.Sprintf(" · %d always allowed", allowed)
		}
		if failures, err := access.Failures(item.Manifest.ID); err == nil && len(failures) > 0 {
			detail += " · " + plural(len(failures), "recent failure")
		}
		if item.Manifest.Description != "" {
			detail += " · " + item.Manifest.Description
		}
		screen.Actions = append(screen.Actions, workapp.ControlAction{Key: fmt.Sprint(i + 1), Label: item.Manifest.Name, Detail: detail, Action: "inspect", Args: []string{item.Manifest.ID, item.Hash}})
	}
	screen.Actions = append(screen.Actions, workapp.ControlAction{Key: "R", Label: "Refresh", Action: "status"})
	return screen, nil
}

func extensionDetail(store extension.Store, access extensionaccess.Store, settingsStore config.Store, id, hash string) (workapp.ControlScreen, error) {
	item, err := installedExtension(store, id)
	if err != nil {
		return workapp.ControlScreen{}, err
	}
	if item.Hash != hash {
		return workapp.ControlScreen{}, errors.New("this extension changed; go back to the list and open it again")
	}
	settings, err := settingsStore.Load()
	if err != nil {
		return workapp.ControlScreen{}, err
	}
	grants, err := access.Get()
	if err != nil {
		return workapp.ControlScreen{}, err
	}
	enabled := extensionEnabled(settings.Extensions)[id]
	state := "Disabled"
	if enabled {
		state = "Enabled"
	}
	pin := []string{id, item.Hash}
	actions := []workapp.ControlAction{{Key: "B", Label: "All extensions", Action: "status"}}
	if enabled {
		actions = append(actions, workapp.ControlAction{Key: "E", Label: "Disable", Action: "disable", Args: pin, Review: true, Description: "Stop using this extension in chats and scheduled tasks and forget its always-allowed tools. Its files stay installed."})
	} else {
		actions = append(actions, workapp.ControlAction{Key: "E", Label: "Enable", Action: "enable", Args: pin, Review: true, Description: "Use this extension's instructions in future chats and offer its tools. Each tool asks before it runs."})
	}
	var toolLines []string
	for _, tool := range item.Manifest.Tools {
		name := extension.ToolName(id, tool.Name)
		mode := "asks before each run"
		if grants.Allows(extensionaccess.Scope{Extension: id, Hash: item.Hash, Tool: name}) {
			mode = "always allowed"
			actions = append(actions, workapp.ControlAction{Label: "Stop always allowing " + tool.Name, Action: "revoke", Args: append(append([]string{}, pin...), name), Review: true,
				Description: "Ask before each run of " + name + " again, in chat. Scheduled tasks stop using it."})
		}
		toolLines = append(toolLines, fmt.Sprintf("%s — %s. %s", tool.Name, mode, tool.Description))
	}
	if len(toolLines) == 0 {
		toolLines = []string{"No tools; this extension only adds instructions."}
	}
	blocks := []uisnapshot.Block{{Title: "Tools", Lines: toolLines}}
	version := []string{"Installed: " + shortHash(item.Hash)}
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
			Description: fmt.Sprintf("Replace version %s with the kept version %s. Rolling back again restores this one. Always-allowed tools ask again.", shortHash(item.Hash), shortHash(previous.Hash))})
	}
	permissions := item.Manifest.Permissions
	if len(item.Manifest.Tools) > 0 {
		network := "Network: none"
		if len(permissions.Network) > 0 {
			network = "Network: " + strings.Join(permissions.Network, ", ") + " only"
		}
		storage := "Storage: none"
		if permissions.Storage {
			size, _ := extension.DirectorySize(store.DataPath(id))
			storage = fmt.Sprintf("Storage: private data folder, %s of %d MiB used", byteSize(size), extension.MaximumStorageBytes>>20)
			if size > 0 {
				actions = append(actions, workapp.ControlAction{Label: "Delete stored data", Action: "clear-data", Args: pin, Review: true,
					Description: "Delete everything this extension saved in its data folder. Its files and settings stay."})
			}
		}
		accessLines := []string{network, storage}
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
				Description: "Kept in the macOS Keychain and given to this extension's tools as " + name + " when they run. It is never shown to the model or saved in chats, and is removed from anything a tool prints.",
				Fields:      []workapp.ControlField{{Label: name, Secret: true, Help: "Paste the key as one line."}}})
		}
		blocks = append(blocks, uisnapshot.Block{Title: "Access", Lines: append(accessLines, "Changing access means sending a new version for review.")})
	}
	blocks = append(blocks, uisnapshot.Block{Title: "Version", Lines: version})
	if instructions, err := extensionInstructions(item); err == nil && instructions != "" {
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
	actions = append(actions, workapp.ControlAction{Key: "X", Label: "Remove extension", Action: "remove", Args: pin, Review: true,
		Description: "Delete this extension's files, its previous version, its always-allowed tools and its failure history. Recreating it needs a new code review."})
	subtitle := state + " · " + plural(len(item.Manifest.Tools), "tool")
	if item.Manifest.Description != "" {
		subtitle += " · " + item.Manifest.Description
	}
	return workapp.ControlScreen{Location: "extension:" + id, Panel: uisnapshot.Panel{Kind: "extensions", Title: item.Manifest.Name, Subtitle: subtitle, Blocks: blocks}, Actions: actions}, nil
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
