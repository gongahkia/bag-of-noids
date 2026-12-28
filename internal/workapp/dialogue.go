package workapp

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"sort"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gongahkia/bag-of-noids/internal/agent"
	"github.com/gongahkia/bag-of-noids/internal/usage"
	"github.com/gongahkia/bag-of-noids/internal/workrun"
	"github.com/gongahkia/bag-of-noids/internal/worksession"
)

// ConversationInput is the immutable envelope captured by admission. Public
// conversation text is context, never replay, tool results or approval grants.
type ConversationInput struct {
	WorkToolHint     string                        `json:"-"`
	Noid             string                        `json:"-"` // who does the work, from the routing decision
	TurnID           string                        `json:"-"`
	PreferSteering   bool                          `json:"prefer_steering,omitempty"`
	ConversationID   string                        `json:"conversation_id,omitempty"`
	BeforeSequence   uint64                        `json:"-"`
	BeforeTime       time.Time                     `json:"-"`
	Version          int                           `json:"version"`
	Source           string                        `json:"source"`
	GoalID           string                        `json:"goal_id,omitempty"`
	RunOptions       RunOptions                    `json:"run_options"`
	Recent           []workrun.ConversationMessage `json:"recent,omitempty"`
	TaskContext      []workrun.ConversationTask    `json:"task_context,omitempty"`
	ProcessingDigest string                        `json:"processing_digest,omitempty"`
	CredentialPins   map[string]string             `json:"credential_pins,omitempty"`
	ScopeDigest      string                        `json:"scope_digest,omitempty"`
	OAuthRefreshPins map[string]string             `json:"oauth_refresh_pins,omitempty"`
}

// DialoguePeer comes from another native owner through the host-only channel.
// Every peer is checked against this conversation's durable task origin.
type DialoguePeer struct {
	PlanPhase            string    `json:"plan_phase,omitempty"`
	NeedsInspection      bool      `json:"needs_inspection,omitempty"`
	ConversationID       string    `json:"conversation_id"`
	TurnID               string    `json:"turn_id"`
	RunID                string    `json:"run_id,omitempty"`
	State                string    `json:"state"`
	CanGuide             bool      `json:"can_guide"`
	CanStop              bool      `json:"can_stop"`
	CanReviewInputs      bool      `json:"can_review_inputs"`
	CanRevisePlan        bool      `json:"can_revise_plan"`
	CanCorrectAction     bool      `json:"can_correct_action"`
	CanApprove           bool      `json:"can_approve,omitempty"`
	WaitingFor           string    `json:"waiting_for,omitempty"`
	WaitingSince         time.Time `json:"waiting_since,omitzero"`
	ReviewControlID      string    `json:"review_control_id,omitempty"`
	PreparationControlID string    `json:"preparation_control_id,omitempty"`
	Summary              string    `json:"summary,omitempty"`
}
type DialogueHost struct {
	CanStart  bool           `json:"can_start"`
	OtherBusy bool           `json:"other_busy"`
	Peers     []DialoguePeer `json:"peers"`
}
type DialogueDispatch struct {
	Sequence    uint64 `json:"sequence"`
	Kind        string `json:"kind"`
	TurnID      string `json:"turn_id"`
	ChildID     string `json:"child_id"`
	TargetRun   string `json:"target_run,omitempty"`
	Instruction string `json:"instruction,omitempty"`
	OwnerTask   string `json:"owner_task,omitempty"`
}
type DialogueDispatchResult struct {
	TurnID        string `json:"turn_id"`
	ChildID       string `json:"child_id"`
	CancelledPlan bool   `json:"cancelled_plan,omitempty"`
	RevisingPlan  bool   `json:"revising_plan,omitempty"`
	Error         string `json:"error,omitempty"`
}
type DialogueControl struct {
	ParentID    string `json:"parent_id"`
	TurnID      string `json:"turn_id"`
	RequestID   string `json:"request_id"`
	RunID       string `json:"run_id"`
	Action      string `json:"action"`
	Instruction string `json:"instruction,omitempty"`
}
type DialogueControlResult struct {
	RequestID     string `json:"request_id"`
	CancelledPlan bool   `json:"cancelled_plan,omitempty"`
	RevisingPlan  bool   `json:"revising_plan,omitempty"`
	Error         string `json:"error,omitempty"`
	control       DialogueControl
}
type conversationRouted struct {
	Revision     uint64
	Conversation string
	TurnID       string
	Request      workrun.ConversationRequest
	Decision     workrun.ConversationDecision
	Err          error
}

func (m Model) conversationAvailable() bool {
	return m.dialogueHost && m.config.RouteConversation != nil && m.retainsRequests() && m.config.ManagedSessions
}
func (m Model) conversationActive() bool {
	if !m.conversationAvailable() {
		return false
	}
	if m.primaryID != "" && m.conversation != m.primaryID && !m.running && m.planPreparing == "" && m.planRevising == "" {
		pendingPlan := false
		for _, request := range m.requests.Requests {
			if request.Plan != nil && request.Pending() {
				pendingPlan = true
				break
			}
		}
		if !pendingPlan {
			return false
		}
	}
	if intake := m.desktop.IntroductionChat; intake != nil && m.desktop.Introduction == "started" && intake.ConversationID == m.conversation {
		return true
	}
	if m.primary {
		return true
	}
	if m.running || len(m.dialogueTurns) > 0 || m.planPreparing != "" || m.dialogueRouting != "" || len(m.dialogueQueue) > 0 || m.dialogueOtherBusy {
		return true
	}
	for _, request := range m.requests.Requests {
		if _, ok := m.localConversationTask(request); ok {
			return true
		}
	}
	for _, peer := range m.dialoguePeers {
		if peer.State == "running" || peer.State == "review" || peer.State == "queued" || peer.CanRevisePlan {
			return true
		}
	}
	return false
}
func (m *Model) restoreDialogue() {
	if m.dialogueCancel != nil {
		m.dialogueCancel()
	}
	m.dialogueTurns, m.dialogueQueue, m.dialoguePeers = nil, nil, nil
	m.dialogueChecked = false
	m.dialogueRouting, m.dialogueIssue, m.dialogueDispatch = "", "", nil
	if !m.retainsRequests() {
		return
	}
	turns, more, err := m.config.SessionStore.DialoguePage(m.conversation, 0, 100)
	if err != nil {
		m.dialogueIssue = "Couldn't restore conversation messages: " + err.Error()
		return
	}
	m.dialogueTurns, m.dialogueMore = turns, more
	// Restoring is inspection. In-flight routing or dispatch is unconfirmed;
	// it is never relaunched by a snapshot, focus change or restart.
}

// markUnansweredDialogue says so when the app closed, or left this chat, before
// it had decided what to do with a message. Deciding changes nothing, so the
// person can safely send it again; it is never sent again on its own.
func (m *Model) markUnansweredDialogue() {
	if m.dialogueChecked || !m.retainsRequests() {
		return
	}
	m.dialogueChecked = true
	for _, turn := range slices.Clone(m.dialogueTurns) {
		if turn.State != "received" && turn.State != "routing" || turn.ID == m.dialogueRouting || slices.Contains(m.dialogueQueue, turn.ID) {
			continue
		}
		turn.State, turn.Response = "failed", ""
		turn.Issue = "Bag of Noids closed or left this chat before it got to this message, so nothing was done. Send it again if you still need it."
		if _, err := m.saveDialogue(turn); err != nil {
			m.dialogueIssue = "Couldn't mark an unanswered message: " + err.Error()
			return
		}
	}
}
func (m *Model) rememberDialogue(turn worksession.DialogueTurn) {
	for index := range m.dialogueTurns {
		if m.dialogueTurns[index].ID == turn.ID {
			m.dialogueTurns[index] = turn
			return
		}
	}
	m.dialogueTurns = append(m.dialogueTurns, turn)
	if len(m.dialogueTurns) > 100 {
		m.dialogueTurns = m.dialogueTurns[len(m.dialogueTurns)-100:]
		m.dialogueMore = true
	}
}
func (m Model) dialogueByID(id string) (worksession.DialogueTurn, error) {
	return m.config.SessionStore.ReadDialogue(m.conversation, id)
}
func (m *Model) saveDialogue(turn worksession.DialogueTurn) (worksession.DialogueTurn, error) {
	previous := turn.UpdatedAt
	turn.UpdatedAt = time.Now().UTC()
	if turn.UpdatedAt.Before(previous) {
		turn.UpdatedAt = previous
	}
	next, err := m.config.SessionStore.UpdateDialogue(turn, turn.Revision)
	if err == nil {
		m.rememberDialogue(next)
	}
	return next, err
}
func (m Model) conversationRecent() []workrun.ConversationMessage {
	type entry struct {
		at      time.Time
		message workrun.ConversationMessage
	}
	var entries []entry
	if intake := m.desktop.IntroductionChat; intake != nil && intake.ConversationID == m.conversation {
		entries = append(entries, entry{intake.StartedAt, workrun.ConversationMessage{Role: "assistant", Text: intake.Greeting}})
	}
	for _, question := range m.desktop.Questions {
		if question.ConversationID == m.conversation {
			entries = append(entries, entry{question.At, workrun.ConversationMessage{Role: "assistant", Text: question.Text}})
		}
	}
	for _, message := range m.messages {
		if (message.role == "You" || message.role == "Bag of Noids") && message.text != "" {
			role := "assistant"
			if message.role == "You" {
				role = "user"
			}
			entries = append(entries, entry{message.createdAt, workrun.ConversationMessage{Role: role, Text: boundedConversation(message.text, 8192)}})
		}
	}
	for _, turn := range m.dialogueTurns {
		if m.inlineDialogueVisibleInMessages(turn.ID) {
			continue
		}
		entries = append(entries, entry{turn.CreatedAt, workrun.ConversationMessage{Role: "user", Text: boundedConversation(turn.Text, 8192)}})
		if turn.Response != "" {
			entries = append(entries, entry{turn.UpdatedAt, workrun.ConversationMessage{Role: "assistant", Text: boundedConversation(turn.Response, 8192)}})
		}
	}
	sort.SliceStable(entries, func(i, j int) bool { return entries[i].at.Before(entries[j].at) })
	var recent []workrun.ConversationMessage
	for _, entry := range entries {
		recent = append(recent, entry.message)
	}
	if len(recent) > 16 {
		recent = recent[len(recent)-16:]
	}
	bytes := 0
	for i := len(recent) - 1; i >= 0; i-- {
		bytes += len(recent[i].Text)
		if bytes > 48*1024 {
			recent = recent[i+1:]
			break
		}
	}
	return recent
}
func boundedConversation(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	for limit > 0 && text[limit]&0xc0 == 0x80 {
		limit--
	}
	return text[:limit] + "…"
}
func (m Model) conversationTasks() []workrun.ConversationTask {
	var tasks []workrun.ConversationTask
	seen := map[string]bool{}
	// The executing owner comes first, followed by its undispatched reviews.
	for _, request := range m.requests.Requests {
		if request.ID == m.activeRequest {
			if task, ok := m.localConversationTask(request); ok {
				tasks = append(tasks, task)
				seen[request.ID] = true
			}
		}
	}
	for _, request := range m.requests.Requests {
		if !seen[request.ID] && len(tasks) < 16 {
			if task, ok := m.localConversationTask(request); ok {
				tasks = append(tasks, task)
				seen[request.ID] = true
			}
		}
	}
	for _, peer := range m.dialoguePeers {
		if peer.State == "running" || peer.State == "review" || peer.State == "queued" || peer.CanRevisePlan {
			if seen[peer.ConversationID] || len(tasks) >= 16 {
				continue
			}
			turn, err := m.dialogueByID(peer.TurnID)
			if err != nil || turn.TaskChat != peer.ConversationID {
				continue
			}
			tasks = append(tasks, workrun.ConversationTask{NeedsInspection: peer.NeedsInspection, ID: peer.ConversationID, Title: m.taskDisplayTitle(peer.ConversationID, turn.Text), State: peer.State, Summary: boundedConversation(peer.Summary, 2048), CanGuide: peer.CanGuide && peer.RunID != "", CanStop: peer.CanStop && peer.RunID != "", CanRevisePlan: peer.CanRevisePlan && peer.RunID != "", CanReviewInputs: peer.CanReviewInputs && peer.RunID != "", ControlID: peer.RunID, PreparationControlID: peer.PreparationControlID, CanCorrectAction: peer.CanCorrectAction && peer.ReviewControlID != "", ReviewControlID: peer.ReviewControlID, CanApprove: peer.CanApprove && peer.ReviewControlID != "", WaitingFor: peer.WaitingFor, WaitingSince: peer.WaitingSince})
			seen[peer.ConversationID] = true
		}
	}
	// Keep recent results inspectable by the conversational model as well as
	// the human. Terminal outcomes never inherit a live control capability.
	peers := map[string]DialoguePeer{}
	for _, peer := range m.dialoguePeers {
		peers[peer.ConversationID] = peer
	}
	for index := len(m.dialogueTurns) - 1; index >= 0 && len(tasks) < 16; index-- {
		turn := m.dialogueTurns[index]
		peer, ok := peers[turn.TaskChat]
		if !ok || turn.TaskChat == "" || seen[turn.TaskChat] || peer.TurnID != turn.ID {
			continue
		}
		current, err := m.dialogueByID(turn.ID)
		if err != nil || current.TaskChat != peer.ConversationID {
			continue
		}
		tasks = append(tasks, workrun.ConversationTask{NeedsInspection: peer.NeedsInspection, ID: peer.ConversationID, Title: m.taskDisplayTitle(peer.ConversationID, current.Text), State: peer.State, Summary: boundedConversation(peer.Summary, 2048), CanContinue: peer.State == "completed"})
		seen[peer.ConversationID] = true
	}
	return tasks
}

// ConfigureDialogueHost accepts no workflow state from the renderer. The host
// reports only native owner capabilities; durable provenance filters each peer.
func (m Model) ConfigureDialogueHost(host DialogueHost) Model {
	m.refreshPlanEditMessages()
	m.dialogueHost = true
	m.markUnansweredDialogue()
	m.dialogueCanStart = host.CanStart
	m.dialogueOtherBusy = host.OtherBusy
	m.dialoguePeers = nil
	if !m.retainsRequests() || len(host.Peers) > 32 {
		return m
	}
	seen := map[string]bool{}
	for _, peer := range host.Peers {
		if seen[peer.ConversationID] || !slices.Contains([]string{"running", "review", "queued", "interrupted", "completed", "failed", "stopped", "unconfirmed"}, peer.State) || len(peer.Summary) > 8192 {
			continue
		}
		origin, err := m.config.SessionStore.DialogueTask(peer.ConversationID)
		if err != nil || origin == nil || origin.ParentConversationID != m.conversation || !m.config.SessionStore.DialogueTaskTurn(peer.ConversationID, m.conversation, peer.TurnID) {
			continue
		}
		seen[peer.ConversationID] = true
		m.dialoguePeers = append(m.dialoguePeers, peer)
	}
	// On restart, project only confirmed durable results. Stored running/queued
	// states without a live owner remain unconfirmed and are never relaunched.
	for index := len(m.dialogueTurns) - 1; index >= 0; index-- {
		turn := m.dialogueTurns[index]
		if turn.TaskChat != "" && !seen[turn.TaskChat] {
			peer := m.retainedDialoguePeer(turn)
			if peer != nil {
				m.dialoguePeers = append(m.dialoguePeers, *peer)
				seen[turn.TaskChat] = true
			}
		}
	}
	return m
}

func (m Model) retryDialogueAdmission(request BridgeUploadSubmission, text string) (bool, error) {
	if !m.retainsRequests() {
		return false, nil
	}
	id := fmt.Sprintf("%x", sha256.Sum256([]byte(request.RequestID)))
	turn, err := m.config.SessionStore.ReadDialogue(m.conversation, id)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var input ConversationInput
	if json.Unmarshal(turn.Options, &input) != nil || input.Version != 1 || turn.Text != text || input.PreferSteering != request.PreferSteering || !slices.Equal(input.RunOptions.Uploads, request.Files) || input.RunOptions.ReplyToUpdateID != request.ReplyToUpdateID || input.RunOptions.ReplyToTaskID != request.ReplyToTaskID || input.RunOptions.PlanFirst != request.PlanFirst {
		return true, errors.New("this message identity already belongs to different text or inputs")
	}
	return true, nil
}
func (m Model) admitConversation(request BridgeUploadSubmission, text string) (tea.Model, tea.Cmd) {
	if len(m.dialogueQueue) >= 16 {
		m.bridgeUploadResult.Error = "Bag of Noids has several messages to consider. Wait for a response before sending another."
		return m, nil
	}
	release := func() {}
	if m.config.BeforeLocalCommand != nil {
		var err error
		release, err = m.config.BeforeLocalCommand()
		if err != nil {
			m.bridgeUploadResult.Error = err.Error()
			return m, nil
		}
	}
	defer release()
	options := m.submissionOptions()
	options.Uploads = append([]string(nil), request.Files...)
	options.ReplyToUpdateID = request.ReplyToUpdateID
	options.ReplyToTaskID = request.ReplyToTaskID
	options.PlanFirst = request.PlanFirst
	input := ConversationInput{PreferSteering: request.PreferSteering, ConversationID: m.conversation, Version: 1, Source: m.source, GoalID: m.goalID, RunOptions: retainedRunOptions(options), Recent: m.conversationRecent(), TaskContext: m.conversationTasks()}
	if options.ReplyToTaskID != "" {
		selected := input.TaskContext[:0]
		for _, task := range input.TaskContext {
			if task.ID == options.ReplyToTaskID {
				selected = append(selected, task)
			}
		}
		input.TaskContext = selected
	}
	for index := range input.TaskContext {
		input.TaskContext[index].CanGuide, input.TaskContext[index].CanStop = false, false
		input.TaskContext[index].CanRevisePlan = false
		input.TaskContext[index].CanReviewInputs = false
		input.TaskContext[index].CanCorrectAction = false
		input.TaskContext[index].ReviewControlID = ""
		input.TaskContext[index].PreparationControlID = ""
	}
	if m.config.CaptureConversationInput != nil {
		var err error
		input, err = m.config.CaptureConversationInput(input)
		if err != nil {
			m.bridgeUploadResult.Error = err.Error()
			return m, nil
		}
	}
	data, err := json.Marshal(input)
	if err != nil {
		m.bridgeUploadResult.Error = err.Error()
		return m, nil
	}
	turn, err := m.config.SessionStore.AdmitDialogue(m.conversation, request.RequestID, text, data, time.Now())
	if err != nil {
		m.bridgeUploadResult.Error = err.Error()
		return m, nil
	}
	m.rememberDialogue(turn)
	m.options.Attachments, m.options.Uploads, m.options.ExcludedKnowledgeIDs = nil, nil, nil
	m.options.RefreshSource = false
	m.options.BrowserSession, m.options.BrowserPolicy = "", ""
	m.options.DesktopSession, m.options.DesktopPolicy = "", ""
	if turn.State == "received" {
		m.dialogueQueue = append(m.dialogueQueue, turn.ID)
	}
	return m.startConversationRoute()
}
func (m Model) startConversationRoute() (tea.Model, tea.Cmd) {
	if m.dialogueRouting != "" || m.dialogueDispatch != nil || len(m.dialogueQueue) == 0 {
		return m, nil
	}
	id := m.dialogueQueue[0]
	m.dialogueQueue = m.dialogueQueue[1:]
	turn, err := m.dialogueByID(id)
	if err != nil {
		m.dialogueIssue = err.Error()
		return m, nil
	}
	if turn.State != "received" {
		return m.startConversationRoute()
	}
	var input ConversationInput
	if json.Unmarshal(turn.Options, &input) != nil || input.Version != 1 || input.Source != m.source {
		return m.failConversation(turn, "The captured conversation scope is unavailable. Send a new message after reviewing this chat.")
	}
	// Work admission can precede its operation channel. Retain early steering
	// until that same owner is ready; never turn it into another execution.
	if input.PreferSteering && m.running && m.operation == nil && !m.cancelling && m.planPreparing == "" && m.planRevising == "" && !input.RunOptions.PlanFirst && len(input.RunOptions.Uploads) == 0 && len(input.RunOptions.Attachments) == 0 {
		for _, captured := range input.TaskContext {
			if captured.ID == m.activeRequest && captured.State == "running" && (input.RunOptions.ReplyToTaskID == "" || input.RunOptions.ReplyToTaskID == captured.ID) {
				m.dialogueQueue = append([]string{id}, m.dialogueQueue...)
				return m, nil
			}
		}
	}
	turn.State = "routing"
	turn, err = m.saveDialogue(turn)
	if err != nil {
		m.dialogueIssue = err.Error()
		return m, nil
	}
	m.dialogueRouting = id
	ctx, cancel := context.WithCancel(context.Background())
	m.dialogueCancel = cancel
	request := workrun.ConversationRequest{ReplyToTaskID: input.RunOptions.ReplyToTaskID, Text: turn.Text, Recent: input.Recent, Tasks: m.conversationTasks(), HasFiles: len(input.RunOptions.Uploads) > 0 || len(input.RunOptions.Attachments) > 0 || input.RunOptions.ReplyToUpdateID != "", PlanFirst: input.RunOptions.PlanFirst, CanStart: m.dialogueCanStart, CanWork: m.config.Run != nil && (m.dialogueCanStart || m.running) && len(m.queue) < 16}
	for i := range request.Tasks {
		if !turn.CreatedAt.After(request.Tasks[i].WaitingSince) {
			request.Tasks[i].CanApprove = false // sent before this card was there to answer
		}
	}
	request.Noids = m.conversationNoids()
	if m.interaction != nil {
		request.CanWork = false // inline work would wait behind this decision
	}
	request.AcknowledgementBlocked = input.RunOptions.RefreshSource || m.acknowledgementBlocked() || !workrun.AcknowledgementContextSafe(input.TaskContext, input.Recent)
	input.ConversationID, input.BeforeSequence, input.BeforeTime = m.conversation, turn.Sequence, turn.CreatedAt
	if request.ReplyToTaskID != "" {
		var selected []workrun.ConversationTask
		for _, task := range request.Tasks {
			if task.ID == request.ReplyToTaskID {
				selected = append(selected, task)
			}
		}
		request.Tasks = selected
	}
	input.TurnID = id
	route, conversation := m.config.RouteConversation, m.conversation
	decision, steering := preferredSteering(request, input, m.activeRequest)
	return m, func() tea.Msg {
		if steering {
			return conversationRouted{Conversation: conversation, TurnID: id, Revision: turn.Revision, Request: request, Decision: decision}
		}
		decision, err := route(ctx, request, input)
		return conversationRouted{Conversation: conversation, TurnID: id, Revision: turn.Revision, Request: request, Decision: decision, Err: err}
	}
}
func (m Model) failConversation(turn worksession.DialogueTurn, issue string) (tea.Model, tea.Cmd) {
	turn.State, turn.Issue = "failed", boundedConversation(issue, 4000)
	turn.Response = ""
	if _, err := m.saveDialogue(turn); err != nil {
		m.dialogueIssue = "Couldn't confirm the message outcome: " + err.Error()
	}
	return m.startConversationRoute()
}
func (m Model) finishConversationRoute(value conversationRouted) (tea.Model, tea.Cmd) {
	if value.Conversation != m.conversation || value.TurnID != m.dialogueRouting {
		return m, nil
	}
	if m.desktop.IntroductionChat != nil {
		m = m.RefreshDesktopPreferences()
	}
	if m.dialogueCancel != nil {
		m.dialogueCancel()
	}
	m.dialogueCancel = nil
	m.dialogueRouting = ""
	turn, err := m.dialogueByID(value.TurnID)
	if err != nil {
		m.dialogueIssue = err.Error()
		return m.startConversationRoute()
	}
	if turn.State != "routing" || turn.Revision != value.Revision || turn.Text != value.Request.Text {
		m.rememberDialogue(turn)
		m.dialogueIssue = "The retained message changed while routing. Inspect its current outcome; no decision was replayed."
		return m.startConversationRoute()
	}
	if value.Err != nil {
		if errors.Is(value.Err, workrun.ErrConversationDecision) {
			return m.failConversation(turn, "Bag of Noids couldn’t decide how to handle this message. Your message is saved and no task was changed.")
		}
		if errors.Is(value.Err, usage.ErrPaused) {
			return m.failConversation(turn, "New messages are paused. Resume them in Settings › Usage, then send this again.")
		}
		if errors.Is(value.Err, usage.ErrLimit) {
			return m.failConversation(turn, "Your usage limit is reached, so I can’t answer yet. Change it under Daily limit in Settings, then send this again.")
		}
		reason := value.Err.Error()
		var provider agent.ProviderRequestError
		if errors.As(value.Err, &provider) && provider.Summary != "" {
			reason = provider.Summary
		}
		return m.failConversation(turn, "Couldn't respond to this message: "+reason+". Your original message is retained; no task was changed.")
	}
	current := value.Request
	current.Tasks = m.conversationTasks()
	current.CanStart = m.dialogueCanStart
	current.CanWork = m.config.Run != nil && (m.dialogueCanStart || m.running) && len(m.queue) < 16
	current.AcknowledgementBlocked = current.AcknowledgementBlocked || m.acknowledgementBlocked()
	if err := value.Decision.Validate(current); err != nil {
		return m.failConversation(turn, "The task or available controls changed while Bag of Noids considered this message. Send a new message after reviewing its current state.")
	}
	var controlID string
	if value.Decision.Kind == "guide" || value.Decision.Kind == "stop" || value.Decision.Kind == "revise_plan" || value.Decision.Kind == "revise_action" || value.Decision.Kind == "approve" {
		reviewed := value.Decision.Kind == "revise_action" || value.Decision.Kind == "approve"
		for _, task := range value.Request.Tasks {
			if task.ID == value.Decision.Target {
				controlID = task.ControlID
				if reviewed {
					controlID = task.ReviewControlID
				}
				if value.Decision.Kind == "approve" && !task.CanApprove {
					controlID = ""
				}
			}
		}
		matched := false
		for _, task := range current.Tasks {
			if task.ID == value.Decision.Target && controlID != "" && (reviewed && task.ReviewControlID == controlID || !reviewed && (task.ControlID == controlID || value.Decision.Kind == "revise_plan" && task.PreparationControlID == controlID)) {
				matched = true
			}
		}
		if !matched {
			return m.failConversation(turn, "That task's operation or reviewed plan changed while Bag of Noids considered your message. No task was changed. Review its current state before trying again.")
		}
	}
	decision, _ := json.Marshal(value.Decision)
	turn.Decision = decision
	if value.Decision.Kind == "reply" || value.Decision.Kind == "clarify" {
		turn.State, turn.Response = "answered", value.Decision.Text
		if value.Decision.Kind == "clarify" {
			turn.State = "clarification"
		}
		if _, err := m.saveDialogue(turn); err != nil {
			m.dialogueIssue = err.Error()
		} else if m.config.Replied != nil {
			m.config.Replied(m.conversation, turn.Text, turn.Response)
		}
		return m.startConversationRoute()
	}
	turn.State = "ready"
	turn, err = m.saveDialogue(turn)
	if err != nil {
		m.dialogueIssue = err.Error()
		return m.startConversationRoute()
	}
	if value.Decision.Kind == "work" {
		return m.startInlineDialogue(turn)
	}
	if value.Decision.Kind == "task" || value.Decision.Kind == "plan" || value.Decision.Kind == "continue" {
		bind := m.config.BindConversationTask
		if bind == nil {
			return m.failConversation(turn, "Independent task creation is unavailable. Your original message and files are retained.")
		}
		bound, child, claimed, err := bind(m.conversation, turn.ID, m.source, turn.Revision)
		if err != nil {
			return m.failConversation(turn, "Couldn't create independent work: "+err.Error())
		}
		m.rememberDialogue(bound)
		if claimed {
			m.dialogueSequence++
			m.dialogueDispatch = &DialogueDispatch{Sequence: m.dialogueSequence, Kind: "task", TurnID: turn.ID, ChildID: child.ID}
		}
		return m, nil
	}
	turn.State = "dispatching"
	if value.Decision.Kind == "revise_plan" {
		turn.State, turn.Response = "editing_plan", "Changing the plan…"
	}
	turn, err = m.saveDialogue(turn)
	if err != nil {
		m.dialogueIssue = err.Error()
		return m.startConversationRoute()
	}
	if m.ownsConversationTask(value.Decision.Target) {
		if value.Decision.Kind == "approve" {
			next, command, err := m.approveInWords(controlID)
			if err != nil {
				return m.failConversation(turn, err.Error())
			}
			m = next
			turn.State, turn.Response = "guided", approvedInWords
			if _, err := m.saveDialogue(turn); err != nil {
				m.dialogueIssue = "Your yes went through, but this message could not be saved: " + err.Error()
			}
			routed, more := m.startConversationRoute()
			return routed, tea.Batch(command, more)
		}
		if value.Decision.Kind == "revise_plan" {
			// Both current-chat and delegated revisions cross the same host
			// admission boundary before their owner starts the model call.
			m.dialogueSequence++
			m.dialogueDispatch = &DialogueDispatch{Sequence: m.dialogueSequence, Kind: "revise_plan", TurnID: turn.ID, ChildID: m.conversation, OwnerTask: value.Decision.Target, TargetRun: controlID, Instruction: value.Decision.Instruction}
			return m, nil
		}
		cancelledPlan := false
		if value.Decision.Kind == "guide" {
			err = m.operation.Steer(value.Decision.Instruction)
		} else if value.Decision.Kind == "revise_action" {
			err = m.correctPendingAction(controlID, value.Decision.Instruction)
		} else {
			cancelledPlan, err = m.stopConversationTask(value.Decision.Target, controlID)
		}
		if err != nil {
			return m.failConversation(turn, err.Error())
		}
		turn.State, turn.Response = "guided", "I passed that correction to the running task."
		if value.Decision.Kind == "revise_action" {
			turn.Response = actionCorrectionAccepted
		}
		if value.Decision.Kind == "stop" {
			turn.State, turn.Response = "stopped", "I'm stopping that task. Any external action already in progress may still need its receipt checked."
			if cancelledPlan {
				turn.Response = planDropped
			}
		}
		if _, err := m.saveDialogue(turn); err != nil {
			m.dialogueIssue = "The control was accepted, but its receipt could not be confirmed. Do not replay it automatically: " + err.Error()
		}
		return m.startConversationRoute()
	}
	for _, peer := range m.dialoguePeers {
		if peer.ConversationID == value.Decision.Target {
			m.dialogueSequence++
			m.dialogueDispatch = &DialogueDispatch{Sequence: m.dialogueSequence, Kind: value.Decision.Kind, TurnID: turn.ID, ChildID: peer.ConversationID, TargetRun: controlID, Instruction: value.Decision.Instruction}
			return m, nil
		}
	}
	return m.failConversation(turn, "That task is no longer available. No different task was selected.")
}
func (m Model) FinishDialogueDispatch(result DialogueDispatchResult) (tea.Model, tea.Cmd) {
	request := m.dialogueDispatch
	if request == nil || request.TurnID != result.TurnID || request.ChildID != result.ChildID {
		return m, nil
	}
	m.dialogueDispatch = nil
	turn, err := m.dialogueByID(result.TurnID)
	if err != nil {
		m.dialogueIssue = err.Error()
		return m.startConversationRoute()
	}
	if request.Kind == "revise_plan" && (turn.State == "guided" || turn.State == "failed" || turn.State == "interrupted") {
		// The model may have completed and retained its result before an owner
		// acknowledgement was lost. Prefer that exact durable outcome; never
		// overwrite it with a transport error or repeat the proposal.
		m.rememberDialogue(turn)
		return m.startConversationRoute()
	}
	if result.Error != "" {
		return m.failConversation(turn, "The task request was not confirmed: "+result.Error+". Inspect its retained state before trying again.")
	}
	if request.Kind == "revise_plan" && result.RevisingPlan {
		// Admission is acknowledged immediately; the owner retains the actual
		// proposal outcome in this same turn after the asynchronous model call.
		m.rememberDialogue(turn)
		return m.startConversationRoute()
	}
	switch request.Kind {
	case "task":
		turn.State, turn.Response = "delegated", "I've started that as independent work. You can keep talking here."
		var decision workrun.ConversationDecision
		var input ConversationInput
		if json.Unmarshal(turn.Decision, &decision) == nil && decision.Kind == "continue" {
			turn.Response = "I’m following up in that task."
		}
		if json.Unmarshal(turn.Decision, &decision) == nil && json.Unmarshal(turn.Options, &input) == nil && (decision.Kind == "plan" || input.RunOptions.PlanFirst) {
			turn.Response = "I’m working out a plan. I’ll show you before I do anything, and ask if I’m unsure."
		}
	case "guide":
		turn.State, turn.Response = "guided", "I passed that correction to the selected task."
	case "revise_action":
		turn.State, turn.Response = "guided", actionCorrectionAccepted
	case "approve":
		turn.State, turn.Response = "guided", approvedInWords
	case "stop":
		turn.State, turn.Response = "stopped", "I'm stopping the selected task. Retained results and external-action receipts remain available."
		if result.CancelledPlan {
			turn.Response = planDropped
		}
	default:
		return m.failConversation(turn, "Unknown task dispatch result.")
	}
	if _, err := m.saveDialogue(turn); err != nil {
		m.dialogueIssue = "The task owner accepted the request, but its receipt was not confirmed. Inspect it before retrying: " + err.Error()
	}
	return m.startConversationRoute()
}

// These gates do not authorize anything; they decline the shortcut and leave
// existing inspection/routing/approval machinery in control.
func (m Model) acknowledgementBlocked() bool {
	if intake := m.desktop.IntroductionChat; intake != nil && m.desktop.Introduction == "started" && intake.ConversationID == m.conversation {
		return true
	}
	return m.quitting || m.interaction != nil || len(m.pendingInteractions) > 0 || m.pendingConnection() != "" || m.bridgeExternal != nil || m.sessionRequest != nil || m.planPreparing != "" || m.planRevising != "" || m.receiptBusy || len(m.actionRecoveries) > 0 || m.actionRecoveryIssue != "" || m.actionRecoveryTruncated || len(m.requestRecoveryViews()) > 0 || m.dialogueIssue != ""
}

func (m Model) canQuickAcknowledge(request BridgeUploadSubmission, text string) bool {
	options := m.submissionOptions()
	_, ok := workrun.QuickAcknowledgement(workrun.ConversationRequest{Text: text, Recent: m.conversationRecent(), Tasks: m.conversationTasks(), HasFiles: len(request.Files) > 0 || len(options.Attachments) > 0 || request.ReplyToUpdateID != "" || request.ReplyToTaskID != "", PlanFirst: request.PlanFirst, AcknowledgementBlocked: options.RefreshSource || m.acknowledgementBlocked()})
	return m.conversationAvailable() && ok
}

// The person's noids, read afresh so one made a moment ago can take work.
func (m Model) conversationNoids() []workrun.ConversationNoid {
	if m.config.SessionStore == nil {
		return nil
	}
	store, err := m.config.SessionStore.Noids()
	if err != nil {
		return nil
	}
	list, _ := store.List()
	var result []workrun.ConversationNoid
	for _, noid := range list {
		result = append(result, workrun.ConversationNoid{ID: noid.ID, Name: noid.Name, Purpose: noid.Purpose})
	}
	return result
}

func (m Model) taskDisplayTitle(id, fallback string) string {
	if m.config.SessionStore != nil {
		if chat, err := m.config.SessionStore.Load(id); err == nil && chat.Title != "" && chat.Title != "New chat" {
			return boundedConversation(chat.Title, 256)
		}
	}
	return boundedConversation(fallback, 256)
}
