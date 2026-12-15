package main

import (
	"regexp"
	"strings"

	"github.com/gongahkia/hot-cross-buns/internal/agent"
	"github.com/gongahkia/hot-cross-buns/internal/auth"
	"github.com/gongahkia/hot-cross-buns/internal/config"
	"github.com/gongahkia/hot-cross-buns/internal/modelcatalog"
)

// withFallbacks wraps the chosen model so a step can move to a backup when
// the chosen provider is unavailable. A backup that cannot be built, such as
// a cloud model under Local Only or one without a login, is skipped.
func withFallbacks(backend agent.Model, provider, modelName string, choices []config.ModelChoice) {
	native, ok := backend.(*nativeWorkBackend)
	if !ok || len(choices) == 0 {
		return
	}
	var backups []agent.NamedModel
	for _, choice := range choices {
		if len(backups) == config.MaxFallbacks {
			break
		}
		if choice.Provider == provider && choice.Model == modelName {
			continue
		}
		resolvedProvider, resolvedModel, err := resolveConfiguredProvider(choice.Provider, choice.Model)
		if err != nil {
			continue
		}
		model, err := nativeWorkModel(resolvedProvider, resolvedModel, "")
		if err != nil {
			continue
		}
		if built, ok := model.(*nativeWorkBackend); ok {
			backups = append(backups, agent.NamedModel{Label: fallbackLabel(resolvedProvider, resolvedModel), Model: built.Model})
		}
	}
	if len(backups) == 0 {
		return
	}
	native.Model = &agent.FallbackModel{Primary: agent.NamedModel{Label: fallbackLabel(provider, modelName), Model: native.Model}, Fallbacks: backups}
}

func fallbackLabel(provider, modelName string) string {
	if modelName == "" {
		return provider
	}
	return displayModel(modelName)
}

var fallbackModelID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/@+-]{0,255}$`)

// fallbackAction saves the ordered backup chat models. Only provider and
// model names are stored; credentials stay with each provider's setup.
func (b *nativeProviderBackend) fallbackAction(a modelcatalog.NativeProviderAction, r modelcatalog.NativeProviderResult) modelcatalog.NativeProviderResult {
	fail := func(message string) modelcatalog.NativeProviderResult { r.Error = message; return r }
	if len(a.Fallbacks) > config.MaxFallbacks {
		return fail("Choose up to three backup models.")
	}
	credentials, err := auth.New(b.stateDir)
	if err != nil {
		return fail("Private credentials could not be opened.")
	}
	redact, err := providerRedactor(credentials)
	if err != nil {
		return fail("Private credential metadata could not be read.")
	}
	choices := make([]config.ModelChoice, 0, len(a.Fallbacks))
	seen := map[config.ModelChoice]bool{}
	for _, choice := range a.Fallbacks {
		next := config.ModelChoice{Provider: strings.TrimSpace(choice.Provider), Model: strings.TrimSpace(choice.Model)}
		if !fallbackModelID.MatchString(next.Provider) || !fallbackModelID.MatchString(next.Model) || redact(next.Provider) != next.Provider || redact(next.Model) != next.Model {
			return fail("Choose backup models from the list.")
		}
		if seen[next] {
			continue
		}
		seen[next] = true
		choices = append(choices, next)
	}
	if err := b.settings.Update(func(settings *config.Settings) error {
		settings.ModelFallbacks = choices
		return nil
	}); err != nil {
		return fail("Could not save the backup models.")
	}
	r.Confirmed, r.Changed = true, true
	return r
}
