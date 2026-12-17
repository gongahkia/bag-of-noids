package main

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/gongahkia/hot-cross-buns/internal/config"
	"github.com/gongahkia/hot-cross-buns/internal/model"
	"github.com/gongahkia/hot-cross-buns/internal/modelcatalog"
	"github.com/gongahkia/hot-cross-buns/internal/workapp"
)

func workModelPanel(store config.Store, stateDir string) func() (workapp.ModelPanel, error) {
	return func() (workapp.ModelPanel, error) {
		settings, err := store.Load()
		if err != nil {
			return nil, err
		}
		defaults := workModelDefaults{settings: store}
		selected := settings.ChatDefaults()
		return modelcatalog.NewModelCatalogPanel(modelcatalog.Config{
			StateDir: stateDir,
			Provider: selected.Provider, Model: selected.Model,
			CustomProviders: settings.CustomProviders, ModelAliases: settings.ModelAliases,
			ProviderEndpoints: settings.ProviderEndpoints, ProviderOptions: settings.ProviderOptions,
			Theme:              settings.Theme,
			SaveModelSelection: defaults.SetDefaults,
			SaveCloudModel:     saveTUICloudModelConfiguration(store, stateDir),
			ModelManagement:    newTUIModelManagementBackend(store, stateDir),
			RenameModel:        renameModelDisplayName(store),
		}), nil
	}
}

// workModelDefaults is the small settings callback needed by the Work TUI's
// model picker. The retired Code TUI management backend carried this alongside
// unrelated run/session administration.
type workModelDefaults struct{ settings config.Store }

func (defaults workModelDefaults) SetDefaults(provider, modelName string) error {
	provider = strings.TrimSpace(provider)
	modelName = strings.TrimSpace(modelName)
	if provider == "" || len(provider) > 128 || strings.ContainsAny(provider, "\r\n") {
		return errors.New("default provider is invalid")
	}
	if len(modelName) > 512 || strings.ContainsAny(modelName, "\r\n") {
		return errors.New("default model is invalid")
	}
	return defaults.settings.Update(func(settings *config.Settings) error {
		if provider == codexOrchestrator {
			modelName = valueOrDefault(modelName, codexOrchestratorModel())
			if err := codexOrchestratorIssue(*settings, modelName); err != nil {
				return err
			}
		} else if provider == acpBrain {
			modelName = valueOrDefault(modelName, acpDefaultModel(*settings))
			if err := acpIssue(*settings, modelName); err != nil {
				return err
			}
		} else if provider == piBrain {
			modelName = valueOrDefault(modelName, piDefaultModel(*settings))
			if err := piIssue(*settings, modelName); err != nil {
				return err
			}
		} else if custom, found := configuredCustomProvider(*settings, provider); found {
			if modelName == "" {
				modelName = custom.DefaultModel
			}
			if !customProviderSupportsModel(custom, modelName) {
				return fmt.Errorf("model %q is not configured for custom provider %q", modelName, custom.ID)
			}
			provider = custom.ID
		} else {
			parsed, err := model.ParseProvider(provider)
			if err != nil {
				return err
			}
			provider = string(parsed)
			modelName = model.EffectiveModel(parsed, modelName)
		}
		settings.RememberOrchestratorModel(settings.Defaults.Provider, settings.Defaults.Model)
		settings.RememberOrchestratorModel(provider, modelName)
		settings.AddAgentModel(provider, modelName)
		settings.Defaults.Provider = provider
		settings.Defaults.Model = modelName
		return nil
	})
}

// renameModelDisplayName saves a display label for provider/model. An empty
// label restores the original name. Provider model IDs never change.
func renameModelDisplayName(store config.Store) func(context.Context, string, string, string) (map[string]string, error) {
	return func(ctx context.Context, provider, modelName, alias string) (map[string]string, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		provider, modelName, alias = strings.TrimSpace(provider), strings.TrimSpace(modelName), strings.TrimSpace(alias)
		if provider == "" || modelName == "" {
			return nil, errors.New("provider and model are required to rename a display label")
		}
		var aliases map[string]string
		err := store.Update(func(settings *config.Settings) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			if settings.ModelAliases == nil {
				settings.ModelAliases = make(map[string]string)
			}
			key := config.ModelAliasKey(provider, modelName)
			if alias == "" {
				delete(settings.ModelAliases, key)
			} else {
				settings.ModelAliases[key] = alias
			}
			aliases = make(map[string]string, len(settings.ModelAliases))
			for k, v := range settings.ModelAliases {
				aliases[k] = v
			}
			return nil
		})
		return aliases, err
	}
}
