package main

import (
	"slices"
	"strings"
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
		if !slices.Contains(config.VoiceProviders, provider) {
			t.Fatal("settings do not list", provider)
		}
		if err := (config.DesktopSettings{Voice: config.VoiceSettings{Provider: provider}}).Validate(); err != nil {
			t.Fatal(provider, err)
		}
	}
	for _, model := range []string{"", speech.AppleModel} {
		if err := (config.DesktopSettings{Voice: config.VoiceSettings{Provider: speech.AppleProvider, Model: model}}).Validate(); err != nil {
			t.Fatal("Apple on-device", model, err)
		}
	}
	for _, model := range append([]string{""}, speech.ParakeetModels()...) {
		if err := (config.DesktopSettings{Voice: config.VoiceSettings{Provider: speech.ParakeetProvider, Model: model}}).Validate(); err != nil {
			t.Fatal("Parakeet", model, err)
		}
	}
	if err := (config.DesktopSettings{Voice: config.VoiceSettings{Provider: speech.ParakeetProvider, Model: "v9"}}).Validate(); err == nil {
		t.Fatal("an unlisted Parakeet model was accepted")
	}
	if !slices.Contains(config.VoiceProviders, speech.ParakeetProvider) || !slices.Contains(config.VoiceProviders, speech.AppleProvider) || !slices.Contains(config.VoiceProviders, speech.LocalProvider) {
		t.Fatal("on-device providers missing from settings")
	}
	if err := (config.DesktopSettings{Voice: config.VoiceSettings{Provider: speech.LocalProvider, Model: "large-v1"}}).Validate(); err == nil {
		t.Fatal("an unlisted local model was accepted")
	}
}

func TestSpeechOnlyServicesReadTheirKeyFromTheirOwnVariable(t *testing.T) {
	t.Setenv("HOT_CROSS_BUNS_STATE_DIR", t.TempDir())
	t.Setenv("HOT_CROSS_BUNS_CONFIG_DIR", t.TempDir())
	settings := config.Default()
	settings.Desktop.Voice = config.VoiceSettings{Enabled: true, Provider: "deepgram"}
	t.Setenv("DEEPGRAM_API_KEY", "")
	_, status, err := resolveVoiceConfiguration(settings, t.TempDir())
	if err != nil || status.Ready || !strings.Contains(status.Issue, "Paste this service's API key") || status.Model != "nova-3" {
		t.Fatalf("without a key: %#v %v", status, err)
	}
	t.Setenv("DEEPGRAM_API_KEY", "dg-test")
	backend, status, err := resolveVoiceConfiguration(settings, t.TempDir())
	if err != nil || !status.Ready || backend.APIKey != "dg-test" {
		t.Fatalf("with a key: %#v %v", status, err)
	}
}
