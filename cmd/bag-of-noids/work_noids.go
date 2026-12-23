package main

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"maps"
	"slices"
	"strings"

	"github.com/gongahkia/bag-of-noids/internal/noids"
	"github.com/gongahkia/bag-of-noids/internal/uisnapshot"
	"github.com/gongahkia/bag-of-noids/internal/workapp"
	"github.com/gongahkia/bag-of-noids/internal/workrun"
)

// The noids a person makes (internal/noids), from Settings → Noids and from
// the chat. Both save at once except that the chat shows words it wrote for a
// noid before they are kept.

// The parts of a look, in the order the page shows them.
var lookParts = []struct{ key, label string }{{"shape", "Shape"}, {"color", "Colour"}, {"finish", "Finish"}, {"eyes", "Eyes"}, {"move", "Movement"}}

func currentLookOptions() (lookOptions, bool) {
	_, path, err := lookFiles()
	if err != nil {
		return lookOptions{}, false
	}
	options, err := readLookOptions(path)
	return options, err == nil
}

// startingLook gives a noid a look of its own, worked out from its name so
// that two noids rarely match.
func startingLook(seed string, chosen map[string]string) map[string]string {
	options, ok := currentLookOptions()
	if !ok {
		return chosen
	}
	sum := sha256.Sum256([]byte(seed))
	at := 0
	pick := func(count int) int {
		value := binary.BigEndian.Uint16(sum[at : at+2])
		at += 2
		return int(value) % count
	}
	look := map[string]string{}
	if len(options.Colors) > 0 {
		color := options.Colors[pick(len(options.Colors))]
		look["color"], look["accent"] = color.ID, color.GoesWith
	}
	for _, key := range slices.Sorted(maps.Keys(options.Choices)) {
		if list := options.Choices[key]; len(list) > 0 && at < 28 {
			look[key] = list[pick(len(list))].ID
		}
	}
	maps.Copy(look, chosen)
	if chosen["color"] != "" && chosen["accent"] == "" {
		look["accent"] = accentFor(options, chosen["color"])
	}
	return look
}

func accentFor(options lookOptions, color string) string {
	for _, option := range options.Colors {
		if option.ID == color {
			return option.GoesWith
		}
	}
	return color
}

func noidsControl(ctx context.Context, stateDir, action string, args []string) (workapp.ControlScreen, error) {
	if err := ctx.Err(); err != nil {
		return workapp.ControlScreen{}, err
	}
	store, err := noids.Open(stateDir)
	if err != nil {
		return workapp.ControlScreen{}, err
	}
	arg := func(index int) string {
		if index < len(args) {
			return args[index]
		}
		return ""
	}
	open := ""
	switch action {
	case "status", "inspect":
		open = arg(0)
	case "add":
		added, err := store.Add(noids.Noid{Name: arg(0), Purpose: arg(1), Instructions: arg(2), Look: startingLook(arg(0), nil)})
		if err != nil {
			return workapp.ControlScreen{}, err
		}
		open = added.ID
	case "idea":
		at := slices.IndexFunc(noids.Ideas, func(n noids.Noid) bool { return n.Name == arg(0) })
		if at < 0 {
			return workapp.ControlScreen{}, errors.New("that idea is no longer here")
		}
		idea := noids.Ideas[at]
		idea.Look = startingLook(idea.Name, nil)
		if _, err := store.Add(idea); err != nil {
			return workapp.ControlScreen{}, err
		}
	case "set", "remove":
		noid := store.Find(arg(0))
		if noid == nil {
			return workapp.ControlScreen{}, noids.ErrChanged
		}
		if action == "remove" {
			if err := store.Remove(noid.ID, arg(1)); err != nil {
				return workapp.ControlScreen{}, err
			}
			break
		}
		if err := setNoidField(noid, arg(2), arg(3)); err != nil {
			return workapp.ControlScreen{}, err
		}
		if err := store.Update(*noid, arg(1)); err != nil {
			return workapp.ControlScreen{}, err
		}
		open = noid.ID
	default:
		return workapp.ControlScreen{}, errors.New("unknown noid action")
	}
	if noid := store.Find(open); noid != nil {
		return noidPage(*noid), nil
	}
	list, err := store.List()
	if err != nil {
		return workapp.ControlScreen{}, err
	}
	return noidList(list), nil
}

func setNoidField(noid *noids.Noid, field, value string) error {
	switch field {
	case "name":
		noid.Name = value
	case "purpose":
		noid.Purpose = value
	case "instructions":
		noid.Instructions = value
	default:
		options, ok := currentLookOptions()
		if !ok {
			return errors.New("looks can be changed from the Bag of Noids app")
		}
		clean, err := cleanLook(options, map[string]string{field: value})
		if err != nil || field == "name" {
			return errors.New("that look is not available")
		}
		look := maps.Clone(noid.Look)
		if look == nil {
			look = map[string]string{}
		}
		maps.Copy(look, clean)
		if field == "color" {
			look["accent"] = accentFor(options, value)
		}
		noid.Look = look
	}
	return nil
}

func noidFields(noid noids.Noid) []workapp.ControlField {
	return []workapp.ControlField{
		{Label: "Name", Value: noid.Name, Help: "Up to 24 characters. Use it in chat to ask for this noid."},
		{Label: "What it’s for", Value: noid.Purpose, Help: "One sentence. It decides which requests go to this noid."},
		{Label: "Instructions", Value: noid.Instructions, Kind: "multiline", Help: "Optional. How it should work, every time."},
	}
}

func noidList(list []noids.Noid) workapp.ControlScreen {
	screen := workapp.ControlScreen{Panel: uisnapshot.Panel{Kind: "noids", Title: "Noids",
		Subtitle: "Helpers with a purpose of their own. Ask for one by name, or just ask and the right one takes it.",
		Blocks: []uisnapshot.Block{{Title: "About", Lines: []string{
			"Your main chat stays the one place you talk. When a request suits a noid, that noid does it as a task and answers there.",
			"A noid at work can bring in your other noids to look things up at the same time.",
			"A noid has the same access as Bag of Noids and asks you the same questions. It never gets more."}}}}}
	have := map[string]bool{}
	for _, noid := range list {
		have[strings.ToLower(noid.Name)] = true
		screen.Actions = append(screen.Actions, workapp.ControlAction{Group: "Your noids", Identity: noid.ID, Label: noid.Name, Detail: noid.Purpose, Look: noid.Look, Action: "inspect", Args: []string{noid.ID}})
	}
	for _, idea := range noids.Ideas {
		if !have[strings.ToLower(idea.Name)] {
			screen.Actions = append(screen.Actions, workapp.ControlAction{Group: "Ideas", Identity: idea.Name, Label: "Add " + idea.Name, Detail: idea.Purpose, Look: startingLook(idea.Name, nil), Action: "idea", Args: []string{idea.Name}})
		}
	}
	screen.Actions = append(screen.Actions,
		workapp.ControlAction{Key: "N", Label: "Make a noid", Action: "add", Save: true, Fields: noidFields(noids.Noid{})},
		workapp.ControlAction{Key: "R", Label: "Refresh", Action: "status"})
	return screen
}

func noidPage(noid noids.Noid) workapp.ControlScreen {
	digest := noid.Digest()
	set := func(field string) []string { return []string{noid.ID, digest, field} }
	fields := noidFields(noid)
	written := "None"
	if noid.Instructions != "" {
		written = noid.Instructions
	}
	screen := workapp.ControlScreen{Location: "noid:" + noid.ID, Panel: uisnapshot.Panel{Kind: "noids", Title: noid.Name, Subtitle: noid.Purpose}}
	screen.Actions = append(screen.Actions,
		workapp.ControlAction{Key: "B", Label: "All noids", Action: "status", Look: noid.Look, Identity: noid.ID},
		workapp.ControlAction{Group: "About", Label: "Name", Detail: noid.Name, Action: "set", Args: set("name"), Save: true, Fields: fields[:1]},
		workapp.ControlAction{Group: "About", Label: "What it’s for", Detail: noid.Purpose, Action: "set", Args: set("purpose"), Save: true, Fields: fields[1:2]},
		workapp.ControlAction{Group: "About", Label: "Instructions", Detail: written, Action: "set", Args: set("instructions"), Save: true, Fields: fields[2:]})
	if options, ok := currentLookOptions(); ok {
		for _, part := range lookParts {
			list := options.Choices[part.key]
			if part.key == "color" {
				list = options.Colors
			}
			for _, choice := range list {
				state := ""
				if noid.Look[part.key] == choice.ID {
					state = "chosen"
				}
				screen.Actions = append(screen.Actions, workapp.ControlAction{Group: "Look", Identity: part.key, State: state, Label: part.label + ": " + choice.Label, Action: "set", Args: append(set(part.key), choice.ID)})
			}
		}
	}
	screen.Actions = append(screen.Actions, workapp.ControlAction{Label: "Remove noid", Action: "remove", Args: []string{noid.ID, digest}, Review: true,
		Description: noid.Name + " stops taking new work. Its past tasks stay in your chats."})
	return screen
}

func (c appController) inspectNoids() (any, error) {
	store, err := noids.Open(c.stateDir)
	if err != nil {
		return nil, err
	}
	list, err := store.List()
	if err != nil {
		return nil, err
	}
	items := []map[string]any{}
	for _, noid := range list {
		items = append(items, map[string]any{"noid": noid, "digest": noid.Digest()})
	}
	result := map[string]any{"noids": items, "most": noids.Most, "ideas": noids.Ideas}
	if options, ok := currentLookOptions(); ok {
		result["look_options"] = options
	}
	return result, nil
}

func (c appController) prepareNoid(change workrun.AppChange) (workrun.AppMutation, error) {
	var in struct {
		Action       string            `json:"action"`
		ID           string            `json:"id"`
		Expected     string            `json:"expected_digest"`
		Name         *string           `json:"name"`
		Purpose      *string           `json:"purpose"`
		Instructions *string           `json:"instructions"`
		Look         map[string]string `json:"look"`
	}
	if err := workrun.DecodeAppArguments(change.Value, &in); err != nil {
		return workrun.AppMutation{}, err
	}
	store, err := noids.Open(c.stateDir)
	if err != nil {
		return workrun.AppMutation{}, err
	}
	look := map[string]string{}
	if len(in.Look) > 0 {
		options, ok := currentLookOptions()
		if !ok {
			return workrun.AppMutation{}, errors.New("a noid's look can only be chosen from the Bag of Noids app")
		}
		if _, named := in.Look["name"]; named {
			return workrun.AppMutation{}, errors.New("put the name beside look, not in it")
		}
		if look, err = cleanLook(options, in.Look); err != nil {
			return workrun.AppMutation{}, err
		}
		if look["color"] != "" && look["accent"] == "" {
			look["accent"] = accentFor(options, look["color"])
		}
	}
	noid := noids.Noid{}
	if in.Action != "create" {
		found := store.Find(in.ID)
		if found == nil || found.Digest() != in.Expected {
			return workrun.AppMutation{}, noids.ErrChanged
		}
		noid = *found
	}
	before := noid
	if in.Action == "remove" {
		return workrun.AppMutation{Review: true, Summary: noid.Name + " removed.", Preview: map[string]any{"remove": noid, "effect": "It stops taking new work. Its past tasks stay."}, Apply: func(ctx context.Context) (any, error) {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			return map[string]any{"removed": noid.ID}, store.Remove(noid.ID, in.Expected)
		}}, nil
	}
	if in.Action != "create" && in.Action != "update" {
		return workrun.AppMutation{}, errors.New("choose create, update or remove")
	}
	for _, field := range []struct {
		from *string
		to   *string
	}{{in.Name, &noid.Name}, {in.Purpose, &noid.Purpose}, {in.Instructions, &noid.Instructions}} {
		if field.from != nil {
			*field.to = *field.from
		}
	}
	if in.Action == "create" {
		// A stand-in id, so the words can be checked before the review.
		noid.ID, noid.Look = "noid", startingLook(noid.Name, look)
	} else {
		merged := maps.Clone(noid.Look)
		if merged == nil {
			merged = map[string]string{}
		}
		maps.Copy(merged, look)
		noid.Look = merged
	}
	if noid, err = noid.Clean(); err != nil {
		return workrun.AppMutation{}, err
	}
	if noid.Digest() == before.Digest() {
		return workrun.AppMutation{}, errors.New("choose at least one thing to change")
	}
	words := in.Action == "create" || noid.Name != before.Name || noid.Purpose != before.Purpose || noid.Instructions != before.Instructions
	review := workrun.WordsReview{Title: "Make “" + noid.Name + "”", Effect: "Requests that suit it can go to this noid. It gets no extra access."}
	if in.Action == "update" {
		review.Title = "Change “" + before.Name + "”"
	}
	for _, change := range []workrun.WordsChange{{Title: "Name", Before: before.Name, After: noid.Name}, {Title: "What it’s for", Before: before.Purpose, After: noid.Purpose}, {Title: "Instructions", Before: before.Instructions, After: noid.Instructions}} {
		if change.Before != change.After {
			review.Changes = append(review.Changes, change)
		}
	}
	return workrun.AppMutation{Review: words, Summary: noid.Name + " saved.", Preview: review, Apply: func(ctx context.Context) (any, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if in.Action == "update" {
			return map[string]any{"noid": noid}, store.Update(noid, in.Expected)
		}
		added, err := store.Add(noid)
		return map[string]any{"noid": added}, err
	}}, nil
}
