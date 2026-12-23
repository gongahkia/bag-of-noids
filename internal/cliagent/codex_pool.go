package cliagent

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"
)

// codexIdle is how long a finished App Server stays warm for the next model
// step. Steps of one task follow each other within seconds; an idle process
// is closed soon after so it does not hold memory between tasks.
var codexIdle = 90 * time.Second

// codexMaxAge bounds how long one process serves steps, so a login change or
// Codex update reaches Noids without a restart.
var codexMaxAge = 15 * time.Minute

// codexProcess is one running App Server. Each Noids step still starts its own
// ephemeral thread with the full history, so reuse changes only the process
// start and handshake, not what the model sees.
type codexProcess struct {
	key     string
	wire    *rpcWire
	close   func()
	started time.Time
	timer   *time.Timer
	// threads holds every thread this process ran. Late requests from them
	// are ignored rather than treated as unexpected.
	threads map[string]bool
	// stale lists turns that ended at a Noids tool call; Codex still waits
	// for a result that never comes, so they are interrupted before reuse.
	stale []codexTurnRef
}

type codexTurnRef struct{ thread, turn string }

type codexPool struct {
	mu   sync.Mutex
	idle map[string]*codexProcess
}

var sharedCodexPool = &codexPool{idle: map[string]*codexProcess{}}

func codexPoolKey(cfg Config, codeMode bool) string {
	encoded, _ := json.Marshal(cfg)
	return fmt.Sprintf("%s|%p|%t", encoded, cfg.LiveFiles, codeMode)
}

// take returns an idle process for key, or nil. A process is handed to one
// step at a time.
func (p *codexPool) take(key string) *codexProcess {
	p.mu.Lock()
	defer p.mu.Unlock()
	proc := p.idle[key]
	if proc == nil {
		return nil
	}
	delete(p.idle, key)
	proc.timer.Stop()
	if proc.wire.err() != nil || time.Since(proc.started) > codexMaxAge {
		go proc.close()
		return nil
	}
	return proc
}

// put keeps a healthy process warm. A slot already taken closes the newcomer,
// so at most one idle process exists per configuration.
func (p *codexPool) put(proc *codexProcess) {
	if proc.wire.err() != nil || time.Since(proc.started) > codexMaxAge {
		proc.close()
		return
	}
	p.mu.Lock()
	if p.idle[proc.key] != nil {
		p.mu.Unlock()
		proc.close()
		return
	}
	p.idle[proc.key] = proc
	proc.timer = time.AfterFunc(codexIdle, func() {
		p.mu.Lock()
		if p.idle[proc.key] != proc {
			p.mu.Unlock()
			return
		}
		delete(p.idle, proc.key)
		p.mu.Unlock()
		proc.close()
	})
	p.mu.Unlock()
}

// release ends abandoned turns and discards events they left in the queue,
// so the next step starts from a quiet process. Interrupting is best effort:
// a process that does not answer promptly is closed instead of reused.
func (proc *codexProcess) release(ctx context.Context) bool {
	for _, ref := range proc.stale {
		call, cancel := context.WithTimeout(ctx, 2*time.Second)
		_, err := proc.wire.Call(call, "turn/interrupt", map[string]any{"threadId": ref.thread, "turnId": ref.turn})
		cancel()
		if err != nil && proc.wire.err() != nil {
			return false
		}
	}
	proc.stale = nil
	proc.drain()
	return proc.wire.err() == nil
}

func (proc *codexProcess) drain() {
	for {
		select {
		case _, ok := <-proc.wire.events:
			if !ok {
				return
			}
		default:
			return
		}
	}
}
