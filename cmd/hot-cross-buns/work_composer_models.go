package main

import (
	"os"
	"strings"
	"time"

	"github.com/gongahkia/hot-cross-buns/internal/auth"
	"github.com/gongahkia/hot-cross-buns/internal/config"
	"github.com/gongahkia/hot-cross-buns/internal/model"
	"github.com/gongahkia/hot-cross-buns/internal/workapp"
)

// Read only Hot Cross Buns's configured providers. Discovery, credentials and downloads
// stay in model management; opening the composer never starts network activity.
func workComposerModels(store config.Store, stateDir string) ([]workapp.ComposerModel, error) {
	settings, err := store.Load()
	if err != nil {
		return nil, err
	}
	credentials, err := auth.New(stateDir)
	if err != nil {
		return nil, err
	}
	choices := []workapp.ComposerModel{}
	add := func(provider, name string) {
		for _, choice := range choices {
			if choice.Provider == provider && choice.Model == name {
				return
			}
		}
		label := strings.TrimSpace(settings.ModelAliases[config.ModelAliasKey(provider, name)])
		if label == "" {
			label = name
		}
		choices = append(choices, workapp.ComposerModel{Provider: provider, Model: name, Label: label})
	}
	for _, id := range model.Names() {
		provider, err := model.ParseProvider(id)
		if err != nil {
			continue
		}
		ready := len(remainingCredentialSources(provider)) > 0
		credential, found, readErr := credentials.Read(hotCrossBunsCredentialStoreKey(provider))
		if readErr != nil {
			ready = false
		} else if found {
			ready = credential.IsAPIKey() && !credential.Expired(time.Now())
		}
		if !ready {
			continue
		}
		for _, name := range model.CuratedModels(provider) {
			add(id, name)
		}
		for _, name := range settings.OrchestratorModels[id] {
			add(id, name)
		}
		if id == settings.Defaults.Provider {
			add(id, model.EffectiveModel(provider, settings.Defaults.Model))
		}
	}
	// A signed-in Codex CLI is a subscription brain like any other provider:
	// its models run through the same HCB tool loop. Listing them reads only
	// the binary, the login file and the last reported catalogue.
	if codexAvailable() {
		for _, name := range codexChoices() {
			add(codexOrchestrator, name)
		}
		if settings.Defaults.Provider == codexOrchestrator && strings.TrimSpace(settings.Defaults.Model) != "" {
			add(codexOrchestrator, strings.TrimSpace(settings.Defaults.Model))
		}
		if name := strings.TrimSpace(os.Getenv("HOT_CROSS_BUNS_CODEX_ORCHESTRATOR_MODEL")); name != "" {
			add(codexOrchestrator, name)
		}
	}
	// Every model the installed Pi is signed in to runs through the same
	// loop: subscriptions, API keys and local servers.
	for _, entry := range piCatalog() {
		add(piBrain, entry.HCBName())
	}
	// Installed agent CLIs that speak ACP, each with its own default model.
	// An agent is listed only once it has opened a session here, so an
	// installed CLI that is not signed in stays out of the picker.
	for _, entry := range acpInstalled() {
		models, ready := acpReady(stateDir, entry)
		if !ready {
			continue
		}
		add(acpBrain, entry.ID)
		for _, name := range models {
			add(acpBrain, entry.ID+"/"+name)
		}
	}
	for i := range choices {
		if choices[i].Provider == acpBrain && choices[i].Label == choices[i].Model {
			choices[i].Label = acpLabel(choices[i].Model)
		}
	}
	for _, provider := range settings.CustomProviders {
		// Saved settings may still list the retired local provider; skip it.
		if config.IsRetiredLocalProvider(provider.ID) {
			continue
		}
		if provider.APIKeyEnv != "" && strings.TrimSpace(os.Getenv(provider.APIKeyEnv)) == "" {
			continue
		}
		for _, name := range provider.Models {
			add(provider.ID, name)
		}
	}
	for i := range choices {
		if config.IsAgentModelProvider(choices[i].Provider) {
			chosen := choices[i].Provider == settings.Defaults.Provider && choices[i].Model == settings.Defaults.Model
			if settings.RejectedAgentModel(choices[i].Provider, choices[i].Model) && !chosen {
				choices[i].Review = "rejected"
			} else if !chosen && !settings.HasAgentModel(choices[i].Provider, choices[i].Model) {
				choices[i].Review = "pending"
			}
		}
		selected := settings
		selected.Defaults = config.Defaults{Provider: choices[i].Provider, Model: choices[i].Model}
		status, err := workModelStatusForSettings(selected, stateDir)
		choices[i].Processing = status.Processing.Kind
		if (choices[i].Provider == codexOrchestrator || choices[i].Provider == piBrain || choices[i].Provider == acpBrain) && status.Issue != "" {
			choices[i].Unavailable = status.Issue
			continue
		}
		if err != nil || status.Issue != "" {
			choices[i].Unavailable = "Complete this provider's model, credentials and endpoint setup before using it."
		}
	}
	return choices, nil
}
