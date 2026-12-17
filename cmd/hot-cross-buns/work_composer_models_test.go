package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gongahkia/hot-cross-buns/internal/auth"
	"github.com/gongahkia/hot-cross-buns/internal/config"
	"github.com/gongahkia/hot-cross-buns/internal/model"
)

func TestComposerModelsKeepAliasesSeparateFromIdentityAndHidePrivateConfiguration(t *testing.T) {
	store, err := config.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	settings := config.Default()
	settings.Defaults = config.Defaults{Provider: "fixture", Model: "model-one"}
	settings.CustomProviders = []config.CustomProvider{
		{ID: "fixture", BaseURL: "http://localhost:1234/private-endpoint", Models: []string{"model-one", "model-two"}, DefaultModel: "model-one"},
		{ID: "locked", BaseURL: "http://localhost:1234/another-private-endpoint", APIKeyEnv: "HOT_CROSS_BUNS_COMPOSER_TEST_KEY", Models: []string{"locked-model"}, DefaultModel: "locked-model"},
	}
	settings.ModelAliases = map[string]string{config.ModelAliasKey("fixture", "model-two"): "Friendly model"}
	t.Setenv("HOT_CROSS_BUNS_COMPOSER_TEST_KEY", "")
	if err := store.Save(settings); err != nil {
		t.Fatal(err)
	}
	choices, err := workComposerModels(store, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	seenAlias, seenLocked := false, false
	for _, choice := range choices {
		if choice.Provider == "fixture" && choice.Model == "model-two" {
			seenAlias = choice.Label == "Friendly model" && choice.Unavailable == ""
		}
		if choice.Provider == "locked" {
			seenLocked = true
		}
	}
	if !seenAlias || seenLocked {
		t.Fatal("incorrect configured model metadata")
	}
	encoded, _ := json.Marshal(choices)
	if strings.Contains(string(encoded), "private-endpoint") || strings.Contains(string(encoded), "HOT_CROSS_BUNS_COMPOSER_TEST_KEY") {
		t.Fatal("picker exposed private configuration")
	}
}

func TestComposerModelsOmitUnconfiguredSavedSelection(t *testing.T) {
	t.Setenv("OPENCODE_API_KEY", "")
	store, err := config.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	settings := config.Default()
	settings.InferenceMode = "allow_cloud"
	settings.Defaults = config.Defaults{Provider: "opencode", Model: "kimi-k2.7-code"}
	if err := store.Save(settings); err != nil {
		t.Fatal(err)
	}
	stateDir := t.TempDir()
	choices, err := workComposerModels(store, stateDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, choice := range choices {
		if choice.Provider == "opencode" {
			t.Fatal("saved defaults exposed an unconfigured provider in the picker")
		}
	}
	credentials, err := auth.New(stateDir)
	if err != nil {
		t.Fatal(err)
	}
	if err := credentials.Put("opencode", auth.Credential{Type: "api_key", Key: "composer-fixture-key"}); err != nil {
		t.Fatal(err)
	}
	choices, err = workComposerModels(store, stateDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, choice := range choices {
		if choice.Provider == "opencode" && choice.Model == "kimi-k2.7-code" && choice.Unavailable == "" {
			return
		}
	}
	t.Fatal("configured selection did not become available after setup")
}

func TestSavedCloudModelsRemainSelectableAfterSwitchingProviders(t *testing.T) {
	b := nativeProviderFixture(t)
	t.Setenv("OPENAI_API_KEY", "saved-model-fixture")
	settings, _ := b.settings.Load()
	settings.InferenceMode = "allow_cloud"
	settings.Defaults = config.Defaults{Provider: "openai", Model: "custom-first"}
	if err := b.settings.Save(settings); err != nil {
		t.Fatal(err)
	}
	defaults := workModelDefaults{settings: b.settings}
	for _, choice := range [][2]string{{"openai", "custom-second"}, {"anthropic", "claude-sonnet-5"}} {
		if err := defaults.SetDefaults(choice[0], choice[1]); err != nil {
			t.Fatal(err)
		}
	}
	choices, err := workComposerModels(b.settings, b.stateDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, wanted := range []string{"custom-first", "custom-second"} {
		found := false
		for _, choice := range choices {
			found = found || choice.Provider == "openai" && choice.Model == wanted && choice.Unavailable == ""
		}
		if !found {
			t.Fatalf("lost saved model %q after switching providers", wanted)
		}
	}
	if err := defaults.SetDefaults("openai", "custom-first"); err != nil {
		t.Fatal(err)
	}
}

// A signed-in Codex CLI appears like any other configured provider, without
// an environment switch and without starting Codex to list it.
func TestComposerModelsDiscoverSignedInCodexWithoutStartingIt(t *testing.T) {
	bin, home := t.TempDir(), t.TempDir()
	marker := filepath.Join(t.TempDir(), "started")
	if err := os.WriteFile(filepath.Join(bin, "codex"), []byte("#!/bin/sh\ntouch "+marker+"\nexit 1\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	t.Setenv("CODEX_HOME", home)
	t.Setenv("HOT_CROSS_BUNS_CODEX_ORCHESTRATOR_MODEL", "")
	store, err := config.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	settings := config.Default()
	settings.InferenceMode = "allow_cloud"
	if err := store.Save(settings); err != nil {
		t.Fatal(err)
	}
	codex := func() map[string]string {
		choices, err := workComposerModels(store, t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		found := map[string]string{}
		for _, choice := range choices {
			if choice.Provider == codexOrchestrator {
				found[choice.Model] = choice.Unavailable
			}
		}
		return found
	}
	if len(codex()) != 0 {
		t.Fatal("listed Codex without a ChatGPT login")
	}
	login := `{"auth_mode":"chatgpt","tokens":{"access_token":"fixture-token"}}`
	if err := os.WriteFile(filepath.Join(home, "auth.json"), []byte(login), 0600); err != nil {
		t.Fatal(err)
	}
	found := codex()
	if issue, ok := found["gpt-6.2-sol"]; !ok || issue != "" || len(found) != len(model.CodexCLIModels()) {
		t.Fatal("signed-in Codex models are not selectable", found)
	}
	if codexOrchestratorModel() != "gpt-6.2-sol" {
		t.Fatal("unexpected default Codex model", codexOrchestratorModel())
	}
	defaults := workModelDefaults{settings: store}
	if err := defaults.SetDefaults(codexOrchestrator, "gpt-6-luna"); err != nil {
		t.Fatal(err)
	}
	if saved, _ := store.Load(); saved.Defaults != (config.Defaults{Provider: codexOrchestrator, Model: "gpt-6-luna"}) {
		t.Fatal("Codex selection was not saved", saved.Defaults)
	}
	settings, _ = store.Load()
	settings.InferenceMode = "local_only"
	if err := store.Save(settings); err != nil {
		t.Fatal(err)
	}
	// Local Only was removed on 17 December 2026; a saved flag is ignored.
	if len(codex()) == 0 {
		t.Fatal("a saved Local Only flag hid the signed-in Codex models")
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("listing models started Codex")
	}
}
