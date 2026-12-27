package cliagent

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"time"

	"github.com/gongahkia/bag-of-noids/internal/agent"
)

// A Codex App Server once sat for minutes on a turn it had no connection for, and
// said nothing. Silence alone proves nothing: writing one long file is quiet for
// minutes too, but holds its connection the whole time. So a turn is given up only
// when Codex is quiet and connected to nothing, at two checks in a row.
var (
	codexQuiet     = 45 * time.Second
	codexRecheck   = 10 * time.Second
	codexConnected = processConnected
)

var errCodexStalled = errors.New("Codex stopped answering without a connection")

const codexStalledTwice codexTurnError = "Codex lost its connection and did not get it back. Check your internet connection, then try again"

// watchCodex cancels the returned context with errCodexStalled as its cause.
func watchCodex(ctx context.Context, wire *rpcWire) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancelCause(ctx)
	wire.heard.Store(time.Now().UnixNano())
	go func() {
		wait, suspect := codexQuiet, int64(0)
		for {
			timer := time.NewTimer(wait)
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
			}
			heard := wire.heard.Load()
			if quiet := time.Since(time.Unix(0, heard)); quiet < codexQuiet {
				wait, suspect = max(codexQuiet-quiet, time.Millisecond), 0 // a wait Codex announced is in the future
				continue
			}
			wait = codexRecheck
			connected, known := codexConnected(ctx, wire.pid)
			if ctx.Err() != nil {
				return
			}
			logCodex("quiet for %s, connected=%t known=%t", time.Since(time.Unix(0, heard)).Round(time.Second), connected, known)
			if connected || !known {
				suspect = 0
				continue
			}
			if suspect == heard {
				cancel(errCodexStalled)
				return
			}
			suspect = heard
		}
	}()
	return ctx, func() { cancel(nil) }
}

// logCodex adds a line to the app's chat log, which Save diagnostics includes. It says
// how a turn went, never what was in it. Backend (app-host/src/backend.mjs) keeps lines
// that start with "log: " out of the error it shows when a chat stops.
func logCodex(format string, values ...any) {
	if os.Getenv("BAG_OF_NOIDS_UI_BACKEND") == "1" {
		fmt.Fprintf(os.Stderr, "log: codex "+format+"\n", values...)
	}
}

// onceMoreIfStalled runs a turn again on a new process. Nothing has happened yet that
// could happen twice: Noids runs a turn's tool calls only after it returns them.
func onceMoreIfStalled(run func() (agent.Turn, error)) (agent.Turn, error) {
	turn, err := run()
	if errors.Is(err, errCodexStalled) {
		logCodex("stopped a disconnected Codex, starting another")
		turn, err = run()
	}
	if errors.Is(err, errCodexStalled) {
		err = codexStalledTwice
	}
	return turn, err
}

// processConnected says whether a process, or any it started (ownProcess gives each
// Codex a group of its own), has a network connection. Only macOS is
// checked: elsewhere the answer is "not known", and a turn keeps its usual limit.
func processConnected(ctx context.Context, pid int) (connected, known bool) {
	if runtime.GOOS != "darwin" || pid == 0 {
		return false, false
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/usr/sbin/lsof", "-nP", "-a", "-g", strconv.Itoa(pid), "-i", "-Fn")
	var problem bytes.Buffer
	cmd.Stderr = &problem
	out, err := cmd.Output()
	if len(bytes.TrimSpace(out)) > 0 {
		return true, true
	}
	var exited *exec.ExitError // it leaves with 1 when it finds nothing
	return false, errors.As(err, &exited) && exited.ExitCode() == 1 && ctx.Err() == nil && len(bytes.TrimSpace(problem.Bytes())) == 0
}
