package main

import (
	"context"
	"errors"
	"time"

	"github.com/gongahkia/bag-of-noids/internal/steering"
	"github.com/gongahkia/bag-of-noids/internal/workrun"
)

// inspectSteering lists what the person told Noids to raise more or less of.
func (c appController) inspectSteering() (any, error) {
	store, err := steering.Open(c.stateDir)
	if err != nil {
		return nil, err
	}
	entries, err := store.List()
	if err != nil {
		return nil, err
	}
	return map[string]any{"preferences": entries, "how_to_undo": `bag_of_noids_app_update {"setting":"steering","value":{"action":"remove","id":"<id>"}}`,
		"note": "These are the person's own words about what to raise. Briefs, follow-up checks and calendar-clash flags read them."}, nil
}

// prepareSteering saves or undoes one preference the person stated in the
// chat. It changes only what Noids chooses to mention, so it needs no review.
func (c appController) prepareSteering(change workrun.AppChange) (workrun.AppMutation, error) {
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
