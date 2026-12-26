package cliagent

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sync/atomic"
	"testing"
	"time"
)

func poolProcess(key string, closed *atomic.Int32) *codexProcess {
	return &codexProcess{key: key, wire: &rpcWire{events: make(chan json.RawMessage, 4)}, started: time.Now(), threads: map[string]bool{}, close: func() { closed.Add(1) }}
}

func TestCodexPoolReusesOneIdleProcessPerConfiguration(t *testing.T) {
	pool := &codexPool{idle: map[string]*codexProcess{}}
	var closed atomic.Int32
	first, second := poolProcess("a", &closed), poolProcess("a", &closed)
	pool.put(first)
	pool.put(second)
	if closed.Load() != 1 {
		t.Fatalf("a second idle process for one configuration should close, closed=%d", closed.Load())
	}
	if got := pool.take("a"); got != first {
		t.Fatalf("take returned %p, want the warm process %p", got, first)
	}
	if pool.take("a") != nil || pool.take("b") != nil {
		t.Fatal("a process is handed to one step at a time and never to another configuration")
	}
}

func TestCodexPoolClosesIdleOldAndFailedProcesses(t *testing.T) {
	defer func(idle, age time.Duration) { codexIdle, codexMaxAge = idle, age }(codexIdle, codexMaxAge)
	codexIdle = 20 * time.Millisecond
	pool := &codexPool{idle: map[string]*codexProcess{}}
	var closed atomic.Int32
	pool.put(poolProcess("idle", &closed))
	deadline := time.Now().Add(2 * time.Second)
	for closed.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if closed.Load() != 1 || pool.take("idle") != nil {
		t.Fatalf("an idle process should close after the idle period, closed=%d", closed.Load())
	}
	codexIdle = time.Minute
	old := poolProcess("old", &closed)
	old.started = time.Now().Add(-codexMaxAge - time.Second)
	pool.put(old)
	failed := poolProcess("failed", &closed)
	failed.wire.failure = errors.New("exited")
	pool.put(failed)
	if closed.Load() != 3 || pool.take("old") != nil || pool.take("failed") != nil {
		t.Fatalf("old and failed processes should close instead of staying warm, closed=%d", closed.Load())
	}
}

func TestCodexPoolKeySeparatesSandboxAndToolMode(t *testing.T) {
	cfg := Config{Kind: "codex", Executable: "/bin/codex", TimeoutSeconds: 60}
	other := cfg
	other.ReadOnlyRoots = []string{"/data"}
	if codexPoolKey(cfg, false) == codexPoolKey(cfg, true) || codexPoolKey(cfg, false) == codexPoolKey(other, false) {
		t.Fatal("processes with different tool modes or sandbox roots must not be shared")
	}
}

func TestCodexReusedProcessIgnoresOnlyItsEarlierThreads(t *testing.T) {
	defer func(previous time.Duration) { codexCallSettle = previous }(codexCallSettle)
	codexCallSettle = 20 * time.Millisecond
	late := `{"id":7,"method":"item/tool/call","params":{"threadId":"earlier","turnId":"old","callId":"x","tool":"read_file","arguments":{}}}`
	done := `{"method":"turn/completed","params":{"threadId":"own","turn":{"id":"turn","status":"completed"}}}`
	turn, err := readCodexModelTurnAfter(context.Background(), codexEvents(t, late, done), "own", "turn", map[string]bool{"read_file": true}, map[string]bool{"earlier": true})
	if err != nil || len(turn.ToolCalls) != 0 {
		t.Fatalf("a late call from this process's earlier thread should be ignored: turn=%+v err=%v", turn, err)
	}
	if _, err := readCodexModelTurnAfter(context.Background(), codexEvents(t, late, done), "own", "turn", map[string]bool{"read_file": true}, nil); err == nil {
		t.Fatal("a call from an unknown thread must still stop the turn")
	}
}

// Codex repeats each message it is handed as an event, before it answers.
func TestCodexTurnSurvivesALongChat(t *testing.T) {
	fromCodex, codexOut := io.Pipe()
	codexIn, toCodex := io.Pipe()
	go func() {
		lines := bufio.NewScanner(codexIn)
		lines.Buffer(nil, 1024*1024)
		for lines.Scan() {
			var request struct {
				ID, Method string
				Params     struct{ Items []json.RawMessage }
			}
			if json.Unmarshal(lines.Bytes(), &request) != nil {
				return
			}
			for i := range request.Params.Items {
				fmt.Fprintf(codexOut, `{"method":"rawResponseItem/completed","params":{"threadId":"own","n":%d}}`+"\n", i)
			}
			after := ""
			if request.Method == "turn/start" {
				fmt.Fprintln(codexOut, `{"method":"item/completed","params":{"threadId":"own","turnId":"turn","item":{"type":"agentMessage","text":"early"}}}`)
				after = `{"method":"turn/completed","params":{"threadId":"own","turn":{"id":"turn","status":"completed"}}}`
			}
			fmt.Fprintf(codexOut, `{"id":%q,"result":{"thread":{"id":"own"},"turn":{"id":"turn"}}}`+"\n", request.ID)
			if after != "" {
				fmt.Fprintln(codexOut, after)
			}
		}
	}()
	wire := newProtocolWireLimit(fromCodex, toCodex, false, false, 1024*1024)
	defer wire.Close()
	history := make([]map[string]any, 400)
	for i := range history {
		history[i] = codexHistoryMessage("user", "input_text", "hello")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	turn, _, err := (CodexModel{}).turn(ctx, wire, false, nil, "system", []any{map[string]any{"type": "text", "text": "input"}}, history, nil, nil)
	if err != nil || turn.Text != "early" {
		t.Fatalf("turn=%+v err=%v", turn, err)
	}
}
