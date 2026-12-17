package modelcatalog

import (
	"context"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/gongahkia/hot-cross-buns/internal/config"
)

func (m Model) beginModelRename() (tea.Model, tea.Cmd) {
	provider, model, found := m.selectedModelIdentity()
	if !found {
		m.notice = notice{text: "Select a model before changing its display name.", kind: noticeError}
		return m, nil
	}
	input := textinput.New()
	input.Prompt = ""
	input.Placeholder = "display name (empty restores the original)"
	input.CharLimit = 128
	input.Width = max(24, m.inlineWidth()-2)
	input.SetValue(m.modelAlias(provider, model))
	command := input.Focus()
	m.localModels.renaming = &modelRename{provider: provider, model: model, input: input}
	return m, command
}

func (m Model) updateModelRename(message tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.localModels.renaming == nil {
		return m, nil
	}
	switch message.String() {
	case "esc", "ctrl+c":
		m.localModels.renaming = nil
		m.notice = notice{text: "Model display-name change cancelled.", kind: noticeInfo}
		return m, nil
	case "enter":
		rename := m.localModels.renaming
		if m.config.RenameModel == nil {
			m.notice = notice{text: "Model management is unavailable in this TUI session.", kind: noticeError}
			return m, nil
		}
		m.localModels.renaming = nil
		m.localModels.action = localModelRenaming
		renameModel := m.config.RenameModel
		operation := startLocalModelOperation(func(ctx context.Context) localModelOperationDone {
			aliases, err := renameModel(ctx, rename.provider, rename.model, rename.input.Value())
			return localModelOperationDone{aliases: aliases, err: err}
		})
		m.localModels.operation = operation
		return m, tea.Batch(m.localModels.spinner.Tick, waitForLocalModelOperation(operation))
	}
	var command tea.Cmd
	m.localModels.renaming.input, command = m.localModels.renaming.input.Update(message)
	return m, command
}

func (m Model) selectedModelIdentity() (string, string, bool) {
	cloud, found := m.selectedCloudModel()
	if !found || !cloud.selectable {
		return "", "", false
	}
	return cloud.provider, cloud.model, true
}

func (m Model) modelAlias(provider, model string) string {
	return strings.TrimSpace(m.config.ModelAliases[config.ModelAliasKey(provider, model)])
}

func (m Model) modelDisplayName(provider, model, fallback string) string {
	if alias := m.modelAlias(provider, model); alias != "" {
		return alias
	}
	return fallback
}

func (m *Model) applyModelAliases(aliases map[string]string) {
	m.config.ModelAliases = cloneModelAliasMap(aliases)
}

func cloneModelAliasMap(aliases map[string]string) map[string]string {
	result := make(map[string]string, len(aliases))
	for key, value := range aliases {
		result[key] = value
	}
	return result
}

func (m Model) localModelActionLabel() string {
	switch m.localModels.action {
	case localModelRenaming:
		return "saving model display name"
	case localModelDiscovering:
		return "requesting untrusted model catalog"
	default:
		return ""
	}
}
