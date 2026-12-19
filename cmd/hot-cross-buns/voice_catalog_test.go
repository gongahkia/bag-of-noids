package main

import (
	"slices"
	"testing"

	"github.com/gongahkia/hot-cross-buns/internal/config"
	"github.com/gongahkia/hot-cross-buns/internal/speech"
)

// Settings validation and the download catalogue must offer the same models,
// or a listed model could not be saved.
func TestVoiceSettingsAcceptEveryListedModelAndCloudService(t *testing.T) {
	var ids []string
	for _, m := range speech.LocalModels() {
		ids = append(ids, m.ID)
	}
	if !slices.Equal(ids, config.LocalWhisperModels) {
		t.Fatal("settings and catalogue disagree", ids, config.LocalWhisperModels)
	}
	for _, id := range ids {
		if err := (config.DesktopSettings{Voice: config.VoiceSettings{Provider: speech.LocalProvider, Model: id}}).Validate(); err != nil {
			t.Fatal(id, err)
		}
	}
	for _, provider := range speech.CloudProviders() {
		if err := (config.DesktopSettings{Voice: config.VoiceSettings{Provider: provider}}).Validate(); err != nil {
			t.Fatal(provider, err)
		}
	}
	if err := (config.DesktopSettings{Voice: config.VoiceSettings{Provider: speech.LocalProvider, Model: "large-v1"}}).Validate(); err == nil {
		t.Fatal("an unlisted local model was accepted")
	}
}
