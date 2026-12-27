package cliagent

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/gongahkia/bag-of-noids/internal/agent"
)

func stallTimes(t *testing.T, connected, known bool) {
	quiet, recheck, check := codexQuiet, codexRecheck, codexConnected
	t.Cleanup(func() { codexQuiet, codexRecheck, codexConnected = quiet, recheck, check })
	codexQuiet, codexRecheck = 60*time.Millisecond, 15*time.Millisecond
	codexConnected = func(context.Context, int) (bool, bool) { return connected, known }
}

func TestCodexIsGivenUpOnlyWhenQuietAndDisconnected(t *testing.T) {
	for _, test := range []struct{ connected, known, stalled bool }{{false, true, true}, {true, true, false}, {false, false, false}} {
		stallTimes(t, test.connected, test.known)
		ctx, stop := watchCodex(context.Background(), &rpcWire{})
		select {
		case <-ctx.Done():
		case <-time.After(400 * time.Millisecond):
		}
		if got := errors.Is(context.Cause(ctx), errCodexStalled); got != test.stalled {
			t.Errorf("connected %t, known %t: stalled = %t", test.connected, test.known, got)
		}
		stop()
	}
}

func TestATalkingOrWaitingCodexIsLeftAlone(t *testing.T) {
	stallTimes(t, false, true)
	wire := &rpcWire{}
	ctx, stop := watchCodex(context.Background(), wire)
	defer stop()
	for range 20 {
		time.Sleep(20 * time.Millisecond)
		wire.heard.Store(time.Now().UnixNano())
	}
	wire.heard.Store(time.Now().Add(300 * time.Millisecond).UnixNano()) // it said it would wait
	time.Sleep(250 * time.Millisecond)
	if ctx.Err() != nil {
		t.Fatal("a working Codex was given up")
	}
}

func TestAStalledTurnRunsOnceMore(t *testing.T) {
	runs := 0
	turn, err := onceMoreIfStalled(func() (agent.Turn, error) {
		if runs++; runs == 1 {
			return agent.Turn{}, errCodexStalled
		}
		return agent.Turn{Text: "ready"}, nil
	})
	if err != nil || turn.Text != "ready" || runs != 2 {
		t.Fatalf("%q %v after %d", turn.Text, err, runs)
	}
	runs = 0
	if _, err = onceMoreIfStalled(func() (agent.Turn, error) { runs++; return agent.Turn{}, errCodexStalled }); !errors.Is(err, codexStalledTwice) || runs != 2 {
		t.Fatalf("%v after %d", err, runs)
	}
	runs = 0
	if _, err = onceMoreIfStalled(func() (agent.Turn, error) { runs++; return agent.Turn{}, codexLoginRejected }); !errors.Is(err, codexLoginRejected) || runs != 1 {
		t.Fatalf("%v after %d", err, runs)
	}
}

// The check runs on a process like Codex: one in a group of its own, here with the
// connection held by a process it started.
func TestAConnectionIsSeen(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("only macOS is checked")
	}
	for script, want := range map[string]bool{"/usr/bin/nc -l 127.0.0.1 0 & wait": true, "/bin/sleep 20 & wait": false} {
		cmd := exec.CommandContext(t.Context(), "/bin/sh", "-c", script)
		stop := ownProcess(cmd)
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		connected, known := false, false
		for range 20 {
			if connected, known = processConnected(t.Context(), cmd.Process.Pid); connected {
				break
			}
			time.Sleep(50 * time.Millisecond)
		}
		stop()
		_ = cmd.Wait()
		if connected != want || !known {
			t.Errorf("%s: connected %t, known %t", script, connected, known)
		}
	}
}

// Whole turns with real processes and the real check: the first Codex accepts the turn
// and goes silent with no connection, and the turn is answered by a second one.
func TestASilentCodexIsReplaced(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("only macOS is checked")
	}
	stallTimes(t, false, true)
	codexQuiet, codexRecheck = 1500*time.Millisecond, 100*time.Millisecond // time for a slow start
	answering, err := os.ReadFile("testdata/codex_rpc.sh")
	if err != nil {
		t.Fatal(err)
	}
	silent := strings.Replace(string(answering), `      printf '{"id":"%s","result":{"turn":{"id":"turn-%s"}}}\n' "$id" "$count"`, "      sleep 60", 1)
	if silent == string(answering) {
		t.Fatal("the fixture changed")
	}
	r := fixtureRequest(t, "")
	home := t.TempDir()
	login := `{"auth_mode":"chatgpt","tokens":{"access_token":"synthetic-local-access","refresh_token":"synthetic-refresh"}}`
	if err := os.WriteFile(filepath.Join(home, "auth.json"), []byte(login), 0600); err != nil {
		t.Fatal(err)
	}
	r.Config = Config{Kind: "codex", AuthMode: "codex_login", CodexHome: home, Executable: r.Config.Executable, TimeoutSeconds: 30}
	put := func(script string) {
		next := r.Config.Executable + ".next"
		if err := os.WriteFile(next, []byte(script), 0700); err != nil {
			t.Error(err)
		}
		if err := os.Rename(next, r.Config.Executable); err != nil {
			t.Error(err)
		}
	}
	for _, recovers := range []bool{false, true} { // a Codex that answered is kept for the next turn
		put(silent)
		seen := map[int]bool{}
		codexConnected = func(ctx context.Context, pid int) (bool, bool) {
			if seen[pid] = true; recovers {
				put(string(answering))
			}
			return processConnected(ctx, pid)
		}
		turn, err := (CodexModel{Config: r.Config}).Complete(t.Context(), agent.TurnRequest{Messages: []agent.Message{{Role: "user", Content: "read-only fixture"}}})
		if recovers && (err != nil || !strings.Contains(turn.Text, "Updated note.txt") || len(seen) != 1) {
			t.Errorf("not replaced: %q, %v, %d stalled", turn.Text, err, len(seen))
		}
		if !recovers && (err == nil || !strings.Contains(err.Error(), "lost its connection") || len(seen) != 2) {
			t.Errorf("gave up wrongly: %v, %d stalled", err, len(seen))
		}
	}
}
