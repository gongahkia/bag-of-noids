package main

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"time"

	"github.com/gongahkia/bag-of-noids/internal/auth"
	"github.com/gongahkia/bag-of-noids/internal/config"
	"github.com/gongahkia/bag-of-noids/internal/connector"
	"github.com/gongahkia/bag-of-noids/internal/model"
	"github.com/gongahkia/bag-of-noids/internal/scheduleaccess"
	"github.com/gongahkia/bag-of-noids/internal/workhistory"
	"github.com/gongahkia/bag-of-noids/internal/workrun"
)

type appController struct {
	stateDir        string
	settings        config.Store
	request         *workrun.Request
	startSupervisor func(string) error
}

func (c appController) Inspect(ctx context.Context, query workrun.AppQuery) (any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	settings, err := c.settings.Load()
	if err != nil {
		return nil, err
	}
	switch query.Topic {
	case "extensions":
		return c.inspectExtensions(query)
	case "memory_synthesis":
		return c.inspectMemorySynthesis()
	case "folders":
		return c.inspectFolders(query.ConversationID)
	case "mcp":
		return c.inspectMCP(query.Query)
	case "memory_sync":
		return c.inspectMemorySync()
	case "schedules":
		return c.inspectSchedules(query)
	case "attention":
		return c.inspectAttention(ctx, query.ID)
	case "routines":
		return c.inspectRoutines(query)
	case "meetings":
		return meetingWorkflow(), nil
	case "followups":
		return c.inspectFollowups(query)
	case "looking_after":
		return c.inspectLookingAfter(ctx, query)
	case "steering":
		return c.inspectSteering()
	case "scorecard":
		return readScorecard(c.stateDir, time.Now())
	case "connector_sources":
		return c.inspectConnectorSources(ctx, query.Query)
	case "setup":
		// The setup self-test: a real read through the subscription, no account data returned.
		return readSetupStatus(ctx, subscriptionBridge, true)
	case "terminal":
		return map[string]any{"preferences": settings.TerminalPreferences(), "imported": settings.TUI.Preferences != nil, "scope": "Terminal appearance and navigation only. Task scope, permissions, accounts, models and drafts are unchanged."}, nil
	case "settings":
		effort, effortErr := c.inspectWorkEffort(query.ConversationID)
		if effortErr != nil {
			return nil, effortErr
		}
		selected, err := currentWorkModelStatus(c.settings, c.stateDir)
		// Exact endpoint routing is available in the trusted terminal context
		// view. It must not be uploaded through a model-facing settings tool.
		selected.Processing.Destination = ""
		currentModel := ""
		if c.request != nil {
			currentModel = c.request.Provider
		}
		return map[string]any{"work_effort": effort, "model": selected, "model_effect": modelDefaultsEffect, "current_task_model": currentModel, "theme": settings.Theme, "terminal": settings.TerminalPreferences(), "retrieval": settings.Embeddings, "learn_from_chats": settings.Desktop.LearnsFromChats(), "refer_to_chats": settings.Desktop.RefersToChats(), "storage": "Private Bag of Noids content is stored locally. Cloud retrieval uploads eligible saved text and queries; cloud chat processes supplied context remotely.", "settings_pages": []string{"Connections", "Memory & privacy", "Models", "Usage & limits", "Data & backups", "Recovery", "About & updates"}}, err
	case "models":
		type choice struct {
			Provider string   `json:"provider"`
			Models   []string `json:"models"`
		}
		choices := []choice{}
		for _, name := range model.Names() {
			provider, _ := model.ParseProvider(name)
			names := append([]string{}, model.CuratedModels(provider)...)
			for _, saved := range settings.OrchestratorModels[name] {
				if !slices.Contains(names, saved) {
					names = append(names, saved)
				}
			}
			choices = append(choices, choice{name, names})
		}
		for _, custom := range settings.CustomProviders {
			choices = append(choices, choice{custom.ID, append([]string{}, custom.Models...)})
		}
		configured, err := workComposerModels(c.settings, c.stateDir)
		if err != nil {
			return nil, err
		}
		return map[string]any{"selected": settings.Defaults, "choices": choices, "configured": configured, "specialists": settings.WorkRoles, "assignable_specialists": assignableSpecialists, "note": "Use configured for processing destinations and setup issues. Curated choices are not proof of authentication. Set up new models in Settings → Models."}, nil
	case "usage", "data", "recovery":
		screen, err := workControls(c.stateDir)(ctx, query.Topic, "status", nil)
		return screen.Panel, err
	case "connections":
		credentials, err := auth.New(c.stateDir)
		if err != nil {
			return nil, err
		}
		choices := []map[string]any{}
		for _, descriptor := range settings.Connectors {
			operations := []string{}
			operationAccess := []map[string]any{}
			for _, operation := range descriptor.Operations() {
				operations = append(operations, operation.ID)
				operationAccess = append(operationAccess, map[string]any{"id": operation.ID, "capability": operation.Capability, "permission": connector.PermissionSet(settings.ConnectorPermissions).Resolve(descriptor.ID, operation.ID, operation.Capability)})
			}
			status, err := nativeCredentialStatus(descriptor, credentials)
			if err != nil {
				return nil, err
			}
			choices = append(choices, map[string]any{"id": descriptor.ID, "name": descriptor.Name, "kind": descriptor.Kind, "account_status": status, "account_note": "A saved sign-in is not proof of access; verify with a real read.", "operations": operations, "operation_access": operationAccess, "selected_for_this_run": c.request != nil && slices.Contains(c.request.ConnectorIDs, descriptor.ID)})
		}
		return map[string]any{"connections": choices, "setup_choices": connectionSetupChoices(), "setup_note": "Use connection_setup to prepare public connection details for review in chat. Authentication happens privately in Connections. Local executable MCP setup is under topic mcp.", "task_setup": "Use bag_of_noids_request_access to retain this task’s missing account or operation requirement. This does not grant access; the user repairs setup and reviews the original task before continuing.", "note": "Manage accounts in Settings → Connections. Sign-in, live access checks and reconnect happen there; never ask for credentials in chat. Selection applies to future requests; it does not authenticate or authorize external changes."}, nil
	case "outputs":
		return c.inspectOutputs(query.ID)
	case "shortcuts":
		return map[string]any{"bindings": settings.Desktop.ResolvedShortcuts(), "defaults": config.DefaultShortcuts, "note": "Shortcuts use Ctrl on every platform; Enter sends and Tab queues only in an active conversation composer. Tab still completes slash commands and navigates forms. Legacy Mod/Cmd bindings resolve to Ctrl. Use shortcut default to reset one action. Escape and terminal controls remain reserved."}, nil
	case "voice":
		_, status, err := voiceConfiguration(settings, c.stateDir)
		return status, err
	case "basket":
		return c.inspectBasket(ctx)
	case "laptops":
		return c.inspectLaptops(ctx, query.ID)
	case "noids":
		return c.inspectNoids()
	case "look":
		return c.inspectLook()
	default:
		return nil, fmt.Errorf("unknown Bag of Noids app topic %q", query.Topic)
	}
}

func (c appController) inspectOutputs(id string) (any, error) {
	store, err := workhistory.Open(c.stateDir)
	if err != nil {
		return nil, err
	}
	if id != "" {
		record, err := store.Load(id)
		if err != nil {
			return nil, err
		}
		if record.Evidence.ArtifactManifestPath == "" {
			return nil, errors.New("this run has no sealed output; inspect outputs after it finishes")
		}
		return summarizeWorkBundle(filepath.Dir(record.Evidence.ArtifactManifestPath))
	}
	records, err := store.List(20)
	if err != nil {
		return nil, err
	}
	items := []map[string]any{}
	for _, record := range records {
		if record.Evidence.ArtifactManifestPath == "" {
			continue
		}
		bundle, err := summarizeWorkBundle(filepath.Dir(record.Evidence.ArtifactManifestPath))
		if err != nil {
			items = append(items, map[string]any{"id": record.ID, "issue": err.Error()})
			continue
		}
		for i := range bundle.Artifacts {
			bundle.Artifacts[i].Preview = ""
			bundle.Artifacts[i].PreviewKind = ""
		}
		items = append(items, map[string]any{"id": record.ID, "title": record.ObjectiveSummary, "status": bundle.Status, "artifacts": bundle.Artifacts})
	}
	return map[string]any{"runs": items, "limit": 20}, nil
}

func (c appController) Prepare(ctx context.Context, change workrun.AppChange) (workrun.AppMutation, error) {
	if change.Setting == "snooze_update" {
		return c.prepareSnooze(change)
	}
	if change.Setting == "basket" {
		return c.prepareBasket(change)
	}
	if change.Setting == "laptop" {
		return c.prepareLaptop(change)
	}
	if change.Setting == "feature" {
		return c.prepareFeature(change)
	}
	if change.Setting == "noid" {
		return c.prepareNoid(change)
	}
	if change.Setting == "look" {
		return c.prepareLook(change)
	}
	if change.Setting == "routine" {
		return c.prepareRoutine(change)
	}
	if change.Setting == "steering" {
		return c.prepareSteering(change)
	}
	if change.Setting == "connector" {
		return c.prepareConnectorBuild(change)
	}
	if change.Setting == "schedule" {
		return c.prepareSchedule(ctx, change)
	}
	if change.Setting == "followup" {
		mutation, err := c.prepareFollowup(ctx, change)
		if err != nil {
			return mutation, err
		}
		agreement, ok := mutation.Preview.(workrun.AppAgreement)
		if !ok {
			return workrun.AppMutation{}, errors.New("follow-up review is unavailable")
		}
		return c.withSchedulingPermission(mutation, scheduleaccess.Review{Action: agreement.Action, Title: agreement.Title, Lines: agreement.Lines})
	}
	return c.prepareSettings(ctx, change)
}

var _ workrun.AppController = appController{}
