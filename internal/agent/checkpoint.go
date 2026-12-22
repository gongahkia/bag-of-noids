package agent

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/gongahkia/hot-cross-buns/internal/filelock"
	"github.com/gongahkia/hot-cross-buns/internal/privatefs"
	"github.com/gongahkia/hot-cross-buns/internal/workspace"
)

var ErrCheckpoint = errors.New("checkpoint cannot be resumed safely")
var ErrPaused = errors.New("agent paused at a durable turn boundary")

// ErrSuspended is the cancellation cause when the process is closing rather
// than the person stopping the task: its checkpoint stays open for a resume.
var ErrSuspended = errors.New("the app closed while this task was running")

const checkpointLimit = 16 * 1024 * 1024

// CheckpointConfig is host-only. Scope must cover resource identities, account
// pins, permissions, policy revisions and execution workspace. Resume is always
// explicit and requires the host to revalidate current authority and resources.
type CheckpointConfig struct {
	Directory string
	ID        string
	Scope     string
	Resume    bool
	// ResumeInterrupted also accepts a checkpoint cut off inside a model
	// request or a tool call. A cut-off call is never run again: the model is
	// told that it has no result and decides what to do.
	ResumeInterrupted bool
	// Capture returns the host state for this save, or nil when the run cannot
	// be resumed from it. The pending call is nil outside a tool call.
	Capture    func(pending *ToolCall) json.RawMessage
	Revalidate func(context.Context, RunCheckpoint) error
	// Repeatable reports a call that can be made again without a second effect.
	Repeatable     func(ToolCall) bool
	Sanitize       func([]Message) []Message
	ActiveDeadline func() time.Time // Optional host budget, capped by the caller's deadline.
}
type RunCheckpoint struct {
	HostState       json.RawMessage   `json:"host_state,omitempty"`
	Version         int               `json:"version"`
	Binding         string            `json:"binding"`
	State           string            `json:"state"`
	NextStep        int               `json:"next_step"`
	Messages        []Message         `json:"messages"`
	Archived        []Message         `json:"archived,omitempty"`
	Summary         string            `json:"summary,omitempty"`
	ActiveTools     []ToolDefinition  `json:"active_tools"`
	FallbackApplied bool              `json:"fallback_applied"`
	PendingCall     *ToolCall         `json:"pending_call,omitempty"`
	Budget          *CheckpointBudget `json:"budget,omitempty"`
	Deadline        time.Time         `json:"deadline,omitempty"`
	MediaOmitted    bool              `json:"media_omitted,omitempty"`
}
type CheckpointBudget struct {
	Limits Limits `json:"limits"`
	Usage  Usage  `json:"usage"`
}
type checkpointSession struct {
	config  CheckpointConfig
	root    workspace.Root
	lock    *os.File
	path    string
	binding string
}

func openCheckpoint(config CheckpointConfig, binding string) (*checkpointSession, error) {
	if config.Directory == "" || config.ID == "" || config.Scope == "" {
		return nil, fmt.Errorf("%w: missing host scope", ErrCheckpoint)
	}
	if err := privatefs.MkdirAll(config.Directory); err != nil {
		return nil, err
	}
	info, err := os.Lstat(config.Directory)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return nil, ErrCheckpoint
	}
	root, err := workspace.Open(config.Directory)
	if err != nil {
		return nil, err
	}
	osRoot, err := os.OpenRoot(root.Path())
	if err != nil {
		return nil, err
	}
	defer osRoot.Close()
	name := checkpointHash([]byte(config.ID))
	lock, err := filelock.OpenRootFile(osRoot, name+".lock", os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err := filelock.Lock(lock, filelock.Exclusive|filelock.Nonblocking); err != nil {
		lock.Close()
		return nil, fmt.Errorf("%w: checkpoint already owned", ErrCheckpoint)
	}
	session := &checkpointSession{config: config, root: root, lock: lock, path: name + ".json", binding: binding}
	if !config.Resume {
		if _, err := osRoot.Lstat(session.path); !errors.Is(err, os.ErrNotExist) {
			session.close()
			return nil, fmt.Errorf("%w: checkpoint already exists", ErrCheckpoint)
		}
	}
	return session, nil
}
func (s *checkpointSession) close() { _ = filelock.Unlock(s.lock); _ = s.lock.Close() }
func checkpointHash(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
func checkpointBinding(options RunOptions, definitions []ToolDefinition, model Model, steps int) string {
	ids := []string{}
	for _, rule := range options.Policies {
		ids = append(ids, rule.ID)
	}
	raw, _ := json.Marshal(struct {
		Task, System, Scope string
		Tools               []ToolDefinition
		Model               ContextPolicy
		MaxSteps            int
		InitialTools        []string
		MaxParallelReads    int
		Rules               []string
	}{options.Task, options.System, options.Checkpoint.Scope, definitions, ContextFor(model), steps, options.InitialTools, options.MaxParallelReads, ids})
	return checkpointHash(raw)
}
func (s *checkpointSession) save(ctx context.Context, snapshot RunCheckpoint) error {
	snapshot.Version = 1
	snapshot.Binding = s.binding
	if s.config.Capture != nil && (snapshot.State == "ready" || snapshot.State == "model_pending" || snapshot.State == "tool_pending") {
		snapshot.HostState = s.config.Capture(snapshot.PendingCall)
	}
	snapshot.Messages = cloneMessages(snapshot.Messages)
	snapshot.Archived = cloneMessages(snapshot.Archived)
	// Visual bytes and opaque visual continuations are ephemeral. Text-only
	// checkpoints remain resumable; media workflows require fresh observation.
	for _, messages := range [][]Message{snapshot.Messages, snapshot.Archived} {
		for i := range messages {
			visual := len(messages[i].Images) > 0 || len(messages[i].Attachments) > 0 || messages[i].IsObservation
			for _, call := range messages[i].ToolCalls {
				visual = visual || call.Kind == ToolCallComputer
			}
			if visual {
				snapshot.MediaOmitted = true
				messages[i].Images = nil
				messages[i].Attachments = nil
				messages[i].ProviderData = nil
			}
		}
	}
	if s.config.Sanitize != nil {
		snapshot.Messages = s.config.Sanitize(snapshot.Messages)
		snapshot.Archived = s.config.Sanitize(snapshot.Archived)
	}
	if deadline, ok := s.deadline(ctx); ok {
		snapshot.Deadline = deadline
	}
	raw, err := json.Marshal(snapshot)
	if err != nil {
		return err
	}
	envelope, err := json.Marshal(struct {
		Checksum string          `json:"checksum"`
		Payload  json.RawMessage `json:"payload"`
	}{checkpointHash(raw), raw})
	if err != nil {
		return err
	}
	return s.root.WriteRegularFileAtomic(s.path, envelope, checkpointLimit)
}

// ReadCheckpointCandidate checks a retained checkpoint for explicit host
// review. The runner repeats validation under the checkpoint lock.
func ReadCheckpointCandidate(directory, id string, interrupted bool) (RunCheckpoint, error) {
	root, err := workspace.Open(directory)
	if err != nil {
		return RunCheckpoint{}, err
	}
	return readCheckpoint(root, checkpointHash([]byte(id))+".json", interrupted)
}

func readCheckpoint(root workspace.Root, path string, interrupted bool) (RunCheckpoint, error) {
	var envelope struct {
		Checksum string          `json:"checksum"`
		Payload  json.RawMessage `json:"payload"`
	}
	raw, err := root.ReadRegularFile(path, checkpointLimit)
	if err != nil {
		return RunCheckpoint{}, err
	}
	if json.Unmarshal(raw, &envelope) != nil || checkpointHash(envelope.Payload) != envelope.Checksum {
		return RunCheckpoint{}, ErrCheckpoint
	}
	var snapshot RunCheckpoint
	if json.Unmarshal(envelope.Payload, &snapshot) != nil || snapshot.Version != 1 || snapshot.NextStep < 1 ||
		snapshot.MediaOmitted || !snapshot.Deadline.IsZero() && time.Now().After(snapshot.Deadline) {
		return RunCheckpoint{}, ErrCheckpoint
	}
	if snapshot.State == "tool_pending" {
		if !interrupted || snapshot.PendingCall == nil || !slices.ContainsFunc(unansweredCalls(snapshot.Messages), func(call ToolCall) bool { return call.ID == snapshot.PendingCall.ID }) {
			return RunCheckpoint{}, ErrCheckpoint
		}
		return snapshot, nil
	}
	if snapshot.PendingCall != nil {
		return RunCheckpoint{}, ErrCheckpoint
	}
	if snapshot.State == "ready" {
		return snapshot, nil
	}
	if !interrupted || snapshot.State != "model_pending" || snapshot.Budget == nil ||
		snapshot.Budget.Limits.Tokens != 0 || snapshot.Budget.Usage.ModelRequests >= snapshot.Budget.Limits.ModelRequests-1 {
		return RunCheckpoint{}, ErrCheckpoint
	}
	// The abandoned inference may have reached the provider. Reserve its
	// request conservatively and leave its token cost unknown.
	snapshot.Budget.Usage.ModelRequests++
	snapshot.Budget.Usage.UnknownRequests++
	return snapshot, nil
}

func (s *checkpointSession) load(ctx context.Context, maxSteps int) (RunCheckpoint, error) {
	snapshot, err := readCheckpoint(s.root, s.path, s.config.ResumeInterrupted)
	if err != nil {
		return RunCheckpoint{}, fmt.Errorf("%w: saved turn is unavailable", ErrCheckpoint)
	}
	// A cut-off tool call belongs to a turn that has been spent.
	next := snapshot.NextStep
	if snapshot.State == "tool_pending" {
		next++
	}
	if snapshot.Binding != s.binding || next > maxSteps {
		return RunCheckpoint{}, fmt.Errorf("%w: the original context policy, instructions or tool surface changed", ErrCheckpoint)
	}
	if !snapshot.Deadline.IsZero() {
		deadline, ok := s.deadline(ctx)
		if !ok || deadline.After(snapshot.Deadline) {
			return RunCheckpoint{}, fmt.Errorf("%w: original deadline exceeded or widened", ErrCheckpoint)
		}
	}
	if s.config.Revalidate == nil {
		return RunCheckpoint{}, fmt.Errorf("%w: host revalidation required", ErrCheckpoint)
	}
	if err := s.config.Revalidate(ctx, snapshot); err != nil {
		return RunCheckpoint{}, fmt.Errorf("%w: scope revalidation failed: %v", ErrCheckpoint, err)
	}
	if err := ctx.Err(); err != nil {
		return RunCheckpoint{}, err
	}
	if snapshot.State == "tool_pending" {
		s.settle(&snapshot)
	}
	return snapshot, nil
}

// unansweredCalls returns the calls of the last model turn without a result.
func unansweredCalls(messages []Message) []ToolCall {
	answered := map[string]bool{}
	for i := len(messages) - 1; i >= 0; i-- {
		switch {
		case messages[i].Role == RoleTool:
			answered[messages[i].ToolCallID] = true
		case messages[i].Role == RoleAgent:
			var open []ToolCall
			for _, call := range messages[i].ToolCalls {
				if !answered[call.ID] {
					open = append(open, call)
				}
			}
			return open
		default:
			return nil
		}
	}
	return nil
}

// settle answers every call the interruption left open, so the next turn
// starts from a complete transcript. Nothing runs here.
func (s *checkpointSession) settle(snapshot *RunCheckpoint) {
	for _, call := range unansweredCalls(snapshot.Messages) {
		reason := "interrupted: the app restarted before this call ran, so it did nothing. Call it again if you still need it."
		if s.config.Repeatable != nil && s.config.Repeatable(call) {
			reason = "interrupted: the app restarted before this call returned. It is safe to call again."
		} else if call.ID == snapshot.PendingCall.ID {
			reason = "interrupted: the app restarted while this call was running, so it may or may not have taken effect. Check the current state before you try it again, and tell the person if you cannot check."
		}
		snapshot.Messages = append(snapshot.Messages, Message{Role: RoleTool, Content: encodeToolFailure(errors.New(reason)), ToolCallID: call.ID, ToolName: call.Name})
	}
	snapshot.State, snapshot.PendingCall = "ready", nil
	snapshot.NextStep++
}

func (s *checkpointSession) deadline(ctx context.Context) (time.Time, bool) {
	deadline, ok := ctx.Deadline()
	if s.config.ActiveDeadline != nil {
		active := s.config.ActiveDeadline()
		if !active.IsZero() && (!ok || active.Before(deadline)) {
			return active, true
		}
	}
	return deadline, ok
}

// CheckpointPath is useful for private diagnostics, never a resume capability.
func CheckpointPath(directory, id string) string {
	return filepath.Join(directory, checkpointHash([]byte(id))+".json")
}

func checkpointBudget(model Model) *CheckpointBudget {
	if m, ok := model.(*budgetModel); ok {
		return &CheckpointBudget{Limits: m.budget.CurrentLimits(), Usage: m.budget.Usage()}
	}
	return nil
}
func restoreCheckpointBudget(model Model, snapshot *CheckpointBudget) error {
	current := checkpointBudget(model)
	if (current == nil) != (snapshot == nil) {
		return ErrCheckpoint
	}
	if current == nil {
		return nil
	}
	m := model.(*budgetModel)
	b := m.budget
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.Parent != nil || b.Limits != snapshot.Limits {
		return fmt.Errorf("%w: shared or changed budget", ErrCheckpoint)
	}
	if b.usage.ModelRequests != 0 {
		raw, _ := json.Marshal(b.usage)
		saved, _ := json.Marshal(snapshot.Usage)
		if string(raw) != string(saved) {
			return ErrCheckpoint
		}
		return nil
	}
	if snapshot.Usage.ModelRequests < 0 || snapshot.Usage.UnknownRequests < 0 || snapshot.Usage.InputTokens < 0 || snapshot.Usage.OutputTokens < 0 {
		return ErrCheckpoint
	}
	b.usage = snapshot.Usage
	return nil
}
