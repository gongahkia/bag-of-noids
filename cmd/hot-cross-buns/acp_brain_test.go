package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gongahkia/hot-cross-buns/internal/cliagent"
	"github.com/gongahkia/hot-cross-buns/internal/config"
)

func TestACPAgentsResolveOnlyWhenInstalledAndFlagHiddenReasoning(t *testing.T) {
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "copilot"), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	t.Setenv("HOT_CROSS_BUNS_ACP", "on")
	settings := config.Settings{}
	if got := acpDefaultModel(settings); got != "copilot" {
		t.Fatalf("default agent %q", got)
	}
	if err := acpIssue(settings, "copilot"); err != nil {
		t.Fatal(err)
	}
	if err := acpIssue(settings, "gemini"); err == nil || !strings.Contains(err.Error(), "install Gemini CLI") {
		t.Fatalf("missing agent not reported: %v", err)
	}
	if err := acpIssue(settings, "nonsense"); err == nil {
		t.Fatal("unknown agent accepted")
	}
	if err := acpIssue(settings, "copilot/bad model"); err == nil {
		t.Fatal("invalid model accepted")
	}
	if !strings.Contains(acpProcessing("copilot").Description, "Reasoning hidden") {
		t.Fatal("hidden reasoning not flagged")
	}
	if provider, model, err := resolveConfiguredProviderWith(settings, acpBrain, ""); err != nil || provider != acpBrain || model != "copilot" {
		t.Fatal(provider, model, err)
	}
	if acpLabel("opencode/opencode/big-pickle") != "OpenCode · big-pickle" || acpLabel("copilot") != "GitHub Copilot CLI" {
		t.Fatal(acpLabel("opencode/opencode/big-pickle"), acpLabel("copilot"))
	}
	state := t.TempDir()
	writeACPModels(state, "copilot", []string{"gpt-x"}, time.Now())
	a, _ := cliagent.FindACPAgent("copilot")
	if got := acpCatalog(state, a); len(got) != 1 || got[0] != "gpt-x" {
		t.Fatal("disk cache not read", got)
	}
	t.Setenv("HOT_CROSS_BUNS_ACP", "off")
	if acpDefaultModel(settings) != "" || acpIssue(settings, "copilot") == nil {
		t.Fatal("turning ACP off must hide agents")
	}
}
