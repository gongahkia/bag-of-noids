package modelcatalog

import (
	"context"

	tea "github.com/charmbracelet/bubbletea"
)

// openModelCatalog opens the cloud and custom-provider catalog. Local models
// were removed on 17 December 2026, so there is no setup choice to make first.
func (m Model) openModelCatalog() (tea.Model, tea.Cmd) {
	if m.config.ModelManagement == nil {
		m.notice = notice{text: "Model management is unavailable in this TUI session.", kind: noticeError}
		return m, nil
	}
	m.screen = catalogScreen
	m.localModels.confirmation = localModelNoConfirmation
	m.selectActiveModelCatalogEntry()
	return m.beginCloudCredentialStatus()
}

func (m Model) beginCloudCredentialStatus() (tea.Model, tea.Cmd) {
	if m.config.ModelManagement == nil {
		return m, nil
	}
	return m, loadCredentialStatuses(m.config.ModelManagement)
}

func loadCredentialStatuses(backend ManagementBackend) tea.Cmd {
	return func() tea.Msg {
		statuses, err := backend.CredentialStatuses()
		return credentialStatusesMsg{statuses: statuses, err: err}
	}
}

func (m *Model) cancelLocalOperation() {
	if m.localModels.operation != nil {
		m.localModels.operation.cancel()
		m.localModels.operation = nil
	}
}

func (m Model) updateCatalogKeys(message tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.localModels.cloudSetup != nil {
		return m.updateCloudModelSetup(message)
	}
	if m.localModels.confirmation != localModelNoConfirmation {
		return m.updateCatalogConfirmation(message)
	}
	if m.localModels.customSetup != nil {
		return m.updateCustomProviderSetup(message)
	}
	if m.localModels.renaming != nil {
		return m.updateModelRename(message)
	}
	if m.localModels.action != localModelIdle {
		switch message.String() {
		case "ctrl+c", "esc":
			m.cancelLocalOperation()
			m.localModels.generation++
			m.localModels.action = localModelIdle
			m.notice = notice{text: "Model operation cancellation requested.", kind: noticeInfo}
		}
		return m, nil
	}
	switch message.String() {
	case "esc", "q":
		m.screen = closedScreen
		m.notice = notice{text: "Returned to Work. The selected model remains available for the next run.", kind: noticeInfo}
		return m, m.focusField()
	case "r":
		return m.beginCloudCredentialStatus()
	case "up", "k", "ctrl+p":
		m.moveModelCatalogSelection(-1)
	case "down", "j", "ctrl+n":
		m.moveModelCatalogSelection(1)
	case "e":
		return m.beginModelRename()
	case "n":
		return m.beginCustomProviderCreate()
	case "c":
		return m.beginCustomProviderEdit()
	case "g":
		return m.beginCustomProviderDiscover()
	case "d":
		return m.beginRemoveCloudCredential()
	case "u", "enter":
		cloud, found := m.selectedCloudModel()
		if !found {
			m.notice = notice{text: "No cloud model is selected.", kind: noticeError}
			return m, nil
		}
		return m.useCloudModel(cloud)
	case "x", "delete":
		return m.beginRemoveCustomProvider()
	}
	return m, nil
}

func (m Model) updateCatalogConfirmation(message tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch message.String() {
	case "esc", "n", "ctrl+c":
		confirmation := m.localModels.confirmation
		m.localModels.confirmation = localModelNoConfirmation
		m.localModels.pendingCustom = nil
		m.localModels.discovery = nil
		switch confirmation {
		case localModelConfirmRemoveCredential:
			m.notice = notice{text: "Credential removal cancelled. The stored Hot Cross Buns credential was not changed.", kind: noticeInfo}
		case localModelConfirmRemoveCustom:
			m.notice = notice{text: "Custom provider removal cancelled. Configuration was not changed.", kind: noticeInfo}
		case localModelConfirmSaveCustom:
			m.notice = notice{text: "Custom provider save cancelled. Configuration was not written.", kind: noticeInfo}
		case localModelConfirmApplyDiscovery:
			m.notice = notice{text: "Model catalog replacement cancelled. Discovered IDs were not saved.", kind: noticeInfo}
		}
		return m, nil
	case "enter", "y":
		confirmation := m.localModels.confirmation
		m.localModels.confirmation = localModelNoConfirmation
		switch confirmation {
		case localModelConfirmRemoveCredential:
			return m.removeCloudCredential()
		case localModelConfirmRemoveCustom:
			return m.removeCustomProvider()
		case localModelConfirmSaveCustom:
			return m.saveReviewedCustomProvider()
		case localModelConfirmApplyDiscovery:
			return m.applyCustomProviderDiscovery()
		}
	}
	return m, nil
}

func startLocalModelOperation(run func(context.Context) localModelOperationDone) *localModelOperation {
	ctx, cancel := context.WithCancel(context.Background())
	operation := &localModelOperation{cancel: cancel, done: make(chan localModelOperationDone, 1)}
	go func() {
		defer cancel()
		operation.done <- run(ctx)
	}()
	return operation
}

func waitForLocalModelOperation(operation *localModelOperation) tea.Cmd {
	return func() tea.Msg {
		return localModelDoneMsg{operation: operation, done: <-operation.done}
	}
}
