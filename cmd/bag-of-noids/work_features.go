package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/gongahkia/bag-of-noids/internal/config"
	"github.com/gongahkia/bag-of-noids/internal/extension"
	"github.com/gongahkia/bag-of-noids/internal/plugins"
	"github.com/gongahkia/bag-of-noids/internal/workapp"
	"github.com/gongahkia/bag-of-noids/internal/workrun"
)

// The app's own features are plugins whose words anyone may change while the
// app runs (internal/extension/features.go). Every request reads them afresh.

func currentFeatures(stateDir string, settings config.Settings) extension.Features {
	chosen := extensionEnabled(settings.Extensions)
	var tweaks map[string]extension.Tweak
	if store, err := plugins.OpenState(stateDir); err == nil {
		tweaks, _ = store.Tweaks() // unreadable changes leave the originals
	}
	return extension.NewFeatures(func(id string) bool {
		on, set := chosen[id]
		return set && !on
	}, tweaks)
}

func savedFeatures(stateDir string) extension.Features {
	store, err := config.DefaultStore()
	if err != nil {
		return extension.Features{}
	}
	settings, err := store.Load()
	if err != nil {
		return extension.Features{}
	}
	return currentFeatures(stateDir, settings)
}

// featureControls are the words and undo of one plugin on its own page.
func featureControls(stateDir string, item extension.Installed) ([]workapp.ControlAction, error) {
	store, err := plugins.OpenState(stateDir)
	if err != nil {
		return nil, err
	}
	shape, steps, err := store.Shape(item.Manifest.ID)
	if err != nil {
		return nil, err
	}
	pin := func(extra ...string) []string {
		return append([]string{item.Manifest.ID, item.Hash, shape.Digest()}, extra...)
	}
	var actions []workapp.ControlAction
	if item.Builtin {
		for _, text := range extension.Texts(item.Manifest.ID) {
			now, changed := shape.Texts[text.Name]
			state := ""
			if changed {
				state = "changed"
			} else {
				now = text.Original
			}
			detail := now
			if detail == "" {
				detail = "Left out"
			}
			actions = append(actions, workapp.ControlAction{Group: "Words", Identity: text.Name, State: state, Label: text.Title, Detail: detail, Action: "set-words", Save: true, Args: pin(text.Name),
				Description: "What this feature tells your noid. Clear it to leave it out.",
				Fields:      []workapp.ControlField{{Label: text.Title, Value: now, Kind: "multiline"}}})
		}
		added := shape.Added
		if added == "" {
			added = "Nothing added"
		}
		actions = append(actions, workapp.ControlAction{Group: "Words", Identity: "added", Label: "Your own instructions", Detail: added, Action: "set-added", Save: true, Args: pin(),
			Description: "Said as well as the words above. It cannot give extra access or skip an approval.",
			Fields:      []workapp.ControlField{{Label: "Your own instructions", Value: shape.Added, Kind: "multiline"}}})
	}
	if len(steps) > 0 {
		actions = append(actions, workapp.ControlAction{Label: "Undo last change", Detail: "Made " + steps[len(steps)-1].At.Local().Format("2 Jan 15:04"), Action: "undo-change", Args: pin()})
	}
	if !shape.Tweak.Empty() || len(shape.Settings) > 0 {
		actions = append(actions, workapp.ControlAction{Label: "Back to original", Detail: "Undo can bring your changes back.", Action: "reset-changes", Args: pin()})
	}
	return actions, nil
}

// changeFeature runs one of the actions featureControls offers.
func changeFeature(stateDir, action string, item extension.Installed, args []string) (string, error) {
	store, err := plugins.OpenState(stateDir)
	if err != nil {
		return "", err
	}
	want := map[string]int{"set-words": 5, "set-added": 4, "undo-change": 3, "reset-changes": 3}[action]
	if len(args) != want {
		return "", errors.New("open the plugin again before changing it")
	}
	id, expected := item.Manifest.ID, args[2]
	if action == "undo-change" {
		return "Undone.", store.UndoLast(id, expected)
	}
	shape, _, err := store.Shape(id)
	if err != nil {
		return "", err
	}
	switch action {
	case "set-words":
		if shape.Texts == nil {
			shape.Texts = map[string]string{}
		}
		shape.Texts[args[3]] = args[4]
	case "set-added":
		shape.Added = args[3]
	case "reset-changes":
		shape = plugins.Shape{}
	}
	if item.Builtin {
		if shape.Tweak, err = extension.CleanTweak(id, shape.Tweak); err != nil {
			return "", err
		}
	} else if !shape.Tweak.Empty() {
		return "", errors.New("change an added plugin by sending a new version")
	}
	return "Saved. It counts from your next message.", store.Reshape(id, shape, expected, time.Now())
}

// prepareFeature changes a plugin's words or settings from the chat, or undoes
// that. New words are shown first, since they steer every later request.
func (c appController) prepareFeature(change workrun.AppChange) (workrun.AppMutation, error) {
	var in struct {
		Action   string                     `json:"action"`
		ID       string                     `json:"id"`
		Expected string                     `json:"expected_digest"`
		Texts    map[string]string          `json:"texts"`
		Added    *string                    `json:"added"`
		Settings map[string]json.RawMessage `json:"settings"`
	}
	if err := workrun.DecodeAppArguments(change.Value, &in); err != nil {
		return workrun.AppMutation{}, err
	}
	installed, err := c.extensionStore()
	if err != nil {
		return workrun.AppMutation{}, err
	}
	item, err := installedExtension(installed, in.ID)
	if err != nil {
		return workrun.AppMutation{}, err
	}
	store, err := plugins.OpenState(c.stateDir)
	if err != nil {
		return workrun.AppMutation{}, err
	}
	shape, steps, err := store.Shape(in.ID)
	if err != nil {
		return workrun.AppMutation{}, err
	}
	if shape.Digest() != in.Expected {
		return workrun.AppMutation{}, plugins.ErrTweaked
	}
	name := item.Manifest.Name
	if in.Action != "change" && (len(in.Texts)+len(in.Settings) > 0 || in.Added != nil) {
		return workrun.AppMutation{}, errors.New("undo and reset take only id and expected_digest")
	}
	next := plugins.Shape{Tweak: extension.Tweak{Texts: maps.Clone(shape.Texts), Added: shape.Added}, Settings: maps.Clone(shape.Settings)}
	switch in.Action {
	case "undo":
		if len(steps) == 0 {
			return workrun.AppMutation{}, errors.New("there is no change to undo")
		}
		return workrun.AppMutation{Summary: name + ": last change undone.", Apply: func(ctx context.Context) (any, error) {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			return map[string]any{"undone": in.ID}, store.UndoLast(in.ID, in.Expected)
		}}, nil
	case "reset":
		next = plugins.Shape{}
	case "change":
		if next.Texts == nil {
			next.Texts = map[string]string{}
		}
		maps.Copy(next.Texts, in.Texts)
		if in.Added != nil {
			next.Added = *in.Added
		}
		if next.Settings == nil {
			next.Settings = map[string]json.RawMessage{}
		}
		for _, key := range slices.Sorted(maps.Keys(in.Settings)) {
			index := slices.IndexFunc(item.Manifest.Settings, func(value extension.SettingManifest) bool { return value.Name == key })
			if index < 0 {
				return workrun.AppMutation{}, fmt.Errorf("%s has no setting called %q", name, key)
			}
			if _, err := item.Manifest.Settings[index].Parse(in.Settings[key]); err != nil {
				return workrun.AppMutation{}, fmt.Errorf("%s: %w", item.Manifest.Settings[index].Label, err)
			}
			next.Settings[key] = in.Settings[key]
		}
	default:
		return workrun.AppMutation{}, errors.New("choose change, undo or reset")
	}
	if item.Builtin {
		if next.Tweak, err = extension.CleanTweak(in.ID, next.Tweak); err != nil {
			return workrun.AppMutation{}, err
		}
	} else if !next.Tweak.Empty() {
		return workrun.AppMutation{}, errors.New("change what an added plugin says with extension_setup update")
	}
	if next.Digest() == shape.Digest() {
		return workrun.AppMutation{}, errors.New("choose at least one thing to change")
	}
	review := workrun.WordsReview{Title: "Change how “" + name + "” works", Effect: "Counts from the next message, and can be undone in chat or in Settings → Plugins. It gives no extra access and skips no approval."}
	for _, text := range extension.Texts(in.ID) {
		if before, after := textNow(shape.Tweak, text), textNow(next.Tweak, text); before != after {
			review.Changes = append(review.Changes, workrun.WordsChange{Title: text.Title, Before: before, After: after})
		}
	}
	if next.Added != shape.Added {
		review.Changes = append(review.Changes, workrun.WordsChange{Title: "Added instructions", Before: shape.Added, After: next.Added})
	}
	// Going back to what ships with the app needs no review.
	return workrun.AppMutation{Review: len(review.Changes) > 0 && in.Action == "change", Summary: name + " changed.", Preview: review, Apply: func(ctx context.Context) (any, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		return map[string]any{"changed": in.ID, "note": "Counts from the next message. Undo is available."}, store.Reshape(in.ID, next, in.Expected, time.Now())
	}}, nil
}

func textNow(tweak extension.Tweak, text extension.Text) string {
	if changed, ok := tweak.Texts[text.Name]; ok {
		return changed
	}
	return text.Original
}

// describeFeature adds what can be changed to one inspected plugin.
func describeFeature(stateDir string, item extension.Installed, entry map[string]any) error {
	store, err := plugins.OpenState(stateDir)
	if err != nil {
		return err
	}
	shape, steps, err := store.Shape(item.Manifest.ID)
	if err != nil {
		return err
	}
	entry["change_digest"], entry["changes_to_undo"] = shape.Digest(), len(steps)
	if !item.Builtin {
		return nil
	}
	texts := map[string]any{}
	for _, text := range extension.Texts(item.Manifest.ID) {
		_, changed := shape.Texts[text.Name]
		texts[text.Name] = map[string]any{"title": text.Title, "says": textNow(shape.Tweak, text), "changed": changed}
	}
	entry["texts"], entry["added"], entry["app_tools"] = texts, shape.Added, item.Manifest.Covers
	return nil
}
