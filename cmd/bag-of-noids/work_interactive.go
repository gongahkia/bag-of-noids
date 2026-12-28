package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/gongahkia/bag-of-noids/internal/filenav"
	"github.com/gongahkia/bag-of-noids/internal/names"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/atotto/clipboard"
	"github.com/gongahkia/bag-of-noids/internal/action"
	"github.com/gongahkia/bag-of-noids/internal/actionlog"
	"github.com/gongahkia/bag-of-noids/internal/agent"
	"github.com/gongahkia/bag-of-noids/internal/artifact"
	"github.com/gongahkia/bag-of-noids/internal/config"
	"github.com/gongahkia/bag-of-noids/internal/delivery"
	"github.com/gongahkia/bag-of-noids/internal/followup"
	"github.com/gongahkia/bag-of-noids/internal/goal"
	"github.com/gongahkia/bag-of-noids/internal/hostproc"
	"github.com/gongahkia/bag-of-noids/internal/inbox"
	"github.com/gongahkia/bag-of-noids/internal/jobs"
	"github.com/gongahkia/bag-of-noids/internal/learning"
	"github.com/gongahkia/bag-of-noids/internal/memory"
	"github.com/gongahkia/bag-of-noids/internal/personalization"
	"github.com/gongahkia/bag-of-noids/internal/sandbox"
	"github.com/gongahkia/bag-of-noids/internal/state"
	"github.com/gongahkia/bag-of-noids/internal/suggestion"
	"github.com/gongahkia/bag-of-noids/internal/telemetry"
	"github.com/gongahkia/bag-of-noids/internal/uisnapshot"
	sharedusage "github.com/gongahkia/bag-of-noids/internal/usage"
	"github.com/gongahkia/bag-of-noids/internal/workapp"
	"github.com/gongahkia/bag-of-noids/internal/workhistory"
	"github.com/gongahkia/bag-of-noids/internal/workhome"
	"github.com/gongahkia/bag-of-noids/internal/workrun"
	"github.com/gongahkia/bag-of-noids/internal/worksession"
	"github.com/gongahkia/bag-of-noids/internal/workspace"
)

func workInteractive() error {
	return workInteractiveConversation("")
}

func workInteractiveConversation(startConversationID string) error {
	return workInteractiveConversationForGoal(startConversationID, "")
}

func workInteractiveGoal(goalID string) error {
	return workInteractiveConversationForGoal("", goalID)
}

func workInteractiveConversationForGoal(startConversationID, goalID string) error {
	workingDirectory, err := os.Getwd()
	if err != nil {
		return err
	}
	originalWorkingDirectory := workingDirectory
	backend := os.Getenv("BAG_OF_NOIDS_UI_BACKEND") == "1"
	if !backend {
		if goalID != "" {
			return errors.New("open this goal in the browser app")
		}
		if startConversationID != "" {
			return errors.New("open retained chats in the browser app")
		}
		return errors.New("start the browser app with make run")
	}
	stateDir, err := state.ResolveDir(os.Getenv("BAG_OF_NOIDS_STATE_DIR"))
	if err != nil {
		return err
	}
	if os.Getenv("BAG_OF_NOIDS_UI_SESSION_HOST") == "1" && os.Getenv("BAG_OF_NOIDS_UI_START_SOURCE") != "" {
		source, sourceErr := filepath.EvalSymlinks(os.Getenv("BAG_OF_NOIDS_UI_START_SOURCE"))
		if sourceErr != nil {
			return sourceErr
		}
		info, sourceErr := os.Stat(source)
		if sourceErr != nil {
			return sourceErr
		}
		if !info.IsDir() {
			return errors.New("the chat workspace is not a directory")
		}
		workingDirectory = source
	}
	goalStore, err := goal.Open(stateDir)
	if err != nil {
		return err
	}
	var goalTitle string
	if goalID != "" {
		currentGoal, loadErr := goalStore.Load(goalID)
		if loadErr != nil {
			return loadErr
		}
		if currentGoal.Status != goal.Active {
			return fmt.Errorf("goal %s is %s; resume it before chatting", goalID, currentGoal.Status)
		}
		workingDirectory = currentGoal.SourcePath
		goalTitle = currentGoal.Title
		startConversationID = currentGoal.ConversationID
	}
	sessions, err := worksession.Open(stateDir)
	if err != nil {
		return err
	}
	history, err := workhistory.Open(stateDir)
	if err != nil {
		return err
	}
	deliveryStore, err := delivery.Open(stateDir)
	if err != nil {
		return err
	}
	learningStore, err := learning.Open(stateDir)
	if err != nil {
		return err
	}
	conversations, err := sessions.List(8)
	if err != nil {
		return err
	}
	if startConversationID != "" {
		found := false
		for _, conversation := range conversations {
			found = found || conversation.ID == startConversationID
		}
		if !found {
			conversation, loadErr := sessions.Load(startConversationID)
			if loadErr != nil {
				return loadErr
			}
			conversations = append([]worksession.Conversation{conversation}, conversations...)
		}
	}
	jobStore, err := jobs.Open(stateDir)
	if err != nil {
		return err
	}
	definitions, err := jobStore.List()
	if err != nil {
		return err
	}
	supervisorRunning := false
	for _, definition := range definitions {
		if definition.Enabled {
			supervisorRunning = jobSupervisorRequest("health", io.Discard) == nil
			break
		}
	}
	inboxStore, err := inbox.Open(stateDir)
	if err != nil {
		return err
	}
	inboxEntries, err := inboxStore.List(false, 20)
	if err != nil {
		return err
	}
	goals, err := goalStore.List()
	if err != nil {
		return err
	}
	attention, err := workhome.Read(stateDir, goals, inboxEntries)
	if err != nil {
		return err
	}
	settings, err := loadSettings()
	if err != nil {
		return err
	}
	settingsStore, err := config.DefaultStore()
	if err != nil {
		return err
	}
	nativeProviders := &nativeProviderBackend{settings: settingsStore, stateDir: stateDir}
	connections := &connectionControls{stateDir: stateDir}
	application := workapp.New(workapp.Config{
		Replied: func(conversation, message, reply string) {
			tellPlugins(stateDir, "reply", map[string]string{"chat": conversation, "message": message, "reply": reply})
			go func() { _ = checkHistoryAhead(context.Background(), stateDir, conversation) }() // best effort: the next reply checks whatever is left
		},
		MaintainHistory:          func(ctx context.Context) error { return runSummaryMaintenance(ctx, stateDir) },
		CaptureConversationInput: captureConversationAdmission,
		ReviewRequestAccess:      reviewRequestAccess,
		CanResumeWork: func(source, conversation, id, text string) bool {
			saved, _, err := workrun.ReadSavedWork(stateDir, conversation, id)
			return err == nil && workrun.SameSource(source, saved.Source) && saved.Objective == strings.TrimSpace(text)
		},
		ResumeNeeds:       func(options workapp.RunOptions) string { return interruptedTaskNeeds(stateDir, options) },
		RouteConversation: routeInteractiveConversation(stateDir),
		BindConversationTask: func(parent, turn, source string, revision uint64) (worksession.DialogueTurn, worksession.Conversation, bool, error) {
			release, err := state.Guard(stateDir, false)
			if err != nil {
				return worksession.DialogueTurn{}, worksession.Conversation{}, false, err
			}
			defer release()
			return sessions.BindDialogueTask(parent, turn, source, revision, time.Now())
		},
		ComposerSources: func() ([]workapp.ComposerSource, error) { return connections.composerSources(settingsStore) },
		SelectComposerSources: func(id string, expected, ids []string) error {
			return selectComposerSources(settingsStore, stateDir, id, expected, ids)
		},
		SaveConnections: func(id string, ids []string) error {
			release, err := state.Guard(stateDir, false)
			if err != nil {
				return err
			}
			defer release()
			selected := append([]string{}, ids...)
			prior, err := sessions.LoadPreferences(id)
			if err != nil {
				return err
			}
			next := prior
			next.ConnectorIDs = &selected
			return sessions.SavePreferences(id, next, &prior)
		},
		Desktop: settings.Desktop,
		ReadTerminal: func() (config.TerminalPreferences, bool, error) {
			current, err := settingsStore.Load()
			return current.TerminalPreferences(), current.TUI.Preferences != nil, err
		},
		SaveTerminal:   settingsStore.UpdateTerminalPreferences,
		ImportTerminal: settingsStore.ImportTerminalPreferences,
		ReadDesktop: func() (config.DesktopSettings, error) {
			current, err := settingsStore.Load()
			return current.Desktop, err
		},
		NativeProviders: nativeProviders.Apply,
		ReviewQueue:     func(action suggestion.QueueAction) suggestion.QueueResult { return applyReviewQueue(stateDir, action) },
		PersonalMemory: func(action personalization.CatalogAction) personalization.CatalogResult {
			release, err := state.Guard(stateDir, false)
			if err != nil {
				return personalization.CatalogResult{RequestID: action.RequestID, Error: err.Error()}
			}
			defer release()
			if strings.HasPrefix(action.Action, "intro_") {
				return introductionAction(stateDir, settingsStore, action)
			}
			return personalization.ApplyMemoryCatalog(stateDir, action)
		},
		Models:              workModelPanel(settingsStore, stateDir),
		ComposerModels:      func() ([]workapp.ComposerModel, error) { return workComposerModels(settingsStore, stateDir) },
		SelectComposerModel: workModelDefaults{settings: settingsStore}.SetDefaults,
		SaveAutoModel: func(next config.AutoModel) error {
			return settingsStore.Update(func(settings *config.Settings) error { settings.Desktop.AutoModel = next; return nil })
		},
		SelectedModel: func() (string, string, error) {
			current, err := settingsStore.Load()
			selected := current.ChatDefaults()
			return selected.Provider, selected.Model, err
		},
		ModelStatus: func() (workapp.ModelStatus, error) {
			return currentWorkModelStatus(settingsStore, stateDir)
		},
		Live:                     true,
		BridgeMode:               backend,
		ManagedSessions:          os.Getenv("BAG_OF_NOIDS_UI_SESSION_HOST") == "1",
		StartNew:                 os.Getenv("BAG_OF_NOIDS_UI_BOOT_MODE") == "new",
		StartView:                os.Getenv("BAG_OF_NOIDS_UI_BOOT_MODE") == "view",
		ViewOriginConversationID: os.Getenv("BAG_OF_NOIDS_UI_VIEW_ORIGIN"),
		InitialTitle:             goalTitle,
		GoalID:                   goalID,
		CurrentFolder:            workingDirectory, Conversations: conversations, Jobs: definitions, SupervisorRunning: supervisorRunning, Inbox: inboxEntries, Goals: goals, Attention: attention,
		RefreshAttention: func() (workhome.Attention, error) {
			freshGoals, err := goalStore.List()
			if err != nil {
				return workhome.Attention{}, err
			}
			freshInbox, err := inboxStore.List(false, 20)
			if err != nil {
				return workhome.Attention{}, err
			}
			return workhome.Read(stateDir, freshGoals, freshInbox)
		},
		ListGoals: goalStore.List,
		ReadGoalReview: func(id string) (goal.Record, goal.Plan, error) {
			record, err := goalStore.Load(id)
			if err != nil {
				return record, goal.Plan{}, err
			}
			plan, err := goalStore.LoadPlan(id)
			return record, plan, err
		},
		SetGoalStatusReviewed: func(id string, status goal.Status, digest string) (goal.Record, error) {
			release, err := state.Guard(stateDir, false)
			if err != nil {
				return goal.Record{}, err
			}
			defer release()
			return goalStore.SetStatusReviewed(id, status, digest)
		},
		SelectGoal: func(id string) (workapp.GoalState, error) {
			record, err := goalStore.Load(id)
			if err != nil {
				return workapp.GoalState{}, err
			}
			if record.Status != goal.Active {
				return workapp.GoalState{}, fmt.Errorf("goal %s is %s", id, record.Status)
			}
			goalID = id
			return workapp.GoalState{Title: record.Title, SourcePath: record.SourcePath, ConversationID: record.ConversationID}, nil
		},
		ClearGoal: func() { goalID = "" },
		ResetPrivateState: func() (workapp.GoalState, error) {
			goalID = ""
			source := originalWorkingDirectory
			if info, err := os.Stat(source); err != nil || !info.IsDir() {
				source = filepath.Join(stateDir, names.Data(stateDir), "empty-workspace")
				if err = os.MkdirAll(source, 0700); err != nil {
					return workapp.GoalState{}, err
				}
			}
			return workapp.GoalState{SourcePath: source, Title: "Work in " + filepath.Base(source)}, nil
		},
		AgendaAction: func(arguments []string) (string, error) {
			if goalID != "" {
				arguments = append(append([]string(nil), arguments...), "--goal", goalID)
			}
			var output bytes.Buffer
			err := goalAgendaCommand(goalStore, arguments, &output)
			return strings.TrimSpace(output.String()), err
		},
		PlanAction: func(command string) (string, error) {
			if goalID == "" {
				return "", errors.New("select an active goal with /goals before using /plan")
			}
			return workTUIPlanAction(goalStore, goalID, command)
		},
		PlanResult: func(command string) (*uisnapshot.Result, error) { return workPlanResult(goalStore, goalID, command) },
		ActivityAction: func() (string, error) {
			var output bytes.Buffer
			err := renderWorkTUIActivity(stateDir, goalID, &output)
			return strings.TrimSpace(output.String()), err
		},
		ActivityResult: func() (*uisnapshot.Result, error) { return workActivityResult(stateDir, goalID) },
		NotificationAction: func(arguments []string) (string, error) {
			if goalID == "" {
				return "", errors.New("select an active goal with /goals before using /notifications")
			}
			var output bytes.Buffer
			err := goalNotificationsCommand(goalStore, append([]string{goalID}, arguments...), &output)
			return strings.TrimSpace(output.String()), err
		},
		SuggestionAction: func(arguments []string) (string, error) {
			var output bytes.Buffer
			err := suggestionCommand(arguments, &output)
			return strings.TrimSpace(output.String()), err
		},
		MemoryAction: func(arguments []string) (string, error) {
			if goalID != "" && len(arguments) > 0 && (arguments[0] == "add" || arguments[0] == "list" || arguments[0] == "search") {
				hasGoal := false
				for _, argument := range arguments {
					if argument == "--goal" || strings.HasPrefix(argument, "--goal=") {
						hasGoal = true
						break
					}
				}
				if !hasGoal {
					arguments = append([]string{arguments[0], "--goal", goalID}, arguments[1:]...)
				}
			}
			var output bytes.Buffer
			err := memoryCommand(arguments, &output)
			return strings.TrimSpace(output.String()), err
		},
		MemoryResult: func(arguments []string) (*uisnapshot.Result, error) {
			return workMemoryResult(stateDir, goalID, arguments)
		},
		ReadChatMemories: func(conversationID, activeGoal string) ([]memory.Record, error) {
			store, err := memory.Open(stateDir)
			if err != nil {
				return nil, err
			}
			records, err := store.List(activeGoal, false)
			if err != nil && memory.ReadWarning(err) == "" {
				return nil, err
			}
			var owned []memory.Record
			for _, record := range records {
				if record.Origin != nil && record.Origin.ConversationID == conversationID {
					owned = append(owned, record)
				}
			}
			return owned, err
		},
		ReviewChatMemory: func(a workapp.ChatMemoryAction, activeGoal string) error {
			release, err := state.Guard(stateDir, false)
			if err != nil {
				return err
			}
			defer release()
			store, err := memory.Open(stateDir)
			if err != nil {
				return err
			}
			return store.ReviewChat(a.ID, a.ConversationID, activeGoal, a.Updated, a.Action, a.Text)
		},
		RecallStatus:               func(ctx context.Context) (workapp.RecallStatus, error) { return workRecallStatus(ctx, stateDir) },
		ConfigureHistoryEmbeddings: configureHistoryEmbeddings, ConfigureRecall: configureWorkRecall,
		ConfigureMemorySynthesis: func(mode string) error {
			return settingsStore.Update(func(settings *config.Settings) error { settings.Desktop.MemorySynthesis = mode; return nil })
		},
		ConfigureChatLearning: func(enabled bool) error {
			return settingsStore.Update(func(settings *config.Settings) error { settings.Desktop.LearnFromChats = &enabled; return nil })
		},
		ConfigureChatHistory: func(enabled bool) error {
			return settingsStore.Update(func(settings *config.Settings) error { settings.Desktop.ReferToChats = &enabled; return nil })
		},
		ReadContext: func(workID, activeGoal string) (workapp.ContextState, error) {
			return readWorkContext(stateDir, workID, activeGoal)
		},
		ChangeKnowledge: func(id, action, text, activeGoal, revision string) (string, error) {
			return changeWorkKnowledge(stateDir, id, action, text, activeGoal, revision)
		},
		SaveFollowup:         func(draft followup.Draft) (goal.Record, jobs.Definition, error) { return saveFollowup(stateDir, draft) },
		ReadChecks:           func() ([]workhome.Check, bool, error) { return readFollowupChecks(stateDir) },
		DesktopNotifications: settings.Notifications.Desktop,
		SetCheckEnabled: func(id string, enabled bool, expected string) error {
			release, err := state.Guard(stateDir, false)
			if err != nil {
				return err
			}
			defer release()
			store, err := jobs.Open(stateDir)
			if err != nil {
				return err
			}
			_, err = store.SetEnabledReviewed(id, enabled, expected)
			return err
		},
		ReadQuietChecks: func(jobID string) (jobs.QuietAudit, error) {
			store, err := jobs.Open(stateDir)
			if err != nil {
				return jobs.QuietAudit{}, err
			}
			return store.QuietWatchAudit(jobID, 50)
		},
		ReviewQuietCheck: func(jobID, attemptID, verdict, note, revision string) error {
			release, err := state.Guard(stateDir, false)
			if err != nil {
				return err
			}
			defer release()
			store, err := jobs.Open(stateDir)
			if err != nil {
				return err
			}
			_, err = store.ReviewQuietWatchReviewed(jobID, attemptID, verdict, note, revision, time.Now())
			return err
		},
		InboxStore:         &inboxStore,
		StartSupervisor:    func() error { return startLocalSupervisor(stateDir) },
		PilotAction:        workPilotResult,
		Controls:           workControlsWithConnections(stateDir, connections),
		SkillTitle:         skillTitles(stateDir),
		PendingConnection:  connections.signIn.Pending,
		ReadOverview:       func(ctx context.Context) (workhome.Overview, error) { return readEverydayOverview(ctx, stateDir) },
		ControlCommand:     func(args []string) *exec.Cmd { return overviewTerminalCommand(stateDir, args) },
		BeforeLocalCommand: func() (func(), error) { return state.Guard(stateDir, false) },
		NoteAction:         func(command string) (string, error) { return workTUINoteAction(command, goalID) },
		NoteResult:         func(command string) (*uisnapshot.Result, error) { return workNoteResult(goalID, command) },
		SkillAction:        workTUISkillAction,
		SkillResult:        workSkillResult,
		FileNavigation: func(operation, path, conversation, source string) (filenav.State, error) {
			return fileNavigation(settingsStore, conversation, source, operation, path)
		},
		ResolveSource: func(path string) (string, error) {
			if !filepath.IsAbs(path) {
				path = filepath.Join(workingDirectory, path)
			}
			root, err := workspace.Open(path)
			if err != nil {
				return "", err
			}
			return root.Path(), nil
		},
		ConnectorChoices: func() []string {
			current, loadErr := settingsStore.Load()
			if loadErr != nil {
				return nil
			}
			ids := make([]string, 0, len(current.Connectors))
			for _, descriptor := range current.Connectors {
				ids = append(ids, descriptor.ID)
			}
			return ids
		},
		ConnectorAction: workTUIConnectorAction,
		ConnectorCommand: func(args []string) *exec.Cmd {
			command := workTUIConnectorCommand(args)
			if command != nil {
				command.Env = append(os.Environ(), "BAG_OF_NOIDS_STATE_DIR="+stateDir)
			}
			return command
		},
		BundleAction: workTUIBundleAction(stateDir),
		ValidateUploads: func(source string, paths, uploads []string) error {
			_, _, err := loadWorkPromptAttachments(source, paths, uploads)
			return err
		},
		ReviewBundle: func(path string) (*uisnapshot.Result, error) { return workReviewResult(stateDir, path) },
		CheckReceipt: workReceiptChecker(stateDir),
		ReadActionRecoveries: func(owner string) ([]actionlog.Entry, error) {
			journal, err := actionlog.Open(stateDir)
			if err != nil {
				return nil, err
			}
			entries, err := journal.List("")
			if err != nil {
				return nil, err
			}
			var owned []actionlog.Entry
			for _, entry := range entries {
				if entry.ConversationID == owner {
					owned = append(owned, entry)
				}
			}
			return owned, nil
		},
		ListConversations: func() ([]worksession.Conversation, error) {
			page, err := sessions.PageConversations(worksession.ConversationQuery{})
			if err != nil {
				return nil, err
			}
			if page.Incomplete || page.Skipped > 0 {
				return nil, errors.New("some conversations could not be read; open Conversations to inspect the available history")
			}
			items := make([]worksession.Conversation, 0, len(page.Items))
			for _, item := range page.Items {
				items = append(items, worksession.Conversation{ID: item.ID, Title: item.Title, SourcePath: item.Source, UpdatedAt: item.UpdatedAt, Pinned: item.Pinned, Archived: item.Archived})
			}
			return items, nil
		},
		QueryConversations: sessions.PageConversationsContext,
		OrganizeConversation: func(change worksession.ConversationChange) (worksession.Conversation, error) {
			release, err := state.Guard(stateDir, false)
			if err != nil {
				return worksession.Conversation{}, err
			}
			defer release()
			return sessions.OrganizeConversation(change)
		},
		PreparePlan: func(ctx context.Context, r worksession.Request) (worksession.PlanContent, error) {
			return prepareDesktopTaskPlan(ctx, stateDir, r)
		},
		RevisePlan: func(ctx context.Context, r worksession.Request) (worksession.PlanContent, error) {
			return reviseDesktopTaskPlan(ctx, stateDir, r)
		},
		ForkDialogueConversation: func(parent, turn string, revision uint64, request string) (worksession.Conversation, error) {
			release, err := state.Guard(stateDir, false)
			if err != nil {
				return worksession.Conversation{}, err
			}
			defer release()
			return sessions.ForkDialogueOnce(parent, turn, revision, request, time.Now())
		},
		ForkConversation: func(parent, revision, run, request string) (worksession.Conversation, error) {
			release, err := state.Guard(stateDir, false)
			if err != nil {
				return worksession.Conversation{}, err
			}
			defer release()
			return sessions.ForkChatOnce(parent, revision, run, request, time.Now())
		},
		LoadConversation: func(conversationID string) (workapp.ConversationState, error) {
			restored, err := loadWorkTUIConversation(sessions, conversationID)
			if err != nil {
				return restored, err
			}
			currentGoals, err := goalStore.List()
			if err != nil {
				return workapp.ConversationState{}, err
			}
			goalID = ""
			for _, record := range currentGoals {
				if record.ConversationID == conversationID {
					goalID = record.ID
					break
				}
			}
			return restored, nil
		},
		LoadConversationOptions: func(conversationID string) (workapp.RunOptions, error) {
			return loadWorkTUIConversationOptions(sessions, conversationID)
		},
		StartConversationID: startConversationID,
		LastConversation:    sessions.Active,
		PrimaryConversation: sessions.Primary,
		EnsureMainConversation: func(source string) (string, error) {
			release, err := state.Guard(stateDir, false)
			if err != nil {
				return "", err
			}
			defer release()
			chat, err := sessions.EnsurePrimary(source, time.Now())
			return chat.ID, err
		},
		RememberConversation: func(id string) error {
			release, err := state.Guard(stateDir, false)
			if err != nil {
				return err
			}
			defer release()
			return sessions.SetActive(id)
		},
		CreateConversation: func(source string) (worksession.Conversation, error) {
			release, err := state.Guard(stateDir, false)
			if err != nil {
				return worksession.Conversation{}, err
			}
			defer release()
			return sessions.CreateChat(source, time.Now())
		},
		FirstRun: settings.ChatDefaults().Provider == "" && len(conversations) == 0,
		JobAction: func(arguments []string) (string, error) {
			release, err := state.Guard(stateDir, false)
			if err != nil {
				return "", err
			}
			defer release()
			return workTUIJobAction(arguments)
		},
		RefreshJobs: jobStore.List,
		InboxAction: func(arguments []string) (string, error) {
			var output bytes.Buffer
			err := inboxCommand(arguments, &output)
			return strings.TrimSpace(output.String()), err
		},
		RefreshInbox: func() ([]inbox.Entry, error) {
			return inboxStore.List(false, 20)
		},
		Run: func(source, conversationID, prompt string, options workapp.RunOptions) workapp.RunResult {
			if options.DialogueParent != "" || options.DialogueTurn != "" {
				// Validate delegated ownership and scope inside the native execution
				// boundary, after its non-executing source-setup preflight.
				return runInteractiveWorkGoal(source, conversationID, prompt, stateDir, options, goal.Record{})
			}
			// runInteractiveWorkGoal owns the run's data lease and releases it
			// before reviewed maintenance. Do not wrap it in a second lease.
			if goalID != "" {
				currentGoal, loadErr := goalStore.Load(goalID)
				if loadErr != nil {
					return workapp.RunResult{Error: loadErr.Error()}
				}
				if currentGoal.Status != goal.Active {
					return workapp.RunResult{Error: fmt.Sprintf("goal %s is %s", goalID, currentGoal.Status)}
				}
				if source != currentGoal.SourcePath || (conversationID != "" && currentGoal.ConversationID != "" && conversationID != currentGoal.ConversationID) {
					return workapp.RunResult{Error: "this chat is bound to its goal workspace and conversation; use bag-of-noids to work elsewhere"}
				}
				result := runInteractiveWorkGoal(currentGoal.SourcePath, currentGoal.ConversationID, prompt, stateDir, options, currentGoal)
				if result.ConversationID != "" {
					release, guardErr := state.Guard(stateDir, false)
					if guardErr != nil {
						result.Error = guardErr.Error()
						return result
					}
					defer release()
					if _, attachErr := goalStore.AttachConversation(goalID, result.ConversationID); attachErr != nil && result.Error == "" {
						result.Error = attachErr.Error()
					}
				}
				return result
			}
			return runInteractiveWork(source, conversationID, prompt, stateDir, options)
		},
		MoveBack: func(conversationID string) (string, error) {
			conversation, err := sessions.Load(conversationID)
			if err != nil {
				return "", err
			}
			revision, err := sessions.LoadRevision(conversationID, conversation.HeadRevision)
			if err != nil {
				return "", err
			}
			if revision.ParentRevisionID == "" {
				return "", errors.New("already at the first revision")
			}
			moved, err := sessions.MoveHead(conversationID, revision.ParentRevisionID)
			if err != nil {
				return "", err
			}
			return "Moved back to " + moved.HeadRevision + ". Your newer branch is still retained.", nil
		},
		MoveForward: func(conversationID string) (string, error) {
			conversation, err := sessions.Load(conversationID)
			if err != nil {
				return "", err
			}
			children, err := sessions.Children(conversationID, conversation.HeadRevision)
			if err != nil {
				return "", err
			}
			if len(children) == 0 {
				return "", errors.New("there is no forward revision")
			}
			if len(children) > 1 {
				var choices []string
				for _, child := range children {
					choices = append(choices, child.ID+" — "+firstLine(child.Objective))
				}
				return "", errors.New("choose a branch from History:\n" + strings.Join(choices, "\n"))
			}
			moved, err := sessions.MoveHead(conversationID, children[0].ID)
			if err != nil {
				return "", err
			}
			return "Moved forward to " + moved.HeadRevision + ".", nil
		},
		MoveToRevision: func(conversationID, revisionID string) (string, error) {
			conversation, err := sessions.Load(conversationID)
			if err != nil {
				return "", err
			}
			children, err := sessions.Children(conversationID, conversation.HeadRevision)
			if err != nil {
				return "", err
			}
			for _, child := range children {
				if child.ID == revisionID {
					moved, moveErr := sessions.MoveHead(conversationID, revisionID)
					if moveErr != nil {
						return "", moveErr
					}
					return "Moved forward to " + moved.HeadRevision + ".", nil
				}
			}
			return "", errors.New("selected revision is not a child of the current head")
		},
		HistoryStore:  &history,
		DeliveryStore: &deliveryStore,
		LearningStore: &learningStore,
		SessionStore:  &sessions,
		FeedbackAction: func(workID string, arguments []string) (string, error) {
			return workFeedbackTUIAction(stateDir, workID, arguments)
		},
		Inspect:           inspectWorkTUITopic,
		DoctorResult:      func() (*uisnapshot.Result, error) { return doctorResult(nil) },
		Copy:              clipboard.WriteAll,
		Theme:             settings.Theme,
		SetTheme:          saveTheme,
		ReadTheme:         func() (string, error) { current, err := loadSettings(); return current.Theme, err },
		StatusLine:        settings.TUI.StatusLine,
		StatusLineEnabled: settings.TUI.StatusLineEnabled,
		SetStatusLine:     saveWorkStatusLine(settingsStore),
	})
	return runUIBridge(application)
}

func workTUIConnectorAction(arguments []string) (string, error) {
	var output bytes.Buffer
	err := connectorCommandWithIO(arguments, os.Stdin, &output)
	return strings.TrimSpace(output.String()), err
}

func workTUIJobAction(arguments []string) (string, error) {
	var output bytes.Buffer
	err := jobCommand(arguments, &output)
	return strings.TrimSpace(output.String()), err
}

func workTUIConnectorCommand(arguments []string) *exec.Cmd {
	command := hostproc.Command(os.Args[0], append([]string{"provider", "connector"}, arguments...)...)
	command.Stdin = os.Stdin
	command.Stdout = os.Stdout
	command.Stderr = os.Stderr
	return command
}

func runInteractiveWork(source, conversationID, prompt, stateDir string, options workapp.RunOptions) workapp.RunResult {
	return runInteractiveWorkGoal(source, conversationID, prompt, stateDir, options, goal.Record{})
}

func runInteractiveWorkGoal(source, conversationID, prompt, stateDir string, options workapp.RunOptions, currentGoal goal.Record) workapp.RunResult {
	release, guardErr := state.Guard(stateDir, false)
	if guardErr != nil {
		return workapp.RunResult{Error: guardErr.Error()}
	}
	releaseProfile := sync.OnceFunc(release)
	defer releaseProfile()
	requestedAt := time.Now()
	ctx := options.Context
	if ctx == nil {
		ctx = context.Background()
	}
	ctx = sharedusage.WithState(sharedusage.WithCategory(ctx, "chat"), stateDir)
	if failure := sourcePreparationFailure(stateDir, source, conversationID, prompt, options); failure != nil {
		return *failure
	}
	dialogue, dialogueGoal, err := resolveDialogueExecution(stateDir, source, conversationID, prompt, options)
	if err != nil {
		return workapp.RunResult{Error: err.Error()}
	}
	if dialogue != nil {
		currentGoal = dialogueGoal
	}
	reference := requestedAt
	var recent []workrun.ConversationMessage
	if dialogue != nil {
		reference = dialogue.BeforeTime
		recent = dialogue.Recent
	}
	if target, matched := requestedBrowserPage(prompt, options, recent); matched {
		return openRequestedBrowserPage(ctx, stateDir, conversationID, target)
	}
	if preset, matched := requestedConnectionSetup(prompt, options); matched {
		return openRequestedConnection(stateDir, conversationID, preset)
	}
	if reminder, err, matched := requestedReminder(prompt, options, reference); matched {
		if err != nil {
			return workapp.RunResult{ApplicationOnly: true, FinalText: err.Error()}
		}
		return runRequestedReminder(ctx, stateDir, source, conversationID, options, reminder)
	}
	var mode action.Mode
	var contract artifact.Contract
	var decisionOrigin, decisionReason, resumeID string
	if options.ResumeCheckpoint {
		saved, _, err := workrun.ReadSavedWork(stateDir, conversationID, options.RuntimeRequestID)
		if err != nil || !workrun.SameSource(source, saved.Source) || saved.Objective != strings.TrimSpace(prompt) {
			return workapp.RunResult{ResumeRejected: true, Error: "The saved checkpoint is unavailable or the original scope changed."}
		}
		mode, contract, decisionOrigin, decisionReason, resumeID = saved.Mode, saved.Contract, saved.DecisionOrigin, saved.DecisionReason, saved.Run
		requestedAt = saved.RequestedAt
	} else {
		var paths []string
		var toolHint string
		if dialogue != nil {
			toolHint = dialogue.WorkToolHint
		}
		mode, paths, decisionOrigin, decisionReason, err = resolveInteractiveWork(ctx, prompt, options, toolHint)
		if err != nil {
			return workapp.RunResult{Error: err.Error()}
		}
		contract, err = interactiveWorkContract(mode, paths)
		if err != nil {
			return workapp.RunResult{Error: err.Error()}
		}
	}

	var appChanges []workrun.AppChange
	var appScreen *workapp.ControlScreen
	var appScreenFamily string
	var appScreenAction string
	var afterAppRun []struct {
		change   workrun.AppChange
		mutation workrun.AppMutation
	}
	var appChangesMu sync.Mutex
	_, editsLiveFile := inPlaceFileEditTail(prompt, options.PreviousArtifacts)
	followLiveEdit := editsLiveFile && liveEditRefersToPriorFile(prompt)
	request := workrun.Request{
		BrowserSession:  options.BrowserSession,
		BrowserPolicy:   options.BrowserPolicy,
		DesktopSession:  options.DesktopSession,
		DesktopPolicy:   options.DesktopPolicy,
		ReplyToUpdateID: options.ReplyToUpdateID,
		AfterAppRun: func(change workrun.AppChange, mutation workrun.AppMutation) {
			appChangesMu.Lock()
			defer appChangesMu.Unlock()
			afterAppRun = append(afterAppRun, struct {
				change   workrun.AppChange
				mutation workrun.AppMutation
			}{change, mutation})
		},
		OnAppChange: func(change workrun.AppChange) {
			appChangesMu.Lock()
			defer appChangesMu.Unlock()
			appChanges = append(appChanges, change)
		},
		ForegroundApp:         true,
		DisableNoteProposals:  os.Getenv("BAG_OF_NOIDS_UI_FRONTEND") == "web",
		RequireLiveFileResult: editsLiveFile && !followLiveEdit && mode != action.Inspect,
		FollowLiveFileEdit:    followLiveEdit && mode != action.Inspect,
		RunID:                 resumeID, Resume: options.ResumeCheckpoint,
		UserRequestID:      options.RuntimeRequestID,
		EnableCode:         mode != action.Inspect,
		RequestedAt:        requestedAt,
		PreparationContext: ctx,
		SourcePath:         source, ConversationID: conversationID, Objective: prompt,
		MaxSteps: options.MaxSteps, Mode: mode, Contract: contract,
		DecisionOrigin: decisionOrigin, DecisionReason: decisionReason,
		ExcludedKnowledgeIDs:    append([]string(nil), options.ExcludedKnowledgeIDs...),
		GoalContext:             goalContext(currentGoal),
		GoalID:                  currentGoal.ID,
		ConnectorIDs:            append([]string(nil), options.ConnectorIDs...),
		WebOrigins:              append([]string(nil), options.WebOrigins...),
		IgnoredInstructionPaths: append([]string(nil), options.IgnoredInstructionPaths...),
		RefreshSource:           options.RefreshSource || currentGoal.ID != "",
		OnEvent:                 options.OnEvent, Steering: options.Steering,
	}
	if dialogue != nil {
		request.ToolHint = dialogue.WorkToolHint
		request.NoidID = dialogue.Noid
		request.OriginConversationID = options.DialogueParent
		request.TraceWorkflow = options.DialogueParent + "\x00" + options.DialogueTurn
		request.TraceParent = telemetry.ID(request.TraceWorkflow, 32)
		request.OAuthRefreshPins = dialogue.OAuthRefreshPins
	}
	parse := func(values []string) ([][]string, error) {
		var result verificationFlags
		for _, v := range values {
			if err := result.Set(v); err != nil {
				return nil, err
			}
		}
		return result, nil
	}
	request.Code = workrun.CodePolicy{MaxSteps: options.Code.MaxSteps, Scopes: options.Code.Scopes, Profile: options.Code.Profile, Sandbox: sandbox.Policy{Mode: sandbox.Mode(options.Code.Sandbox), Network: sandbox.Network(options.Code.Network)}, Capabilities: options.Code.Capabilities, BrowserSession: options.Code.BrowserSession}
	if request.EnableCode && options.Code.Capabilities == nil {
		request.Code.Capabilities = []string{workrun.CodeCapabilityTerminal}
	}
	for _, pair := range []struct {
		values []string
		target *[][]string
	}{{options.Code.Verification, &request.Code.Verification}, {options.Code.Setup, &request.Code.Setup}, {options.Code.AllowedCommands, &request.Code.AllowedCommands}, {options.Code.AllowedCommandPrefixes, &request.Code.AllowedCommandPrefixes}} {
		*pair.target, err = parse(pair.values)
		if err != nil {
			return workapp.RunResult{Error: err.Error()}
		}
	}
	if len(request.Code.Verification) == 0 {
		request.Code.Verification = parseSuggestedVerification(suggestedVerificationCommands(source))
	}
	request.InputIDs = append([]string(nil), options.Uploads...)
	request.Images, request.Attachments, request.OriginalFiles, err = loadWorkPromptAttachmentSelection(source, options.Attachments, options.Uploads)
	if err != nil {
		return workapp.RunResult{Error: err.Error()}
	}
	if err := bindDesktopTaskPlan(stateDir, options, &request); err != nil {
		return workapp.RunResult{Error: err.Error()}
	}
	service, err := configuredWorkService(options.ModelProvider, options.ModelName, stateDir, &request)
	if err != nil {
		// Nothing ran, so an interrupted task goes back to waiting.
		return workapp.RunResult{ResumeRejected: options.ResumeCheckpoint, Error: err.Error()}
	}
	if dialogue != nil {
		context, err := prepareDialogueContinuity(ctx, stateDir, service.Executor.Model, prompt, *dialogue)
		if err != nil {
			return workapp.RunResult{Error: err.Error()}
		}
		// Bind the observation time to the request and keep transient archive
		// notices out of the replay prompt; the prompt already marks it as bounded.
		context.AsOf = requestedAt.UTC()
		context.Notices = nil
		data, err := json.Marshal(context)
		if err != nil {
			return workapp.RunResult{Error: err.Error()}
		}
		request.ConversationContext = string(data)
	}
	recoveryScope, recoveryScopeErr := captureConversationInput(workapp.ConversationInput{Version: 1, Source: source, RunOptions: options})
	if recoveryScopeErr == nil {
		request.ResumeScope = recoveryScope.ScopeDigest
	}
	var outcome workrun.Outcome
	if options.OnOperation != nil {
		operation := service.Start(ctx, request)
		options.OnOperation(operation)
		for range operation.Events {
		} // events also arrive through the caller's sink.
		completion := <-operation.Done
		outcome, err = completion.Outcome, completion.Err
	} else {
		outcome, err = service.Execute(ctx, request)
	}
	if err == nil {
		releaseProfile()
		for _, pending := range afterAppRun {
			if ctx.Err() != nil {
				err = ctx.Err()
				break
			}
			applied, applyErr := pending.mutation.Apply(ctx)
			if applyErr != nil {
				err = fmt.Errorf("apply Bag of Noids setting: %w", applyErr)
				break
			}
			if review, ok := applied.(appScreenResult); ok {
				screen := review.Screen
				appScreen = &screen
				appScreenFamily = review.Family
				appScreenAction = review.FormAction
			}
			request.OnAppChange(pending.change)
		}
	}
	appChangesMu.Lock()
	changes := append([]workrun.AppChange(nil), appChanges...)
	appChangesMu.Unlock()
	if outcome.Recovery != nil {
		if outcome.Manifest.RunID == "" || outcome.RevisionID == "" {
			outcome.Recovery.RetrySafe = false
			outcome.Recovery.Repair = "The original failed run could not be fully retained. Inspect its local outputs and action receipts before any further execution."
		}
		if recoveryScopeErr == nil {
			outcome.Recovery.ScopeDigest = recoveryScope.ScopeDigest
			outcome.Recovery.ProcessingDigest = recoveryScope.ProcessingDigest
		} else {
			outcome.Recovery.RetrySafe = false
			outcome.Recovery.Repair = "Original account and processing scope could not be verified. Inspect this task before preparing further work."
		}
	}
	result := workapp.RunResult{ResumeRejected: options.ResumeCheckpoint && errors.Is(err, agent.ErrCheckpoint), Recovery: outcome.Recovery, AppScreen: appScreen, AppScreenFamily: appScreenFamily, AppScreenAction: appScreenAction, AppChanges: changes, Activity: outcome.Activity, WorkID: outcome.Manifest.RunID, ConversationID: outcome.ConversationID, RevisionID: outcome.RevisionID, SnapshotID: outcome.SnapshotID, FinalText: outcome.Result.FinalText}
	if outcome.Work.Path != "" {
		result.OutputPath = outcome.Work.Output.Path()
		if summary, summaryErr := summarizeWorkBundle(outcome.Work.Path); summaryErr == nil {
			result.Bundle = summary
		} else if err == nil {
			err = summaryErr
		}
	}
	if err != nil {
		result.Error = err.Error()
	}
	return result
}

// interactiveWorkContract keeps optional coding drafts read-only toward
// connected services. Optional output must not broaden external authority.
func interactiveWorkContract(mode action.Mode, paths []string) (artifact.Contract, error) {
	disposition := action.Forbid
	if mode == action.Draft {
		disposition = action.Propose
	} else if mode == action.Act {
		disposition = action.Approve
	}
	if mode == action.Inspect || len(paths) == 0 {
		contract := artifact.InspectionContract()
		contract.AllowOptionalArtifacts = mode == action.Draft
		if !contract.AllowOptionalArtifacts {
			contract.ExternalActions = disposition
		}
		return contract, contract.Validate()
	}
	return workContract(mode, disposition, artifactFlags(paths), nil)
}

// resolveInteractiveWork spends one model request only when explicit controls
// and clear language leave the desired output uncertain. A failed classifier
// degrades to inspection; it cannot select act or connected capabilities.
func resolveInteractiveWork(ctx context.Context, prompt string, options workapp.RunOptions, toolHint string) (action.Mode, []string, string, string, error) {
	if team, _, err := workrun.ParseTeamRequest(prompt); len(team) > 0 || err != nil {
		if err != nil {
			return "", nil, "", "", err
		}
		if options.PlanFirst || len(options.Artifacts) > 0 || options.Mode != "" && options.Mode != "auto" && options.Mode != string(action.Inspect) {
			return "", nil, "", "", errors.New("use Auto or Inspect mode without required artifacts or Plan first for a specialist team")
		}
		return action.Inspect, nil, "explicit", "User-selected read-only specialists.", nil
	}
	mode, paths, err := inferInteractiveWork(prompt, options)
	if err != nil {
		return "", nil, "", "", err
	}
	if mode == action.Inspect && workrun.RequestsCalculation(prompt) {
		return mode, paths, "auto", "The user requested the calculator.", nil
	}
	if mode == action.Inspect && toolHint != "" && workrun.ValidWorkToolHint(toolHint) {
		return mode, paths, "model", "The conversation routed a read-only tool for this request.", nil
	}
	if mode == action.Inspect && options.ReplyToUpdateID != "" && strings.HasSuffix(strings.TrimSpace(prompt), "?") {
		return mode, paths, "auto", "The user asked a question about a selected update.", nil
	}
	if !ambiguousInteractivePrompt(prompt, options) {
		origin := "auto"
		if options.Mode != "" && options.Mode != "auto" || len(options.Artifacts) > 0 {
			origin = "explicit"
		}
		return mode, paths, origin, "Selected from explicit controls or clear request wording.", nil
	}
	defaults, err := configuredDefaults()
	if err != nil {
		return action.Inspect, nil, "auto", "Classification unavailable; using inspect mode.", nil
	}
	if options.ModelProvider != "" {
		defaults.Provider = options.ModelProvider
	}
	if options.ModelName != "" {
		defaults.Model = options.ModelName
	}
	provider, modelName, err := resolveConfiguredProvider(defaults.Provider, defaults.Model)
	if err != nil {
		return action.Inspect, nil, "auto", "Classification unavailable; using inspect mode.", nil
	}
	backend, err := nativeWorkModel(provider, modelName, "")
	if err != nil {
		return action.Inspect, nil, "auto", "Classification unavailable; using inspect mode.", nil
	}
	routeCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	turn, err := backend.Complete(sharedusage.WithCategory(routeCtx, "routing"), agent.TurnRequest{
		System:   `Classify the user's immediate request for the Bag of Noids desktop personal agent. Return one JSON object only: {"mode":"inspect"|"draft","artifact":"optional basename.ext"}. Inspect handles questions and app operations, including creating, listing, editing, pausing, resuming or canceling Noids reminders and scheduled runs. Creating a reminder or saving a task prompt does not ask for an output file. Text describing what a scheduled task should do is future work, not a request to create that deliverable now. Draft is only for an actual file requested as an output of this immediate turn. Never choose act, a connector, a goal, or a schedule. If uncertain, choose inspect.`,
		Messages: []agent.Message{{Role: agent.RoleUser, Content: prompt}},
	})
	if err != nil || len(turn.ToolCalls) > 0 || len(turn.Text) > 2048 {
		return action.Inspect, nil, "auto", "Classification unavailable; using inspect mode.", nil
	}
	var route struct {
		Mode     string `json:"mode"`
		Artifact string `json:"artifact"`
	}
	if json.Unmarshal([]byte(strings.TrimSpace(turn.Text)), &route) != nil {
		return action.Inspect, nil, "auto", "Classification unavailable; using inspect mode.", nil
	}
	if route.Mode != "draft" {
		return action.Inspect, nil, "model", "Ambiguous request classified as a question.", nil
	}
	if named := namedArtifactPaths(prompt); len(named) > 0 {
		return action.Draft, named, "model", "Ambiguous request classified as a deliverable.", nil
	}
	path := strings.TrimSpace(route.Artifact)
	if path == "" || filepath.Base(path) != path || artifact.ValidateOutputPath(path) != nil {
		return action.Draft, inferArtifactPaths(prompt), "model", "Ambiguous request classified as a deliverable.", nil
	}
	return action.Draft, []string{path}, "model", "Ambiguous request classified as a deliverable.", nil
}

func ambiguousInteractivePrompt(prompt string, options workapp.RunOptions) bool {
	if options.Mode != "" && options.Mode != "auto" || len(options.Artifacts) > 0 {
		return false
	}
	lower := strings.ToLower(strings.TrimSpace(prompt))
	if _, editsLiveFile := inPlaceFileEditTail(prompt, options.PreviousArtifacts); editsLiveFile {
		return false
	}
	// App schedules are saved state, while a requested schedule document is a
	// deliverable. Let semantic routing distinguish these before verb heuristics.
	if containsAny(lower, "reminder", "remind me", "scheduled task", "recurring task", "one-time task", "schedule ", "noids schedule", "bag of noids schedule", "follow-up check") {
		return true
	}
	if codingContinuation(lower, options.PreviousArtifacts) || codingFileRequest(lower) {
		return false
	}
	if strings.HasSuffix(lower, "?") || requestsWorkArtifact(lower) || containsAny(lower, "implement ", "fix ", "refactor ", ".md", ".json", ".csv", ".docx", ".xlsx", ".pdf", ".pptx", ".svg", ".html") {
		return false
	}
	if len(options.PreviousArtifacts) > 0 && containsAny(lower, "revise", "rewrite", "update it", "edit it", "tighten", "improve it") {
		return false
	}
	return !containsAny(lower, "what ", "why ", "how ", "when ", "where ", "who ", "explain ", "summarize ")
}

func inferInteractiveWork(prompt string, options workapp.RunOptions) (action.Mode, []string, error) {
	modeName := strings.ToLower(strings.TrimSpace(options.Mode))
	if modeName == "" {
		modeName = "auto"
	}
	paths := append([]string(nil), options.Artifacts...)
	if modeName != "auto" {
		mode := action.Mode(modeName)
		if err := mode.Validate(); err != nil {
			return "", nil, err
		}
		if mode == action.Inspect && len(paths) > 0 {
			return "", nil, errors.New("inspect mode cannot require deliverables; use /artifact clear or /mode draft")
		}
		return mode, paths, nil
	}
	if len(paths) > 0 {
		return action.Draft, paths, nil
	}
	lower := strings.ToLower(prompt)
	if tail, editsLiveFile := inPlaceFileEditTail(prompt, options.PreviousArtifacts); editsLiveFile {
		return action.Draft, namedArtifactPaths(tail), nil
	}
	// A verified coding follow-up must not turn its retained .patch files
	// into required document outputs or depend on a separate classifier call.
	if codingContinuation(lower, options.PreviousArtifacts) {
		return action.Draft, nil, nil
	}

	if len(options.PreviousArtifacts) > 0 && containsAny(lower, "revise", "rewrite", "update it", "edit it", "tighten", "improve it", "change it", "continue working") {
		return action.Draft, append([]string(nil), options.PreviousArtifacts...), nil
	}
	codeWork := codingFileRequest(lower) || containsAny(lower, "implement ", "fix ", "refactor ", "repair ", "add a test", "create a test", "write code", "write a script", "add a feature", "add support", "change the code", "update the code", "patch ")
	named := namedArtifactPaths(prompt)
	// Format words may describe a source. Require a creation cue or named
	// output before sealing an artifact contract.
	if !codeWork && !requestsWorkArtifact(lower) && len(named) == 0 {
		return action.Inspect, nil, nil
	}
	if len(named) > 0 {
		return action.Draft, named, nil
	}
	if codeWork {
		// Mentioning a source SPEC.md, CSV importer or JSON parser does not
		// request an output document. Preserve explicitly requested companion files.
		for _, marker := range []string{"and write ", "and create ", "and draft ", "and produce "} {
			if _, deliverable, found := strings.Cut(lower, marker); found {
				return action.Draft, inferArtifactPaths(deliverable), nil
			}
		}
		return action.Draft, nil, nil
	}
	return action.Draft, inferArtifactPaths(prompt), nil
}

var inPlaceEditMarker = regexp.MustCompile(`(?i)\s+in[ -]place\b`)
var liveEditLeadIn = regexp.MustCompile(`(?i)^(?:(?:great|okay|ok|thanks|thank you)[,.!]?\s+)?(?:now\s+)?(?:please\s+)?`)
var openThenEdit = regexp.MustCompile("(?i)^open (?:the file )?(`[^`]+`|[^\\r\\n]+?) and (?:edit|update|modify) it in[ -]place\\b")
var liveFileReference = regexp.MustCompile(`(?i)(?:^(?:the contents of )?|\b(?:in|of)\s+)(?:that|the same) (?:file|spreadsheet|document|workbook|cell)\b`)

func inPlaceFileEditTail(prompt string, previousArtifacts []string) (string, bool) {
	prompt = strings.TrimSpace(prompt)
	// Copying a displayed prompt can preserve its Markdown blockquote. Treat
	// it as a wrapper only when the entire message is quoted.
	if strings.HasPrefix(prompt, ">") {
		lines := strings.Split(prompt, "\n")
		for i, line := range lines {
			trimmed := strings.TrimSpace(line)
			if trimmed == "" {
				continue
			}
			unquoted, ok := strings.CutPrefix(trimmed, ">")
			if !ok {
				return "", false
			}
			lines[i] = strings.TrimSpace(unquoted)
		}
		prompt = strings.Join(lines, "\n")
	}
	prompt = liveEditLeadIn.ReplaceAllString(strings.TrimSpace(prompt), "")
	if marker := openThenEdit.FindStringSubmatchIndex(prompt); marker != nil && explicitLivePath(prompt[marker[2]:marker[3]]) {
		return prompt[marker[1]:], true
	}
	verb, target, _ := strings.Cut(prompt, " ")
	if !slices.Contains([]string{"edit", "update", "modify", "change", "replace", "rewrite"}, strings.ToLower(verb)) {
		return "", false
	}
	if reference := liveEditReferenceIndex(target); reference != nil && len(previousArtifacts) == 0 {
		return target[reference[1]:], true
	}
	if !containsAny(strings.ToLower(target), "file ", "filesystem tool") && !explicitLivePath(target) {
		return "", false
	}
	if marker := inPlaceEditMarker.FindStringIndex(prompt); marker != nil {
		return prompt[marker[1]:], true
	}
	return "", false
}

func liveEditRefersToPriorFile(prompt string) bool {
	prompt = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(prompt), ">"))
	prompt = liveEditLeadIn.ReplaceAllString(prompt, "")
	verb, target, _ := strings.Cut(prompt, " ")
	if !slices.Contains([]string{"edit", "update", "modify", "change", "replace", "rewrite"}, strings.ToLower(verb)) {
		return false
	}
	return liveEditReferenceIndex(target) != nil
}

func liveEditReferenceIndex(target string) []int {
	reference := liveFileReference.FindStringIndex(target)
	if marker := inPlaceEditMarker.FindStringIndex(target); reference != nil && marker != nil && marker[0] < reference[0] {
		return nil
	}
	return reference
}

func explicitLivePath(text string) bool {
	text = strings.TrimLeft(strings.TrimSpace(text), "`\"'")
	return strings.HasPrefix(text, "/") || strings.HasPrefix(text, "~/") ||
		len(text) >= 3 && text[1] == ':' && (text[2] == '\\' || text[2] == '/')
}

func requestsWorkArtifact(lower string) bool {
	if containsAny(lower, "write ", "create ", "produce ", "generate ", "prepare ", "build ", "reconcile ", "design ", "export ", "turn this into", "make a ") {
		return true
	}
	words := strings.Fields(lower)
	for i := 0; i+1 < len(words); i++ {
		if words[i] != "draft" {
			continue
		}
		// A reference to an existing draft cannot supply a creation verb.
		if i == 0 || !slices.Contains([]string{"a", "the", "this", "that", "my", "your", "our", "existing", "previous", "current", "saved", "verified", "retained", "original"}, words[i-1]) {
			return true
		}
	}
	return false
}

func codingContinuation(prompt string, previous []string) bool {
	prior := false
	for _, name := range previous {
		prior = prior || strings.HasPrefix(name, "code/") && strings.HasSuffix(name, ".patch")
	}
	return prior && containsAny(prompt, "extend ", "support ", "handle ", "add ", "change ", "update ", "repair ", "continue working", "revise ")
}

func codingFileRequest(prompt string) bool {
	if !containsAny(prompt, "create ", "write ", "build ", "update ", "edit ") {
		return false
	}
	for _, word := range strings.Fields(prompt) {
		name := strings.Trim(word, "`'\".,:;()[]{}")
		switch strings.ToLower(filepath.Ext(name)) {
		case ".go", ".py", ".js", ".jsx", ".cjs", ".mjs", ".ts", ".tsx", ".rs", ".java", ".c", ".cpp", ".h", ".hpp", ".rb", ".sh", ".sql", ".kt", ".swift", ".svelte", ".vue":
			return true
		}
	}
	return false
}

func containsAny(value string, needles ...string) bool {
	for _, needle := range needles {
		if strings.Contains(value, needle) {
			return true
		}
	}
	return false
}

// An explicit output name follows a creation verb or a destination marker in
// a transformation. After a name, commas and "and" can introduce more files.
func namedArtifactPaths(prompt string) []string {
	var paths []string
	var seeking, source, afterName, list, destination bool
	var previous, penultimate string
	for _, field := range strings.Fields(prompt) {
		candidate := strings.Trim(field, "`'\".,:;()[]{}")
		word := strings.ToLower(candidate)
		switch word {
		case "write", "create", "draft", "produce", "generate", "prepare", "build", "save", "export", "update", "edit", "design", "make", "add":
			seeking, source, afterName, list = true, false, false, false
		case "analyze", "analyse", "synthesize", "summarize", "turn", "convert", "extract":
			seeking, source, afterName, list = true, true, false, false
		case "up":
			if previous == "add" {
				seeking, afterName, list = false, false, false
			}
		case "from", "use", "using", "existing", "input", "source", "about", "of", "based":
			source, afterName, list = true, false, false
		case "review":
			if previous != "for" && !(penultimate == "for" && (previous == "my" || previous == "your")) {
				seeking, afterName, list = false, false, false
			}
		case "cite", "read", "reference", "inspect", "compare", "mention", "explain", "check", "see", "tell", "verify", "attach", "include", "optional", "optionally":
			seeking, afterName, list = false, false, false
		}
		switch strings.ToLower(filepath.Ext(word)) {
		case ".md", ".txt", ".json", ".csv", ".yaml", ".yml", ".docx", ".xlsx", ".pdf", ".pptx", ".svg", ".html", ".htm":
			candidate = strings.TrimPrefix(candidate, "output/")
			protected := strings.HasPrefix(candidate, "source/") || strings.HasPrefix(candidate, "input/") || strings.HasPrefix(candidate, "previous/")
			if (seeking && (!source || destination) || list) && !protected && artifact.ValidateOutputPath(candidate) == nil {
				if !slices.Contains(paths, candidate) {
					paths = append(paths, candidate)
				}
				seeking, afterName, list = false, true, strings.HasSuffix(field, ",")
				break
			}
			afterName = false
		default:
			if afterName {
				list = list || word == "and"
				afterName = false
			}
		}
		if strings.HasSuffix(field, ":") && seeking {
			source = false
		}
		if strings.HasSuffix(field, ".") || strings.HasSuffix(field, ";") || strings.HasSuffix(field, "?") || strings.HasSuffix(field, "!") {
			seeking, afterName, list = false, false, false
		}
		penultimate, previous = previous, word
		destination = slices.Contains([]string{"as", "in", "to", "into", "called", "named"}, word)
	}
	return paths
}

func inferArtifactPaths(prompt string) []string {
	if paths := namedArtifactPaths(prompt); len(paths) > 0 {
		return paths
	}
	// Names in read clauses do not decide the format of an unnamed output.
	words := strings.Fields(strings.ToLower(prompt))
	words = slices.DeleteFunc(words, func(word string) bool {
		return filepath.Ext(strings.Trim(word, "`'\".,:;()[]{}")) != ""
	})
	prompt = strings.Join(words, " ")
	switch {
	case containsAny(prompt, "presentation", "slide deck", "slides", "pptx", "deck"):
		return []string{"deck.pptx"}
	case containsAny(prompt, "poster", "svg", "vector graphic"):
		return []string{"design.svg"}
	case containsAny(prompt, "html", "web page", "webpage", "dashboard", "prototype"):
		return []string{"prototype.html"}
	case strings.Contains(prompt, "reconcile") || strings.Contains(prompt, "workbook"):
		return []string{"checked.xlsx", "memo.md"}
	case strings.Contains(prompt, "spreadsheet"):
		return []string{"workbook.xlsx"}
	case strings.Contains(prompt, "csv"):
		return []string{"results.csv"}
	case strings.Contains(prompt, "json"):
		return []string{"result.json"}
	case strings.Contains(prompt, "pdf"):
		return []string{"report.pdf"}
	case strings.Contains(prompt, "docx") || strings.Contains(prompt, "word document"):
		return []string{"report.docx"}
	case strings.Contains(prompt, "brief"):
		return []string{"brief.md"}
	case strings.Contains(prompt, "memo"):
		return []string{"memo.md"}
	case strings.Contains(prompt, "report"):
		return []string{"report.md"}
	default:
		return []string{"deliverable.md"}
	}
}

func summarizeWorkBundle(path string) (workapp.BundleSummary, error) {
	bundle, err := artifact.OpenBundle(path)
	if err != nil {
		return workapp.BundleSummary{}, err
	}
	if err := artifact.VerifyBundle(bundle); err != nil {
		return workapp.BundleSummary{}, err
	}
	valid := map[string]bool{}
	for _, file := range bundle.Manifest.Artifacts {
		valid[file.Path] = true
	}
	for _, validation := range bundle.Manifest.Validations {
		if !validation.Passed {
			valid[validation.Path] = false
		}
	}
	summary := workapp.BundleSummary{Path: bundle.Path, Status: string(bundle.Manifest.Status)}
	summary.ManifestSHA256 = bundle.ManifestSHA256
	for _, file := range bundle.Manifest.Artifacts {
		summary.Artifacts = append(summary.Artifacts, workapp.ArtifactSummary{
			SHA256: file.SHA256, Path: file.Path, MediaType: file.MediaType, Bytes: file.Bytes, Valid: valid[file.Path],
		})
	}
	for _, candidate := range bundle.Manifest.Candidates {
		summary.Candidates = append(summary.Candidates, workapp.CandidateSummary{
			ID: candidate.ID, PatchPath: candidate.PatchPath, Status: candidate.Status,
			ChangedPaths: append([]string(nil), candidate.ChangedPaths...),
		})
	}
	projectWorkBundleDetails(bundle, &summary)
	return summary, nil
}

func workTUIBundleAction(stateDir string) func(workapp.BundleActionRequest) (string, error) {
	return func(request workapp.BundleActionRequest) (string, error) {
		bundle, err := artifact.OpenBundle(request.BundlePath)
		if err != nil {
			return "", err
		}
		if err := artifact.VerifyBundle(bundle); err != nil {
			return "", err
		}
		store, err := delivery.Open(stateDir)
		if err != nil {
			return "", err
		}
		switch request.Action {
		case "preview":
			previews, err := artifact.PreviewBundle(bundle)
			if err != nil {
				return "", err
			}
			sections := make([]string, 0, len(previews)+1)
			for _, preview := range previews {
				section := preview.Path + " · " + preview.Summary
				if preview.Content != "" {
					content := preview.Content
					if len(content) > 4000 {
						content = content[:4000] + "\n…"
					}
					section += "\n" + content
				}
				sections = append(sections, section)
			}
			records, err := store.ListWork(bundle.Manifest.RunID)
			if err != nil {
				return "", err
			}
			for _, record := range records {
				sections = append(sections, formatDeliveryRecord("Changes", record, nil))
			}
			if len(sections) == 0 {
				return "This inspection turn has no deliverable files.", nil
			}
			return strings.Join(sections, "\n\n"), nil
		case "save":
			if !request.Execute {
				plan, err := delivery.PreviewArtifacts(bundle, request.Target, request.Replace)
				if err != nil {
					return "", err
				}
				for _, operation := range plan.Operations {
					if operation.Disposition == artifact.ApplyConflict {
						return "", fmt.Errorf("%s already exists with different contents; review it or use /save --replace", operation.Path)
					}
				}
				return formatApplyPlan("Save verified deliverables", plan), nil
			}
			record, deliveryErr := store.DeliverArtifacts(context.Background(), bundle, request.Target, request.Replace)
			return formatDeliveryRecord("Saved verified deliverables", record, deliveryErr), nil
		case "apply-code":
			if !request.Execute {
				candidate, err := delivery.PreviewCandidate(context.Background(), bundle, request.Target, request.CandidateID)
				if err != nil {
					return "", err
				}
				return fmt.Sprintf("Apply verified candidate %s to %s\nChanged paths: %s", candidate.ID, request.Target, strings.Join(candidate.ChangedPaths, ", ")), nil
			}
			changedPaths := ""
			for _, candidate := range bundle.Manifest.Candidates {
				if candidate.ID == request.CandidateID && candidate.Status == "verified" {
					changedPaths = strings.Join(candidate.ChangedPaths, ", ")
					break
				}
			}
			record, deliveryErr := store.DeliverCandidate(context.Background(), bundle, request.Target, request.CandidateID)
			result := formatDeliveryRecord("Applied verified Code candidate", record, deliveryErr)
			if changedPaths != "" {
				result += "\nChanged paths: " + changedPaths
			}
			if deliveryErr == nil {
				result += "\nReview and commit the checkout changes."
			}
			return result, nil
		case "retry":
			if !request.Execute {
				record, err := store.PreviewRetry(bundle.Manifest.RunID, request.DeliveryID)
				if err != nil {
					return "", err
				}
				return formatDeliveryRecord("Retry local changes", record, nil), nil
			}
			record, deliveryErr := store.Retry(context.Background(), bundle.Manifest.RunID, request.DeliveryID)
			return formatDeliveryRecord("Retried local changes", record, deliveryErr), nil
		default:
			return "", fmt.Errorf("unknown bundle action %q", request.Action)
		}
	}
}

func formatDeliveryRecord(title string, record delivery.Record, deliveryErr error) string {
	if record.ID == "" {
		return title
	}
	lines := []string{title, "Delivery: " + record.ID, "Target: " + record.TargetPath}
	for _, effect := range record.Effects {
		mark := "○"
		switch effect.Status {
		case delivery.Applied:
			mark = "✓"
		case delivery.Failed:
			mark = "!"
		case delivery.Unknown:
			mark = "?"
		case delivery.Superseded:
			mark = "~"
		}
		lines = append(lines, fmt.Sprintf("%s %s · %s", mark, effect.SourcePath, effect.Status))
	}
	if deliveryErr != nil {
		lines = append(lines, "Delivery incomplete: "+deliveryErr.Error())
	}
	return strings.Join(lines, "\n")
}

func formatApplyPlan(title string, plan artifact.ApplyPlan) string {
	lines := []string{title + " to " + plan.Target}
	for _, operation := range plan.Operations {
		lines = append(lines, "  "+string(operation.Disposition)+" "+operation.Path)
	}
	return strings.Join(lines, "\n")
}

func loadWorkTUIConversationOptions(store worksession.Store, conversationID string) (options workapp.RunOptions, resultErr error) {
	conversation, err := store.Load(conversationID)
	if err != nil {
		return workapp.RunOptions{}, err
	}
	options = workapp.RunOptions{
		Mode: "auto", MaxSteps: 24,
		Code: workapp.CodeOptions{MaxSteps: 16, Sandbox: "strict", Network: "deny"},
	}
	defer func() {
		if resultErr == nil {
			preferences, err := store.LoadPreferences(conversationID)
			if err != nil {
				resultErr = err
				return
			}
			if preferences.ConnectorIDs != nil {
				options.ConnectorIDs = append([]string{}, (*preferences.ConnectorIDs)...)
			}
			if preferences.WorkEffort != nil {
				budget, err := worksession.WorkEffortBudget(*preferences.WorkEffort)
				if err != nil {
					resultErr = err
					return
				}
				options.MaxSteps, options.Code.MaxSteps = budget.MaxSteps, budget.CodeMaxSteps
			}
		}
	}()
	if conversation.HeadRevision == "" {
		return options, nil
	}
	revision, err := store.LoadRevision(conversationID, conversation.HeadRevision)
	if err != nil {
		return workapp.RunOptions{}, err
	}
	if revision.Replay == nil || len(revision.Replay.Configuration) == 0 {
		return options, nil
	}
	var configuration struct {
		Contract            artifact.Contract
		Mode                action.Mode
		Code                workrun.CodePolicy
		Connectors          []string
		WebOrigins          []string
		IgnoredInstructions []string
		MaxSteps            int
	}
	if err := json.Unmarshal(revision.Replay.Configuration, &configuration); err != nil {
		return workapp.RunOptions{}, fmt.Errorf("decode retained Work settings: %w", err)
	}
	if configuration.MaxSteps > 0 {
		options.MaxSteps = configuration.MaxSteps
	}
	if revision.Status == string(artifact.Completed) {
		for _, requirement := range configuration.Contract.Artifacts {
			options.PreviousArtifacts = append(options.PreviousArtifacts, requirement.Path)
		}
	}
	options.ConnectorIDs = append([]string(nil), configuration.Connectors...)
	options.WebOrigins = append([]string(nil), configuration.WebOrigins...)
	options.IgnoredInstructionPaths = append([]string(nil), configuration.IgnoredInstructions...)
	if configuration.Code.MaxSteps > 0 {
		options.Code.MaxSteps = configuration.Code.MaxSteps
	}
	options.Code.Scopes = append([]string(nil), configuration.Code.Scopes...)
	options.Code.Profile = configuration.Code.Profile
	options.Code.Sandbox = string(configuration.Code.Sandbox.Mode)
	options.Code.Network = string(configuration.Code.Sandbox.Network)
	options.Code.Capabilities = append([]string(nil), configuration.Code.Capabilities...)
	options.Code.BrowserSession = configuration.Code.BrowserSession
	return options, nil
}

// loadWorkTUIConversation reconstructs exactly the visible path to a
// conversation's selected head. Revision siblings remain available through
// history navigation, but never leak into the active branch's transcript.
// Bundle cards are created only from a freshly verified manifest.
func loadWorkTUIConversation(store worksession.Store, conversationID string) (workapp.ConversationState, error) {
	conversation, err := store.Load(conversationID)
	if err != nil {
		return workapp.ConversationState{}, err
	}
	state := workapp.ConversationState{
		Title:      conversation.Title,
		SourcePath: conversation.SourcePath,
		RevisionID: conversation.HeadRevision,
		SnapshotID: conversation.SnapshotID,
	}
	info, branchErr := store.Branch(conversationID)
	if branchErr != nil {
		return workapp.ConversationState{}, branchErr
	}
	if info != nil {
		state.Branch = &workapp.BranchLink{ConversationID: info.ParentConversationID, RevisionID: info.ParentRevisionID}
	}
	if conversation.HeadRevision == "" {
		return state, nil
	}
	lineage, err := store.Lineage(conversationID, conversation.HeadRevision)
	if err != nil {
		return workapp.ConversationState{}, err
	}
	state.Messages = make([]workapp.TranscriptMessage, 0, len(lineage)*3)
	for _, revision := range lineage {
		started := revision.CreatedAt
		if revision.Activity != nil && !revision.Activity.StartedAt.IsZero() {
			started = revision.Activity.StartedAt
		}
		// The revision ID lets an inline chat turn recognise its own retained
		// message after a reload instead of showing the prompt twice.
		state.Messages = append(state.Messages, workapp.TranscriptMessage{RevisionID: revision.ID, CreatedAt: started, ReplyToUpdateID: revision.ReplyToUpdateID, Role: "You", Text: revision.Objective, InputIDs: append([]string(nil), revision.InputIDs...), Inputs: append([]string(nil), revision.InputNames...)})
		activity := revision.Activity.Clone()
		if strings.TrimSpace(revision.FinalText) != "" {
			state.Messages = append(state.Messages, workapp.TranscriptMessage{RevisionID: func() string {
				if revision.Status == "completed" {
					return revision.ID
				}
				return ""
			}(), RunID: filepath.Base(revision.BundlePath), Activity: activity, Role: "Bag of Noids", Text: revision.FinalText})
		} else if revision.Status != string(artifact.Completed) {
			state.Messages = append(state.Messages, workapp.TranscriptMessage{
				RunID: filepath.Base(revision.BundlePath), Activity: activity, Role: "Bag of Noids", Text: unfinishedNote(revision.Status),
			})
		}
		bundle, bundleErr := summarizeWorkBundle(revision.BundlePath)
		if bundleErr != nil {
			// Keep restoration usable when an older bundle has been removed or no
			// longer verifies, while making the missing review evidence explicit.
			state.Messages = append(state.Messages, workapp.TranscriptMessage{
				Role: "Bag of Noids", Text: "The retained deliverables for revision " + revision.ID + " cannot be displayed: " + bundleErr.Error(),
			})
			continue
		}
		if info != nil {
			for _, origin := range info.Revisions {
				if origin.RevisionID == revision.ID && origin.RunID == bundle.RunID {
					copy := origin
					bundle.InheritedOrigin = &copy
					bundle.Actions = nil
					bundle.ActionsTruncated = false
					break
				}
			}
		}
		state.Messages = append(state.Messages, workapp.TranscriptMessage{Role: "Deliverables", Bundle: &bundle})
		if revision.ID == conversation.HeadRevision {
			state.LastBundle = bundle
			state.OutputPath = filepath.Join(bundle.Path, "output")
		}
	}
	return state, nil
}

func inspectWorkTUITopic(topic string) (string, error) {
	var output bytes.Buffer
	var err error
	switch topic {
	case "doctor":
		err = doctor(nil, &output)
	case "agents":
		err = agentCommand([]string{"list"}, &output)
	case "settings":
		err = configure([]string{"show"}, &output)
	default:
		err = fmt.Errorf("unknown inspection topic %q", topic)
	}
	return strings.TrimSpace(output.String()), err
}

func unifiedResume(arguments []string, out io.Writer) error {
	if len(arguments) == 0 {
		return workInteractive()
	}
	stateDir, err := state.ResolveDir(os.Getenv("BAG_OF_NOIDS_STATE_DIR"))
	if err != nil {
		return err
	}
	store, err := worksession.Open(stateDir)
	if err != nil {
		return err
	}
	if _, err := store.Load(arguments[0]); err != nil {
		return fmt.Errorf("load Bag of Noids conversation %q: %w", arguments[0], err)
	}
	if len(arguments) == 1 {
		return workInteractiveConversation(arguments[0])
	}
	forwarded := append([]string{"resume", arguments[0]}, arguments[1:]...)
	return workSessionCommand(forwarded, os.Stdin, out, nativeWorkModel)
}

// unfinishedNote stands in for an answer that was never written.
func unfinishedNote(status string) string {
	if status == "cancelled" || status == "canceled" {
		return "You stopped this one."
	}
	return "I couldn’t finish this one. Send it again to try once more."
}
