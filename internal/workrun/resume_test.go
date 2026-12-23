package workrun

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gongahkia/hot-cross-buns/internal/action"
	"github.com/gongahkia/hot-cross-buns/internal/actionlog"
	"github.com/gongahkia/hot-cross-buns/internal/agent"
	"github.com/gongahkia/hot-cross-buns/internal/artifact"
	"github.com/gongahkia/hot-cross-buns/internal/orchestrator"
	"github.com/gongahkia/hot-cross-buns/internal/workactivity"
	"github.com/gongahkia/hot-cross-buns/internal/worksession"
	"github.com/gongahkia/hot-cross-buns/internal/workspace"
)

// closingModel plays its turns, then the app closes during its next request.
type closingModel struct {
	turns    []agent.Turn
	close    func()
	requests []agent.TurnRequest
}

func (m *closingModel) Complete(ctx context.Context, request agent.TurnRequest) (agent.Turn, error) {
	m.requests = append(m.requests, request)
	if len(m.turns) == 0 {
		m.close()
		return agent.Turn{}, ctx.Err()
	}
	turn := m.turns[0]
	m.turns = m.turns[1:]
	return turn, nil
}

func resumableRequest(t *testing.T, state string) Request {
	t.Helper()
	source := t.TempDir()
	sessions, err := worksession.Open(state)
	if err != nil {
		t.Fatal(err)
	}
	conversation, err := sessions.CreateChat(source, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return Request{ForegroundApp: true, SourcePath: source, Objective: "Plan my morning", Mode: action.Inspect, Contract: artifact.InspectionContract(),
		ConversationID: conversation.ID, UserRequestID: strings.Repeat("ab", 16), ResumeScope: "scope", RequestedAt: time.Now()}
}

const morningTodo = `{"items":[{"text":"Read the inbox","state":"running"},{"text":"Write the plan","state":"pending"}]}`

func TestWorkResumesAfterTheAppClosesDuringAModelRequest(t *testing.T) {
	state := t.TempDir()
	request := resumableRequest(t, state)
	ctx, stop := context.WithCancelCause(context.Background())
	first := &closingModel{close: func() { stop(agent.ErrSuspended) }, turns: []agent.Turn{{ToolCalls: []agent.ToolCall{
		{ID: "list", Name: workactivity.TodoTool, Arguments: json.RawMessage(morningTodo)},
		{ID: "settings", Name: "hot_cross_buns_app_inspect", Arguments: json.RawMessage(`{"topic":"model"}`)},
	}}}}
	app := &appControllerFixture{}
	if _, err := (Executor{App: app, Model: first, StateDir: state}).Execute(ctx, request); !errors.Is(err, agent.ErrSuspended) {
		t.Fatal("closing the app did not suspend the task", err)
	}
	saved, _, err := ReadSavedWork(state, request.ConversationID, request.UserRequestID)
	if err != nil {
		t.Fatal("suspended task cannot resume", err)
	}
	request.Resume, request.RunID = true, saved.Run
	var shown *workactivity.Todo
	request.OnEvent = func(event agent.Event) {
		if event.ToolCall != nil && event.ToolCall.Name == workactivity.TodoTool {
			if todo, err := workactivity.ParseTodo(event.ToolCall.Arguments); err == nil {
				shown = &todo
			}
		}
	}
	second := &scriptedModel{turns: []agent.Turn{{Text: "Your morning is planned."}}}
	outcome, err := (Executor{App: app, Model: second, StateDir: state}).Execute(context.Background(), request)
	if err != nil || outcome.Result.FinalText != "Your morning is planned." {
		t.Fatal(outcome.Result.FinalText, err)
	}
	if shown == nil || len(shown.Items) != 2 {
		t.Fatal("the to-do list was lost in the restart", shown)
	}
	if messages := second.requests[0].Messages; len(messages) != 4 || messages[3].ToolCallID != "settings" {
		t.Fatal("finished steps were lost in the restart", messages)
	}
}

func TestWorkResumesAfterTheAppClosesOnAnUnansweredReview(t *testing.T) {
	state := t.TempDir()
	request := resumableRequest(t, state)
	ctx, stop := context.WithCancelCause(context.Background())
	request.ApproveAppChange = func(ctx context.Context, _ any) (bool, error) {
		stop(agent.ErrSuspended)
		return false, ctx.Err()
	}
	app := &appControllerFixture{review: true}
	first := &scriptedModel{turns: []agent.Turn{{ToolCalls: []agent.ToolCall{
		{ID: "theme", Name: "hot_cross_buns_app_update", Arguments: json.RawMessage(`{"setting":"theme","value":{"theme":"mono"}}`)},
		{ID: "after", Name: "hot_cross_buns_app_inspect", Arguments: json.RawMessage(`{"topic":"model"}`)},
	}}}}
	if _, err := (Executor{App: app, Model: first, StateDir: state}).Execute(ctx, request); !errors.Is(err, agent.ErrSuspended) {
		t.Fatal(err)
	}
	saved, checkpoint, err := ReadSavedWork(state, request.ConversationID, request.UserRequestID)
	if err != nil || checkpoint.PendingCall == nil || checkpoint.PendingCall.ID != "theme" {
		t.Fatal("the interrupted review was not retained", checkpoint.PendingCall, err)
	}
	request.Resume, request.RunID = true, saved.Run
	request.ApproveAppChange = func(context.Context, any) (bool, error) {
		t.Error("a restart asked again by itself")
		return false, nil
	}
	second := &scriptedModel{turns: []agent.Turn{{Text: "I still need your OK for the theme."}}}
	if _, err := (Executor{App: app, Model: second, StateDir: state}).Execute(context.Background(), request); err != nil {
		t.Fatal(err)
	}
	messages := second.requests[0].Messages
	if len(messages) != 4 || !strings.Contains(messages[2].Content, "may or may not") || !strings.Contains(messages[3].Content, "safe to call again") {
		t.Fatal("the model was not told what the restart cut off", messages)
	}
	if app.applied != 0 {
		t.Fatal("a restart applied an unapproved change")
	}
}

func TestStoppedWorkDoesNotStayResumable(t *testing.T) {
	state := t.TempDir()
	request := resumableRequest(t, state)
	ctx, stop := context.WithCancel(context.Background())
	model := &closingModel{close: stop}
	if _, err := (Executor{Model: model, StateDir: state}).Execute(ctx, request); err == nil || errors.Is(err, agent.ErrSuspended) {
		t.Fatal(err)
	}
	saved, _, err := ReadSavedWork(state, request.ConversationID, request.UserRequestID)
	if err != nil {
		return
	}
	request.Resume, request.RunID = true, saved.Run
	if _, err := (Executor{Model: model, StateDir: state}).Execute(context.Background(), request); !errors.Is(err, agent.ErrCheckpoint) {
		t.Fatal("a task the person stopped was resumed", err)
	}
}

func TestResumeEffectsNeverTreatOutsideActionsAsRepeatable(t *testing.T) {
	boundary := workResumeBoundary{tools: map[string]agent.Tool{"filesystem": namedTool("filesystem"), "extension_x_send": namedTool("extension_x_send"), "work_edit_document": namedTool("work_edit_document"), "unknown_effect": namedTool("unknown_effect"), "memory_remember": namedTool("memory_remember"), "calculate": namedTool("calculate")}}
	for _, test := range []struct {
		name, arguments string
		want            resumeEffect
	}{
		{"calculate", `{}`, resumeRead},
		{"filesystem", `{"operation":"read","path":"a"}`, resumeRead},
		{"filesystem", `{"operation":"write","path":"a"}`, resumeHost},
		{"memory_remember", `{}`, resumeHost},
		{"write_artifact", `{"path":"a.md"}`, resumeDraft},
		{"extension_x_send", `{}`, resumeHost},
		{"work_edit_document", `{}`, resumeOutput},
		{"unknown_effect", `{}`, resumeNever},
		{"browser_click", `{}`, resumeScreen},
		{"browser_snapshot", `{}`, resumeRead},
		{"desktop_action", `{}`, resumeScreen},
		{"computer_action", `{}`, resumeNever},
		{"delegate_agents", `{}`, resumeAgents},
		{"start_agent", `{}`, resumeAgents},
		{"list_agents", `{}`, resumeRead},
		{"code_apply_patch", `{}`, resumeCode},
		{"code_git_diff", `{}`, resumeRead},
		{"read_file", `{"path":"previous/a.md"}`, resumeNever},
	} {
		if got := boundary.effect(agent.ToolCall{Name: test.name, Arguments: json.RawMessage(test.arguments)}); got != test.want {
			t.Errorf("%s %s: got %d, want %d", test.name, test.arguments, got, test.want)
		}
	}
}

type namedTool string

func (n namedTool) Definition() agent.ToolDefinition { return agent.ToolDefinition{Name: string(n)} }
func (namedTool) Execute(context.Context, json.RawMessage) (agent.ToolResult, error) {
	return agent.ToolResult{}, nil
}

func TestResumeKeepsSpentWebBudgetButNotGrants(t *testing.T) {
	spent := &webResearchScope{public: true, requests: 7, searches: 3, reviews: 1, denied: map[string]bool{"sites": true}}
	resumed := &webResearchScope{origins: map[string]bool{}, denied: map[string]bool{}}
	if !resumed.restore(spent.usage()) || resumed.requests != 7 || resumed.searches != 3 || resumed.reviews != 1 || !resumed.denied["sites"] || resumed.public {
		t.Fatal("web budget reset or a grant outlived its task")
	}
	if resumed.restore(nil) || (*webResearchScope)(nil).restore(spent.usage()) {
		t.Fatal("mismatched web scope accepted")
	}
}

func TestWorkWithAttachmentsAndAFinishedChangeResumes(t *testing.T) {
	state := t.TempDir()
	request := resumableRequest(t, state)
	request.Attachments = []agent.Attachment{{Name: "notes.txt", MediaType: "text/plain", Data: []byte("synthetic notes")}}
	request.MemoryContext = "Prefers tea"
	ctx, stop := context.WithCancelCause(context.Background())
	first := &closingModel{close: func() { stop(agent.ErrSuspended) }, turns: []agent.Turn{{ToolCalls: []agent.ToolCall{
		{ID: "theme", Name: "hot_cross_buns_app_update", Arguments: json.RawMessage(`{"setting":"theme","value":{"theme":"mono"}}`)},
	}}}}
	app := &appControllerFixture{}
	if _, err := (Executor{App: app, Model: first, StateDir: state}).Execute(ctx, request); !errors.Is(err, agent.ErrSuspended) {
		t.Fatal(err)
	}
	saved, _, err := ReadSavedWork(state, request.ConversationID, request.UserRequestID)
	if err != nil || app.applied != 1 {
		t.Fatal("a task that changed a setting cannot resume", app.applied, err)
	}
	request.Resume, request.RunID = true, saved.Run
	changed := request
	changed.Attachments = []agent.Attachment{{Name: "notes.txt", MediaType: "text/plain", Data: []byte("different notes")}}
	if _, err := (Executor{App: app, Model: &scriptedModel{}, StateDir: state}).Execute(context.Background(), changed); !errors.Is(err, agent.ErrCheckpoint) {
		t.Fatal("a changed attachment was accepted", err)
	}
	request.MemoryContext = "Prefers coffee" // memory may move on while the app is closed
	second := &scriptedModel{turns: []agent.Turn{{Text: "Done."}}}
	if _, err := (Executor{App: app, Model: second, StateDir: state}).Execute(context.Background(), request); err != nil {
		t.Fatal(err)
	}
	if app.applied != 1 {
		t.Fatal("a finished change was made twice")
	}
	if len(second.requests[0].Messages[0].Attachments) != 1 {
		t.Fatal("the attached file was lost in the restart")
	}
}

func TestCutOffSendIsToldApartByItsReceipt(t *testing.T) {
	record := func(status action.Status) action.Record {
		return action.Record{Status: status, Proposal: action.Proposal{ID: "proposal", Operation: "gmail_send"}}
	}
	for _, test := range []struct {
		name    string
		entries []actionlog.Entry
		want    string
	}{
		{"not approved yet", nil, "nothing was sent"},
		{"sent", []actionlog.Entry{{Action: record(action.Executed)}}, "already gone through"},
		{"started", []actionlog.Entry{{Action: record(action.Unknown)}}, "Do not repeat it"},
	} {
		var actions []action.Record
		boundary := workResumeBoundary{stateMu: &sync.Mutex{}, actions: &actions,
			receipts: func() ([]actionlog.Entry, error) { return test.entries, nil }}
		if err := boundary.recoverReceipts(); err != nil {
			t.Fatal(err)
		}
		if got := boundary.sendOutcome(); !strings.Contains(got, test.want) {
			t.Errorf("%s: %q", test.name, got)
		}
		if len(actions) != len(test.entries) {
			t.Errorf("%s: the receipt was not kept with the task", test.name)
		}
	}
}

func TestResumeNoticeSaysWhatTheRestartLost(t *testing.T) {
	boundary := workResumeBoundary{restored: resumeEvidence{Queued: []string{"Use the fast model"}}}
	now := time.Now()
	if got := boundary.notice(agent.RunCheckpoint{SavedAt: now.Add(-3 * time.Hour)}, now); !strings.Contains(got, "3h0m0s") || !strings.Contains(got, "Use the fast model") {
		t.Fatal(got)
	}
	if got := (&workResumeBoundary{}).notice(agent.RunCheckpoint{SavedAt: now.Add(-time.Minute)}, now); got != "" {
		t.Fatal("a quick restart needs no note", got)
	}
}

func TestResumePolicyIgnoresOnlyWhichBrowserGrantIsUsed(t *testing.T) {
	digest := func(request Request) string {
		value, err := resumePolicyDigest(request)
		if err != nil {
			t.Fatal(err)
		}
		return value
	}
	shared := digest(Request{BrowserSession: "first", BrowserPolicy: "a"})
	if shared != digest(Request{BrowserSession: "second", BrowserPolicy: "b"}) {
		t.Fatal("tabs shared again cannot continue the task")
	}
	if shared == digest(Request{}) || shared == digest(Request{DesktopSession: "first"}) {
		t.Fatal("a resume could gain or lose a kind of access")
	}
}

func TestResumeTellsTheModelToLookBeforeItRepeatsAnAction(t *testing.T) {
	boundary := workResumeBoundary{live: func() liveState { return liveState{Browser: "new"} }}
	boundary.restored.Live.Browser = "old"
	for name, want := range map[string]string{"browser_click": "browser_snapshot", "desktop_action": "desktop_snapshot", "await_agent": "list_agents", "code_apply_patch": "code_git_diff"} {
		if got := boundary.outcome(agent.ToolCall{Name: name}); !strings.Contains(got, want) {
			t.Errorf("%s: %q", name, got)
		}
	}
	if notice := boundary.notice(agent.RunCheckpoint{}, time.Now()); !strings.Contains(notice, "browser_tabs") {
		t.Fatal("the model may use tab IDs that no longer exist", notice)
	}
}

func TestCodingContinuesFromItsLastCheckoutAndPatches(t *testing.T) {
	work, err := workspace.CreateWork(t.TempDir(), t.TempDir(), "work-resume", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"conversation-code-source", "conversation-code-2-source", "integration-004"} {
		if err := os.Mkdir(filepath.Join(work.Scratch.Path(), name), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	var opened CodeRequest
	code := &conversationCode{work: work, integration: &codeIntegration{}, request: CodeRequest{ID: conversationCodeID, ScratchPath: work.Scratch.Path(), ParentRunID: "run"},
		factory: func(_ context.Context, request CodeRequest) (*CodeSession, error) {
			opened = request
			return nil, ErrCodeCheckoutLost
		}}
	code.resume(true)
	if code.Check() == nil {
		t.Fatal("unstaged work could be forgotten after a restart")
	}
	if err := code.open(context.Background(), ""); !errors.Is(err, ErrCodeCheckoutLost) {
		t.Fatal(err)
	}
	if opened.Recover != "conversation-code-2" || opened.ID != "conversation-code-3" {
		t.Fatal("wrong checkout continued", opened.Recover, opened.ID)
	}
	if code.Check() != nil || code.request.Recover != "" {
		t.Fatal("a lost checkout blocks the task for good")
	}

	state := t.TempDir()
	candidates := filepath.Join(state, "hot-cross-buns", "candidates", "run")
	if err := os.MkdirAll(candidates, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(candidates, "one.json"), []byte(`{"id":"one","status":"verified","patch_path":"code/one.patch","sha256":"aa"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	integration := &codeIntegration{request: Request{StateDir: state, RunID: "run"}, work: work, patches: map[string]string{}, accepted: map[string]string{}}
	tasks := []orchestrator.Task{{Status: "completed", Result: orchestrator.Result{ArtifactPath: "code/two.patch", ArtifactSHA256: "bb"}}}
	if err := integration.restore(map[string]string{"code/three.patch": "cc"}, tasks); err != nil {
		t.Fatal(err)
	}
	if integration.accepted["code/one.patch"] != "aa" || integration.patches["code/two.patch"] != "bb" || integration.patches["code/three.patch"] != "cc" || integration.next != 4 || len(integration.records) != 1 {
		t.Fatalf("patches were lost in the restart: %+v", integration)
	}
}

func TestAWorkersTaskResumesThoughMemoryChanged(t *testing.T) {
	state := t.TempDir()
	request := resumableRequest(t, state)
	request.MemoryContext = "Likes tea."
	ctx, stop := context.WithCancelCause(context.Background())
	first := &closingModel{close: func() { stop(agent.ErrSuspended) }, turns: []agent.Turn{{ToolCalls: []agent.ToolCall{
		{ID: "list", Name: workactivity.TodoTool, Arguments: json.RawMessage(morningTodo)},
	}}}}
	executor := func(model agent.Model) Executor {
		return Executor{Model: model, StateDir: state, WorkerModels: []WorkerModel{{Provider: "fixture/worker", Model: model}}}
	}
	if _, err := executor(first).Execute(ctx, request); !errors.Is(err, agent.ErrSuspended) {
		t.Fatal("closing the app did not suspend the task", err)
	}
	saved, _, err := ReadSavedWork(state, request.ConversationID, request.UserRequestID)
	if err != nil {
		t.Fatal(err)
	}
	request.Resume, request.RunID, request.MemoryContext = true, saved.Run, "Likes coffee."
	outcome, err := executor(&scriptedModel{turns: []agent.Turn{{Text: "Planned."}}}).Execute(context.Background(), request)
	if err != nil || outcome.Result.FinalText != "Planned." {
		t.Fatal("the worker's own record refused the resumed task", outcome.Result.FinalText, err)
	}
}
