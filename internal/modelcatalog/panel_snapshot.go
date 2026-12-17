package modelcatalog

import (
	"strings"

	"github.com/gongahkia/hot-cross-buns/internal/uisnapshot"
)

// UISnapshot exposes model-management state to the terminal and desktop.
// Model selection, credential handling, and confirmations still run in Go.
func (p *ModelCatalogPanel) UISnapshot() uisnapshot.Panel {
	panel := uisnapshot.Panel{Kind: "models", Title: "Models", Notice: p.noticeText()}
	if p.help {
		panel.Title = "Model help"
		panel.Blocks = []uisnapshot.Block{
			{Title: "Browse", Lines: []string{"↑/↓ choose · Enter use · Esc back to Work · R refresh"}},
			{Title: "Cloud API key", Lines: []string{"C configure API key · N new provider · G discover", "D remove credential · X remove provider · E rename"}},
			{Title: "Coding subscriptions", Lines: []string{"Signed-in Codex, Pi and ACP agents appear in the composer's model list; no API key is needed."}},
		}
		panel.Footer = "Ctrl+O or Esc close help"
		panel.Hints = []uisnapshot.Hint{{Shortcut: "Ctrl+O/Esc", Action: "close"}}
		return panel
	}
	if p.focused() {
		return p.focusedSnapshot(panel)
	}
	panel.Subtitle = "Cloud models and custom providers"
	panel.Selected = p.model.localModels.cloudIndex
	for _, entry := range p.model.cloudModels() {
		panel.Rows = append(panel.Rows, uisnapshot.Row{Label: entry.name, Detail: entry.status})
	}
	panel.Footer = "↑/↓ choose · Enter use · C configure key · D forget · N provider · G discover · Esc back · Ctrl+O help"
	panel.Hints = []uisnapshot.Hint{{Shortcut: "↑/↓", Action: "choose"}, {Shortcut: "Enter", Action: "use"}, {Shortcut: "C", Action: "configure"}, {Shortcut: "N", Action: "new provider"}, {Shortcut: "G", Action: "discover"}, {Shortcut: "E", Action: "rename"}, {Shortcut: "D", Action: "forget credential"}, {Shortcut: "X", Action: "remove provider"}, {Shortcut: "Esc", Action: "back"}}
	if p.model.localModels.action != localModelIdle {
		panel.Notice = p.model.localModelActionLabel()
	}
	if len(panel.Rows) == 0 && panel.Notice == "" {
		panel.Notice = "No models available yet."
	}
	return panel
}

func (p *ModelCatalogPanel) focusedSnapshot(panel uisnapshot.Panel) uisnapshot.Panel {
	panel.Kind = "model-form"
	state := p.model.localModels
	switch {
	case state.confirmation != localModelNoConfirmation:
		panel.Kind = "confirmation"
		title, hint, detail := p.model.modelCatalogConfirmationContent()
		panel.Title = title
		panel.Blocks = []uisnapshot.Block{snapshotContent("", hint, detail)}
		panel.Footer = p.confirmationFooter(state.confirmation) + " · Ctrl+O help"
		panel.Hints = []uisnapshot.Hint{{Shortcut: "Enter", Action: "confirm"}, {Shortcut: "Esc", Action: "cancel"}}
		switch state.confirmation {
		case localModelConfirmRemoveCredential:
			panel.Hints[0].Action, panel.Hints[0].Tone = "remove stored credential", "error"
		case localModelConfirmRemoveCustom:
			panel.Hints[0].Action, panel.Hints[0].Tone = "remove provider", "error"
		case localModelConfirmSaveCustom:
			panel.Hints[0].Action = "save provider"
		case localModelConfirmApplyDiscovery:
			panel.Hints[0].Action = "replace configured models"
		}
	case state.cloudSetup != nil:
		panel.Title = "Configure " + state.cloudSetup.provider
		panel.Subtitle = state.cloudSetup.configurationHint()
		for index, field := range state.cloudSetup.fields() {
			label, _, input := state.cloudSetup.fieldPresentation(field)
			value := snapshotValue(input.Value(), input.Placeholder)
			if field == cloudSetupCredentialField && input.Value() != "" {
				value = "••••••••"
			}
			fieldInput := &uisnapshot.Input{Value: input.Value(), Placeholder: input.Placeholder, Limit: input.CharLimit}
			if field == cloudSetupCredentialField {
				fieldInput.Secret, fieldInput.Value = true, ""
			}
			panel.Rows = append(panel.Rows, uisnapshot.Row{Label: label, Detail: value, Input: fieldInput})
			if field == state.cloudSetup.focus {
				panel.Selected = index
			}
		}
		panel.Footer = "Tab next field · Enter save · Esc cancel"
		panel.Hints = []uisnapshot.Hint{{Shortcut: "Tab", Action: "next field"}, {Shortcut: "Enter", Action: "save"}, {Shortcut: "Esc", Action: "cancel"}}
	case state.customSetup != nil:
		panel.Title = "Custom provider"
		panel.Subtitle = "Endpoint metadata only; secrets remain in environment variables."
		for index, field := range state.customSetup.fields() {
			label, value := state.customSetup.snapshotField(field)
			panel.Rows = append(panel.Rows, uisnapshot.Row{Label: label, Detail: value, Input: state.customSetup.bridgeInput(field)})
			if field == state.customSetup.focus {
				panel.Selected = index
			}
		}
		panel.Footer = "Tab next field · Enter review · Esc cancel"
		panel.Hints = []uisnapshot.Hint{{Shortcut: "Tab", Action: "next field"}, {Shortcut: "Enter", Action: "review"}, {Shortcut: "Esc", Action: "cancel"}}
	case state.renaming != nil:
		panel.Title = "Rename model"
		panel.Subtitle = "The provider model ID does not change."
		panel.Rows = []uisnapshot.Row{{Label: "Display name", Detail: state.renaming.input.Value(), Input: &uisnapshot.Input{Value: state.renaming.input.Value(), Limit: 2048}}}
		panel.Footer = "Enter save · Esc cancel"
		panel.Hints = []uisnapshot.Hint{{Shortcut: "Enter", Action: "save"}, {Shortcut: "Esc", Action: "cancel"}}
	}
	return panel
}

func snapshotContent(title, hint, detail string) uisnapshot.Block {
	lines := []string{}
	if hint != "" {
		lines = append(lines, hint)
	}
	if detail != "" {
		lines = append(lines, strings.Split(detail, "\n")...)
	}
	return uisnapshot.Block{Title: title, Lines: lines}
}

func snapshotValue(value, placeholder string) string {
	if value == "" {
		return placeholder
	}
	return value
}

func (form *customProviderSetupForm) snapshotField(field customProviderField) (string, string) {
	switch field {
	case customProviderIDField:
		return "Provider ID", snapshotValue(form.id.Value(), form.id.Placeholder)
	case customProviderURLField:
		return "Chat Completions URL", snapshotValue(form.baseURL.Value(), form.baseURL.Placeholder)
	case customProviderEnvField:
		return "API key environment variable", snapshotValue(form.apiKeyEnv.Value(), form.apiKeyEnv.Placeholder)
	case customProviderModelsField:
		return "Model IDs", snapshotValue(form.models.Value(), form.models.Placeholder)
	default:
		return "Default model", snapshotValue(form.defaultModel.Value(), form.defaultModel.Placeholder)
	}
}
