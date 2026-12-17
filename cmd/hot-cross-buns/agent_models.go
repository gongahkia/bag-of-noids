package main

import (
	"strings"

	"github.com/gongahkia/hot-cross-buns/internal/auth"
	"github.com/gongahkia/hot-cross-buns/internal/config"
	"github.com/gongahkia/hot-cross-buns/internal/modelcatalog"
)

// agentModelsAction saves which Pi and agent models found on this computer the
// user approved or rejected in Models. Only approved models (and the current
// chat model) reach the model picker.
func (b *nativeProviderBackend) agentModelsAction(a modelcatalog.NativeProviderAction, r modelcatalog.NativeProviderResult) modelcatalog.NativeProviderResult {
	fail := func(message string) modelcatalog.NativeProviderResult { r.Error = message; return r }
	if len(a.AgentModels) > config.MaxAgentModels || len(a.RejectedAgentModels) > config.MaxAgentModels {
		return fail("Too many models. Remove some before adding more.")
	}
	credentials, err := auth.New(b.stateDir)
	if err != nil {
		return fail("Private credentials could not be opened.")
	}
	redact, err := providerRedactor(credentials)
	if err != nil {
		return fail("Private credential metadata could not be read.")
	}
	read := func(list []modelcatalog.ModelChoice) ([]config.ModelChoice, bool) {
		choices := make([]config.ModelChoice, 0, len(list))
		seen := map[config.ModelChoice]bool{}
		for _, choice := range list {
			next := config.ModelChoice{Provider: strings.TrimSpace(choice.Provider), Model: strings.TrimSpace(choice.Model)}
			if !config.IsAgentModelProvider(next.Provider) || !fallbackModelID.MatchString(next.Model) || redact(next.Model) != next.Model {
				return nil, false
			}
			if !seen[next] {
				seen[next] = true
				choices = append(choices, next)
			}
		}
		return choices, true
	}
	approved, ok := read(a.AgentModels)
	rejected, ok2 := read(a.RejectedAgentModels)
	if !ok || !ok2 {
		return fail("Choose models found on this computer from the list.")
	}
	if err := b.settings.Update(func(settings *config.Settings) error {
		settings.AgentModels, settings.RejectedAgentModels = nil, nil
		if len(approved) > 0 {
			settings.AgentModels = approved
		}
		if len(rejected) > 0 {
			settings.RejectedAgentModels = rejected
		}
		return nil
	}); err != nil {
		return fail("Could not save your model choices.")
	}
	r.Confirmed, r.Changed = true, true
	return r
}
