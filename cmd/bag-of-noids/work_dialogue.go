package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/gongahkia/bag-of-noids/internal/names"
	"github.com/gongahkia/bag-of-noids/internal/telemetry"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/gongahkia/bag-of-noids/internal/agent"
	"github.com/gongahkia/bag-of-noids/internal/auth"
	"github.com/gongahkia/bag-of-noids/internal/config"
	"github.com/gongahkia/bag-of-noids/internal/connector"
	"github.com/gongahkia/bag-of-noids/internal/continuity"
	"github.com/gongahkia/bag-of-noids/internal/goal"
	"github.com/gongahkia/bag-of-noids/internal/memory"
	"github.com/gongahkia/bag-of-noids/internal/personalization"
	"github.com/gongahkia/bag-of-noids/internal/state"
	sharedusage "github.com/gongahkia/bag-of-noids/internal/usage"
	"github.com/gongahkia/bag-of-noids/internal/workapp"
	"github.com/gongahkia/bag-of-noids/internal/workrun"
	"github.com/gongahkia/bag-of-noids/internal/worksession"
)

// Capture account and capability configuration locally, without sending another
// account probe or recording credentials in a conversation. The existing runtime
// also enforces the captured OAuth grant pins when each connector is used.
func captureConversationInput(input workapp.ConversationInput) (workapp.ConversationInput, error) {
	return captureConversationSetup(input, false)
}

// Conversation admission can retain unavailable selections without granting
// source access. The router has no tools; execution uses the strict capture.
func captureConversationAdmission(input workapp.ConversationInput) (workapp.ConversationInput, error) {
	return captureConversationSetup(input, true)
}

// Missing selections are bounded references, never fabricated descriptors.
func captureConversationSetup(input workapp.ConversationInput, allowMissing bool) (workapp.ConversationInput, error) {
	settings, err := loadSettings()
	if err != nil {
		return input, err
	}
	registry, err := connector.NewRegistry(settings.Connectors)
	if err != nil {
		return input, err
	}
	credentials, err := noidsCredentials()
	if err != nil {
		return input, err
	}
	selected := []connector.Descriptor{}
	missing := []string{}
	grants := map[string]string{}
	pins := map[string]string{}
	credentialPins := map[string]string{}
	for _, id := range input.RunOptions.ConnectorIDs {
		descriptor, ok := registry.Get(id)
		if !ok {
			if allowMissing {
				missing = append(missing, id)
				continue
			}
			return input, fmt.Errorf("selected source %q is no longer configured", id)
		}
		selected = append(selected, descriptor)
		credential, found, err := credentials.Read(descriptor.CredentialRef())
		if err != nil {
			return input, err
		}
		if !found && descriptor.Authentication == connector.AuthNone {
			credentialPins[id] = connector.CredentialPin(descriptor, auth.Credential{})
		}
		if found {
			credentialPins[id] = connector.CredentialPin(descriptor, credential)
			data, err := json.Marshal(credential)
			if err != nil {
				return input, err
			}
			if descriptor.Authentication == connector.AuthOAuth && credential.Refresh != "" {
				pins[id] = connector.OAuthGrantPin(descriptor, credential.Refresh)
				grants[id] = pins[id]
			} else {
				grants[id] = fmt.Sprintf("%x", sha256.Sum256(data))
			}
		}
	}
	// These settings can change execution authority or processing destination.
	// Cosmetic preferences/default-model changes do not invalidate captured work.
	scope := map[string]any{"inference_mode": settings.InferenceMode, "embeddings": settings.Embeddings, "connectors": selected, "grants": grants, "permissions": settings.ConnectorPermissions, "endpoints": settings.ProviderEndpoints, "provider_options": settings.ProviderOptions, "custom_providers": settings.CustomProviders, "extensions": settings.Extensions, "extension_trusts": settings.ExtensionTrusts, "hooks": settings.HookTrusts, "lsp": settings.LSPTrusts, "mcp": settings.MCPTrusts, "execution": settings.Execution, "roles": settings.WorkRoles, "external_agents": settings.ExternalAgents}
	if len(settings.ContextWindows) > 0 {
		scope["context_windows"] = settings.ContextWindows
	}
	if len(missing) > 0 {
		scope["missing_sources"] = missing
	}
	data, err := json.Marshal(scope)
	if err != nil {
		return input, err
	}
	processing := map[string]any{}
	for key, value := range scope {
		if key != "connectors" && key != "grants" && key != "permissions" && key != "missing_sources" {
			processing[key] = value
		}
	}
	processingData, _ := json.Marshal(processing)
	input.ProcessingDigest = fmt.Sprintf("%x", sha256.Sum256(processingData))
	input.CredentialPins = credentialPins
	input.ScopeDigest = fmt.Sprintf("%x", sha256.Sum256(data))
	input.OAuthRefreshPins = pins
	return input, nil
}

func verifyConversationScope(input workapp.ConversationInput) error {
	return verifyConversationScopeFor(input, false)
}

func verifyConversationScopeFor(input workapp.ConversationInput, conversationOnly bool) error {
	current, err := captureConversationSetup(input, conversationOnly)
	if err != nil {
		return err
	}
	if input.ScopeDigest == "" || input.ScopeDigest != current.ScopeDigest || !maps.Equal(input.OAuthRefreshPins, current.OAuthRefreshPins) {
		return errors.New("your accounts, permissions or settings changed after you sent this, so I stopped. Send it again to start fresh")
	}
	return nil
}

func routeInteractiveConversation(stateDir string) func(context.Context, workrun.ConversationRequest, workapp.ConversationInput) (workrun.ConversationDecision, error) {
	return func(ctx context.Context, request workrun.ConversationRequest, input workapp.ConversationInput) (decision workrun.ConversationDecision, routeErr error) {
		var trace *telemetry.Trace
		if input.TurnID != "" {
			key := input.ConversationID + "\x00" + input.TurnID
			trace = telemetry.NewLinked(telemetry.ID(key, 32), key, "", time.Now().UTC())
			finish := trace.Phase("routing")
			defer func() {
				finish(routeErr)
				trace.SetOutcome(routeErr)
				routeErr = errors.Join(routeErr, trace.Finish(filepath.Join(stateDir, names.Data(stateDir), "traces", telemetry.ID(key, 32)), os.Getenv("BAG_OF_NOIDS_OTLP_ENDPOINT")))
			}()
		}
		if err := verifyConversationScopeFor(input, true); err != nil {
			return workrun.ConversationDecision{}, err
		}
		if err := ctx.Err(); err != nil {
			return workrun.ConversationDecision{}, err
		}
		levels, err := autoLevels(stateDir)
		if err != nil {
			return workrun.ConversationDecision{}, err
		}
		if len(levels) > 0 {
			request.Auto = true
			// The light model reads each message, so choosing costs no extra call.
			input.RunOptions.ModelProvider, input.RunOptions.ModelName = levels[0].Use.Provider, levels[0].Use.Model
			defer func() { decision = withAutoModel(decision, levels) }()
		}
		if team, _, err := workrun.ParseTeamRequest(request.Text); err != nil {
			return workrun.ConversationDecision{Kind: "clarify", Text: err.Error()}, nil
		} else if len(team) > 0 {
			if request.PlanFirst {
				return workrun.ConversationDecision{Kind: "clarify", Text: "Turn off Plan first to start this read-only team."}, nil
			}
			if request.CanWork {
				return workrun.ConversationDecision{Kind: "work"}, nil
			}
			if request.CanStart {
				return workrun.ConversationDecision{Kind: "task", Title: "Specialist team"}, nil
			}
			return workrun.ConversationDecision{Kind: "clarify", Text: "Choose a working folder and model before starting the team."}, nil
		}
		if request.CanWork && !request.PlanFirst && !request.HasFiles && request.ReplyToTaskID == "" {
			if target, matched := requestedBrowserPage(request.Text, input.RunOptions, input.Recent); matched {
				if target == "" {
					return workrun.ConversationDecision{Kind: "clarify", Text: "Which webpage should I open? Send me its URL."}, nil
				}
				return workrun.ConversationDecision{Kind: "work"}, nil
			}
			if _, matched := requestedConnectionSetup(request.Text, input.RunOptions); matched {
				return workrun.ConversationDecision{Kind: "work"}, nil
			}
			if _, err, matched := requestedReminder(request.Text, input.RunOptions, input.BeforeTime); matched {
				if err != nil {
					return workrun.ConversationDecision{Kind: "clarify", Text: err.Error()}, nil
				}
				return workrun.ConversationDecision{Kind: "work"}, nil
			}
		}
		if decision, handled, err := routeIntroduction(ctx, stateDir, request, input); handled || err != nil {
			return decision, err
		}
		if decision, ok := workrun.QuickAcknowledgement(request); ok {
			return decision, nil
		}
		if !request.PlanFirst && (input.RunOptions.BrowserSession != "" || input.RunOptions.DesktopSession != "") {
			if request.CanWork {
				return workrun.ConversationDecision{Kind: "work"}, nil
			}
			return workrun.ConversationDecision{Kind: "clarify", Text: "Open an available chat with a model selected before using the shared browser or app."}, nil
		}
		if input.RunOptions.ReplyToUpdateID != "" && request.CanWork && !request.PlanFirst {
			return workrun.ConversationDecision{Kind: "work"}, nil
		}
		if input.RunOptions.ReplyToUpdateID == "" && request.RoutesToCalculation() {
			return workrun.ConversationDecision{Kind: "work"}, nil
		}
		if request.CanWork && !request.PlanFirst && !request.HasFiles && request.ReplyToTaskID == "" && input.RunOptions.ReplyToUpdateID == "" {
			if _, editsLiveFile := inPlaceFileEditTail(request.Text, input.RunOptions.PreviousArtifacts); editsLiveFile {
				if input.RunOptions.Mode == "inspect" {
					return workrun.ConversationDecision{Kind: "clarify", Text: "Switch from Inspect to Auto or Draft mode to edit the live file."}, nil
				}
				return workrun.ConversationDecision{Kind: "work"}, nil
			}
		}
		provider, model, err := resolveConfiguredProvider(input.RunOptions.ModelProvider, input.RunOptions.ModelName)
		if err != nil {
			return workrun.ConversationDecision{}, err
		}
		backend, err := nativeWorkModel(provider, model, "")
		if err != nil {
			return workrun.ConversationDecision{}, err
		}
		settings, err := loadSettings()
		if err != nil {
			return workrun.ConversationDecision{}, err
		}
		if custom, found := configuredCustomProvider(settings, provider); found {
			processing := workModelProcessing(provider, custom.BaseURL)
			request.LocalModel = processing.Kind == "local" || processing.Kind == "local_endpoint"
			request.PreferPlainReply = request.LocalModel && !custom.NativeStructured &&
				agent.ContextFor(backend).Window <= 32768 && input.RunOptions.ReplyToUpdateID == ""
		}
		// An explicit fresh file submission needs the scoped Work tools. The
		// conversational model cannot see the files and may merely promise work.
		if request.LocalModel && request.CanWork && !request.PlanFirst && request.ReplyToTaskID == "" &&
			len(request.Tasks) == 0 && input.RunOptions.ReplyToUpdateID == "" &&
			len(input.RunOptions.Uploads)+len(input.RunOptions.Attachments) > 0 {
			return workrun.ConversationDecision{Kind: "work"}, nil
		}
		if input.ConversationID != "" {
			request.LearnFromChats = settings.Desktop.LearnsFromChats()
			request.ReferToChats = settings.Desktop.RefersToChats()
			summaryInput := input
			summaryInput.RunOptions.ModelProvider, summaryInput.RunOptions.ModelName = provider, model
			lastAsked.Store(input.ConversationID, summaryInput)
			finishRecall := func(error) {}
			if trace != nil {
				finishRecall = trace.Phase("context_retrieval")
			}
			profile := agent.ContextFor(backend)
			// ContextPolicy already reserves the native clock. Structured routing
			// reserves repair space up front. Plain routing checks before retrying.
			overhead := 0
			if !request.UsesPlainReply() {
				overhead += agent.StructuredRepairTokens(profile)
			}
			request.RoutingOverheadTokens = overhead
			if !request.UsesPlainReply() {
				request.Cards = shownCards(stateDir, input.ConversationID)
			}
			bare := request
			bare.Recent, bare.Continuity = nil, ""
			reserved := workrun.ConversationTokens(profile, bare) + overhead
			if len(request.Cards) > 0 && reserved > profile.InputLimit() { // the message matters more than the cards
				request.Cards, bare.Cards = nil, nil
				reserved = workrun.ConversationTokens(profile, bare) + overhead
			}
			if reserved > profile.InputLimit() {
				return workrun.ConversationDecision{}, errors.New("the current message and task references exceed the selected model's input budget; shorten the message or choose a larger context window")
			}
			context, err := prepareDialogueContinuity(ctx, stateDir, backend, request.Text, summaryInput, reserved)
			finishRecall(err)
			if err != nil && !errors.Is(err, continuity.ErrContextBudget) {
				return workrun.ConversationDecision{}, err
			}
			if summaryErr := enqueueSummaryMaintenance(ctx, stateDir, summaryInput); summaryErr != nil {
				context.Notices = append(context.Notices, "Archive maintenance was deferred; original history remains available.")
			}
			for err == nil {
				request.Recent = nil
				for _, message := range context.Recent {
					request.Recent = append(request.Recent, workrun.ConversationMessage{Role: message.Role, Text: message.Text})
				}
				view := context
				view.Recent = nil
				data, marshalErr := json.Marshal(view)
				if marshalErr != nil {
					return workrun.ConversationDecision{}, marshalErr
				}
				request.Continuity = string(data)
				excess := workrun.ConversationTokens(profile, request) + overhead - profile.InputLimit()
				if excess <= 0 {
					break
				}
				full, _ := json.Marshal(context)
				err = continuity.FitModelContext(&context, profile, profile.Count(string(full))-excess-64)
			}
			if errors.Is(err, continuity.ErrContextBudget) {
				request.Recent, request.Continuity = nil, ""
			}
		}
		if sessions, err := worksession.Open(stateDir); err == nil && input.ConversationID != "" {
			summarized := false
			var continuityView struct {
				Summary string `json:"earlier_conversation_summary"`
			}
			if json.Unmarshal([]byte(request.Continuity), &continuityView) == nil {
				summarized = continuityView.Summary != ""
			}
			ctx = agent.WithContextReporter(ctx, func(value agent.ContextUsage) {
				value.Summarized = value.Summarized || summarized
				_ = sessions.SaveContextUsage(input.ConversationID, value)
			})
		}
		if trace != nil {
			ctx = agent.WithStructuredTrace(ctx, trace.Record, time.Now, 1)
		}
		request.Features = savedFeatures(stateDir)
		decision, err = workrun.RouteConversation(sharedusage.WithState(sharedusage.WithCategory(ctx, "routing"), stateDir), backend, request)
		if err != nil {
			return decision, err
		}
		return answerCard(stateDir, decision)
	}
}

func prepareDialogueContinuity(ctx context.Context, stateDir string, model agent.Model, text string, input workapp.ConversationInput, reserved ...int) (continuity.Context, error) {
	if _, err := personalization.SyncMarkdown(stateDir); err != nil {
		return continuity.Context{}, fmt.Errorf("review local memory file edits: %w", err)
	}
	release, err := state.Guard(stateDir, false)
	if err != nil {
		return continuity.Context{}, err
	}
	defer release()
	if err := verifyConversationScopeFor(input, true); err != nil {
		return continuity.Context{}, err
	}
	settings, err := loadSettings()
	if err != nil {
		return continuity.Context{}, err
	}
	sessions, err := worksession.Open(stateDir)
	if err != nil {
		return continuity.Context{}, err
	}
	chat, err := sessions.Load(input.ConversationID)
	if err != nil {
		return continuity.Context{}, err
	}
	if chat.SourcePath != input.Source {
		return continuity.Context{}, errors.New("conversation continuity source changed")
	}
	main, err := sessions.Primary()
	if err != nil {
		return continuity.Context{}, err
	}
	var recent []continuity.Message
	for _, message := range input.Recent {
		recent = append(recent, continuity.Message{Role: message.Role, Text: message.Text})
	}
	var reports []continuity.Report
	for _, task := range input.TaskContext {
		reports = append(reports, continuity.Report{ID: task.ID, Title: continuity.Clip(task.Title, 256), State: task.State, Summary: continuity.Clip(task.Summary, 1024)})
	}
	embedder, _ := configuredHistoryEmbedder(stateDir, settings)
	overhead := 0
	if len(reserved) > 0 {
		overhead = reserved[0]
	}
	result, err := continuity.Build(sharedusage.WithState(sharedusage.WithCategory(ctx, "retrieval"), stateDir), stateDir, model, continuity.Options{
		ReservedTokens: overhead, Embedder: embedder, AdmittedRecent: recent, Reports: reports,
		ConversationID: input.ConversationID, GoalID: input.GoalID, Query: text, BeforeSequence: input.BeforeSequence, BeforeTime: input.BeforeTime,
		Excluded: input.RunOptions.ExcludedKnowledgeIDs, Main: main == input.ConversationID, ReferToChats: settings.Desktop.RefersToChats(), LearnFromChats: settings.Desktop.LearnsFromChats(),
	})
	if errors.Is(err, memory.ErrHistoryUnscreened) && ctx.Err() == nil {
		result, err = historyWithheldContext(), nil
	}
	if err != nil {
		return continuity.Context{}, err
	}
	if err := verifyConversationScopeFor(input, true); err != nil {
		return continuity.Context{}, err
	}
	return withChatQuestions(sessions, settings.Desktop.Questions, input, result)
}

// withChatQuestions adds what the noid asked by itself since the last turn, so
// a short answer such as "yes" is read with its question.
func withChatQuestions(sessions worksession.Store, questions []config.ChatQuestion, input workapp.ConversationInput, result continuity.Context) (continuity.Context, error) {
	if len(questions) == 0 {
		return result, nil
	}
	turns, _, err := sessions.DialoguePage(input.ConversationID, input.BeforeSequence, 1)
	if err != nil {
		return result, err
	}
	for _, question := range questions {
		if question.ConversationID != input.ConversationID || !input.BeforeTime.IsZero() && question.At.After(input.BeforeTime) ||
			len(turns) > 0 && question.At.Before(turns[len(turns)-1].CreatedAt) ||
			slices.ContainsFunc(result.Recent, func(message continuity.Message) bool { return message.Text == question.Text }) {
			continue
		}
		result.Recent = append(slices.Clone(result.Recent), continuity.Message{Role: "assistant", Text: question.Text})
	}
	return result, nil
}

// Execution uses the child's own lease/replay/approval owner. Parent context is
// a bounded public reference, never the parent's replay or authorization.
func resolveDialogueExecution(stateDir, source, conversation, text string, options workapp.RunOptions) (*workapp.ConversationInput, goal.Record, error) {
	return resolveDialogueExecutionScope(stateDir, source, conversation, text, options, false)
}
func resolveDialogueExecutionForPreparation(stateDir, source, conversation, text string, options workapp.RunOptions) (*workapp.ConversationInput, goal.Record, error) {
	return resolveDialogueExecutionScope(stateDir, source, conversation, text, options, true)
}
func resolveDialogueExecutionScope(stateDir, source, conversation, text string, options workapp.RunOptions, unstarted bool) (*workapp.ConversationInput, goal.Record, error) {
	if options.DialogueParent == "" && options.DialogueTurn == "" {
		return nil, goal.Record{}, nil
	}
	store, err := worksession.Open(stateDir)
	if err != nil {
		return nil, goal.Record{}, err
	}
	inline := conversation == options.DialogueParent
	origin, err := store.DialogueTask(conversation)
	if err != nil {
		return nil, goal.Record{}, err
	}
	if !inline && (origin == nil || origin.ParentConversationID != options.DialogueParent || !store.DialogueTaskTurn(conversation, options.DialogueParent, options.DialogueTurn)) {
		return nil, goal.Record{}, errors.New("independent task origin changed")
	}
	turn, err := store.ReadDialogue(options.DialogueParent, options.DialogueTurn)
	if err != nil {
		return nil, goal.Record{}, err
	}
	var input workapp.ConversationInput
	if json.Unmarshal(turn.Options, &input) != nil || input.Version != 1 || input.Source != source || turn.Text != text || (!inline && turn.TaskChat != conversation || inline && turn.TaskChat != "") {
		return nil, goal.Record{}, errors.New("independent task inputs changed")
	}
	if input.ConversationID != "" && input.ConversationID != options.DialogueParent {
		return nil, goal.Record{}, errors.New("requesting conversation changed")
	}
	input.ConversationID, input.BeforeSequence, input.BeforeTime = options.DialogueParent, turn.Sequence, turn.CreatedAt
	expected := input.RunOptions
	var decision workrun.ConversationDecision
	if json.Unmarshal(turn.Decision, &decision) != nil {
		return nil, goal.Record{}, errors.New("the retained routing decision is unavailable")
	}
	if inline && (decision.Kind != "work" || input.RunOptions.PlanFirst) {
		return nil, goal.Record{}, errors.New("invalid inline execution decision")
	}
	input.Noid = decision.Noid
	if inline && workrun.ValidWorkToolHint(decision.Tool) {
		input.WorkToolHint = decision.Tool
	}
	if !inline && decision.Kind == "continue" {
		original, err := store.ReadDialogue(options.DialogueParent, origin.TurnID)
		if err != nil {
			return nil, goal.Record{}, err
		}
		var originalInput workapp.ConversationInput
		if json.Unmarshal(original.Options, &originalInput) != nil || originalInput.Version != 1 || originalInput.Source != source || len(input.RunOptions.Uploads) > 0 || len(input.RunOptions.Attachments) > 0 || input.RunOptions.PlanFirst {
			return nil, goal.Record{}, errors.New("original continuation scope is unavailable")
		}
		originalInput.ConversationID, originalInput.BeforeSequence, originalInput.BeforeTime = input.ConversationID, input.BeforeSequence, input.BeforeTime
		input = originalInput
		expected = input.RunOptions
		expected.PlanFirst = false
	}
	if decision.Kind != "continue" {
		if err := errors.Join(workapp.ApplyAuto(&expected, decision), workapp.ApplyAuto(&input.RunOptions, decision)); err != nil {
			return nil, goal.Record{}, err
		}
	}
	if decision.Kind == "plan" {
		expected.PlanFirst = true
		input.RunOptions.PlanFirst = true
	}
	expected.DialogueParent, expected.DialogueTurn = options.DialogueParent, options.DialogueTurn
	b, err := json.Marshal(options)
	if err != nil {
		return nil, goal.Record{}, err
	}
	if options.ResumeCheckpoint {
		journal, err := store.LoadRequests(conversation)
		if err != nil {
			return nil, goal.Record{}, err
		}
		for _, retained := range journal.Requests {
			if retained.ClientID == turn.ID && retained.Text == text && retained.ResumesWith(b) {
				takeResharedAccess(&expected, options)
				takeResharedAccess(&input.RunOptions, options)
			}
		}
	}
	a, err := json.Marshal(expected)
	if err != nil {
		return nil, goal.Record{}, err
	}
	if string(a) != string(b) {
		journal, err := store.LoadRequests(conversation)
		if err != nil {
			return nil, goal.Record{}, err
		}
		matched := false
		for _, retained := range journal.Requests {
			if retained.ClientID == turn.ID && retained.Text == text && worksession.MatchesPlanInputEvolution(retained, a, b) {
				matched = true
			}
		}
		if !matched {
			return nil, goal.Record{}, errors.New("independent task execution settings changed")
		}
	}
	// A source/account transition is authority only when retained in the
	// original request's digest-bound scope chain after explicit human review.
	journal, err := store.LoadRequests(conversation)
	if err != nil {
		return nil, goal.Record{}, err
	}
	for _, retained := range journal.Requests {
		if retained.ClientID != turn.ID || retained.Text != text || !worksession.MatchesPlanInputEvolution(retained, a, b) {
			continue
		}
		if access := retained.Plan.LatestAccessChange(); access != nil {
			first := ""
			for _, change := range retained.Plan.InputChanges {
				if change.Access != nil {
					first = change.Access.BeforeScope
					break
				}
			}
			if first != input.ScopeDigest || input.ProcessingDigest == "" || access.ProcessingDigest != input.ProcessingDigest {
				return nil, goal.Record{}, errors.New("reviewed account access does not match the original task")
			}
			input.RunOptions = options
			input.ScopeDigest = access.AfterScope
			input.OAuthRefreshPins = access.OAuthPins
			input.CredentialPins = access.CredentialPins
		}
	}
	if unstarted {
		current, err := captureConversationSetup(input, true)
		if err != nil {
			return nil, goal.Record{}, err
		}
		if input.ProcessingDigest == "" || input.ProcessingDigest != current.ProcessingDigest {
			return nil, goal.Record{}, errors.New("original task processing configuration changed before preparation")
		}
	} else if err := verifyConversationScope(input); err != nil {
		return nil, goal.Record{}, err
	}
	var record goal.Record
	if input.GoalID != "" {
		goals, err := goal.Open(stateDir)
		if err != nil {
			return nil, record, err
		}
		record, err = goals.Load(input.GoalID)
		if err != nil {
			return nil, record, err
		}
		if record.Status != goal.Active || record.SourcePath != source || record.ConversationID != options.DialogueParent {
			return nil, record, errors.New("the original goal or its workspace changed; inspect it before starting new work")
		}
	}
	return &input, record, nil
}

// takeResharedAccess swaps the browser tabs or computer access a task started
// with, which ended with the app, for what the person has just shared again. A
// task that started without either gains nothing.
func takeResharedAccess(original *workapp.RunOptions, resumed workapp.RunOptions) {
	if original.BrowserSession != "" && resumed.BrowserSession != "" {
		original.BrowserSession, original.BrowserPolicy = resumed.BrowserSession, resumed.BrowserPolicy
	}
	if original.DesktopSession != "" && resumed.DesktopSession != "" {
		original.DesktopSession, original.DesktopPolicy = resumed.DesktopSession, resumed.DesktopPolicy
	}
}

// historyWithheldContext is the context for a turn whose past messages could
// not be checked against what the user asked to forget. The reply goes ahead
// without any of them instead of failing the message.
func historyWithheldContext() continuity.Context {
	return continuity.Context{Notices: []string{"Earlier messages could not be checked against what you asked to forget, so this reply does not use them. Ask the user to repeat anything it needs from before."}}
}
