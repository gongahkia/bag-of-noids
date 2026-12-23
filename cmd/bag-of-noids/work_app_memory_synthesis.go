package main

import (
	"context"
	"errors"

	"github.com/gongahkia/bag-of-noids/internal/config"
	"github.com/gongahkia/bag-of-noids/internal/memorysynthesis"
	"github.com/gongahkia/bag-of-noids/internal/workrun"
)

func (c appController) inspectMemorySynthesis() (any, error) {
	s, e := c.settings.Load()
	if e != nil {
		return nil, e
	}
	store, e := memorysynthesis.Open(c.stateDir)
	if e != nil {
		return nil, e
	}
	r, e := store.Status()
	if e != nil {
		return nil, e
	}
	return map[string]any{
		"mode": s.Desktop.SynthesisMode(), "trigger_items": memorysynthesis.MinItems, "trigger_bytes": memorysynthesis.MinBytes,
		"status": r.Status, "eligible_items": r.EligibleItems, "eligible_bytes": r.EligibleBytes, "oversized_sources": r.OversizedSources,
		"last_attempt": r.LastAttempt, "last_completed": r.LastSuccess, "next_attempt": r.NextAttempt,
		"notes": r.Notes, "suggestions": r.Suggestions, "issue": r.Error,
		"processing": "Uses the configured chat model and shared usage limits. Cloud models receive eligible saved text and permitted source-chat excerpts. Automatic notes are derived reference; other drafts go to Suggestions for review. Originals are preserved.",
	}, nil
}
func (c appController) prepareMemorySynthesis(change workrun.AppChange) (workrun.AppMutation, error) {
	var value struct {
		Mode     string `json:"mode"`
		Expected string `json:"expected_mode"`
	}
	if e := workrun.DecodeAppArguments(change.Value, &value); e != nil {
		return workrun.AppMutation{}, e
	}
	s, e := c.settings.Load()
	if e != nil {
		return workrun.AppMutation{}, e
	}
	if value.Expected != s.Desktop.SynthesisMode() {
		return workrun.AppMutation{}, errors.New("memory synthesis mode changed; inspect again")
	}
	next := s.Desktop
	next.MemorySynthesis = value.Mode
	if value.Mode == "" {
		return workrun.AppMutation{}, errors.New("choose off, review or auto")
	}
	if e = next.Validate(); e != nil {
		return workrun.AppMutation{}, e
	}
	return workrun.AppMutation{Review: value.Mode != "off", AfterReply: true, Summary: "Memory synthesis preference saved.", Preview: map[string]any{"before": value.Expected, "after": value.Mode, "effect": "At the saved-memory threshold, run bounded background synthesis with the configured model. This can send saved text and privacy-screened source-chat excerpts to that provider and consume shared usage limits. Auto makes derived notes available to recall; review offers suggestions first. Originals and existing notes are kept; Off stops future/in-flight synthesis."}, Apply: func(ctx context.Context) (any, error) {
		if e := ctx.Err(); e != nil {
			return nil, e
		}
		e := c.settings.Update(func(current *config.Settings) error {
			if current.Desktop.SynthesisMode() != value.Expected {
				return errors.New("memory synthesis mode changed")
			}
			current.Desktop.MemorySynthesis = value.Mode
			return nil
		})
		if e != nil {
			return nil, e
		}
		return c.inspectMemorySynthesis()
	}}, nil
}
