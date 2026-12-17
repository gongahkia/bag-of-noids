package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gongahkia/hot-cross-buns/internal/config"
	"github.com/gongahkia/hot-cross-buns/internal/modelcatalog"
)

func TestAgentModelApprovalsAreSavedAndListedInTheInventory(t *testing.T) {
	store, err := config.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	backend := &nativeProviderBackend{settings: store, stateDir: t.TempDir()}
	approved := []modelcatalog.ModelChoice{{Provider: "acp", Model: "opencode/big-pickle"}, {Provider: "acp", Model: "opencode/big-pickle"}}
	rejected := []modelcatalog.ModelChoice{{Provider: "pi", Model: "openai-codex/gpt-5.6-luna"}}
	if r := backend.Apply(modelcatalog.NativeProviderAction{RequestID: "approve", Action: "agent_models", AgentModels: approved, RejectedAgentModels: rejected}); r.Error != "" || !r.Changed {
		t.Fatalf("save failed: %+v", r)
	}
	saved, _ := store.Load()
	if len(saved.AgentModels) != 1 || !saved.HasAgentModel("acp", "opencode/big-pickle") || !saved.RejectedAgentModel("pi", "openai-codex/gpt-5.6-luna") {
		t.Fatalf("saved %+v / %+v", saved.AgentModels, saved.RejectedAgentModels)
	}
	inventory, err := backend.modelInventory()
	if err != nil || len(inventory.AgentModels) != 1 || len(inventory.RejectedAgentModels) != 1 {
		t.Fatalf("inventory=%+v err=%v", inventory, err)
	}
	for _, bad := range []modelcatalog.NativeProviderAction{
		{AgentModels: []modelcatalog.ModelChoice{{Provider: "openai", Model: "gpt-6-luna"}}},
		{AgentModels: []modelcatalog.ModelChoice{{Provider: "acp", Model: "gemini\nignore"}}},
		{AgentModels: []modelcatalog.ModelChoice{{Provider: "acp", Model: "gemini"}}, RejectedAgentModels: []modelcatalog.ModelChoice{{Provider: "acp", Model: "gemini"}}},
	} {
		bad.RequestID, bad.Action = "bad", "agent_models"
		if r := backend.Apply(bad); r.Error == "" {
			t.Fatalf("accepted %+v", bad)
		}
	}
	if saved, _ := store.Load(); len(saved.AgentModels) != 1 {
		t.Fatal("a refused save changed the approvals")
	}
}

func TestFoundAgentModelsWaitForApprovalBeforeReachingThePicker(t *testing.T) {
	bin, state := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "copilot"), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	t.Setenv("HOT_CROSS_BUNS_ACP", "on")
	t.Setenv("HOT_CROSS_BUNS_PI", "off")
	writeACPModels(state, "copilot", []string{"gpt-x"}, time.Now())
	store, err := config.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Save(config.Default()); err != nil {
		t.Fatal(err)
	}
	reviews := func() map[string]string {
		choices, err := workComposerModels(store, state)
		if err != nil {
			t.Fatal(err)
		}
		found := map[string]string{}
		for _, choice := range choices {
			if choice.Provider == acpBrain {
				found[choice.Model] = choice.Review
			}
		}
		return found
	}
	if got := reviews(); len(got) != 2 || got["copilot"] != "pending" || got["copilot/gpt-x"] != "pending" {
		t.Fatal("a found agent reached the picker without approval", got)
	}
	if err := store.Update(func(settings *config.Settings) error {
		settings.AgentModels = []config.ModelChoice{{Provider: acpBrain, Model: "copilot/gpt-x"}}
		settings.RejectedAgentModels = []config.ModelChoice{{Provider: acpBrain, Model: "copilot"}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if got := reviews(); got["copilot/gpt-x"] != "" || got["copilot"] != "rejected" {
		t.Fatal("approval and rejection were not applied", got)
	}
	// Choosing a model approves it and clears an earlier rejection.
	if err := (workModelDefaults{settings: store}).SetDefaults(acpBrain, "copilot"); err != nil {
		t.Fatal(err)
	}
	saved, _ := store.Load()
	if !saved.HasAgentModel(acpBrain, "copilot") || saved.RejectedAgentModel(acpBrain, "copilot") {
		t.Fatalf("choosing did not approve: %+v / %+v", saved.AgentModels, saved.RejectedAgentModels)
	}
	if got := reviews(); got["copilot"] != "" {
		t.Fatal("the chosen agent is still waiting for approval", got)
	}
}
