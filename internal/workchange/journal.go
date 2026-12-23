// Package workchange retains bounded presentation evidence from owned operations.
package workchange

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/gongahkia/bag-of-noids/internal/names"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/gongahkia/bag-of-noids/internal/privatefs"
	"github.com/gongahkia/bag-of-noids/internal/workspace"
)

const (
	maxText     = 64 << 10
	maxOffice   = 256 << 10
	maxRecord   = 1 << 20
	keepRecords = 64
)

var office = map[string]bool{".xlsx": true, ".docx": true}

type Revision struct {
	FileSHA256 string `json:"file_sha256,omitempty"`
	SHA256     string `json:"sha256"`
	Data       []byte `json:"data"`
}

type Change struct {
	Line   int       `json:"start_line,omitempty"`
	Path   string    `json:"path"`
	Before *Revision `json:"before"`
	After  *Revision `json:"after"`
}

type Command struct {
	Argv      []string `json:"argv"`
	ExitCode  *int     `json:"exit_code,omitempty"`
	Output    string   `json:"output"`
	Truncated bool     `json:"truncated,omitempty"`
	TimedOut  bool     `json:"timed_out,omitempty"`
}

type record struct {
	Intent  *FileIntent `json:"file_intent,omitempty"`
	ID      string      `json:"id"`
	Run     string      `json:"run"`
	Agent   string      `json:"agent"`
	Scope   string      `json:"scope"`
	Kind    string      `json:"kind"`
	Path    string      `json:"path,omitempty"`
	State   string      `json:"state"`
	Changes []Change    `json:"changes,omitempty"`
	Omitted bool        `json:"omitted,omitempty"`
	Command *Command    `json:"command,omitempty"`
	Error   string      `json:"error,omitempty"`
}

type resource struct {
	Path   string `json:"path"`
	Before string `json:"before,omitempty"`
	After  string `json:"after,omitempty"`
}

type Recorder struct {
	root              workspace.Root
	run, agent, scope string
}

var safeID = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,128}$`)

func Open(state, conversation, run string) Recorder {
	if state == "" || conversation == "" || !safeID.MatchString(run) {
		return Recorder{}
	}
	directory := filepath.Join(state, names.Data(state), "agent-changes", digest([]byte(conversation)))
	if err := privatefs.MkdirAll(directory); err != nil {
		return Recorder{}
	}
	root, _ := workspace.Open(directory)
	return Recorder{root: root, run: run, agent: "Bag of Noids", scope: "Staged output"}
}

func (r Recorder) Actor(agent, scope string) Recorder {
	r.agent, r.scope = agent, scope
	return r
}

type Operation struct {
	mu     sync.Mutex
	owner  Recorder
	record record
	last   time.Time
}

func (r Recorder) Enabled() bool { return r.root.Path() != "" }

func (r Recorder) Start(kind, path string, argv []string) *Operation {
	if !r.Enabled() {
		return nil
	}
	id := fmt.Sprintf("%020d-%s", time.Now().UnixNano(), digest([]byte(r.run + "\x00" + r.agent + "\x00" + stringNonce()))[:16])
	entry := record{ID: id, Run: r.run, Agent: r.agent, Scope: r.scope, Kind: kind, Path: path, State: "proposed"}
	if len(argv) > 0 {
		// argv can contain credentials; the review and tool reply already have the exact argument vector.
		entry.Command = &Command{Argv: []string{filepath.Base(argv[0])}}
	}
	op := &Operation{owner: r, record: entry}
	op.save()
	r.prune()
	return op
}

func (op *Operation) Executing() {
	if op == nil {
		return
	}
	op.mu.Lock()
	defer op.mu.Unlock()
	op.record.State = "executing"
	op.save()
}

func (op *Operation) Output(output string, truncated bool) {
	if op == nil || !op.mu.TryLock() {
		return
	}
	defer op.mu.Unlock()
	if op.record.State != "executing" || op.record.Command == nil || time.Since(op.last) < 150*time.Millisecond {
		return
	}
	op.last = time.Now()
	op.record.Command.Output, op.record.Command.Truncated = output, truncated
	op.save()
}

func (op *Operation) Finish(ctx context.Context, changes []Change, command *Command, omitted bool, err error) {
	if op == nil {
		return
	}
	op.mu.Lock()
	defer op.mu.Unlock()
	if command != nil {
		if op.record.Command != nil {
			command.Argv = op.record.Command.Argv
		}
		op.record.Command = command
	}
	op.record.State = "committed"
	switch {
	case errors.Is(ctx.Err(), context.Canceled) || errors.Is(err, context.Canceled):
		op.record.State = "cancelled"
	case err != nil || errors.Is(ctx.Err(), context.DeadlineExceeded) || command != nil && (command.TimedOut || command.ExitCode != nil && *command.ExitCode != 0):
		op.record.State = "failed"
	}
	if err == nil && op.record.State != "committed" {
		err = ctx.Err()
	}
	if err != nil {
		message := err.Error()
		op.record.Error = strings.ToValidUTF8(message[:min(len(message), 2048)], "�")
	}
	if op.record.State == "committed" {
		op.record.Changes, op.record.Omitted = changes, omitted
	}
	op.save()
}

func (op *Operation) save() error {
	data, err := json.Marshal(op.record)
	if err != nil {
		return err
	}
	if len(data) > maxRecord && len(op.record.Changes) > 0 {
		op.record.Changes, op.record.Omitted = nil, true
		data, err = json.Marshal(op.record)
	}
	if err == nil {
		// Presentation is best effort. An unavailable journal must never retry a mutation.
		if err := op.owner.root.WriteRegularFileAtomic(op.record.ID+".json", data, maxRecord); err != nil {
			return err
		}
		metadata := op.record
		metadata.Changes = nil
		if metadata.Command != nil {
			value := *metadata.Command
			value.Output = ""
			metadata.Command = &value
		}
		resources := make([]resource, 0, len(op.record.Changes))
		for _, change := range op.record.Changes {
			item := resource{Path: change.Path}
			if change.Before != nil {
				item.Before = change.Before.fileHash()
			}
			if change.After != nil {
				item.After = change.After.fileHash()
			}
			resources = append(resources, item)
		}
		index, err := json.Marshal(struct {
			record
			Resources []resource `json:"resources,omitempty"`
		}{metadata, resources})
		if err == nil {
			_ = op.owner.root.WriteRegularFileAtomic(op.record.ID+".index.json", index, maxRecord)
		}
	}
	return err
}

var recordName = regexp.MustCompile(`^[0-9]{20}-[a-f0-9]{16}\.json$`)

func (r Recorder) prune() {
	entries, err := os.ReadDir(r.root.Path())
	if err != nil {
		return
	}
	var names []string
	for _, e := range entries {
		if e.Type().IsRegular() && recordName.MatchString(e.Name()) {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	for _, name := range names[:max(0, len(names)-keepRecords)] {
		_ = os.Remove(filepath.Join(r.root.Path(), name))
		_ = os.Remove(filepath.Join(r.root.Path(), strings.TrimSuffix(name, ".json")+".index.json"))
	}
}

func digest(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }

func Limit(path string) int64 {
	// Skip common private metadata even if a command incidentally changed it.
	ext := strings.ToLower(filepath.Ext(path))
	for _, part := range strings.Split(filepath.ToSlash(path), "/") {
		part = strings.ToLower(part)
		if part == ".git" || part == ".ssh" || part == ".aws" || strings.HasPrefix(part, ".env") || strings.Contains(part, "credential") || strings.Contains(part, "password") || part == ".npmrc" {
			return 0
		}
	}
	switch ext {
	case ".pem", ".key", ".p12", ".pfx", ".crt", ".cer", ".sqlite", ".sqlite3", ".db":
		return 0
	}
	if office[ext] {
		return maxOffice
	}
	return maxText
}

func Verified(path string, before, after []byte) (Change, bool) {
	limit := Limit(path)
	if limit == 0 || len(path) > 4096 || bytes.Equal(before, after) && (before == nil) == (after == nil) {
		return Change{}, false
	}
	convert := func(data []byte) (*Revision, bool) {
		if data == nil {
			return nil, true
		}
		if int64(len(data)) > limit || !office[strings.ToLower(filepath.Ext(path))] && (!utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0) {
			return nil, false
		}
		return &Revision{SHA256: digest(data), Data: data}, true
	}
	a, okA := convert(before)
	b, okB := convert(after)
	return Change{Path: path, Before: a, After: b}, okA && okB
}

func stringNonce() string {
	var data [8]byte
	_, _ = rand.Read(data[:])
	return hex.EncodeToString(data[:])
}
