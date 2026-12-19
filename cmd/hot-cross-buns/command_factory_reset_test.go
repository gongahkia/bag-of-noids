package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// Every path lives in the test's own temporary folder: the state, settings
// and secret overrides keep the reset away from any real profile or Keychain.
func resetFixture(t *testing.T) (stateRoot, configRoot, secrets string) {
	t.Helper()
	base := t.TempDir()
	stateRoot, configRoot, secrets = filepath.Join(base, "state"), filepath.Join(base, "config"), filepath.Join(base, "secrets")
	t.Setenv("HOT_CROSS_BUNS_STATE_DIR", stateRoot)
	t.Setenv("HOT_CROSS_BUNS_CONFIG_DIR", configRoot)
	t.Setenv("HCB_TEST_SECRETS_DIR", secrets)
	for path, text := range map[string]string{
		filepath.Join(stateRoot, "hot-cross-buns", "conversations", "c1", "transcript.jsonl"): "synthetic chat",
		filepath.Join(stateRoot, "hot-cross-buns", "memory", "facts.json"):                    "synthetic fact",
		filepath.Join(stateRoot, "hot-cross-buns", "goals", "g.json"):                         "synthetic task",
		filepath.Join(stateRoot, "hot-cross-buns", "auth.json"):                               "{}",
		filepath.Join(configRoot, "hot-cross-buns", "config.json"):                            "{}",
		filepath.Join(secrets, "connector-fixture"):                                           "synthetic key",
		filepath.Join(secrets, "passwords", "kept-by-web"):                                    "synthetic password",
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return
}

func TestFactoryResetDeletesTheProfileSettingsAndConnectionKeys(t *testing.T) {
	stateRoot, configRoot, secrets := resetFixture(t)
	if err := factoryResetCommand(nil, &bytes.Buffer{}); err == nil {
		t.Fatal("reset ran without --yes")
	}
	if _, err := os.Stat(filepath.Join(stateRoot, "hot-cross-buns", "memory", "facts.json")); err != nil {
		t.Fatal("a refused reset deleted data")
	}
	var out bytes.Buffer
	if err := factoryResetCommand([]string{"--yes"}, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), `"reset":true`) {
		t.Fatalf("unexpected output %q", out.String())
	}
	entries, err := os.ReadDir(filepath.Join(stateRoot, "hot-cross-buns"))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.Name() != ".data-lock" {
			t.Fatalf("%s survived the reset", entry.Name())
		}
	}
	if _, err := os.Stat(filepath.Join(configRoot, "hot-cross-buns", "config.json")); !os.IsNotExist(err) {
		t.Fatal("settings survived the reset")
	}
	if _, err := os.Stat(filepath.Join(secrets, "connector-fixture")); !os.IsNotExist(err) {
		t.Fatal("a connection key survived the reset")
	}
	// The web app's password folder is cleared by the web app itself.
	if _, err := os.Stat(filepath.Join(secrets, "passwords", "kept-by-web")); err != nil {
		t.Fatal("the reset reached into another store's folder")
	}
}

func TestFactoryResetWaitsForBackgroundChecks(t *testing.T) {
	stateRoot, _, _ := resetFixture(t)
	lock := filepath.Join(stateRoot, "hot-cross-buns", "jobs", "supervisor.lock")
	if err := os.MkdirAll(filepath.Dir(lock), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(lock, []byte(strconv.Itoa(os.Getpid())), 0o600); err != nil {
		t.Fatal(err)
	}
	err := factoryResetCommand([]string{"--yes"}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "background checks") {
		t.Fatalf("reset ran while background checks were running: %v", err)
	}
	if _, err := os.Stat(filepath.Join(stateRoot, "hot-cross-buns", "memory", "facts.json")); err != nil {
		t.Fatal("a refused reset deleted data")
	}
}
