package modelcatalog

import (
	"context"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

func TestPanelPersistsSelectionAndIgnoresAnotherVisitMessages(t *testing.T) {
	savedProvider, savedModel := "", ""
	configuration := Config{
		Provider:        "openai",
		Model:           "current",
		ModelManagement: &fakeManagementBackend{},
		SaveModelSelection: func(provider, model string) error {
			savedProvider, savedModel = provider, model
			return nil
		},
	}
	panel := NewModelCatalogPanel(configuration)
	panel.Init()
	next, _ := panel.model.useCloudModel(cloudModelEntry{provider: "openai", model: "selected", name: "selected", selectable: true})
	panel.model = next.(Model)
	if savedProvider != "openai" || savedModel != "selected" {
		t.Fatal("cloud selection was not persisted")
	}
	panel.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if !panel.Closed() {
		t.Fatal("Esc did not close the panel")
	}

	reopened := NewModelCatalogPanel(configuration)
	defer reopened.Close()
	reopened.Init()
	reopened.Update(catalogPanelMessage{panel: panel, message: credentialStatusesMsg{statuses: []StoredCredentialStatus{{Provider: "stale", StoreKey: "stale", Present: true}}}})
	if _, found := reopened.model.localModels.credentials["stale"]; found {
		t.Fatal("closed panel's asynchronous response reached a new visit")
	}
}

func TestPanelCloseCancelsPendingOperation(t *testing.T) {
	entered, cancelled := make(chan struct{}), make(chan struct{})
	panel := NewModelCatalogPanel(Config{ModelManagement: &fakeManagementBackend{}, RenameModel: func(ctx context.Context, _, _, _ string) (map[string]string, error) {
		close(entered)
		<-ctx.Done()
		close(cancelled)
		return nil, ctx.Err()
	}})
	panel.Init()
	panel.model.localModels.renaming = &modelRename{provider: "openai", model: "fixture"}
	panel.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if panel.model.localModels.operation == nil {
		t.Fatal("rename did not start an operation")
	}
	<-entered
	panel.Close()
	<-cancelled
	panel.Close()
}

func TestPanelConfirmationRemainsVisibleInShortTerminal(t *testing.T) {
	panel := NewModelCatalogPanel(Config{ModelManagement: &fakeManagementBackend{}})
	defer panel.Close()
	panel.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	panel.model.localModels.discovery = &CustomProviderDiscovery{ID: "fixture", Models: []string{"model-a", "model-b"}, DefaultModel: "model-a"}
	panel.model.localModels.confirmation = localModelConfirmApplyDiscovery
	view := panelSnapshotText(panel.UISnapshot())
	for _, required := range []string{"Replace configured models?", "fixture default model-a", "model-b", "enter/y confirm", "esc/n cancel"} {
		if !strings.Contains(view, required) {
			t.Fatalf("confirmation hid %q:\n%s", required, view)
		}
	}
}

func TestPanelUsesWorkVisualLanguage(t *testing.T) {
	panel := NewModelCatalogPanel(Config{Provider: "gemini", Model: "gemini-3.5-flash", ModelManagement: &fakeManagementBackend{}})
	defer panel.Close()
	panel.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	panel.model.notice = notice{}

	view := panelSnapshotText(panel.UISnapshot())
	plain := ansi.Strip(view)
	for _, required := range []string{"Cloud models", "gemini", "↑/↓ choose", "Esc back", "Ctrl+O help"} {
		if !strings.Contains(plain, required) {
			t.Fatalf("work-native model panel omitted %q:\n%s", required, plain)
		}
	}
	for _, legacy := range []string{"🐊 Hot Cross Buns  models · hot-cross-buns", "Tab: Cloud / Local", "Readiness is credential/configuration state only", "sign in"} {
		if strings.Contains(plain, legacy) {
			t.Fatalf("model panel retained legacy chrome %q:\n%s", legacy, plain)
		}
	}
}

// Local models were removed on 17 December 2026: the panel opens straight on
// the cloud catalog and offers no local setup, download or Ollama control.
func TestPanelOpensOnCloudCatalogWithoutLocalModels(t *testing.T) {
	panel := NewModelCatalogPanel(Config{ModelManagement: &fakeManagementBackend{}})
	defer panel.Close()
	panel.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	panel.Init()
	snapshots := []string{ansi.Strip(panelSnapshotText(panel.UISnapshot()))}
	panel.Update(tea.KeyMsg{Type: tea.KeyCtrlO})
	snapshots = append(snapshots, ansi.Strip(panelSnapshotText(panel.UISnapshot())))
	if !strings.Contains(snapshots[0], "Cloud models") {
		t.Fatalf("panel did not open on the cloud catalog:\n%s", snapshots[0])
	}
	for _, plain := range snapshots {
		for _, retired := range []string{"Local model", "Ollama", "download"} {
			if strings.Contains(plain, retired) {
				t.Fatalf("model panel still offers %q:\n%s", retired, plain)
			}
		}
	}
}
