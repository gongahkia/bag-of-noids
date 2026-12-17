package main

import (
	"context"
	"errors"
	"time"

	"github.com/gongahkia/hot-cross-buns/internal/clashes"
	"github.com/gongahkia/hot-cross-buns/internal/steering"
	"github.com/gongahkia/hot-cross-buns/internal/workrun"
)

// inspectSteering lists what the person told HCB to raise more or less of.
func (c hotCrossBunsAppController) inspectSteering() (any, error) {
	store, err := steering.Open(c.stateDir)
	if err != nil {
		return nil, err
	}
	entries, err := store.List()
	if err != nil {
		return nil, err
	}
	return map[string]any{"preferences": entries, "how_to_undo": `hot_cross_buns_app_update {"setting":"steering","value":{"action":"remove","id":"<id>"}}`,
		"note": "These are the person's own words about what to raise. Briefs, follow-up checks and calendar-clash flags read them."}, nil
}

// prepareSteering saves or undoes one preference the person stated in the
// chat. It changes only what HCB chooses to mention, so it needs no review.
func (c hotCrossBunsAppController) prepareSteering(change workrun.AppChange) (workrun.AppMutation, error) {
	var input struct {
		Action string `json:"action"`
		Text   string `json:"text"`
		ID     string `json:"id"`
	}
	if err := workrun.DecodeAppArguments(change.Value, &input); err != nil {
		return workrun.AppMutation{}, err
	}
	store, err := steering.Open(c.stateDir)
	if err != nil {
		return workrun.AppMutation{}, err
	}
	switch input.Action {
	case "add":
		return workrun.AppMutation{Summary: "Saved: " + input.Text, Preview: map[string]any{"add": input.Text}, Apply: func(context.Context) (any, error) {
			return store.Add(input.Text, time.Now())
		}}, nil
	case "remove":
		return workrun.AppMutation{Summary: "Removed a saved preference.", Preview: map[string]any{"remove": input.ID}, Apply: func(context.Context) (any, error) {
			return store.Remove(input.ID)
		}}, nil
	}
	return workrun.AppMutation{}, errors.New(`use action "add" with text, or "remove" with id`)
}

// steeringGuidance is the block unattended briefs and checks read.
func steeringGuidance(stateDir string) string {
	store, err := steering.Open(stateDir)
	if err != nil {
		return ""
	}
	entries, err := store.List()
	if err != nil {
		return ""
	}
	return steering.Guidance(entries)
}

// prepareClash records a calendar clash the assistant just pointed out, so
// it also waits in the follow-up list until the earlier meeting starts; or
// forgets one the person resolved. It only changes what HCB shows, so it
// needs no review.
func (c hotCrossBunsAppController) prepareClash(change workrun.AppChange) (workrun.AppMutation, error) {
	var input struct {
		Action string `json:"action"`
		Title  string `json:"title"`
		Detail string `json:"detail"`
		Starts string `json:"starts"`
		ID     string `json:"id"`
	}
	if err := workrun.DecodeAppArguments(change.Value, &input); err != nil {
		return workrun.AppMutation{}, err
	}
	store, err := clashes.Open(c.stateDir)
	if err != nil {
		return workrun.AppMutation{}, err
	}
	switch input.Action {
	case "add":
		starts, err := time.Parse(time.RFC3339, input.Starts)
		if err != nil {
			return workrun.AppMutation{}, errors.New("starts must be the earlier event's start time in RFC 3339 with an offset")
		}
		return workrun.AppMutation{Summary: "Added to follow-ups: " + input.Title, Preview: map[string]any{"add": input.Title, "starts": input.Starts}, Apply: func(context.Context) (any, error) {
			return store.Add(input.Title, input.Detail, starts, time.Now())
		}}, nil
	case "remove":
		return workrun.AppMutation{Summary: "Removed a calendar clash from follow-ups.", Preview: map[string]any{"remove": input.ID}, Apply: func(context.Context) (any, error) {
			return store.Remove(input.ID)
		}}, nil
	}
	return workrun.AppMutation{}, errors.New(`use action "add" with title, detail and starts, or "remove" with id`)
}
