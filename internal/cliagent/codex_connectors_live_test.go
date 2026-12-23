package cliagent

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// NOIDS_RUN_LIVE_CODEX_CONNECTORS=1 go test ./internal/cliagent -run TestLiveCodexConnectors -v
//
// Lists the signed-in Codex's Google Calendar tools and calls get_colors,
// which returns only Google's colour palette, no account data.
func TestLiveCodexConnectors(t *testing.T) {
	if os.Getenv("NOIDS_RUN_LIVE_CODEX_CONNECTORS") != "1" {
		t.Skip("opt-in signed-in Codex connectors")
	}
	path, err := exec.LookPath("codex")
	if err != nil {
		t.Fatal(err)
	}
	path, _ = filepath.EvalSymlinks(path)
	home, _ := os.UserHomeDir()
	engine := CodexModel{Config: Config{Kind: "codex", AuthMode: "codex_login", CodexHome: filepath.Join(home, ".codex"), Executable: path, TimeoutSeconds: 60}}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	tools, err := engine.ConnectorTools(ctx, "google_calendar")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, tool := range tools {
		if tool.Name == "google_calendar.get_colors" && tool.ReadOnly {
			found = true
		}
	}
	if !found {
		t.Skipf("this sign-in has no Google Calendar app (%d tools)", len(tools))
	}
	result, err := engine.CallConnectorTool(ctx, "google_calendar.get_colors", json.RawMessage(`{}`))
	if err != nil && strings.Contains(err.Error(), "not connected") {
		t.Skipf("the call reached the connector, which is not connected on this sign-in: %v", err)
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%d calendar tools; get_colors returned %d bytes", len(tools), len(result))
}
