package main

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/gongahkia/hot-cross-buns/internal/auth"
	"github.com/gongahkia/hot-cross-buns/internal/config"
	"github.com/gongahkia/hot-cross-buns/internal/model"
	"github.com/gongahkia/hot-cross-buns/internal/modelcatalog"
)

type tuiModelManagementBackend struct {
	settings config.Store
	stateDir string
}

func newTUIModelManagementBackend(settings config.Store, stateDir string) modelcatalog.ManagementBackend {
	return &tuiModelManagementBackend{settings: settings, stateDir: stateDir}
}

func (backend *tuiModelManagementBackend) CredentialStatuses() ([]modelcatalog.StoredCredentialStatus, error) {
	credentials, err := auth.New(backend.stateDir)
	if err != nil {
		return nil, err
	}
	providers, err := credentials.Providers()
	if err != nil {
		return nil, err
	}
	now := time.Now()
	statuses := make([]modelcatalog.StoredCredentialStatus, 0, len(providers))
	for _, provider := range providers {
		if strings.HasPrefix(provider, "mcp-") {
			continue
		}
		credential, found, err := credentials.Read(provider)
		if err != nil {
			return nil, err
		}
		if !found {
			continue
		}
		statuses = append(statuses, storedCredentialStatus(provider, credential, now))
	}
	return statuses, nil
}

func (backend *tuiModelManagementBackend) RemoveCredential(providerName string) (modelcatalog.CredentialRemovalResult, error) {
	provider, err := model.ParseProvider(providerName)
	if err != nil {
		return modelcatalog.CredentialRemovalResult{}, err
	}
	if !model.SupportsDirect(provider) {
		return modelcatalog.CredentialRemovalResult{}, fmt.Errorf("provider %q has no Hot Cross Buns-managed cloud credential", provider)
	}
	storeKey := hotCrossBunsCredentialStoreKey(provider)
	credentials, err := auth.New(backend.stateDir)
	if err != nil {
		return modelcatalog.CredentialRemovalResult{}, err
	}
	existing, found, err := credentials.Read(storeKey)
	if err != nil {
		return modelcatalog.CredentialRemovalResult{}, err
	}
	result := modelcatalog.CredentialRemovalResult{
		Provider:         string(provider),
		StoreKey:         storeKey,
		RemainingSources: remainingCredentialSources(provider),
	}
	if found {
		result.Kind = credentialKindLabel(existing)
		if err := credentials.Delete(storeKey); err != nil {
			return modelcatalog.CredentialRemovalResult{}, err
		}
		result.Removed = true
	}
	return result, nil
}

func (backend *tuiModelManagementBackend) SaveCustomProvider(setup modelcatalog.CustomProviderSetup) ([]config.CustomProvider, error) {
	provider, err := customProviderFromSetup(setup)
	if err != nil {
		return nil, err
	}
	if err := reservedCustomProviderIDError(provider.ID); err != nil {
		return nil, err
	}
	var result []config.CustomProvider
	err = backend.settings.Update(func(settings *config.Settings) error {
		settings.CustomProviders = setCustomProvider(settings.CustomProviders, provider)
		result = cloneCustomProviders(settings.CustomProviders)
		return nil
	})
	return result, err
}

func (backend *tuiModelManagementBackend) RemoveCustomProvider(id string) ([]config.CustomProvider, error) {
	id = strings.TrimSpace(id)
	if config.IsRetiredLocalProvider(id) {
		return nil, fmt.Errorf("custom provider ID %q is reserved: it belonged to the local models removed on 17 December 2026", id)
	}
	var result []config.CustomProvider
	err := backend.settings.Update(func(settings *config.Settings) error {
		if !hasCustomProvider(settings.CustomProviders, id) {
			return fmt.Errorf("custom provider %q is not configured", id)
		}
		settings.CustomProviders = removeCustomProvider(settings.CustomProviders, id)
		clearDeletedCustomProviderReferences(settings, id)
		result = cloneCustomProviders(settings.CustomProviders)
		return nil
	})
	return result, err
}

func (backend *tuiModelManagementBackend) DiscoverCustomProvider(id string) (modelcatalog.CustomProviderDiscovery, error) {
	id = strings.TrimSpace(id)
	if config.IsRetiredLocalProvider(id) {
		return modelcatalog.CustomProviderDiscovery{}, fmt.Errorf("custom provider ID %q is reserved: it belonged to the local models removed on 17 December 2026", id)
	}
	settings, err := backend.settings.Load()
	if err != nil {
		return modelcatalog.CustomProviderDiscovery{}, err
	}
	provider, found := findCustomProvider(settings.CustomProviders, id)
	if !found {
		return modelcatalog.CustomProviderDiscovery{}, fmt.Errorf("custom provider %q is not configured", id)
	}
	models, err := discoverModels(provider)
	if err != nil {
		return modelcatalog.CustomProviderDiscovery{}, err
	}
	if len(models) == 0 {
		return modelcatalog.CustomProviderDiscovery{}, fmt.Errorf("custom provider %q returned no model IDs", provider.ID)
	}
	defaultModel := provider.DefaultModel
	if !customProviderSupportsModel(config.CustomProvider{Models: models, DefaultModel: defaultModel}, defaultModel) {
		defaultModel = models[0]
	}
	return modelcatalog.CustomProviderDiscovery{ID: provider.ID, Models: models, DefaultModel: defaultModel}, nil
}

func (backend *tuiModelManagementBackend) ApplyCustomProviderDiscovery(id string, models []string) ([]config.CustomProvider, error) {
	id = strings.TrimSpace(id)
	if config.IsRetiredLocalProvider(id) {
		return nil, fmt.Errorf("custom provider ID %q is reserved: it belonged to the local models removed on 17 December 2026", id)
	}
	var result []config.CustomProvider
	err := backend.settings.Update(func(settings *config.Settings) error {
		provider, found := findCustomProvider(settings.CustomProviders, id)
		if !found {
			return fmt.Errorf("custom provider %q is not configured", id)
		}
		cleaned, err := normalizeCustomProviderModels(models)
		if err != nil {
			return err
		}
		provider.Models = cleaned
		if !customProviderSupportsModel(provider, provider.DefaultModel) {
			provider.DefaultModel = cleaned[0]
		}
		settings.CustomProviders = setCustomProvider(settings.CustomProviders, provider)
		result = cloneCustomProviders(settings.CustomProviders)
		return nil
	})
	return result, err
}

func customProviderFromSetup(setup modelcatalog.CustomProviderSetup) (config.CustomProvider, error) {
	models, err := normalizeCustomProviderModels(setup.Models)
	if err != nil {
		return config.CustomProvider{}, err
	}
	defaultModel := strings.TrimSpace(setup.DefaultModel)
	if defaultModel == "" {
		defaultModel = models[0]
	}
	return config.CustomProvider{
		ID:           strings.TrimSpace(setup.ID),
		BaseURL:      strings.TrimSpace(setup.BaseURL),
		APIKeyEnv:    strings.TrimSpace(setup.APIKeyEnv),
		Models:       models,
		DefaultModel: defaultModel,
	}, nil
}

func normalizeCustomProviderModels(models []string) ([]string, error) {
	cleaned := make([]string, 0, len(models))
	seen := make(map[string]struct{}, len(models))
	for _, modelName := range models {
		modelName = strings.TrimSpace(modelName)
		if modelName == "" {
			continue
		}
		if len(modelName) > 512 || strings.ContainsAny(modelName, "\r\n") {
			return nil, fmt.Errorf("custom provider model %q is invalid", modelName)
		}
		if _, exists := seen[modelName]; exists {
			continue
		}
		seen[modelName] = struct{}{}
		cleaned = append(cleaned, modelName)
	}
	if len(cleaned) == 0 {
		return nil, fmt.Errorf("a custom provider requires at least one model ID")
	}
	if len(cleaned) > 128 {
		return nil, fmt.Errorf("a custom provider supports at most 128 models")
	}
	return cleaned, nil
}

func clearDeletedCustomProviderReferences(settings *config.Settings, id string) {
	if strings.EqualFold(strings.TrimSpace(settings.Defaults.Provider), id) {
		settings.Defaults.Provider = ""
		settings.Defaults.Model = ""
	}
	if len(settings.ModelAliases) == 0 {
		return
	}
	prefix := strings.ToLower(id) + ":"
	for key := range settings.ModelAliases {
		if strings.HasPrefix(strings.ToLower(key), prefix) {
			delete(settings.ModelAliases, key)
		}
	}
}

func storedCredentialStatus(storeKey string, credential auth.Credential, now time.Time) modelcatalog.StoredCredentialStatus {
	return modelcatalog.StoredCredentialStatus{
		Provider: storeKey,
		StoreKey: storeKey,
		Present:  true,
		Kind:     credentialKindLabel(credential),
		Expired:  credential.Expired(now),
	}
}

func credentialKindLabel(credential auth.Credential) string {
	switch {
	case credential.IsOAuth():
		return "OAuth credential"
	case credential.IsBearerToken():
		return "bearer token"
	default:
		return "API key"
	}
}

func hotCrossBunsCredentialStoreKey(provider model.Provider) string {
	return string(provider)
}

func remainingCredentialSources(provider model.Provider) []string {
	sources := make([]string, 0, 4)
	seen := map[string]struct{}{}
	add := func(source string) {
		source = strings.TrimSpace(source)
		if source == "" {
			return
		}
		if _, exists := seen[source]; exists {
			return
		}
		seen[source] = struct{}{}
		sources = append(sources, source)
	}
	addEnv := func(name string) {
		if strings.TrimSpace(os.Getenv(name)) != "" {
			add(name)
		}
	}
	addEnv(model.APIKeyEnvironment(provider))
	return sources
}

func describeCredentialRemoval(result modelcatalog.CredentialRemovalResult) string {
	if result.Removed {
		text := "Removed the Hot Cross Buns " + result.Kind + " for " + result.Provider + " from Hot Cross Buns's private credential file."
		if len(result.RemainingSources) > 0 {
			return text + " This process can still authenticate via " + strings.Join(result.RemainingSources, ", ") + "."
		}
		return text + " No remaining ambient credential source was detected in this process."
	}
	text := "No Hot Cross Buns credential was stored for " + result.Provider + "."
	if len(result.RemainingSources) > 0 {
		return text + " This process can still authenticate via " + strings.Join(result.RemainingSources, ", ") + "."
	}
	return text
}

// removeReviewedCredential uses the existing auth authority without deleting a
// credential that changed after the native confirmation was prepared.
func (backend *tuiModelManagementBackend) removeReviewedCredential(providerName string, expected *auth.Credential) (modelcatalog.CredentialRemovalResult, error) {
	provider, err := model.ParseProvider(providerName)
	if err != nil || !model.SupportsAPIKeyLogin(provider) {
		return modelcatalog.CredentialRemovalResult{}, fmt.Errorf("unsupported credential provider")
	}
	credentials, err := auth.New(backend.stateDir)
	if err != nil {
		return modelcatalog.CredentialRemovalResult{}, err
	}
	release, err := lockCloudCredentialSetup(credentials)
	if err != nil {
		return modelcatalog.CredentialRemovalResult{}, err
	}
	defer release()
	if err = credentials.ReplaceReviewed(string(provider), expected, nil); err != nil {
		return modelcatalog.CredentialRemovalResult{}, err
	}
	return modelcatalog.CredentialRemovalResult{Provider: string(provider), StoreKey: string(provider), Removed: expected != nil, RemainingSources: remainingCredentialSources(provider)}, nil
}

func cloneCustomProviders(providers []config.CustomProvider) []config.CustomProvider {
	result := make([]config.CustomProvider, 0, len(providers))
	for _, provider := range providers {
		provider.Models = append([]string(nil), provider.Models...)
		if provider.ModelDigests != nil {
			digests := make(map[string]string, len(provider.ModelDigests))
			for key, value := range provider.ModelDigests {
				digests[key] = value
			}
			provider.ModelDigests = digests
		}
		result = append(result, provider)
	}
	return result
}
