package cliagent

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gongahkia/bag-of-noids/internal/agent"
)

// NOIDS_RUN_LIVE_CODEX_MODELS=1 go test ./internal/cliagent -run TestLiveCodexListModels -v
func TestLiveCodexListModels(t *testing.T) {
	if os.Getenv("NOIDS_RUN_LIVE_CODEX_MODELS") != "1" {
		t.Skip("opt-in signed-in Codex model catalogue")
	}
	path, err := exec.LookPath("codex")
	if err != nil {
		t.Fatal(err)
	}
	path, _ = filepath.EvalSymlinks(path)
	home, _ := os.UserHomeDir()
	engine := CodexModel{Config: Config{Kind: "codex", AuthMode: "codex_login", CodexHome: filepath.Join(home, ".codex"), Executable: path, TimeoutSeconds: 60}}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	models, err := engine.ListModels(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defaults := 0
	for _, model := range models {
		t.Log(model.ID, model.DisplayName, model.Default)
		if model.Default {
			defaults++
		}
	}
	if defaults != 1 {
		t.Fatal("expected one default model", defaults)
	}
}

// NOIDS_RUN_LIVE_CODEX_MODELS=1 go test ./internal/cliagent -run TestLiveCodexReusesWarmProcess -v
func TestLiveCodexReusesWarmProcess(t *testing.T) {
	if os.Getenv("NOIDS_RUN_LIVE_CODEX_MODELS") != "1" {
		t.Skip("opt-in signed-in Codex model turns")
	}
	path, err := exec.LookPath("codex")
	if err != nil {
		t.Fatal(err)
	}
	path, _ = filepath.EvalSymlinks(path)
	home, _ := os.UserHomeDir()
	model := os.Getenv("NOIDS_LIVE_CODEX_MODEL")
	engine := CodexModel{Effort: "low", Config: Config{Kind: "codex", AuthMode: "codex_login", CodexHome: filepath.Join(home, ".codex"), Executable: path, Model: model, TimeoutSeconds: 120}}
	request := agent.TurnRequest{System: "Answer in one word.", Messages: []agent.Message{{Role: agent.RoleUser, Content: "Reply with the word ready."}}}
	var first *codexProcess
	for step := 0; step < 2; step++ {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		started := time.Now()
		turn, err := engine.Complete(ctx, request)
		cancel()
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("step %d took %s: %q", step+1, time.Since(started).Round(time.Millisecond), strings.TrimSpace(turn.Text))
		deadline := time.Now().Add(5 * time.Second)
		var warm *codexProcess
		for warm == nil && time.Now().Before(deadline) {
			sharedCodexPool.mu.Lock()
			warm = sharedCodexPool.idle[codexPoolKey(engine.Config, false)]
			sharedCodexPool.mu.Unlock()
			time.Sleep(20 * time.Millisecond)
		}
		if warm == nil {
			t.Fatalf("step %d left no warm process", step+1)
		}
		if step == 0 {
			first = warm
		} else if warm != first {
			t.Fatal("the second step started a new process instead of reusing the warm one")
		}
	}
	if proc := sharedCodexPool.take(codexPoolKey(engine.Config, false)); proc != nil {
		proc.close()
	}
}
