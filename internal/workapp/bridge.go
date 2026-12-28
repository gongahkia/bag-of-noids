package workapp

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/gongahkia/bag-of-noids/internal/approvalgrant"
	"github.com/gongahkia/bag-of-noids/internal/extensionaccess"
	"github.com/gongahkia/bag-of-noids/internal/fileaccess"
	"github.com/gongahkia/bag-of-noids/internal/mcpaccess"
	"github.com/gongahkia/bag-of-noids/internal/scheduleaccess"
	"os/exec"
	"regexp"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	appconfig "github.com/gongahkia/bag-of-noids/internal/config"
	"github.com/gongahkia/bag-of-noids/internal/modelcatalog"
	"github.com/gongahkia/bag-of-noids/internal/personalization"
	"github.com/gongahkia/bag-of-noids/internal/suggestion"
	"github.com/gongahkia/bag-of-noids/internal/uisnapshot"
	"github.com/gongahkia/bag-of-noids/internal/workactivity"
	"github.com/gongahkia/bag-of-noids/internal/workhome"
	"github.com/gongahkia/bag-of-noids/internal/workrun"
)

var skillID = regexp.MustCompile(`^[a-z][a-z0-9-]{0,63}$`)

// BridgeState is a display-only projection for the desktop.
// The Go model remains the sole owner of commands, runs, approvals and history.
type BridgeState struct {
	ContextInspectResult      *ContextInspectResult              `json:"context_inspect_result,omitempty"`
	CanCorrectAction          bool                               `json:"can_correct_action"`
	CanRevisePlans            []string                           `json:"can_revise_plans,omitempty"`
	ReviewQueueResult         *suggestion.QueueResult            `json:"review_queue_result,omitempty"`
	PersonalMemoryResult      *personalization.CatalogResult     `json:"personal_memory_result,omitempty"`
	NativeProviderResult      *modelcatalog.NativeProviderResult `json:"native_provider_result,omitempty"`
	NativeWorkspaceResult     *NativeWorkspaceResult             `json:"native_workspace_result,omitempty"`
	NativeCatalogQueryResult  *NativeCatalogResult               `json:"native_catalog_query_result,omitempty"`
	NativeCatalogActionResult *NativeCatalogResult               `json:"native_catalog_action_result,omitempty"`
	PreferencesRevision       uint64                             `json:"preferences_revision"`
	Dialogue                  []DialogueMessage                  `json:"dialogue,omitempty"`
	DialogueMore              bool                               `json:"dialogue_more,omitempty"`
	DialogueIssue             string                             `json:"dialogue_issue,omitempty"`
	DialogueBusy              bool                               `json:"dialogue_busy,omitempty"`
	DialogueActive            bool                               `json:"dialogue_active,omitempty"`
	DialogueDispatch          *DialogueDispatch                  `json:"dialogue_dispatch,omitempty"`
	DialogueBootstrapResult   *DialogueDispatchResult            `json:"dialogue_bootstrap_result,omitempty"`
	DialogueControlResult     *DialogueControlResult             `json:"dialogue_control_result,omitempty"`
	DialogueTask              *DialogueTaskState                 `json:"dialogue_task,omitempty"`
	DialoguePeers             []DialoguePeer                     `json:"dialogue_peers,omitempty"`
	CheckResult               *BridgeCheckResult                 `json:"check_result,omitempty"`
	GoalResult                *BridgeGoalResult                  `json:"goal_result,omitempty"`
	GoalBusy                  bool                               `json:"goal_busy,omitempty"`
	DesktopNotifications      bool                               `json:"desktop_notifications,omitempty"`
	SupervisorRunning         bool                               `json:"supervisor_running"`
	TaskPlans                 []TaskPlanSummary                  `json:"task_plans,omitempty"`
	RequestRecoveries         []RequestRecoveryView              `json:"request_recoveries,omitempty"`
	RequestRecoveryResult     *RequestRecoveryResult             `json:"request_recovery_result,omitempty"`
	TaskPlanResult            *TaskPlanResult                    `json:"task_plan_result,omitempty"`
	Branch                    *BranchLink                        `json:"branch,omitempty"`
	BranchResult              *BranchResult                      `json:"branch_result,omitempty"`
	PendingOperation          string                             `json:"pending_operation,omitempty"`
	CatalogBusy               bool                               `json:"catalog_busy,omitempty"`
	ActionRecoveries          []RecoveredAction                  `json:"action_recoveries,omitempty"`
	ActionRecoveryIssue       string                             `json:"action_recovery_issue,omitempty"`
	ActionRecoveryTruncated   bool                               `json:"action_recovery_truncated,omitempty"`

	ReceiptBusy           bool                       `json:"receipt_busy,omitempty"`
	ReceiptResult         *ReceiptResult             `json:"receipt_result,omitempty"`
	ChatMemories          []ChatMemoryReceipt        `json:"chat_memories,omitempty"`
	ChatMemoryIssue       string                     `json:"chat_memory_issue,omitempty"`
	ChatMemoryResult      *ChatMemoryResult          `json:"chat_memory_result,omitempty"`
	PendingConnection     string                     `json:"pending_connection,omitempty"`
	UpdatesHaveOlder      bool                       `json:"updates_have_older,omitempty"`
	UpdatesHaveNewer      bool                       `json:"updates_have_newer,omitempty"`
	UpdateConversations   []BridgeUpdateConversation `json:"update_conversations,omitempty"`
	ChatUpdateResult      *BridgeUpdateResult        `json:"chat_update_result,omitempty"`
	ChatUpdates           []BridgeChatUpdate         `json:"chat_updates,omitempty"`
	ChatUpdatesIssue      string                     `json:"chat_updates_issue,omitempty"`
	ChatUpdatesTotal      int                        `json:"chat_updates_total,omitempty"`
	ChatChecks            []BridgeChatCheck          `json:"chat_checks,omitempty"`
	ChatChecksIssue       string                     `json:"chat_checks_issue,omitempty"`
	Foreground            bool                       `json:"foreground"`
	SessionRequest        *BridgeSessionRequest      `json:"session_request,omitempty"`
	RequestsRecovered     bool                       `json:"requests_recovered,omitempty"`
	RequestsIssue         string                     `json:"requests_issue,omitempty"`
	RequestsBusy          bool                       `json:"requests_busy,omitempty"` // another copy of the app holds this chat
	Sources               ComposerSources            `json:"sources"`
	SourcesResult         *ComposerResult            `json:"sources_result,omitempty"`
	Composer              ComposerSettings           `json:"composer"`
	ComposerResult        *ComposerResult            `json:"composer_result,omitempty"`
	Terminal              TerminalPreferencesState   `json:"terminal_preferences"`
	TerminalResult        *TerminalPreferencesResult `json:"terminal_preferences_result,omitempty"`
	Desktop               appconfig.DesktopSettings  `json:"desktop"`
	UploadResult          *BridgeUploadResult        `json:"upload_result,omitempty"`
	Mode                  string                     `json:"mode"`
	Panel                 *uisnapshot.Panel          `json:"panel,omitempty"`
	Activity              *workactivity.Trace        `json:"activity,omitempty"`
	Messages              []BridgeMessage            `json:"messages"`
	Commands              []BridgeCommand            `json:"commands"`
	Actions               []workhome.Action          `json:"actions"`
	Title                 string                     `json:"title"`
	Source                string                     `json:"source"`
	ConversationID        string                     `json:"conversation_id,omitempty"`
	Primary               bool                       `json:"primary"`
	PrimaryConversationID string                     `json:"primary_conversation_id,omitempty"`
	RecentConversations   []BridgeConversation       `json:"recent_conversations,omitempty"`
	RecentID              string                     `json:"recent_id,omitempty"`
	RecentIssue           string                     `json:"recent_issue,omitempty"`
	GoalID                string                     `json:"goal_id,omitempty"`
	WorkDetails           BridgeWorkDetails          `json:"work_details"`
	Provider              string                     `json:"provider,omitempty"`
	Model                 string                     `json:"model,omitempty"`
	Theme                 string                     `json:"theme"`
	Status                string                     `json:"status,omitempty"`
	StatusLine            []string                   `json:"status_line"`
	StatusLineEnabled     bool                       `json:"status_line_enabled"`
	Input                 string                     `json:"input,omitempty"`
	Running               bool                       `json:"running"`
	Cancelling            bool                       `json:"cancelling"`
	Elapsed               string                     `json:"elapsed,omitempty"`
	LoadingFrame          int                        `json:"loading_frame"`
	Queued                int                        `json:"queued"`
	Queue                 []BridgeQueuedRun          `json:"queue"`
	QueueResult           *BridgeQueueResult         `json:"queue_result,omitempty"`
	AgentActivity         []BridgeSpecialist         `json:"agent_activity,omitempty"`
	Specialists           []BridgeSpecialist         `json:"specialists,omitempty"`
	SpecialistResult      *BridgeSpecialistResult    `json:"specialist_result,omitempty"`
	GuidanceID            string                     `json:"guidance_id,omitempty"`
	StopID                string                     `json:"stop_id,omitempty"`
	ActiveBrowserSession  string                     `json:"active_browser_session,omitempty"`
	Home                  bool                       `json:"home"`
	FirstRun              bool                       `json:"first_run"`
	SupervisorNeedsStart  bool                       `json:"supervisor_needs_start"`
	Checks                []BridgeCheck              `json:"checks,omitempty"`
	ChecksIssue           string                     `json:"checks_issue,omitempty"`
	FollowingGoals        []BridgeFollowingGoal      `json:"following_goals,omitempty"`
	FollowingIssue        string                     `json:"following_issue,omitempty"`
	Overview              *workhome.Overview         `json:"overview,omitempty"`
	OverviewIssue         string                     `json:"overview_issue,omitempty"`
	External              *BridgeExternal            `json:"external,omitempty"`
	PendingApproval       *BridgeApproval            `json:"pending_approval,omitempty"`
	Notice                string                     `json:"notice,omitempty"`
	Destination           string                     `json:"destination,omitempty"`
}

type BridgeApproval struct {
	Kind         string `json:"kind"`
	ID           int    `json:"id"`
	Token        string `json:"token"`
	MessageIndex int    `json:"message_index"`
	// Remember is what "Always allow" covers; empty when this kind always asks
	// or has its own permission store.
	Remember string `json:"remember,omitempty"`
	Repeats  int    `json:"repeats,omitempty"`
	Page     bool   `json:"page,omitempty"`
	Never    string `json:"never,omitempty"`
	Target   string `json:"target,omitempty"`
	Reason   string `json:"reason,omitempty"`
	Picture  string `json:"picture,omitempty"`
}

// BridgeExternal asks the frontend to give the terminal to a process. The
// command is constructed by the canonical Go application paths.
type BridgeExternal struct {
	Kind    string   `json:"kind"`
	Program string   `json:"program"`
	Args    []string `json:"args"`
	Dir     string   `json:"dir,omitempty"`
	Env     []string `json:"env,omitempty"`
	Action  string   `json:"-"`
	ID      string   `json:"-"`
}

func bridgeExternal(kind, action, id string, command *exec.Cmd) *BridgeExternal {
	var environment []string
	for _, value := range command.Env {
		if strings.HasPrefix(value, "BAG_OF_NOIDS_STATE_DIR=") || strings.HasPrefix(value, "BAG_OF_NOIDS_CONFIG_DIR=") {
			environment = append(environment, value)
		}
	}
	return &BridgeExternal{Kind: kind, Program: command.Path, Args: append([]string(nil), command.Args[1:]...),
		Dir: command.Dir, Env: environment, Action: action, ID: id}
}

type BridgeMessage struct {
	Introduction    bool                `json:"introduction,omitempty"`
	RevisionID      string              `json:"revision_id,omitempty"`
	RunID           string              `json:"run_id,omitempty"`
	CreatedAt       time.Time           `json:"created_at,omitempty"`
	ReplyToUpdateID string              `json:"reply_to_update_id,omitempty"`
	InputIDs        []string            `json:"input_ids,omitempty"`
	Inputs          []string            `json:"inputs,omitempty"`
	Activity        *workactivity.Trace `json:"activity,omitempty"`
	Role            string              `json:"role"`
	Text            string              `json:"text"`
	Bundle          *BundleSummary      `json:"bundle,omitempty"`
	Result          *uisnapshot.Result  `json:"result,omitempty"`
}

type BridgeCommand struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Advanced    bool   `json:"advanced"`
	NeedsInput  bool   `json:"needs_input"`
}
type BridgeCheck struct {
	OfflineSlot string   `json:"offline_slot,omitempty"`
	Missed      string   `json:"missed,omitempty"`
	CatchUp     bool     `json:"catch_up,omitempty"`
	Kind        string   `json:"kind"`
	Timing      string   `json:"timing"`
	Late        bool     `json:"late"`
	ID          string   `json:"id"`
	Digest      string   `json:"digest"`
	Outcome     string   `json:"outcome"`
	Source      string   `json:"source"`
	WatchURL    string   `json:"watch_url,omitempty"`
	Prompt      string   `json:"prompt,omitempty"`
	Skill       string   `json:"skill,omitempty"`
	SkillID     string   `json:"skill_id,omitempty"`
	Connectors  []string `json:"connectors,omitempty"`
	Timezone    string   `json:"timezone"`
	Schedule    string   `json:"schedule"`
	NextDue     string   `json:"next_due,omitempty"`
	LastSuccess string   `json:"last_success,omitempty"`
	NextAction  string   `json:"next_action"`
	Issue       string   `json:"issue,omitempty"`
	EndsAt      string   `json:"ends_at,omitempty"`
	Enabled     bool     `json:"enabled"`
	Editable    bool     `json:"editable"`
	GoalID      string   `json:"goal_id,omitempty"`
	Title       string   `json:"title"`
	Health      string   `json:"health"`
	State       string   `json:"state"`
	Tone        string   `json:"tone"`
}

type BridgeFollowingGoal struct {
	ID           string `json:"id"`
	Title        string `json:"title"`
	Status       string `json:"status"`
	Outcome      string `json:"outcome,omitempty"`
	Digest       string `json:"digest,omitempty"`
	Source       string `json:"source,omitempty"`
	Controllable bool   `json:"controllable,omitempty"`
}

// BridgeWorkDetails contains selections for new requests and the latest
// retained result, including a failed run. It does not measure context usage
// or assert that a selected connector is authenticated or authorized.
type BridgeWorkDetails struct {
	BrowserSession string         `json:"browser_session,omitempty"`
	DesktopSession string         `json:"desktop_session,omitempty"`
	Mode           string         `json:"mode"`
	SnapshotID     string         `json:"snapshot_id,omitempty"`
	Attachments    []string       `json:"attachments"`
	ConnectorIDs   []string       `json:"connector_ids"`
	LatestBundle   *BundleSummary `json:"latest_bundle,omitempty"`
}

func (m Model) BridgeState() BridgeState {
	desktop := m.desktop
	desktop.IntroductionChat, desktop.Questions = nil, nil
	desktop.Shortcuts = m.desktop.ResolvedShortcuts()
	state := BridgeState{
		ContextInspectResult:     m.contextInspectResult,
		CanCorrectAction:         m.bridgeCanCorrectAction(),
		ReviewQueueResult:        m.reviewQueueResult,
		PersonalMemoryResult:     m.personalMemoryResult,
		NativeProviderResult:     m.nativeProviderResult,
		NativeWorkspaceResult:    m.nativeWorkspaceResult,
		NativeCatalogQueryResult: m.nativeCatalogQueryResult, NativeCatalogActionResult: m.nativeCatalogActionResult,
		PreferencesRevision: m.preferencesRevision,
		Dialogue:            m.dialogueMessages(), DialogueMore: m.dialogueMore, DialogueIssue: m.dialogueIssue,
		DialogueActive: m.conversationActive(), DialogueBusy: m.dialogueRouting != "" || len(m.dialogueQueue) > 0 || m.dialogueDispatch != nil,
		DialogueDispatch: m.dialogueDispatch, DialogueBootstrapResult: m.dialogueBootstrapResult, DialogueControlResult: m.dialogueControlResult,
		DialogueTask: m.dialogueTaskState(), DialoguePeers: append([]DialoguePeer(nil), m.dialoguePeers...),
		CatalogBusy: m.catalogSaving != 0,
		TaskPlans:   m.taskPlanSummaries(), TaskPlanResult: m.planResult, RequestRecoveries: m.requestRecoveryViews(), RequestRecoveryResult: m.requestRecoveryResult,
		Branch: m.branchLink, BranchResult: m.branchResult,
		ReceiptBusy: m.receiptBusy, ReceiptResult: m.receiptResult,
		ActionRecoveries: m.actionRecoveries, ActionRecoveryIssue: m.actionRecoveryIssue, ActionRecoveryTruncated: m.actionRecoveryTruncated,
		ChatMemories: append([]ChatMemoryReceipt(nil), m.chatMemories...), ChatMemoryIssue: m.chatMemoryIssue, ChatMemoryResult: m.chatMemoryResult,
		PendingConnection: m.pendingConnection(),
		UpdatesHaveOlder:  m.updatesHaveOlder, UpdatesHaveNewer: len(m.updatePageAnchors) > 0,
		UpdateConversations: append([]BridgeUpdateConversation(nil), m.updateConversations...),
		ChatUpdateResult:    m.chatUpdateResult, ChatUpdates: m.bridgeChatUpdates(), ChatUpdatesIssue: m.chatUpdatesIssue, ChatUpdatesTotal: m.chatUpdatesTotal,
		Foreground:            !m.background,
		SessionRequest:        m.sessionRequest,
		RequestsRecovered:     m.recoveryPending(),
		RequestsIssue:         m.requestsIssue,
		RequestsBusy:          m.requestsIssue == requestsBusyIssue,
		Desktop:               desktop,
		UploadResult:          m.bridgeUploadResult,
		Mode:                  "chat",
		Activity:              m.activity.Clone(),
		Messages:              make([]BridgeMessage, 0, len(m.messages)),
		Commands:              make([]BridgeCommand, 0),
		Actions:               m.config.Attention.Next(),
		Title:                 m.title,
		Source:                m.source,
		ConversationID:        m.conversation,
		Primary:               m.primary,
		PrimaryConversationID: m.primaryID,
		GoalID:                m.goalID,
		Provider:              m.modelStatus.Provider,
		Sources:               m.composerSourceSettings(),
		SourcesResult:         m.sourcesResult,
		Composer:              m.composerSettings(),
		ComposerResult:        m.composerResult,
		Terminal:              m.terminal,
		TerminalResult:        m.terminalResult,
		Model:                 m.modelStatus.Model,
		Theme:                 m.theme,
		Status:                m.status,
		StatusLine:            m.statusLineItems(),
		StatusLineEnabled:     m.statusLineEnabled,
		Input:                 m.input,
		Running:               m.running,
		Cancelling:            m.cancelling,
		Elapsed:               m.workElapsed(),
		LoadingFrame:          m.loadingFrame,
		Queued:                len(m.queue),
		Queue:                 make([]BridgeQueuedRun, 0, len(m.queue)),
		QueueResult:           m.bridgeQueueResult,
		Specialists:           m.bridgeSpecialists(),
		AgentActivity:         m.bridgeAgentActivity(),
		SpecialistResult:      m.bridgeSpecialistResult,
		Home:                  m.home,
		FirstRun:              m.firstRun,
		External:              m.bridgeExternal,
		Notice:                m.bridgeNotice,
	}
	for _, request := range m.requests.Requests {
		if task, ok := m.localConversationTask(request); ok && task.CanRevisePlan {
			state.CanRevisePlans = append(state.CanRevisePlans, request.ID)
		}
	}
	for _, item := range m.queue {
		state.Queue = append(state.Queue, BridgeQueuedRun{ReplyToUpdateID: item.options.ReplyToUpdateID, Interrupted: item.interrupted, CanResume: item.resume, AutoResume: item.autoResume, Needs: item.needs, Inputs: uploadNames(item.options.Uploads), ID: bridgeQueuedRunID(item), Text: item.prompt})
	}
	state.GuidanceID = m.bridgeGuidanceID()
	state.StopID = m.bridgeStopID()
	if m.running && m.activeRequest != "" {
		for _, request := range m.requests.Requests {
			if request.ID == m.activeRequest && request.State == "running" {
				var options RunOptions
				if json.Unmarshal(request.Options, &options) == nil {
					state.ActiveBrowserSession = options.BrowserSession
				}
				break
			}
		}
	}
	switch {
	case m.followupSaving:
		state.PendingOperation = "Saving agreement…"
	case m.recallChecking > 0 && m.section == "memory":
		state.PendingOperation = "Checking recall readiness…"
	case m.controlBusy:
		state.PendingOperation = "Processing request…"
	}
	state.WorkDetails = BridgeWorkDetails{
		BrowserSession: m.options.BrowserSession,
		DesktopSession: m.options.DesktopSession,
		Mode:           m.options.Mode, SnapshotID: m.snapshot,
		Attachments:  append([]string{}, m.options.Attachments...),
		ConnectorIDs: append([]string{}, m.options.ConnectorIDs...),
	}
	if m.lastBundle.Path != "" {
		bundle := cloneBundleSummary(m.lastBundle)
		state.WorkDetails.LatestBundle = &bundle
	}
	state.RecentConversations, state.RecentID = m.bridgeRecentConversations()
	state.RecentIssue = m.bridgeRecentIssue
	state.FollowingIssue = m.bridgeFollowingIssue
	state.ChecksIssue = m.checksIssue
	if m.bridgeFollowingIssue == "" {
		for _, record := range m.config.Goals {
			if record.Status == "active" || record.Status == "paused" {
				digest, _ := record.ReviewDigest()
				state.FollowingGoals = append(state.FollowingGoals, BridgeFollowingGoal{ID: record.ID, Title: singleLine(record.Title), Status: string(record.Status), Outcome: record.Context, Digest: digest, Source: record.SourcePath, Controllable: digest != "" && m.config.ReadGoalReview != nil && m.config.SetGoalStatusReviewed != nil && m.config.ListGoals != nil && m.config.ReadChecks != nil})
			}
		}
	}
	if !m.overview.At.IsZero() {
		copy := m.overview
		state.Overview = &copy
	}
	state.OverviewIssue = m.overviewIssue
	state.DesktopNotifications = m.config.DesktopNotifications
	state.CheckResult, state.SupervisorRunning = m.bridgeCheckResult, m.config.SupervisorRunning
	state.GoalResult = m.bridgeGoalResult
	state.GoalBusy = m.bridgeGoalBusy
	for _, check := range m.checks {
		digest, _ := check.Definition.PolicyDigest()
		state.Checks = append(state.Checks, BridgeCheck{Kind: check.Definition.ScheduleKind(), Timing: check.Definition.Timing(), Late: check.DueNow && check.NextDue.Before(time.Now().Truncate(time.Minute)), ID: check.ID, Digest: digest, GoalID: check.GoalID, Title: singleLine(check.Title), Outcome: check.Outcome, Health: check.HealthLine(), State: check.State, Tone: checkTone(check.State), Source: check.Definition.SourcePath, WatchURL: check.Definition.WatchURL, Connectors: append([]string(nil), check.Definition.ConnectorIDs...), Timezone: check.Definition.Timezone, Schedule: check.Definition.Schedule, NextDue: bridgeCheckTime(check.NextDue), LastSuccess: bridgeCheckTime(check.LastSuccess), NextAction: check.NextAction, Issue: check.Issue, EndsAt: bridgeCheckTime(check.Definition.EndsAt), Enabled: check.Enabled, Editable: check.Definition.GoalWatch || m.config.Controls != nil})
		row := &state.Checks[len(state.Checks)-1]
		row.Prompt = singleLine(check.Definition.Objective)
		if check.Definition.Routine != nil {
			row.Skill, row.SkillID = check.Definition.Routine.Name, check.Definition.Routine.Name
			if m.config.SkillTitle != nil {
				row.Skill = m.config.SkillTitle(row.SkillID, check.Definition.Routine.Revision)
			}
		}
		row.OfflineSlot, row.Missed, row.CatchUp = bridgeCheckTime(check.OfflineSlot), check.Definition.Missed, check.CatchUp
		if m.conversation != "" && check.Definition.OriginConversationID == m.conversation {
			state.ChatChecks = append(state.ChatChecks, BridgeChatCheck{ID: check.ID, Title: singleLine(check.Title), State: check.State, Issue: check.Issue, NextAction: check.NextAction, LastSuccess: bridgeCheckTime(check.LastSuccess), NextDue: bridgeCheckTime(check.NextDue), GapFrom: bridgeCheckTime(check.CoverageGap.From), GapTo: bridgeCheckTime(check.CoverageGap.To), Unsuccessful: check.Unsuccessful, Quiet: bridgeQuietChecks(m.chatQuiet[check.ID])})
		}
	}
	if m.checksIssue != "" {
		owned := len(state.ChatChecks) > 0
		if !owned && m.conversation != "" {
			for _, job := range m.config.Jobs {
				if job.OriginConversationID == m.conversation {
					owned = true
					break
				}
			}
		}
		if owned {
			state.ChatChecksIssue = "Check health could not refresh. Displayed states may be out of date."
		}
	}
	if !m.config.SupervisorRunning {
		for _, job := range m.config.Jobs {
			if job.Enabled {
				state.SupervisorNeedsStart = true
				break
			}
		}
	}
	for _, item := range m.messages {
		state.Messages = append(state.Messages, BridgeMessage{RevisionID: item.revisionID, RunID: item.runID, CreatedAt: item.createdAt, ReplyToUpdateID: item.replyToUpdateID, InputIDs: append([]string(nil), item.inputIDs...), Inputs: append([]string(nil), item.inputs...), Activity: item.activity.Clone(), Role: item.role, Text: item.text, Bundle: cloneBundlePointer(item.bundle), Result: item.result})
	}
	if intake := m.desktop.IntroductionChat; intake != nil && intake.ConversationID == m.conversation {
		state.Messages = append(state.Messages, BridgeMessage{Introduction: true, Role: "Bag of Noids", Text: intake.Greeting, CreatedAt: intake.StartedAt})
	}
	for _, question := range m.desktop.Questions {
		if question.ConversationID == m.conversation {
			state.Messages = append(state.Messages, BridgeMessage{Introduction: true, Role: "Bag of Noids", Text: question.Text, CreatedAt: question.At})
		}
	}
	for _, item := range m.availableCommandEntries() {
		state.Commands = append(state.Commands, BridgeCommand{
			Name: strings.TrimPrefix(item.command, "/"), Description: item.subtitle,
			Advanced: item.advanced, NeedsInput: item.kind == "command-input",
		})
	}
	if panel := m.bridgePanel(); panel != nil {
		panel.ID = bridgePanelID(*panel)
		state.Mode = "panel"
		state.Panel = panel
		destination := m.section
		if m.models != nil {
			destination = "model"
		} else if m.launcher {
			destination = m.launcherMode
		} else if m.section == "controls" {
			destination = m.controlFamily
		} else if m.section == "context" && m.contextWorkID == "" {
			destination = "knowledge"
		}
		if destination != "" {
			state.Destination = "/" + destination
		}
	}
	if m.interaction != nil {
		index := -1
		for i := len(m.messages) - 1; i >= 0; i-- {
			result := m.messages[i].result
			if result != nil && result.Kind == "approval" && m.messages[i].approvalID == m.interaction.ID {
				index = i
				break
			}
		}
		state.PendingApproval = &BridgeApproval{Kind: m.interaction.Kind, ID: m.interaction.ID, Token: m.bridgeApprovalToken(), MessageIndex: index, Remember: m.interaction.Remember, Repeats: m.interaction.Repeats, Page: m.interaction.Page, Never: m.interaction.Never, Target: m.interaction.Target, Reason: m.interaction.Reason, Picture: m.interaction.Picture}
	}
	return state
}

func bridgePanelID(panel uisnapshot.Panel) string {
	panel.ID = ""
	data, _ := json.Marshal(panel)
	if panel.ActionIdentity != "" {
		data = append(data, []byte("\x00"+panel.ActionIdentity)...)
	}
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

func (m Model) bridgeApprovalToken() string {
	if m.interaction == nil {
		return ""
	}
	digest, _ := workrun.InteractionDigest(*m.interaction)
	return fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprintf("%s:%d:%s", m.bridgeGuidanceID(), m.loadingRun, digest))))
}

// RespondBridgeApproval binds the decision to its run and exact preview, even
// when a later run reuses the same numeric interaction ID.
func (m Model) RespondBridgeApproval(id int, token string, approved bool, choices ...string) (tea.Model, tea.Cmd) {
	m.bridgeNotice = ""
	if m.interaction == nil || m.interaction.ID != id || token == "" || token != m.bridgeApprovalToken() {
		m.status = "This approval is no longer pending."
		m.bridgeNotice = m.status
		return m, nil
	}
	command := "/deny"
	if approved {
		command = "/approve"
	}
	if len(choices) > 0 && choices[0] != "" {
		valid := m.interaction.Kind == "file_access" && fileaccess.ValidChoice(choices[0]) || m.interaction.Kind == "schedule_change" && scheduleaccess.ValidChoice(choices[0]) || m.interaction.Kind == "mcp_call" && mcpaccess.ValidChoice(choices[0]) || m.interaction.Kind == "extension_call" && extensionaccess.ValidChoice(choices[0]) || m.interaction.Remember != "" && approvalgrant.ValidChoice(choices[0])
		never := choices[0] == approvalgrant.NeverChoice && m.interaction.Never != ""
		if len(choices) != 1 || !(approved && valid || !approved && never) {
			m.bridgeNotice = "Invalid permission choice for this review"
			return m, nil
		}
		command += " " + choices[0]
	}
	m.input = command
	return m.submitRunningInput()
}

// NavigateBridge switches desktop destinations without treating a navigation
// label as a user prompt. The caller confirms abandoning an unsaved form.
func (m Model) NavigateBridge(command string) (tea.Model, tea.Cmd) {
	m.bridgeNotice = ""
	scopedContext := false
	if fields := strings.Fields(command); len(fields) > 1 && fields[0] == "/context" {
		command, scopedContext = m.contextNavigation(command)
		if !scopedContext {
			m.bridgeNotice = "This answer's retained context is unavailable in the current conversation. Return to its original task and select it again."
			return m, nil
		}
	}
	switch command {
	case "/bag-of-noids", "/chat", "/knowledge", "/new", "/overview", "/goals", "/conversations", "/inbox", "/followup", "/history", "/memory", "/context", "/usage", "/data", "/data plan chats", "/recovery", "/connections", "/browser", "/computer", "/permissions", "/model", "/settings", "/help", "/search", "/routines", "/extensions", "/basket", "/laptops", "/noids":
	default:
		_, skill, one := strings.Cut(command, "/routines ") // one skill's page
		known := scopedContext || one && skillID.MatchString(skill)
		for _, entry := range m.availableCommandEntries() {
			known = known || (entry.command == command && entry.kind == "command")
		}
		if !known {
			return m, nil
		}
	}
	if command == "/bag-of-noids" && m.config.ManagedSessions && !m.controlBusy && !m.followupSaving && m.bridgeExternal == nil {
		if m.models != nil {
			m.closeModelPanel()
		}
		m.cancelControlBackground()
		if m.primary && m.conversation == m.primaryID {
			return m.NavigateBridge("/chat")
		}
		return m.openPrimaryConversation()
	}
	if m.config.ManagedSessions && (m.running && command != "/chat" && command != "/browser" && command != "/computer" && command != "/permissions" || m.pendingConnection() != "" && command != "/connections") && !m.controlBusy && !m.followupSaving && m.bridgeExternal == nil {
		if command == "/new" {
			m.requestSession(BridgeSessionRequest{New: true})
		} else {
			m.requestSession(BridgeSessionRequest{View: command})
		}
		return m, nil
	}
	if (m.running && command != "/chat" && command != "/browser" && command != "/computer" && command != "/permissions") || m.controlBusy || m.followupSaving || m.bridgeExternal != nil {
		m.status = "Finish or stop the current operation before switching views."
		m.bridgeNotice = m.status
		return m, nil
	}
	if m.models != nil {
		m.closeModelPanel()
	}
	m.cancelControlBackground()
	m.controlForm, m.followupForm, m.learningForm = nil, nil, nil
	m.controlPreviewReturn = nil
	m.controlReturnFollowup = false
	m.pendingBundleAction = nil
	m.section, m.launcher = "", false
	m.contextEditing, m.contextConfirm = false, false
	m.recallConfirm = ""
	if command == "/chat" {
		return m, nil
	}
	if command == "/bag-of-noids" {
		return m.openPrimaryConversation()
	}
	if command == "/conversations" {
		cmd := m.openConversationPicker()
		return m, cmd
	}
	if command == "/knowledge" {
		return m.openContext("", true)
	}
	if command == "/new" {
		// Desktop has no shell cwd to return to; keep its selected workspace.
		m.config.CurrentFolder = m.source
	}
	return m.runLocalCommand(command)
}

// SetBridgeInput synchronizes the React composer before an editor handoff.
func (m Model) SetBridgeInput(text string) Model {
	m.input = text
	return m
}

// FinishBridgeExternal returns to the same model after the frontend restores
// the terminal. The callback paths use canonical application services.
func (m Model) FinishBridgeExternal(failure string) (tea.Model, tea.Cmd) {
	job := m.bridgeExternal
	if job == nil {
		return m, nil
	}
	m.bridgeExternal = nil
	var err error
	if failure != "" {
		err = errors.New(failure)
	}
	switch job.Kind {
	case "editor":
		return m.updateComposerEditorDone(composerEditorDone{path: m.composerEditorPath, editor: composerEditor(), err: err})
	case "connector":
		return m.Update(connectorActionDone{action: job.Action, id: job.ID, err: err})
	case "control":
		return m.Update(controlExternalDone{Err: err})
	default:
		m.status = fmt.Sprintf("Unknown external action %q", job.Kind)
		return m, nil
	}
}

// SubmitText routes a complete frontend request through the canonical Work application
// command and run paths as pressing Enter in its native composer.
func (m Model) SubmitText(text string) (tea.Model, tea.Cmd) {
	if m.models != nil || m.launcher || m.section != "" || m.pendingBundleAction != nil {
		return m, nil
	}
	m.input = text
	if m.running {
		return m.submitRunningInput()
	}
	return m.submitComposerInput()
}
