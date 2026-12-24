package main

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"

	"github.com/gongahkia/bag-of-noids/internal/basket"
	"github.com/gongahkia/bag-of-noids/internal/config"
	"github.com/gongahkia/bag-of-noids/internal/extension"
	"github.com/gongahkia/bag-of-noids/internal/uisnapshot"
	"github.com/gongahkia/bag-of-noids/internal/workapp"
)

// Plugins sent between friends' bags. One only ever waits: adding it takes a
// yes from the person, who sees its code and what it can reach.

// installPrepared puts a reviewed bundle in use and lets it run.
func (c appController) installPrepared(store extension.Store, prepared extension.Prepared) (extension.Installed, error) {
	keep, err := c.pluginLimits(store, prepared.ID, prepared.AlreadyInstalled)
	if err != nil {
		return extension.Installed{}, err
	}
	installed, err := store.CommitPrepared(prepared.Token, prepared.Hash, prepared.AlreadyInstalled)
	if err != nil {
		return extension.Installed{}, err
	}
	if err := c.settings.Update(func(settings *config.Settings) error {
		settings.Extensions = setExtensionSetting(settings.Extensions, installed.Manifest.ID, true)
		return nil
	}); err != nil {
		return extension.Installed{}, err
	}
	if prepared.AlreadyInstalled {
		// Grants name the old hash and can never match again; drop them.
		if err := c.revokeExtensionGrants(installed.Manifest.ID); err != nil {
			return extension.Installed{}, err
		}
	}
	if err := allowPlugin(c.stateDir, installed, keep); err != nil {
		return extension.Installed{}, err
	}
	drawPlugin(context.Background(), c.stateDir, installed)
	return installed, nil
}

// sharedPlugin is a plugin that can be sent: one the person added.
func sharedPlugin(id string) (extension.Installed, []byte, error) {
	store, err := extension.DefaultStore()
	if err != nil {
		return extension.Installed{}, nil, err
	}
	item, err := installedExtension(store, id)
	if err != nil {
		return extension.Installed{}, nil, err
	}
	if item.Builtin {
		return extension.Installed{}, nil, errors.New("every Bag of Noids already has this plugin")
	}
	packed, err := basket.PackPlugin(item.Root)
	return item, packed, err
}

const giftPromise = "Its code and words go. Its settings, saved data and keys stay here."

func sendPlugin(mine *basket.Basket, friend, id, hash string) (string, error) {
	item, packed, err := sharedPlugin(id)
	if err != nil {
		return "", err
	}
	if item.Hash != hash {
		return "", errors.New("this plugin changed; look at it again before sending it")
	}
	_, err = mine.Send(friend, basket.Request{Kind: basket.Gift, Text: item.Manifest.Name, Plugin: packed})
	return item.Manifest.Name, err
}

// unpackGift checks a friend's plugin the way any new one is checked. The
// caller must discard what it prepared.
func unpackGift(ctx context.Context, store extension.Store, request basket.Request) (extension.Prepared, error) {
	if request.Kind != basket.Gift {
		return extension.Prepared{}, errors.New("this is not a plugin")
	}
	draft, err := os.MkdirTemp("", "noids-plugin-gift-")
	if err != nil {
		return extension.Prepared{}, err
	}
	defer os.RemoveAll(draft)
	if err := basket.UnpackPlugin(request.Plugin, draft); err != nil {
		return extension.Prepared{}, err
	}
	return store.PrepareSource(ctx, draft)
}

// giftEffect says in words what adding a friend's plugin does.
func giftEffect(store extension.Store, prepared extension.Prepared, bundle extension.Installed) string {
	text := bundle.Manifest.Permissions.Describe() + checksNote(bundle.Manifest.Checks) + bundle.Manifest.ScreenNote()
	if instructions, err := extensionInstructions(bundle); err == nil && instructions != "" {
		text += " Its instructions join what your noid is told."
	}
	if prepared.AlreadyInstalled {
		if current, err := installedExtension(store, prepared.ID); err == nil {
			text += " It replaces your “" + current.Manifest.Name + "” and takes over its settings, saved data and keys. You can go back to the old one."
		}
	}
	return text
}

func giftScreen(ctx context.Context, from string, item basket.Incoming) (workapp.ControlScreen, error) {
	screen := workapp.ControlScreen{Location: "basket:" + item.ID, Panel: uisnapshot.Panel{Kind: "basket", Title: item.Request.Text, Subtitle: from + " sent you this plugin. Nobody has checked it, so add it only if you trust " + from + "."}}
	screen.Actions = append(screen.Actions, workapp.ControlAction{Key: "B", Label: "Everyone", Action: "status"})
	decline := workapp.ControlAction{Label: "No thanks", Action: "decline", Args: []string{item.ID}}
	store, err := extension.DefaultStore()
	if err != nil {
		return screen, err
	}
	prepared, err := unpackGift(ctx, store, item.Request)
	if err != nil {
		screen.Panel.Notice = "This plugin cannot be added: " + err.Error()
		screen.Actions = append(screen.Actions, decline)
		return screen, nil
	}
	defer store.DiscardPrepared(prepared.Token)
	bundle, err := store.PreparedBundle(prepared.Token, prepared.Hash)
	if err != nil {
		return screen, err
	}
	effect := giftEffect(store, prepared, bundle)
	screen.Panel.Title = bundle.Manifest.Name
	screen.Panel.Blocks = []uisnapshot.Block{{Title: "What it does", Lines: []string{bundle.Manifest.Description, effect}}}
	files, err := extensionFiles(bundle.Root)
	if err != nil {
		return screen, err
	}
	for _, file := range files {
		screen.Panel.Blocks = append(screen.Panel.Blocks, uisnapshot.Block{Title: file.Path, Lines: strings.Split(file.Content, "\n"), Collapsible: true})
	}
	screen.Actions = append(screen.Actions, workapp.ControlAction{Label: "Add plugin", Action: "add", Args: []string{item.ID, prepared.Hash}, Review: true,
		Description: "Add “" + bundle.Manifest.Name + "” from " + from + ". From then on it runs without asking each time. " + effect}, decline)
	return screen, nil
}

// addGift installs a waiting plugin, exactly as it was shown.
func addGift(ctx context.Context, stateDir string, mine *basket.Basket, id, hash string) (string, error) {
	view, err := mine.View()
	if err != nil {
		return "", err
	}
	at := slices.IndexFunc(view.Incoming, func(item basket.Incoming) bool { return item.ID == id })
	if at < 0 {
		return "", errors.New("that plugin is no longer waiting")
	}
	store, err := extension.DefaultStore()
	if err != nil {
		return "", err
	}
	settings, err := config.DefaultStore()
	if err != nil {
		return "", err
	}
	prepared, err := unpackGift(ctx, store, view.Incoming[at].Request)
	if err != nil {
		return "", err
	}
	defer store.DiscardPrepared(prepared.Token)
	if prepared.Hash != hash {
		return "", errors.New("this is not the plugin you were shown; look at it again")
	}
	installed, err := (appController{stateDir: stateDir, settings: settings}).installPrepared(store, prepared)
	if err != nil {
		return "", err
	}
	return installed.Manifest.Name, mine.Answer(id, basket.Response{Text: "Added it."})
}
