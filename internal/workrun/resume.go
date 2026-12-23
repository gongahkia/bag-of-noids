package workrun

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/gongahkia/bag-of-noids/internal/names"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/gongahkia/bag-of-noids/internal/action"
	"github.com/gongahkia/bag-of-noids/internal/actionlog"
	"github.com/gongahkia/bag-of-noids/internal/agent"
	"github.com/gongahkia/bag-of-noids/internal/artifact"
	"github.com/gongahkia/bag-of-noids/internal/connector"
	"github.com/gongahkia/bag-of-noids/internal/fileaccess"
	"github.com/gongahkia/bag-of-noids/internal/privatefs"
	"github.com/gongahkia/bag-of-noids/internal/projectcapture"
	"github.com/gongahkia/bag-of-noids/internal/snapshot"
	"github.com/gongahkia/bag-of-noids/internal/telemetry"
	"github.com/gongahkia/bag-of-noids/internal/workactivity"
	"github.com/gongahkia/bag-of-noids/internal/workhistory"
	"github.com/gongahkia/bag-of-noids/internal/workspace"
)

// SavedWork is the host's binding from one admitted request to its Work run.
type SavedWork struct {
	RequestedAt                                                     time.Time
	SourceRefreshRequired                                           bool
	FilePolicyRevision                                              uint64
	Run, Conversation, Request, Source, Snapshot, Parent, Workspace string
	Scope, Objective, Policy, DecisionOrigin, DecisionReason        string
	Mode                                                            action.Mode
	WorkerProvider                                                  string
	Contract                                                        artifact.Contract
	Project                                                         *projectcapture.Bundle
	// ResumePolicy is Policy without the remembered facts, notes, goal text and
	// exact browser or computer grant, which may change in between.
	ResumePolicy string `json:",omitempty"`
}

func resumePolicyDigest(request Request) (string, error) { return PolicyDigest(withoutRecall(request)) }

func withoutRecall(request Request) Request {
	request.MemoryContext, request.NoteContext, request.GoalContext, request.GoalPlanContext = "", "", "", ""
	// Sharing ends with the app, so the person may grant the same kind of
	// access anew. The new grant is checked on its own before the task runs.
	if request.BrowserSession != "" {
		request.BrowserSession, request.BrowserPolicy = "shared", ""
	}
	if request.DesktopSession != "" {
		request.DesktopSession, request.DesktopPolicy = "shared", ""
	}
	return request
}

func checkpointDirectory(state string) string {
	return filepath.Join(state, names.Data(state), "checkpoints")
}
func resumeFilename(request string) string { return "work-" + request + ".json" }
func validRequestIdentity(id string) bool {
	value, err := hex.DecodeString(id)
	return err == nil && len(value) == 16 && strings.ToLower(id) == id
}

// SameSource reports whether a chat's folder is the one a checkpoint saved.
// Checkpoints store the symlink-resolved path from the source snapshot, while
// an older chat may store the path as given (macOS /var is /private/var), so
// a resolvable path that matches after resolution is the same folder. A path
// that cannot be resolved never matches by resolution; identical paths,
// including two empty ones, match as before.
func SameSource(chat, saved string) bool {
	if chat == saved {
		return true
	}
	if chat == "" || saved == "" {
		return false
	}
	resolved, err := filepath.EvalSymlinks(chat)
	return err == nil && resolved == saved
}

// samePath reports whether two existing paths name the same directory once
// symlinks are resolved: the state folder may be reached through /var while
// an opened Work reports /private/var.
func samePath(a, b string) bool {
	if a == b {
		return a != ""
	}
	ra, errA := filepath.EvalSymlinks(a)
	rb, errB := filepath.EvalSymlinks(b)
	return errA == nil && errB == nil && ra == rb
}

func ReadSavedWork(state, conversation, request string) (SavedWork, agent.RunCheckpoint, error) {
	var saved SavedWork
	if state == "" || conversation == "" || !validRequestIdentity(request) {
		return saved, agent.RunCheckpoint{}, agent.ErrCheckpoint
	}
	dir := checkpointDirectory(state)
	if privatefs.Check(dir) != nil {
		return saved, agent.RunCheckpoint{}, agent.ErrCheckpoint
	}
	root, err := workspace.Open(dir)
	if err != nil {
		return saved, agent.RunCheckpoint{}, agent.ErrCheckpoint
	}
	raw, err := root.ReadRegularFile(resumeFilename(request), 256<<10)
	if err != nil || json.Unmarshal(raw, &saved) != nil || saved.Request != request || saved.Conversation != conversation ||
		!validInteractionRunID(saved.Run) || saved.Scope == "" {
		return SavedWork{}, agent.RunCheckpoint{}, agent.ErrCheckpoint
	}
	checkpoint, err := agent.ReadCheckpointCandidate(dir, saved.Run, true)
	if err != nil || len(checkpoint.HostState) == 0 || checkpoint.Deadline.IsZero() {
		return SavedWork{}, agent.RunCheckpoint{}, agent.ErrCheckpoint
	}
	// File permissions granted during the task moved its revision on.
	var host struct{ FilePolicy *uint64 }
	if json.Unmarshal(checkpoint.HostState, &host) == nil && host.FilePolicy != nil {
		saved.FilePolicyRevision = *host.FilePolicy
	}
	return saved, checkpoint, nil
}

func resumeEligible(request Request, team bool) bool {
	return request.ForegroundApp && validRequestIdentity(request.UserRequestID) && request.ResumeScope != "" &&
		(request.Mode == action.Inspect || request.Mode == action.Draft || request.Mode == action.Act) &&
		!team && request.Budget.Parent == nil && request.TaskPlan == nil && !request.RequireCode && request.ScheduledJobID == "" &&
		request.ReplyToUpdateID == ""
}

func saveWorkBoundary(request Request, work workspace.Work, source snapshot.Manifest, policy, resumePolicy string, sourceRefreshRequired bool) error {
	dir := checkpointDirectory(request.StateDir)
	if err := privatefs.MkdirAll(dir); err != nil {
		return err
	}
	if err := privatefs.Check(dir); err != nil {
		return err
	}
	root, err := workspace.Open(dir)
	if err != nil {
		return err
	}
	value := SavedWork{ResumePolicy: resumePolicy, Run: request.RunID, Conversation: request.ConversationID, Request: request.UserRequestID, Source: source.SourcePath,
		Snapshot: source.ID, Parent: request.ParentRevisionID, Workspace: work.Path, Scope: request.ResumeScope, Objective: request.Objective, Policy: policy,
		Mode: request.Mode, WorkerProvider: request.workerProvider, Contract: request.Contract, Project: request.Project, RequestedAt: request.RequestedAt, SourceRefreshRequired: sourceRefreshRequired, FilePolicyRevision: request.resumeFilePolicy, DecisionOrigin: request.DecisionOrigin, DecisionReason: request.DecisionReason}
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return root.WriteRegularFileAtomic(resumeFilename(request.UserRequestID), raw, 256<<10)
}

func reopenSavedWork(request Request, s SavedWork, source snapshot.Manifest) (workspace.Work, error) {
	work, err := workspace.OpenWork(s.Workspace)
	if err != nil || work.ID != request.RunID || !samePath(work.Source.Path(), source.Materialized) || !samePath(work.Path, s.Workspace) ||
		work.Output.Path() != filepath.Join(work.Path, "output") || work.Scratch.Path() != filepath.Join(work.Path, "scratch") {
		return workspace.Work{}, agent.ErrCheckpoint
	}
	if _, err := os.Lstat(work.ManifestPath); !errors.Is(err, os.ErrNotExist) {
		return workspace.Work{}, agent.ErrCheckpoint
	}
	return work, nil
}

func validateSavedHistory(record workhistory.Record, saved SavedWork, request Request, policy, resumePolicy string) error {
	samePolicy := saved.Policy == policy || saved.ResumePolicy != "" && saved.ResumePolicy == resumePolicy
	switch {
	case record.ID != saved.Run || record.Status != workhistory.Running || record.ConversationID != request.ConversationID:
		return fmt.Errorf("%w: the original Work record is no longer open", agent.ErrCheckpoint)
	case record.PolicySHA256 != saved.Policy || !samePolicy || saved.Scope != request.ResumeScope ||
		saved.FilePolicyRevision != request.resumeFilePolicy:
		return fmt.Errorf("%w: the original processing or permissions changed", agent.ErrCheckpoint)
	case saved.Objective != request.Objective || !SameSource(request.SourcePath, saved.Source) || saved.Mode != request.Mode:
		return fmt.Errorf("%w: the original request changed", agent.ErrCheckpoint)
	}
	return nil
}

type resumeEvidence struct {
	// Acted records a change outside the staged workspace, made or possibly
	// made, so a later failure is never offered as safe to retry.
	Acted     bool                   `json:",omitempty"`
	Connected []connector.Provenance `json:",omitempty"`
	Research  *researchUsage         `json:",omitempty"`
	Renderers []artifact.RendererEvidence
	Spans     []telemetry.Span
	Staged    bool
	Entries   []artifact.Evidence
	Used      map[string]string
	Output    map[string]string
	// Actions are the outside actions already recorded, such as sent emails.
	Actions []action.Record `json:",omitempty"`
	// Queued names settings accepted for after the reply. A restart drops them.
	Queued     []string  `json:",omitempty"`
	FilePolicy *uint64   `json:",omitempty"`
	LiveEdit   *liveEdit `json:",omitempty"`
	Live       liveState
}

// liveState is what a task knows about things outside its own files.
type liveState struct {
	Browser      string            `json:",omitempty"` // the grant the tabs below belong to
	Desktop      string            `json:",omitempty"`
	Tabs         []string          `json:",omitempty"` // tabs that need a fresh look
	DesktopCheck bool              `json:",omitempty"` // the computer needs a fresh look
	Unstaged     bool              `json:",omitempty"` // the coding checkout has changes not yet staged
	Patches      map[string]string `json:",omitempty"` // patches made by the host, by digest
}

// liveEdit is what a live file edit has settled so far.
type liveEdit struct{ Seen, Done bool }

type workResumeBoundary struct {
	files     *fileaccess.Task
	actions   *[]action.Record // guarded by stateMu
	receipts  func() ([]actionlog.Entry, error)
	queued    func() []string
	edit      func() liveEdit
	live      func() liveState
	coding    bool // code/ in the output may change while a call runs
	restored  resumeEvidence
	tools     map[string]agent.Tool
	readOnly  *bool
	connected *[]connector.Provenance // guarded by stateMu
	inherited int                     // leading entries reloaded from the parent revision
	research  *webResearchScope
	renderers map[string]artifact.RendererEvidence
	stateMu   *sync.Mutex
	trace     *telemetry.Trace
	staged    bool
	catalog   *evidenceCatalog
	contract  artifact.Contract
	safe      bool
	dirty     bool
	output    map[string]string
	recovered []action.Record // found only in the receipt journal
}

// resumeEffect says what a restart may assume about one tool call.
type resumeEffect int

const (
	resumeNever  resumeEffect = iota // needs a live process, or host state no checkpoint holds
	resumeRead                       // changes nothing, so it can be made again
	resumeDraft                      // writes one named file in the staged output
	resumeOutput                     // writes staged output, but which files is only known once it returns
	resumeHost                       // may change files, settings or memory: check, never repeat blindly
	resumeScreen                     // acts in a shared browser tab or on the computer: look before going on
	resumeAgents                     // starts or waits for specialists, which kept what they finished
	resumeCode                       // changes the task's own coding checkout or its staged patches
	resumeSend                       // acts on a connected account after approval; the receipt journal knows more
)

func (b *workResumeBoundary) effect(call agent.ToolCall) resumeEffect {
	switch call.Name {
	case "discover_tools":
		return resumeRead
	case "read_file", "list_files", "search_files", "read_evidence", "list_evidence", "inspect_table", "extract_document", "artifact_status":
		var paths struct{ Path, Source string }
		_ = json.Unmarshal(call.Arguments, &paths)
		for _, value := range []string{paths.Path, paths.Source} {
			if value == "previous" || strings.HasPrefix(value, "previous/") {
				return resumeNever
			}
		}
		return resumeRead
	case "write_artifact", "write_json_artifact", "write_table_artifact":
		return resumeDraft
	case "work_write_document":
		var input struct {
			TemplatePath string `json:"template_path"`
		}
		if json.Unmarshal(call.Arguments, &input) != nil || input.TemplatePath != "" {
			return resumeOutput
		}
		return resumeDraft
	case "bag_of_noids_request_access", "skill_prepare":
		return resumeNever // they hold setup needs or prepared files
	case "browser_tabs", "browser_snapshot", "browser_screenshot", "desktop_snapshot", "desktop_window", "desktop_screenshot":
		return resumeRead
	case "list_agents", "inspect_agent":
		return resumeRead
	case "start_agent", "await_agent", "steer_agent", "answer_agent", "cancel_agent", "create_agent", "delegate_agents", "complete_code":
		return resumeAgents
	case "code_open", "code_read_file", "code_list_files", "code_search_files", "code_git_status", "code_git_diff":
		return resumeRead
	case "code_use_integration":
		return resumeHost
	case "integrate_code":
		return resumeCode
	}
	if strings.HasPrefix(call.Name, "extension_") {
		return resumeHost // its own short-lived process; the outcome is in the tool result
	}
	if strings.HasPrefix(call.Name, "computer_") {
		return resumeNever // the provider holds the screen's state
	}
	if strings.HasPrefix(call.Name, "browser_") || strings.HasPrefix(call.Name, "desktop_") {
		return resumeScreen
	}
	if strings.HasPrefix(call.Name, "code_") {
		return resumeCode
	}
	tool, known := b.tools[call.Name]
	if !known {
		return resumeRead // the runner answers an unknown tool without running anything
	}
	effects, err := planToolEffects(tool, call)
	if err != nil || len(effects) != 1 {
		return resumeNever
	}
	switch effects[0] {
	case "read":
		return resumeRead
	case "filesystem", "settings":
		return resumeHost
	case "draft":
		return resumeOutput
	case "connected_write":
		return resumeSend
	}
	return resumeNever
}

func (b *workResumeBoundary) repeatable(call agent.ToolCall) bool {
	effect := b.effect(call)
	return effect == resumeRead || effect == resumeDraft
}

func (b *workResumeBoundary) observe(call agent.ToolCall) {
	switch b.effect(call) {
	case resumeRead, resumeHost, resumeSend, resumeScreen, resumeAgents, resumeCode:
		// Finished changes are in the transcript and on disk. The model is
		// never asked to make them again.
	case resumeDraft, resumeOutput:
		b.dirty, b.staged = true, true
	default:
		b.safe = false
	}
}

func (b *workResumeBoundary) capture(pending *agent.ToolCall) json.RawMessage {
	if !b.safe {
		return nil
	}
	acted, staged := b.readOnly != nil && !*b.readOnly, b.staged
	if pending != nil {
		switch b.effect(*pending) {
		case resumeRead, resumeCode:
		case resumeDraft:
			staged = true
		case resumeHost, resumeSend, resumeScreen, resumeAgents:
			acted = true
		default:
			return nil
		}
	}
	if b.dirty || b.coding { // specialists write patches while other calls run
		output, err := fileHashes(context.Background(), b.catalog.work.Output, 512, b.contract.MaxTotalBytes)
		if err != nil {
			b.safe = false
			return nil
		}
		b.output, b.dirty = output, false
	}
	entries := b.catalog.selected()
	if len(entries) > 256 {
		return nil
	}
	b.stateMu.Lock()
	var renderers []artifact.RendererEvidence
	for _, evidence := range rendererEvidence(b.renderers) {
		if b.output[evidence.Path] == evidence.ArtifactSHA256 {
			renderers = append(renderers, evidence)
		}
	}
	var connected []connector.Provenance
	if b.connected != nil {
		connected = append(connected, (*b.connected)[b.inherited:]...)
	}
	var actions []action.Record
	if b.actions != nil {
		actions = append(actions, *b.actions...)
	}
	b.stateMu.Unlock()
	var queued []string
	if b.queued != nil {
		queued = append(append(queued, b.restored.Queued...), b.queued()...)
	}
	var edit *liveEdit
	if b.edit != nil {
		value := b.edit()
		edit = &value
	}
	var live liveState
	if b.live != nil {
		live = b.live()
	}
	var filePolicy *uint64
	if b.files != nil {
		revision := b.files.PolicyRevision()
		filePolicy = &revision
	}
	b.catalog.mu.Lock()
	defer b.catalog.mu.Unlock()
	raw, _ := json.Marshal(resumeEvidence{Entries: entries, Used: b.catalog.used, Output: b.output, Spans: b.trace.CheckpointSpans(), Staged: staged, Renderers: renderers, Acted: acted, Connected: connected, Research: b.research.usage(),
		Actions: actions, Queued: queued, FilePolicy: filePolicy, LiveEdit: edit, Live: live})
	if len(raw) > 256<<10 {
		return nil
	}
	return raw
}

func (b *workResumeBoundary) restore(ctx context.Context, source snapshot.Manifest, checkpoint agent.RunCheckpoint) error {
	var state resumeEvidence
	if len(checkpoint.HostState) == 0 || json.Unmarshal(checkpoint.HostState, &state) != nil || len(state.Entries) > 256 ||
		state.Used == nil || state.Output == nil || len(state.Output) > 512 || len(state.Renderers) > 512 || len(state.Connected) > 256 || len(state.Actions) > actionlog.MaxRunEntries || len(state.Queued) > 64 {
		return agent.ErrCheckpoint
	}
	expected := map[string]string{}
	for _, entry := range source.Entries {
		expected[entry.Path] = entry.SHA256
	}
	files, err := fileHashes(ctx, b.catalog.work.Source, source.Files, max(1, source.Bytes))
	if err != nil || !reflect.DeepEqual(files, expected) {
		return errors.New("frozen source changed")
	}
	actual, err := fileHashes(ctx, b.catalog.work.Output, 512, b.contract.MaxTotalBytes)
	if err != nil {
		return errors.New("staged output changed")
	}
	// A draft cut off mid-write may have replaced its own file and no other.
	drafting := ""
	if call := checkpoint.PendingCall; call != nil && b.effect(*call) == resumeDraft {
		var input struct{ Path string }
		if json.Unmarshal(call.Arguments, &input) == nil && input.Path != "" {
			drafting = filepath.ToSlash(filepath.Clean(input.Path))
		}
	}
	if b.coding {
		// A patch written after the last save is kept, but only a host record
		// can make it usable.
		for name := range actual {
			if _, saved := state.Output[name]; !saved && strings.HasPrefix(name, "code/") {
				state.Output[name] = actual[name]
			}
		}
	}
	if !sameFilesExcept(actual, state.Output, drafting) {
		return errors.New("staged output changed")
	}
	for _, evidence := range state.Renderers {
		if drafting != "" && evidence.Path == drafting && actual[drafting] != evidence.ArtifactSHA256 {
			continue
		}
		if actual[evidence.Path] == "" || actual[evidence.Path] != evidence.ArtifactSHA256 {
			return agent.ErrCheckpoint
		}
		b.renderers[evidence.Path] = evidence
	}
	for locator, digest := range state.Used {
		if !strings.HasPrefix(locator, "source/") || expected[strings.TrimPrefix(locator, "source/")] != digest {
			return agent.ErrCheckpoint
		}
	}
	for _, entry := range state.Entries {
		if !strings.HasPrefix(entry.SnapshotPath, "evidence/") {
			return agent.ErrCheckpoint
		}
		b.catalog.entries[entry.ID] = entry
		if _, _, err := b.catalog.read(entry.ID); err != nil {
			return errors.New("retained evidence changed")
		}
	}
	workRoot, err := workspace.Open(b.catalog.work.Path)
	if err != nil {
		return agent.ErrCheckpoint
	}
	for _, source := range state.Connected {
		if !strings.HasPrefix(source.SnapshotPath, "connected/") {
			return agent.ErrCheckpoint
		}
		digest, err := workRoot.SHA256RegularFile(source.SnapshotPath, 1<<20)
		if err != nil || digest != source.SHA256 {
			return errors.New("retained connected source changed")
		}
	}
	if len(state.Connected) > 0 {
		if b.connected == nil {
			return agent.ErrCheckpoint
		}
		b.stateMu.Lock()
		*b.connected = append(*b.connected, state.Connected...)
		b.stateMu.Unlock()
	}
	if !b.research.restore(state.Research) {
		return agent.ErrCheckpoint
	}
	if b.actions != nil {
		b.stateMu.Lock()
		*b.actions = append(*b.actions, state.Actions...)
		b.stateMu.Unlock()
	}
	b.restored = state
	if err := b.recoverReceipts(); err != nil {
		return err
	}
	if b.readOnly != nil && state.Acted {
		*b.readOnly = false
	}
	b.catalog.used = state.Used
	b.output, b.dirty, b.staged = actual, false, state.Staged
	b.trace.RestoreCheckpointSpans(state.Spans)
	return nil
}

// recoverReceipts adds outside actions the app closed on before it could put
// them in the task's own record. The journal is written before anything is sent.
func (b *workResumeBoundary) recoverReceipts() error {
	if b.receipts == nil || b.actions == nil {
		return nil
	}
	entries, err := b.receipts()
	if err != nil {
		return errors.New("the record of sent actions could not be read")
	}
	b.stateMu.Lock()
	defer b.stateMu.Unlock()
	for _, entry := range entries {
		if entry.Live {
			return errors.New("an outside action is still running")
		}
		if !slices.ContainsFunc(*b.actions, func(known action.Record) bool { return known.Proposal.ID == entry.Action.Proposal.ID }) {
			*b.actions = append(*b.actions, entry.Action)
			b.recovered = append(b.recovered, entry.Action)
		}
	}
	return nil
}

// outcome says what the receipts prove about a cut-off outside action.
func (b *workResumeBoundary) outcome(call agent.ToolCall) string {
	switch b.effect(call) {
	case resumeSend:
		if b.receipts != nil {
			return b.sendOutcome()
		}
	case resumeScreen:
		look := "browser_snapshot"
		if strings.HasPrefix(call.Name, "desktop_") {
			look = "desktop_snapshot"
		}
		return "interrupted: the app restarted during this action, so it may or may not have happened. Look with " + look + " first. Do not repeat it unless what you see shows that it did not happen."
	case resumeAgents:
		return "interrupted: the app restarted while this call was running. Specialists that had finished kept their results; the others stopped. Call list_agents to see each one. Continue an interrupted coding agent with start_agent and its task ID in continue. Start other interrupted work again only if you still need it."
	case resumeCode:
		return "interrupted: the app restarted during this coding step, so it may be half done. Your checkout and staged patches were kept; running commands were stopped. Check code_git_status and code_git_diff before you go on."
	}
	return ""
}

func (b *workResumeBoundary) sendOutcome() string {
	for _, record := range b.recovered {
		if record.Status == action.Executed {
			return "interrupted: the app restarted, but this action had already gone through (" + record.Proposal.Operation + "). Do not do it again."
		}
		return "interrupted: the app restarted after this action was approved and started (" + record.Proposal.Operation + "), so it may have gone through. Do not repeat it. Look for the result in the account if you can read it, and tell the person what you could not confirm."
	}
	return "interrupted: the app restarted before this action was approved, so nothing was sent or changed. Ask again if it is still needed."
}

// notice tells the model what a restart lost and how long it took.
func (b *workResumeBoundary) notice(saved agent.RunCheckpoint, now time.Time) string {
	var parts []string
	if away := now.Sub(saved.SavedAt); !saved.SavedAt.IsZero() && away >= 10*time.Minute {
		parts = append(parts, "The app was closed for "+away.Round(time.Minute).String()+". It is now "+now.Format("Monday 2 January 2006, 15:04 MST")+". Read again anything that may have changed, and do not do anything that is now too late without saying so.")
	}
	if b.live != nil {
		now, before := b.live(), b.restored.Live
		if now.Browser != "" && before.Browser != now.Browser {
			parts = append(parts, "The person shared browser tabs again, and they may be different ones. Earlier tab IDs and page contents no longer apply: call browser_tabs first, and stop and ask if the page you need is not there.")
		} else if now.Browser != "" {
			parts = append(parts, "Browser pages may have changed: take a new browser_snapshot before you act.")
		}
		if now.Desktop != "" {
			parts = append(parts, "Earlier views of the computer no longer apply: take a new desktop_snapshot before you act.")
		}
	}
	if b.restored.Live.Unstaged {
		parts = append(parts, "Your coding checkout was reopened with the changes you had not staged. code_git_diff now shows only what you change from here; read the files to review the earlier part. code_stage still includes everything.")
	}
	if len(b.restored.Queued) > 0 {
		parts = append(parts, "These changes were accepted for after the reply and were not applied: "+strings.Join(b.restored.Queued, "; ")+". Make them again if they are still wanted.")
	}
	if len(parts) == 0 {
		return ""
	}
	return "Note from Bag of Noids, not from the person: this task continues after a restart. " + strings.Join(parts, " ")
}

// lastTodo finds the to-do list the person last saw, so it stays on screen.
func lastTodo(checkpoint agent.RunCheckpoint) *agent.ToolCall {
	for _, messages := range [][]agent.Message{checkpoint.Messages, checkpoint.Archived} {
		for i := len(messages) - 1; i >= 0; i-- {
			for j := len(messages[i].ToolCalls) - 1; j >= 0; j-- {
				call := messages[i].ToolCalls[j]
				if call.Name != workactivity.TodoTool {
					continue
				}
				if arguments, err := activityArguments(call.Arguments); err == nil {
					call.Arguments = arguments
				}
				if _, err := workactivity.ParseTodo(call.Arguments); err == nil {
					return &call
				}
			}
		}
	}
	return nil
}

// sameFilesExcept compares two sets of file digests, ignoring one path.
func sameFilesExcept(a, b map[string]string, except string) bool {
	a, b = maps.Clone(a), maps.Clone(b)
	if except != "" {
		delete(a, except)
		delete(b, except)
	}
	return maps.Equal(a, b)
}

func fileHashes(ctx context.Context, root workspace.Root, maxFiles int, maxBytes int64) (map[string]string, error) {
	files := map[string]string{}
	var observed int64
	err := filepath.WalkDir(root.Path(), func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() || len(files) >= maxFiles || info.Size() > maxBytes-observed {
			return fmt.Errorf("workspace exceeds the checkpoint file boundary")
		}
		name, err := filepath.Rel(root.Path(), path)
		if err != nil {
			return err
		}
		digest, err := root.SHA256RegularFile(name, max(1, info.Size()))
		if err != nil {
			return err
		}
		files[filepath.ToSlash(name)] = digest
		observed += info.Size()
		return nil
	})
	return files, err
}
