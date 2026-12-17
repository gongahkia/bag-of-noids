package modelcatalog

import (
	"errors"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gongahkia/hot-cross-buns/internal/config"
	modelprovider "github.com/gongahkia/hot-cross-buns/internal/model"
)

func TestCloudSetupFailureRequiresReenteringClearedCredential(t *testing.T) {
	calls := 0
	panel := NewModelCatalogPanel(Config{SaveCloudModel: func(setup CloudModelSetup) error {
		calls++
		if calls == 1 {
			return errors.New("credential store unavailable")
		}
		return nil
	}})
	defer panel.Close()
	form := newCloudModelSetupForm(modelprovider.OpenAI, "test-model", "", nil, 100)
	form.credential.SetValue("private-initial-key")
	panel.model.localModels.cloudSetup = &form
	updated, command := panel.model.saveCloudModelSetup()
	panel.model = updated.(Model)
	if command == nil {
		t.Fatal("save was not scheduled")
	}
	panel.Update(command())
	if panel.model.localModels.cloudSetup.credential.Value() != "" || !strings.Contains(panel.model.notice.text, "Re-enter") {
		t.Fatal("failure did not clear and explain credential input")
	}
	if strings.Contains(panelSnapshotText(panel.UISnapshot()), "private-initial-key") {
		t.Fatal("failure exposed credential")
	}
	if !strings.Contains(panel.UISnapshot().Notice, "input was cleared") {
		t.Fatal("snapshot truncated the recovery instruction")
	}
	updated, command = panel.model.saveCloudModelSetup()
	panel.model = updated.(Model)
	if command != nil || calls != 1 {
		t.Fatal("blank retry silently retained a previous credential")
	}
	panel.model.localModels.cloudSetup.credential.SetValue("private-retry-key")
	updated, command = panel.model.saveCloudModelSetup()
	panel.model = updated.(Model)
	if command == nil {
		t.Fatal("explicit retry was not scheduled")
	}
	panel.Update(command())
	if calls != 2 || panel.model.localModels.cloudSetup != nil || !strings.Contains(panel.model.notice.text, "not been tested") {
		t.Fatal("saved setup incorrectly claims verified access")
	}
}

func TestAzureCloudEndpointExpandsResourceURLs(t *testing.T) {
	tests := []struct {
		provider modelprovider.Provider
		endpoint string
		version  string
		want     string
	}{
		{modelprovider.AzureOpenAI, "example-resource.openai.azure.com", "2025-04-01-preview", "https://example-resource.openai.azure.com/openai/deployments/review/chat/completions?api-version=2025-04-01-preview"},
		{modelprovider.AzureOpenAIResponses, "https://example-resource.openai.azure.com", "", "https://example-resource.openai.azure.com/openai/v1/responses?api-version=v1"},
	}
	for _, test := range tests {
		got, err := azureCloudEndpoint(test.provider, test.endpoint, "review", test.version)
		if err != nil {
			t.Fatalf("expand %s endpoint: %v", test.provider, err)
		}
		if got != test.want {
			t.Fatalf("%s endpoint = %q, want %q", test.provider, got, test.want)
		}
	}
}

func TestCloudModelSetupClearsCredentialAndUpdatesSelection(t *testing.T) {
	var saved CloudModelSetup
	panel := NewModelCatalogPanel(Config{
		ProviderEndpoints: map[string]string{
			"azure-openai": "https://existing.openai.azure.com",
		},
		SaveCloudModel: func(setup CloudModelSetup) error {
			saved = setup
			return nil
		},
	})
	defer panel.Close()
	panel.model.width, panel.model.height = 100, 42
	form := newCloudModelSetupForm(modelprovider.AzureOpenAI, "review", "", nil, panel.model.inlineWidth())
	form.credential.SetValue("secret-api-key")
	form.endpoint.SetValue("example-resource.openai.azure.com")
	form.apiVersion.SetValue("2025-04-01-preview")
	form.focus = cloudSetupAPIVersionField
	panel.model.localModels.cloudSetup = &form

	if strings.Contains(panelSnapshotText(panel.UISnapshot()), "secret-api-key") {
		t.Fatal("cloud setup view exposed the typed credential")
	}
	_, command := panel.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if command == nil {
		t.Fatal("save did not schedule the configuration callback")
	}
	panel.Update(command())
	if saved.APIKey != "secret-api-key" || saved.Model != "review" {
		t.Fatalf("saved setup = %#v", saved)
	}
	if panel.model.localModels.cloudSetup != nil || panel.model.provider.Value() != "azure-openai" || panel.model.model.Value() != "review" {
		t.Fatalf("selection = form:%#v provider:%q model:%q", panel.model.localModels.cloudSetup, panel.model.provider.Value(), panel.model.model.Value())
	}
	if strings.Contains(panelSnapshotText(panel.UISnapshot()), "secret-api-key") {
		t.Fatal("saved panel view exposed the typed credential")
	}
}

func TestEveryDirectCloudProviderHasAConfigurationForm(t *testing.T) {
	for _, providerName := range modelprovider.Names() {
		t.Run(providerName, func(t *testing.T) {
			provider, err := modelprovider.ParseProvider(providerName)
			if err != nil {
				t.Fatal(err)
			}
			endpoint := ""
			if provider == modelprovider.AzureOpenAI || provider == modelprovider.AzureOpenAIResponses {
				endpoint = "https://example-resource.openai.azure.com"
			}
			form := newCloudModelSetupForm(provider, "test-model", endpoint, nil, 100)
			if len(form.fields()) == 0 {
				t.Fatal("provider has no configuration fields")
			}
			if _, err := form.configuration(); err != nil {
				t.Fatalf("provider configuration form is unavailable: %v", err)
			}
		})
	}
}

func TestCustomProviderLifecycleRequiresReviewAndKeepsSecretsOut(t *testing.T) {
	backend := &fakeManagementBackend{}
	m := newModel(Config{ModelManagement: backend})
	m.width, m.height = 100, 42

	next, _ := m.updateCatalogKeys(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("n")})
	m = next.(Model)
	form := m.localModels.customSetup
	if form == nil {
		t.Fatal("custom provider form did not open")
	}
	form.id.SetValue("team-gateway")
	form.baseURL.SetValue("https://models.example.com/v1/chat/completions")
	form.apiKeyEnv.SetValue("TEAM_GATEWAY_API_KEY")
	form.models.SetValue("coding-large\ncoding-small")
	form.defaultModel.SetValue("coding-large")
	form.focus = customProviderDefaultField

	next, _ = m.updateCatalogKeys(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(Model)
	if m.localModels.confirmation != localModelConfirmSaveCustom || m.localModels.pendingCustom == nil {
		t.Fatal("custom provider was not staged for explicit review")
	}
	if strings.Contains(customProviderReviewText(*m.localModels.pendingCustom), "secret") {
		t.Fatal("custom-provider review rendered credential material")
	}
	next, command := m.updateCatalogKeys(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(Model)
	if command == nil {
		t.Fatal("confirmed custom provider did not schedule persistence")
	}
	next, _ = m.Update(command())
	m = next.(Model)
	if len(backend.providers) != 1 || backend.providers[0].APIKeyEnv != "TEAM_GATEWAY_API_KEY" {
		t.Fatalf("saved providers = %#v", backend.providers)
	}
	if m.provider.Value() != "team-gateway" || m.config.BaseURL != "https://models.example.com/v1/chat/completions" {
		t.Fatalf("selection = provider:%q endpoint:%q", m.provider.Value(), m.config.BaseURL)
	}

	m = selectCloudProvider(t, m, "team-gateway")
	next, _ = m.updateCatalogKeys(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("x")})
	m = next.(Model)
	if m.localModels.confirmation != localModelConfirmRemoveCustom {
		t.Fatal("custom provider removal skipped confirmation")
	}
	next, command = m.updateCatalogKeys(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(Model)
	next, _ = m.Update(command())
	m = next.(Model)
	if len(backend.providers) != 0 {
		t.Fatalf("providers after removal = %#v", backend.providers)
	}
}

func selectCloudProvider(t *testing.T, m Model, provider string) Model {
	t.Helper()
	for index, entry := range m.cloudModels() {
		if entry.provider == provider {
			m.localModels.cloudIndex = index
			return m
		}
	}
	t.Fatalf("cloud provider %q was not found", provider)
	return Model{}
}

func finishCatalogOperation(t *testing.T, m Model) Model {
	t.Helper()
	for range 8 {
		if m.localModels.operation == nil {
			return m
		}
		next, _ := m.Update(waitForLocalModelOperation(m.localModels.operation)())
		m = next.(Model)
	}
	t.Fatal("model operation did not finish")
	return Model{}
}

type fakeManagementBackend struct {
	providers []config.CustomProvider
}

func (b *fakeManagementBackend) CredentialStatuses() ([]StoredCredentialStatus, error) {
	return nil, nil
}
func (b *fakeManagementBackend) RemoveCredential(provider string) (CredentialRemovalResult, error) {
	return CredentialRemovalResult{Provider: provider, StoreKey: provider, Removed: true}, nil
}
func (b *fakeManagementBackend) SaveCustomProvider(setup CustomProviderSetup) ([]config.CustomProvider, error) {
	b.providers = []config.CustomProvider{{ID: setup.ID, BaseURL: setup.BaseURL, APIKeyEnv: setup.APIKeyEnv, Models: setup.Models, DefaultModel: setup.DefaultModel}}
	return b.providers, nil
}
func (b *fakeManagementBackend) RemoveCustomProvider(string) ([]config.CustomProvider, error) {
	b.providers = nil
	return nil, nil
}
func (b *fakeManagementBackend) DiscoverCustomProvider(id string) (CustomProviderDiscovery, error) {
	return CustomProviderDiscovery{ID: id}, nil
}
func (b *fakeManagementBackend) ApplyCustomProviderDiscovery(string, []string) ([]config.CustomProvider, error) {
	return b.providers, nil
}
