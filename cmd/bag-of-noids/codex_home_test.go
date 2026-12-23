package main

import (
	"os"
	"strings"
	"testing"
)

// TestMain keeps unit tests from discovering the developer's own signed-in
// Codex CLI and Pi. Opt-in live tests set CODEX_HOME or their own switches.
func TestMain(m *testing.M) {
	live := false
	for _, entry := range os.Environ() {
		live = live || strings.HasPrefix(entry, "BAG_OF_NOIDS_LIVE_") || strings.HasPrefix(entry, "NOIDS_RUN_LIVE_")
	}
	if !live && os.Getenv("BAG_OF_NOIDS_PI") == "" {
		os.Setenv("BAG_OF_NOIDS_PI", "off")
	}
	if !live && os.Getenv("BAG_OF_NOIDS_ACP") == "" {
		os.Setenv("BAG_OF_NOIDS_ACP", "off")
	}
	if os.Getenv("CODEX_HOME") == "" && !live {
		dir, err := os.MkdirTemp("", "noids-test-codex-home-")
		if err != nil {
			panic(err)
		}
		os.Setenv("CODEX_HOME", dir)
		code := m.Run()
		os.RemoveAll(dir)
		os.Exit(code)
	}
	os.Exit(m.Run())
}
