package workapp

import (
	"strings"

	"github.com/gongahkia/hot-cross-buns/internal/config"
)

// explainRunFailure keeps provider failures useful without hiding the original
// technical detail.
func explainRunFailure(runError string, status ModelStatus) string {
	detail := strings.TrimSpace(runError)
	lower := strings.ToLower(detail)
	provider := strings.TrimSpace(status.Provider)
	model := strings.TrimSpace(status.Model)
	selected := provider
	if model != "" {
		selected += "/" + model
	}
	if selected == "" {
		selected = "the selected model"
	}

	if config.IsRetiredLocalProvider(provider) || strings.Contains(lower, "custom provider "+config.RetiredLocalProviderID) {
		return config.RetiredLocalModelNotice + "\n" +
			"Detail: " + detail
	}

	if strings.Contains(lower, "connection refused") {
		return "Model endpoint connection refused for " + selected + ".\n" +
			"Detail: " + detail + "\n" +
			"Recovery: open /model to verify the selected provider and endpoint, then make sure its service is running and reachable."
	}
	if strings.Contains(lower, "unknown provider") || strings.Contains(lower, "no direct hot cross buns") {
		return "The selected model provider is no longer available.\n" +
			"Detail: " + detail + "\n" +
			"Recovery: open /model and choose your coding subscription or a cloud API key before sending the request again."
	}
	if strings.Contains(lower, "unauthorized") || strings.Contains(lower, "forbidden") || strings.Contains(lower, "status 401") || strings.Contains(lower, "status 403") {
		return "Model authentication failed for " + selected + ".\n" +
			"Detail: " + detail + "\n" +
			"Recovery: open /model, choose Cloud API key, and update its API key, then resend your request."
	}
	return "I couldn't finish that run: " + detail
}
