package main

import (
	"context"
	"encoding/json"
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
// noid before they are kept. work_noid_line.go draws them.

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
	list, err := store.List()
	if err != nil {
		return workapp.ControlScreen{}, err
	}
	open := ""
	switch action {
	case "status", "inspect":
		open = arg(0)
	case "add":
		added, err := store.Add(noids.Noid{Name: arg(0), Purpose: arg(1), Instructions: arg(2), Look: startingLook(arg(0), "", list)})
		if err != nil {
			return workapp.ControlScreen{}, err
		}
		redrawNoid(ctx, stateDir, store, added, "")
		open = added.ID
	case "idea":
		at := slices.IndexFunc(noids.Ideas, func(n noids.Noid) bool { return n.Name == arg(0) })
		if at < 0 {
			return workapp.ControlScreen{}, errors.New("that idea is no longer here")
		}
		idea := noids.Ideas[at]
		idea.Look = startingLook(idea.Name, idea.Look["line"], list)
		if _, err := store.Add(idea); err != nil {
			return workapp.ControlScreen{}, err
		}
	case "set", "draw", "remove":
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
		open = noid.ID
		if action == "draw" {
			if noid.Digest() != arg(1) {
				return workapp.ControlScreen{}, noids.ErrChanged
			}
			asked := strings.Join(strings.Fields(arg(2)), " ")
			if len([]rune(asked)) > 200 {
				return workapp.ControlScreen{}, errors.New("describe its look in up to 200 characters")
			}
			if strings.EqualFold(asked, noid.Look["reason"]) {
				asked = "" // the same words ask for another drawing of its job
			}
			if !redrawNoid(ctx, stateDir, store, *noid, asked) {
				return workapp.ControlScreen{}, errors.New("it could not be drawn just now; it stays as it was")
			}
			break
		}
		purpose := noid.Purpose
		if err := setNoidField(noid, arg(2), arg(3)); err != nil {
			return workapp.ControlScreen{}, err
		}
		if err := store.Update(*noid, arg(1)); err != nil {
			return workapp.ControlScreen{}, err
		}
		if saved := store.Find(noid.ID); saved != nil && saved.Purpose != purpose {
			redrawNoid(ctx, stateDir, store, *saved, "")
		}
	default:
		return workapp.ControlScreen{}, errors.New("unknown noid action")
	}
	if noid := store.Find(open); noid != nil {
		return noidPage(*noid), nil
	}
	if list, err = store.List(); err != nil {
		return workapp.ControlScreen{}, err
	}
	return noidList(list), nil
}

// redrawNoid draws a saved noid for its job, or as the thing asked for, and
// keeps it, unless the noid was changed meanwhile.
func redrawNoid(ctx context.Context, stateDir string, store noids.Store, noid noids.Noid, asked string) bool {
	others, _ := store.List()
	next := noid
	sketch := noid
	if asked != "" {
		sketch.Look = maps.Clone(noid.Look)
		if sketch.Look == nil {
			sketch.Look = map[string]string{}
		}
		sketch.Look["asked"] = asked
	}
	if next.Look = drawNoid(ctx, stateDir, sketch, others); next.Look["asked"] != "" {
		return false // no answer: it stays as it was
	}
	return next.Digest() != noid.Digest() && store.Update(next, noid.Digest()) == nil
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
		return errors.New("a noid has a name, a purpose and instructions")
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
	screen := workapp.ControlScreen{Panel: uisnapshot.Panel{Kind: "noids", Title: "Noids"}}
	have := map[string]bool{}
	for _, noid := range list {
		have[strings.ToLower(noid.Name)] = true
		screen.Actions = append(screen.Actions, workapp.ControlAction{Group: "Your noids", Identity: noid.ID, Label: noid.Name, Detail: noid.Purpose, Look: noid.Look, Action: "inspect", Args: []string{noid.ID}})
	}
	for _, idea := range noids.Ideas {
		if !have[strings.ToLower(idea.Name)] {
			screen.Actions = append(screen.Actions, workapp.ControlAction{Group: "Ideas", Identity: idea.Name, Label: "Add " + idea.Name, Detail: idea.Purpose, Look: startingLook(idea.Name, idea.Look["line"], list), Action: "idea", Args: []string{idea.Name}})
		}
	}
	screen.Actions = append(screen.Actions, workapp.ControlAction{Key: "R", Label: "Refresh", Action: "status"})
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
	screen := workapp.ControlScreen{Up: "Noids", Location: "noid:" + noid.ID, Panel: uisnapshot.Panel{Kind: "noids", Title: noid.Name, Subtitle: noid.Purpose}}
	screen.Actions = append(screen.Actions,
		workapp.ControlAction{Key: "B", Label: "All noids", Action: "status", Look: noid.Look, Identity: noid.ID},
		workapp.ControlAction{Group: "About", Label: "Name", Detail: noid.Name, Action: "set", Args: set("name"), Save: true, Fields: fields[:1]},
		workapp.ControlAction{Group: "About", Label: "What it’s for", Detail: noid.Purpose, Action: "set", Args: set("purpose"), Save: true, Fields: fields[1:2]},
		workapp.ControlAction{Group: "About", Label: "Instructions", Detail: written, Action: "set", Args: set("instructions"), Save: true, Fields: fields[2:]})
	screen.Actions = append(screen.Actions, workapp.ControlAction{Group: "Drawing", Label: "Its look", Action: "draw", Args: []string{noid.ID, digest}, Inline: true,
		Fields: []workapp.ControlField{{Label: "Its look", Kind: "multiline", Value: noid.Look["reason"], Limit: 800}}})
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
	result := map[string]any{"noids": items, "most": noids.Most, "ideas": noids.Ideas, "look": lookFixed}
	return result, nil
}

func (c appController) prepareNoid(change workrun.AppChange) (workrun.AppMutation, error) {
	var in struct {
		Action       string          `json:"action"`
		ID           string          `json:"id"`
		Expected     string          `json:"expected_digest"`
		Name         *string         `json:"name"`
		Purpose      *string         `json:"purpose"`
		Instructions *string         `json:"instructions"`
		Look         json.RawMessage `json:"look"`
	}
	if err := workrun.DecodeAppArguments(change.Value, &in); err != nil {
		return workrun.AppMutation{}, err
	}
	store, err := noids.Open(c.stateDir)
	if err != nil {
		return workrun.AppMutation{}, err
	}
	if len(in.Look) > 0 {
		return workrun.AppMutation{}, errors.New(lookFixed)
	}
	list, err := store.List()
	if err != nil {
		return workrun.AppMutation{}, err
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
		noid.ID, noid.Look = "noid", startingLook(noid.Name, "", list)
	}
	if noid, err = noid.Clean(); err != nil {
		return workrun.AppMutation{}, err
	}
	if noid.Digest() == before.Digest() {
		return workrun.AppMutation{}, errors.New("choose at least one thing to change")
	}
	review := workrun.WordsReview{Title: "Make “" + noid.Name + "”", Effect: "Requests that suit it can go to this noid. It gets no extra access."}
	if in.Action == "update" {
		review.Title = "Change “" + before.Name + "”"
	}
	for _, change := range []workrun.WordsChange{{Title: "Name", Before: before.Name, After: noid.Name}, {Title: "What it’s for", Before: before.Purpose, After: noid.Purpose}, {Title: "Instructions", Before: before.Instructions, After: noid.Instructions}} {
		if change.Before != change.After {
			review.Changes = append(review.Changes, change)
		}
	}
	return workrun.AppMutation{Review: true, Summary: noid.Name + " saved.", Preview: review, Apply: func(ctx context.Context) (any, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		saved := noid
		if in.Action == "create" {
			added, err := store.Add(noid)
			if err != nil {
				return nil, err
			}
			saved = added
		} else if err := store.Update(noid, in.Expected); err != nil {
			return nil, err
		}
		if in.Action == "create" || noid.Purpose != before.Purpose {
			redrawNoid(ctx, c.stateDir, store, saved, "")
			if drawn := store.Find(saved.ID); drawn != nil {
				saved = *drawn
			}
		}
		return map[string]any{"noid": saved}, nil
	}}, nil
}
