package modelcatalog

import (
	"strings"
)

func normalizeCatalogTheme(name string) string {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "contrast", "mono", "light":
		return strings.ToLower(strings.TrimSpace(name))
	default:
		return "hot-cross-buns"
	}
}

func (m Model) inlineWidth() int {
	if m.width <= 0 {
		return 68
	}
	return min(72, max(16, m.width-4))
}

func (m Model) modelCatalogConfirmationContent() (string, string, string) {
	switch m.localModels.confirmation {
	case localModelConfirmRemoveCredential:
		if cloud, found := m.selectedCloudModel(); found {
			status := m.storedCredential(cloud.provider)
			detail := cloud.provider + " · stored " + status.Kind + "\nOnly Hot Cross Buns's private credential file is changed. Environment variables and one-run keys are unchanged."
			return "Remove stored Hot Cross Buns credential?", "This does not revoke the upstream key and does not log you out of vendor CLIs.", detail
		}
	case localModelConfirmRemoveCustom:
		if cloud, found := m.selectedCloudModel(); found {
			return "Remove custom provider?", "This deletes endpoint metadata from Hot Cross Buns config.json. The named API key environment variable is not changed or unset.", cloud.provider
		}
	case localModelConfirmSaveCustom:
		if m.localModels.pendingCustom != nil {
			return "Save custom provider?", "Review the destination before writing non-secret metadata. No API key is stored.", customProviderReviewText(*m.localModels.pendingCustom)
		}
	case localModelConfirmApplyDiscovery:
		if m.localModels.discovery != nil {
			preview := *m.localModels.discovery
			limit := min(12, len(preview.Models))
			return "Replace configured models?", "These IDs came from an untrusted /models response. Confirming overwrites the configured catalog.", preview.ID + " default " + preview.DefaultModel + "\n" + strings.Join(preview.Models[:limit], "\n")
		}
	}
	return "", "", ""
}

func wrapText(value string, width int) string {
	if width < 8 {
		return value
	}
	lines := strings.Split(value, "\n")
	wrapped := make([]string, 0, len(lines))
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			wrapped = append(wrapped, "")
			continue
		}
		for len(line) > width {
			breakAt := strings.LastIndex(line[:width+1], " ")
			if breakAt <= 0 {
				breakAt = width
			}
			wrapped = append(wrapped, strings.TrimSpace(line[:breakAt]))
			line = strings.TrimSpace(line[breakAt:])
		}
		wrapped = append(wrapped, line)
	}
	return strings.Join(wrapped, "\n")
}

func compact(value string, limit int) string {
	value = strings.Join(strings.Fields(value), " ")
	if limit <= 0 {
		return ""
	}
	if len(value) <= limit {
		return value
	}
	if limit == 1 {
		return "…"
	}
	return value[:limit-1] + "…"
}
