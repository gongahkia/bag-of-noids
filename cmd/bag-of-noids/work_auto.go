package main

import (
	"github.com/gongahkia/bag-of-noids/internal/config"
	"github.com/gongahkia/bag-of-noids/internal/workapp"
	"github.com/gongahkia/bag-of-noids/internal/workrun"
)

// autoLevels lists the model for each level, lightest first, or nothing while
// Auto is off.
func autoLevels(stateDir string) ([]workapp.AutoLevel, error) {
	store, err := config.DefaultStore()
	if err != nil {
		return nil, err
	}
	settings, err := store.Load()
	chat := settings.ChatDefaults()
	if err != nil || !settings.Desktop.AutoModel.On || chat.Provider == "" {
		return nil, err
	}
	models, err := workComposerModels(store, stateDir)
	if err != nil {
		return nil, err
	}
	if status, err := workModelStatusForSettings(settings, stateDir); err == nil {
		chat = config.Defaults{Provider: status.Provider, Model: status.Model}
	}
	return workapp.AutoLevels(settings.Desktop.AutoModel, models, chat), nil
}

// withAutoModel turns the level the model picked into the model that does the
// work. A route that never asked the model counts as standard.
func withAutoModel(decision workrun.ConversationDecision, levels []workapp.AutoLevel) workrun.ConversationDecision {
	if decision.Kind != "work" && decision.Kind != "task" && decision.Kind != "plan" {
		return decision
	}
	if decision.Level == "" {
		decision.Level = "standard"
	}
	for _, level := range levels {
		if level.Level == decision.Level {
			decision.AutoProvider, decision.AutoModel = level.Use.Provider, level.Use.Model
		}
	}
	return decision
}
