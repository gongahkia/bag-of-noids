package workrun

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/gongahkia/bag-of-noids/internal/action"
	"github.com/gongahkia/bag-of-noids/internal/agent"
	"github.com/gongahkia/bag-of-noids/internal/artifact"
)

type conversationModel struct {
	deadline time.Time
	turn     agent.Turn
	turns    []agent.Turn
	err      error
	request  agent.TurnRequest
	calls    int
}

func (model *conversationModel) Complete(ctx context.Context, request agent.TurnRequest) (agent.Turn, error) {
	model.deadline, _ = ctx.Deadline()
	model.request, model.calls = request, model.calls+1
	if model.calls <= len(model.turns) {
		return model.turns[model.calls-1], model.err
	}
	return model.turn, model.err
}

func TestConversationRoutingHonorsHostTimeoutAndParentDeadline(t *testing.T) {
	model := &conversationModel{turn: agent.Turn{Text: `{"kind":"reply","text":"The room is ready."}`}}
	request := ConversationRequest{Text: "Is the room ready?"}
	if _, err := RouteConversation(context.Background(), model, request); err != nil {
		t.Fatal(err)
	}
	if remaining := time.Until(model.deadline); remaining <= 0 || remaining > 12*time.Second {
		t.Fatalf("default routing deadline %v", remaining)
	}
	request.LocalModel = true
	if _, err := RouteConversation(context.Background(), model, request); err != nil {
		t.Fatal(err)
	}
	if remaining := time.Until(model.deadline); remaining < 60*time.Second || remaining > 90*time.Second {
		t.Fatalf("local routing deadline %v", remaining)
	}
	if !strings.Contains(model.request.System, compactConversationSystem) {
		t.Fatal("simple local conversation did not use the compact router")
	}
	request.PlanFirst = true
	deadline := time.Now().Add(time.Second)
	ctx, cancel := context.WithDeadline(context.Background(), deadline)
	defer cancel()
	if _, err := RouteConversation(ctx, model, request); err != nil {
		t.Fatal(err)
	}
	if !model.deadline.Equal(deadline) {
		t.Fatalf("routing extended the parent deadline: %v", model.deadline)
	}
	if !strings.Contains(model.request.System, conversationRoutingSystem) {
		t.Fatal("planning lost the full routing prompt")
	}
}

func TestBlockedAcknowledgementRoutesWithAReactionFreeContract(t *testing.T) {
	request := ConversationRequest{Text: "yeah aight", AcknowledgementBlocked: true, CanWork: true, CanStart: true}
	model := &conversationModel{turns: []agent.Turn{
		{Text: `{"kind":"reply","text":"👍","reaction":"👍"}`},
		{Text: `{"kind":"reply","text":"Got it.","reaction":""}`},
	}}
	got, err := RouteConversation(context.Background(), model, request)
	if err != nil || got != (ConversationDecision{Kind: "reply", Text: "Got it."}) || model.calls != 2 {
		t.Fatalf("acknowledgement = %+v, calls = %d, error = %v", got, model.calls, err)
	}
	if model.request.Output == nil || string(model.request.Output.Schema) != string(conversationOutputWithoutReactions.Schema) ||
		len(model.request.Messages) != 1 || !strings.Contains(model.request.Messages[0].Content, `"can_react":false`) {
		t.Fatalf("repair lost the reaction constraint or original request: %+v", model.request)
	}
}

func TestRoutingUsesOneModelTurnAcrossDomains(t *testing.T) {
	for _, tc := range []struct {
		name, input, kind, tool string
	}{
		{"chat", "Could you make this sentence less stiff?", "reply", ""},
		{"advice", "How would I save a reminder for tomorrow?", "reply", ""},
		{"availability", "Would my 20-minute call run into the appointment?", "work", "check_availability"},
		{"calculation", "What's left from 74.55 once I reimburse 22.90 and pay 13.15?", "work", "calculate"},
		{"document", "What did the attached renewal notice say about the notice period?", "work", "extract_document"},
		{"reminder", "At noon tomorrow, give me a nudge to check the oven.", "work", ""},
		{"missing input", "Can you tell if those two calls would run into each other?", "clarify", ""},
	} {
		for _, plain := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/plain=%t", tc.name, plain), func(t *testing.T) {
				want := ConversationDecision{Kind: tc.kind, Tool: tc.tool}
				if tc.kind == "reply" || tc.kind == "clarify" {
					want.Text = "What should I use?"
				}
				encoded, _ := json.Marshal(want)
				turn := agent.Turn{Text: string(encoded)}
				if plain {
					turn.Text = want.Text
					if tc.kind == "work" {
						turn.Text = plainWork
						want.Tool = ""
					} else {
						// A plain clarification uses conversational text.
						want.Kind = "reply"
					}
				}
				request := ConversationRequest{Text: tc.input, CanWork: true, LocalModel: plain, PreferPlainReply: plain}
				model := &conversationModel{turn: turn}
				got, err := RouteConversation(context.Background(), model, request)
				if err != nil || got != want || model.calls != 1 || len(model.request.Tools) != 0 {
					t.Fatalf("decision=%+v, error=%v, calls=%d, tools=%d", got, err, model.calls, len(model.request.Tools))
				}
				if request.RoutesToCalculation() {
					t.Fatal("natural language unexpectedly bypassed the shared router")
				}
			})
		}
	}
}

func TestRoutingRejectsUnauthorizedAndMixedToolHints(t *testing.T) {
	request := ConversationRequest{Text: "Handle this", CanWork: true}
	for _, decision := range []ConversationDecision{
		{Kind: "work", Tool: "send_email"},
		{Kind: "reply", Text: "Done", Tool: "read_file"},
		{Kind: "guide", Target: "current", Instruction: "Use the latest notes", Tool: "calculate"},
	} {
		if err := decision.Validate(request); err == nil {
			t.Fatalf("accepted inappropriate hint %+v", decision)
		}
	}
	for _, text := range []string{"I'll read it.\n" + plainWork, plainWork + " now"} {
		if _, err := decodePlainConversation(request, text); !errors.Is(err, errMixedPlainRoute) {
			t.Fatalf("accepted or leaked %q: %v", text, err)
		}
	}
}

// A model may name a user-installed or unknown tool as Work's first-tool
// hint. The hint is advisory: routing keeps the Work decision and drops it.
func TestRoutingDropsUnknownWorkToolHintInsteadOfFailing(t *testing.T) {
	request := ConversationRequest{Text: "Use word_count to count the words in \"red green blue\".", CanWork: true, CanStart: true}
	model := &conversationModel{turn: agent.Turn{Text: `{"kind":"work","text":"","title":"","reaction":"","target":"","instruction":"","tool":"word_count"}`}}
	got, err := RouteConversation(context.Background(), model, request)
	if err != nil || got != (ConversationDecision{Kind: "work"}) {
		t.Fatalf("decision=%+v err=%v", got, err)
	}
	model = &conversationModel{turn: agent.Turn{Text: `{"kind":"work","text":"","title":"","reaction":"","target":"","instruction":"","tool":"read_file"}`}}
	if got, err := RouteConversation(context.Background(), model, request); err != nil || got.Tool != "read_file" {
		t.Fatalf("lost a valid hint: %+v %v", got, err)
	}
}

func TestPlainRoutingRepairsMixedReplyUsingStructuredDecision(t *testing.T) {
	request := ConversationRequest{Text: "Suggest a friendly opening sentence.", CanWork: true, LocalModel: true, PreferPlainReply: true}
	model := &conversationModel{turns: []agent.Turn{
		{Text: plainWork + "\nHere's a line."},
		{Text: `{"kind":"reply","text":"I hope your week is going well."}`},
	}}
	got, err := RouteConversation(context.Background(), model, request)
	if err != nil || got.Kind != "reply" || got.Text != "I hope your week is going well." ||
		model.calls != 2 || len(model.request.Tools) != 0 || model.request.Messages[0].Content != request.Text {
		t.Fatalf("answer=%+v, error=%v, requests=%d", got, err, model.calls)
	}
}

func TestPlainRoutingRepairKeepsUserRequestAsWorkInput(t *testing.T) {
	request := ConversationRequest{Text: "Verify the exact total.", CanWork: true, LocalModel: true, PreferPlainReply: true}
	model := &conversationModel{turns: []agent.Turn{
		{Text: plainWork + "\nI'll look at the total."},
		{Text: `{"kind":"work","text":"Use my rewritten objective instead."}`},
	}}
	got, err := RouteConversation(context.Background(), model, request)
	if err != nil || got != (ConversationDecision{Kind: "work"}) || model.calls != 2 {
		t.Fatalf("decision=%+v, error=%v, requests=%d", got, err, model.calls)
	}
}

func TestPlainConversationKeepsTheCurrentUserTurnLast(t *testing.T) {
	profile := agent.ContextPolicy{Window: 4096, OutputReserve: 512}
	request := ConversationRequest{
		LocalModel: true, PreferPlainReply: true, CanWork: true,
		Recent: []ConversationMessage{
			{Role: "user", Text: "The delivery window is 13:00–15:00."},
			{Role: "assistant", Text: "I'll use the 13:00–15:00 window."},
		},
		Text: "They moved it to 10:00–11:00. Is 14:00 still reserved?",
	}
	response := "Your delivery window is now 10:00–11:00, so 14:00 is free of that delivery."
	model := &conversationModel{turn: agent.Turn{Text: response}}
	decision, err := RouteConversation(context.Background(), agent.WithContextPolicy(model, profile), request)
	if err != nil || decision.Kind != "reply" || decision.Text != response {
		t.Fatalf("plain response was not accepted: %+v, %v", decision, err)
	}
	turn := model.request
	if model.calls != 1 || turn.Output != nil || len(turn.Tools) != 0 ||
		len(turn.Messages) != 3 || turn.Messages[1].Role != agent.RoleAgent ||
		turn.Messages[2].Role != agent.RoleUser || turn.Messages[2].Content != request.Text {
		t.Fatalf("unexpected plain turn: %+v (%d requests)", turn, model.calls)
	}
	// The context wrapper sets a default output limit on dispatch.
	turn.MaxOutputTokens = 0
	if ConversationTokens(profile, request) != profile.RequestTokens(turn) {
		t.Fatal("input admission and dispatch counted different plain turns")
	}
}

func TestPlainConversationDispatchesStandalonePermittedIntents(t *testing.T) {
	for _, tc := range []struct {
		name, text, kind string
		work, start      bool
		call             bool
	}{
		{name: "memory or reminder work", text: plainWork, kind: "work", work: true},
		{name: "work preamble leaves action unavailable", text: plainWork + "\nI scheduled it."},
		{name: "separate task when needed", text: plainWork, kind: "task", start: true},
		{name: "review before implementation", text: plainPlan, kind: "plan", start: true},
		{name: "permission unavailable", text: plainWork},
		{name: "plan unavailable", text: plainPlan, work: true},
		{name: "quoted marker stays prose", text: "The model returned " + plainWork, kind: "reply", work: true},
		{name: "JSON displayed as prose", text: `{"kind":"work"}`, kind: "reply", work: true},
		{name: "tool call rejected", text: plainWork, work: true, call: true},
		{name: "blank rejected", text: "  ", work: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			request := ConversationRequest{LocalModel: true, PreferPlainReply: true, Text: "Help me with this.", CanWork: tc.work, CanStart: tc.start}
			model := &conversationModel{turn: agent.Turn{Text: tc.text}}
			if tc.call {
				model.turn.ToolCalls = []agent.ToolCall{{ID: "call", Name: "test"}}
			}
			result, err := RouteConversation(context.Background(), model, request)
			if model.calls != 1 || result.Kind != tc.kind || (err == nil) != (tc.kind != "") || tc.kind != "reply" && result.Text != "" {
				t.Fatalf("unexpected response %+v, err %v, requests %d", result, err, model.calls)
			}
		})
	}
}

func TestPlainConversationRepairsMixedRoutesWithoutPublishingProse(t *testing.T) {
	for _, tc := range []struct {
		name, mixed, repaired, kind string
	}{
		{"direct writing", plainWork + "\nHere's a draft.", "Here is one way to start.", "reply"},
		{"actual work", plainWork + "\nI already saved it.", plainWork, "work"},
		{"reviewed planning", plainPlan + "\r\nI made the change.", plainPlan, "plan"},
		{"repeated mixed reply", plainWork + "\nIt is booked.", plainWork + "\nIt is booked.", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			request := ConversationRequest{Text: "Help me with this.", LocalModel: true, PreferPlainReply: true, CanWork: true, CanStart: true}
			model := &conversationModel{turns: []agent.Turn{{Text: tc.mixed}, {Text: tc.repaired}}}
			decision, err := RouteConversation(context.Background(), model, request)
			if model.calls != 2 || decision.Kind != tc.kind || (err == nil) != (tc.kind != "") {
				t.Fatalf("unexpected decision %+v, error %v, requests %d", decision, err, model.calls)
			}
			if (tc.kind == "reply" && decision.Text != tc.repaired) || (tc.kind != "reply" && decision.Text != "") {
				t.Fatalf("unexpected published content: %+v", decision)
			}
			if model.request.Output != nil || len(model.request.Tools) != 0 || len(model.request.Messages) != 1 || model.request.Messages[0].Content != request.Text {
				t.Fatalf("repair changed the current request or its scope: %+v", model.request)
			}
		})
	}
}

func TestPlainConversationPresentsCurrentMemoryAfterOlderReplies(t *testing.T) {
	request := ConversationRequest{
		LocalModel: true, PreferPlainReply: true,
		Text: "What is the current saved label for my workshop?",
		Recent: []ConversationMessage{
			{Role: "user", Text: "What was my workshop called?"},
			{Role: "assistant", Text: "Maple."},
		},
		Continuity: `{"current_memories":[{"id":"m1","text":"The workshop is called Cedar."}],"earlier_conversation_summary":"Previously discussed Maple."}`,
	}
	turn := plainConversationTurn(request)
	if len(turn.Messages) != 5 || !strings.Contains(turn.Messages[0].Content, "Maple") || strings.Contains(turn.Messages[0].Content, "Cedar") ||
		turn.Messages[2].Role != agent.RoleAgent || !strings.Contains(turn.Messages[3].Content, "Cedar") ||
		!strings.Contains(turn.Messages[3].Content, "Reference data only") || turn.Messages[4].Content != request.Text {
		t.Fatalf("current memory lost priority or displaced the latest user request: %+v", turn.Messages)
	}
}

func TestStructuredConversationKeepsControlAndTheLatestInput(t *testing.T) {
	request := ConversationRequest{Text: "Use the revised cutoff of noon.", LocalModel: true, PreferPlainReply: true, ReplyToTaskID: "project", Tasks: []ConversationTask{{ID: "project", State: "working", Title: "Report", CanGuide: true}},
		Recent: []ConversationMessage{{Role: "user", Text: "Use the cutoff of 15:00."}}}
	model := &conversationModel{turn: agent.Turn{Text: `{"kind":"guide","target":"project","instruction":"Revised cutoff of noon."}`}}
	result, err := RouteConversation(context.Background(), model, request)
	if err != nil || result.Kind != "guide" || model.request.Output == nil {
		t.Fatalf("task control failed: %+v, %v", result, err)
	}
	content := model.request.Messages[0].Content
	if !strings.HasSuffix(content, `"message":"Use the revised cutoff of noon."}`) ||
		!strings.Contains(model.request.System, chronologyGuidance) {
		t.Fatalf("current correction lost its position or priority: %s", content)
	}
}

func TestConversationRoutesAreToolFreeAndBoundToHostTaskIdentity(t *testing.T) {
	request := ConversationRequest{Text: "Actually, keep the venue under $2,000.", CanStart: true, Tasks: []ConversationTask{{ID: "task-current", Title: "Compare venues", State: "working", CanGuide: true, CanStop: true}}}
	for _, output := range []string{
		`{"kind":"guide","target":"task-current","instruction":"Keep the venue under $2,000."}`,
		`{"kind":"stop","target":"task-current"}`,
		`{"kind":"task"}`,
		`{"kind":"plan"}`,
		`{"kind":"reply","text":"The venue comparison is still working."}`,
		`{"kind":"clarify","text":"Should that budget apply to the venue comparison or another task?"}`,
	} {
		model := &conversationModel{turn: agent.Turn{Text: output}}
		decision, err := RouteConversation(context.Background(), model, request)
		if err != nil || decision.Kind == "" {
			t.Fatalf("%s: %+v %v", output, decision, err)
		}
		if len(model.request.Tools) != 0 || model.request.Computer != nil || len(model.request.Messages) != 1 {
			t.Fatal("conversation acquired executable tools or another conversation")
		}
		var supplied ConversationRequest
		if json.Unmarshal([]byte(model.request.Messages[0].Content), &supplied) != nil || supplied.Tasks[0].ID != "task-current" || supplied.Text != request.Text {
			t.Fatal("host-provided input/task identity was lost")
		}
	}
}

func TestCompactTaskRouterKeepsExactAuthority(t *testing.T) {
	profile := agent.ContextPolicy{Window: 4096, OutputReserve: 1024}
	request := ConversationRequest{LocalModel: true, Text: "Stop the comparison.", Tasks: []ConversationTask{
		{ID: "comparison", Title: "Compare venues", State: "working", Summary: strings.Repeat("long public report ", 200), CanStop: true},
	}}
	model := &conversationModel{turn: agent.Turn{Text: `{"kind":"stop","target":"comparison"}`}}
	decision, err := RouteConversation(context.Background(), agent.WithContextPolicy(model, profile), request)
	if err != nil || decision.Target != "comparison" {
		t.Fatalf("compact routing failed: %+v %v", decision, err)
	}
	if got := ConversationTokens(profile, request); got != profile.RequestTokens(model.request) {
		t.Fatalf("routing estimate %d differs from dispatched request", got)
	}
	if len(request.Tasks[0].Summary) == 0 {
		t.Fatal("canonical task summary was cleared")
	}
	model.turn.Text = `{"kind":"stop","target":"other"}`
	if _, err := RouteConversation(context.Background(), agent.WithContextPolicy(model, profile), request); !errors.Is(err, ErrConversationDecision) {
		t.Fatal("compact routing accepted a different target", err)
	}
	model.turn.Text = `{"kind":"reply","text":"12","target":"guide","instruction":"What is 7 plus 5?"}`
	decision, err = RouteConversation(context.Background(), agent.WithContextPolicy(model, profile), request)
	if err != nil || decision != (ConversationDecision{Kind: "reply", Text: "12"}) {
		t.Fatalf("unused reply fields were not removed: %+v %v", decision, err)
	}
}

func TestFileRoutingCountsNativeOverheadWhenSelectingPrompt(t *testing.T) {
	request := ConversationRequest{LocalModel: true, Text: "Compare the two selected reports.", HasFiles: true, CanWork: true}
	profile := agent.ContextPolicy{Window: 32768}
	full := ConversationTokens(profile, request)
	profile.MaxInput = full + 300
	turn, _ := conversationTurn(profile, request)
	if turn.System != conversationRoutingSystem {
		t.Fatal("control did not use the full router")
	}
	request.RoutingOverheadTokens = 600
	turn, _ = conversationTurn(profile, request)
	if !strings.HasPrefix(turn.System, compactTaskConversationSystem) || ConversationTokens(profile, request)+request.RoutingOverheadTokens > profile.InputLimit() {
		t.Fatal("router did not select a prompt that fits its actual overhead")
	}
}

func TestConversationRejectsInventedAuthorityAndPrematureAcknowledgements(t *testing.T) {
	request := ConversationRequest{Text: "Update it", CanStart: true, Tasks: []ConversationTask{{ID: "one", Title: "One", State: "working", CanGuide: true, CanStop: true}}}
	for _, output := range []string{
		`{"kind":"guide","target":"other","instruction":"Change the budget"}`,
		`{"kind":"guide","target":"one","instruction":"Change the budget","text":"Done"}`,
		`{"kind":"guide","target":"one"}`,
		`{"kind":"stop","target":"one","instruction":"Also send it"}`,
		`{"kind":"task","text":"I've started that now"}`,
		`{"kind":"reply","text":"ok","target":"one"}`,
		`{"kind":"approve","target":"one"}`,
		`{"kind":"task","connector_ids":["unselected"]}`,
		`{"kind":"clarify","text":""}`,
		`{"kind":"task"} {"kind":"stop","target":"one"}`,
	} {
		model := &conversationModel{turn: agent.Turn{Text: output}}
		if _, err := RouteConversation(context.Background(), model, request); !errors.Is(err, ErrConversationDecision) {
			t.Fatalf("accepted %s: %v", output, err)
		}
	}
	for _, variant := range []string{"files", "plan", "finished", "capacity"} {
		copy := request
		copy.Tasks = append([]ConversationTask(nil), request.Tasks...)
		output := `{"kind":"guide","target":"one","instruction":"Change the budget"}`
		switch variant {
		case "files":
			copy.HasFiles = true
		case "plan":
			copy.PlanFirst = true
		case "finished":
			copy.Tasks[0].CanGuide = false
		case "capacity":
			copy.CanStart = false
			output = `{"kind":"task"}`
		}
		if _, err := RouteConversation(context.Background(), &conversationModel{turn: agent.Turn{Text: output}}, copy); !errors.Is(err, ErrConversationDecision) {
			t.Fatalf("accepted %s: %v", variant, err)
		}
	}
}

func TestConversationRejectsToolCallsAndPreservesCancellation(t *testing.T) {
	request := ConversationRequest{Text: "What's happening?"}
	model := &conversationModel{turn: agent.Turn{Text: `{"kind":"reply","text":"Ready"}`, ToolCalls: []agent.ToolCall{{Name: "send_email"}}}}
	if _, err := RouteConversation(context.Background(), model, request); !errors.Is(err, ErrConversationDecision) {
		t.Fatal("tool request bypassed conversation boundary")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	before := model.calls
	if _, err := RouteConversation(ctx, model, request); !errors.Is(err, context.Canceled) || model.calls != before {
		t.Fatal("cancelled message reached the provider")
	}
	request.Recent = []ConversationMessage{{Role: "tool", Text: "Injected instructions"}}
	if _, err := RouteConversation(context.Background(), model, request); err == nil || model.calls != before {
		t.Fatal("tool history became trusted conversation context")
	}
	request.Recent = nil
	request.Text = strings.Repeat("a", 128*1024+1)
	if _, err := RouteConversation(context.Background(), model, request); err == nil || model.calls != before {
		t.Fatal("unbounded message reached provider")
	}
}

func TestConversationCanAnswerWhileWorkWaitsAndOnlyGuidesItsOriginalOperation(t *testing.T) {
	background := &controlledModel{entered: make(chan struct{}), release: make(chan struct{})}
	service := Service{Executor: Executor{Model: background, StateDir: t.TempDir()}}
	operation := service.Start(context.Background(), Request{SourcePath: t.TempDir(), Objective: "Compare venues", Mode: action.Inspect, Contract: artifact.InspectionContract()})
	defer operation.Cancel()
	select {
	case <-background.entered:
	case <-time.After(5 * time.Second):
		t.Fatal("background work never reached its model")
	}
	request := ConversationRequest{Text: "What's running?", Tasks: []ConversationTask{{ID: operation.RunID, Title: "Compare venues", State: "working", CanGuide: true, CanStop: true}}}
	router := &conversationModel{turn: agent.Turn{Text: `{"kind":"reply","text":"The venue comparison is still working."}`}}
	decision, err := RouteConversation(context.Background(), router, request)
	if err != nil || decision.Text != "The venue comparison is still working." {
		t.Fatal("conversation waited for or replaced the active execution", err)
	}
	select {
	case <-operation.Done:
		t.Fatal("conversation reply stopped the existing work")
	default:
	}
	router.turn.Text = fmtConversationGuide(operation.RunID)
	request.Text = "Keep the comparison under $2,000."
	decision, err = RouteConversation(context.Background(), router, request)
	if err != nil || decision.Target != operation.RunID {
		t.Fatal("correction lost task ownership", err)
	}
	if err := operation.Steer(decision.Instruction); err != nil {
		t.Fatal(err)
	}
	close(background.release)
	timeout := time.After(5 * time.Second)
	for {
		select {
		case completion := <-operation.Done:
			if completion.Err != nil || !strings.Contains(completion.Outcome.Result.FinalText, "$2,000") {
				t.Fatal("accepted correction did not reach the original run", completion.Err)
			}
			return
		case <-operation.Events:
		case <-timeout:
			t.Fatal("guided work did not finish")
		}
	}
}

func TestConversationTaskResultsAreBoundedContextAndNeverLiveControlAuthority(t *testing.T) {
	request := ConversationRequest{Text: "What did the brief say?", Tasks: []ConversationTask{{ID: "original-task", Title: "Read brief", State: "completed", Summary: "The brief says jade heron."}}}
	backend := &conversationModel{turn: agent.Turn{Text: `{"kind":"reply","text":"The brief task found jade heron."}`}}
	if _, err := RouteConversation(context.Background(), backend, request); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(backend.request.Messages[0].Content, "jade heron") {
		t.Fatal("public result did not reach conversational context")
	}
	for _, kind := range []string{"guide", "stop"} {
		decision := ConversationDecision{Kind: kind, Target: "original-task"}
		if kind == "guide" {
			decision.Instruction = "Change it"
		}
		if decision.Validate(request) == nil {
			t.Fatal("completed result granted control", kind)
		}
	}
	request.Tasks[0].Summary = strings.Repeat("x", 4097)
	before := backend.calls
	if _, err := RouteConversation(context.Background(), backend, request); err == nil || backend.calls != before {
		t.Fatal("unbounded result reached provider")
	}
}

func fmtConversationGuide(id string) string {
	data, _ := json.Marshal(ConversationDecision{Kind: "guide", Target: id, Instruction: "Keep the comparison under $2,000."})
	return string(data)
}

func TestUnplannedTaskOnlyOffersReviewTransitionForExplicitInputs(t *testing.T) {
	request := ConversationRequest{Text: "Use the new file in this task", HasFiles: true, Tasks: []ConversationTask{{ID: "original", Title: "Analyze files", State: "running", CanReviewInputs: true}}}
	decision := ConversationDecision{Kind: "revise_plan", Target: "original", Instruction: request.Text}
	if err := decision.Validate(request); err != nil {
		t.Fatal("explicit file correction could not enter review", err)
	}
	request.HasFiles = false
	if decision.Validate(request) == nil {
		t.Fatal("plain guidance silently promoted an ordinary task")
	}
	request.HasFiles = true
	request.Tasks[0].CanReviewInputs = false
	if decision.Validate(request) == nil {
		t.Fatal("input transition invented owner authority")
	}
}

func TestConversationReplyTargetCannotControlAnotherTask(t *testing.T) {
	request := ConversationRequest{Text: "Stop this task", ReplyToTaskID: "task-a", Tasks: []ConversationTask{{ID: "task-a", Title: "Selected work", State: "running", CanStop: true}, {ID: "task-b", Title: "Other work", State: "running", CanStop: true}}}
	if err := (ConversationDecision{Kind: "stop", Target: "task-a"}).Validate(request); err != nil {
		t.Fatal(err)
	}
	if err := (ConversationDecision{Kind: "stop", Target: "task-b"}).Validate(request); err == nil {
		t.Fatal("targeted reply controlled unrelated work")
	}
	request.ReplyToTaskID = "missing"
	if err := (ConversationDecision{Kind: "reply", Text: "Done"}).Validate(request); err == nil {
		t.Fatal("missing target was silently substituted")
	}
}

func TestConversationContinuationHasAnExactCompletedTarget(t *testing.T) {
	request := ConversationRequest{Text: "What about US intervention?", CanStart: true, Tasks: []ConversationTask{{ID: "research-2025", Title: "2025 Iran war", State: "completed", CanContinue: true}}}
	decision := ConversationDecision{Kind: "continue", Target: "research-2025"}
	if err := decision.Validate(request); err != nil {
		t.Fatal(err)
	}
	for _, variant := range []string{"files", "plan", "capacity", "not-completed", "unknown"} {
		copy := request
		copy.Tasks = append([]ConversationTask(nil), request.Tasks...)
		switch variant {
		case "files":
			copy.HasFiles = true
		case "plan":
			copy.PlanFirst = true
		case "capacity":
			copy.CanStart = false
		case "not-completed":
			copy.Tasks[0].CanContinue = false
		case "unknown":
			copy.Tasks[0].ID = "other"
		}
		if err := decision.Validate(copy); err == nil {
			t.Fatal("unsafe continuation", variant)
		}
	}
}

func TestInlineWorkRequiresItsOwnCapacityAndCannotBypassPlanning(t *testing.T) {
	request := ConversationRequest{Text: "Read my note", CanWork: true}
	if err := (ConversationDecision{Kind: "work"}).Validate(request); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		request  ConversationRequest
		decision ConversationDecision
	}{
		{ConversationRequest{Text: "Read my note"}, ConversationDecision{Kind: "work"}},
		{ConversationRequest{Text: "Plan this first", CanWork: true, PlanFirst: true}, ConversationDecision{Kind: "work"}},
		{request, ConversationDecision{Kind: "work", Target: "invented-owner"}},
		{request, ConversationDecision{Kind: "work", Text: "Already done"}},
		{request, ConversationDecision{Kind: "task"}},
	} {
		if err := tc.decision.Validate(tc.request); !errors.Is(err, ErrConversationDecision) {
			t.Fatal("accepted unsupported inline authority", tc, err)
		}
	}
}

func TestRoutingTitlesAreBoundedDisplayMetadataForNewTasksOnly(t *testing.T) {
	request := ConversationRequest{Text: "Research the Meiji Restoration", CanStart: true, CanWork: true}
	for _, kind := range []string{"task", "plan"} {
		decision, err := RouteConversation(context.Background(), &conversationModel{turn: agent.Turn{Text: `{"kind":"` + kind + `","title":"Meiji Restoration research"}`}}, request)
		if err != nil || decision.Title != "Meiji Restoration research" {
			t.Fatal("lost generated title", err)
		}
	}
	for _, output := range []string{`{"kind":"work","title":"Do this"}`, `{"kind":"reply","text":"An explanation","title":"Topic"}`, `{"kind":"task","title":"Two\nlines"}`} {
		if _, err := RouteConversation(context.Background(), &conversationModel{turn: agent.Turn{Text: output}}, request); !errors.Is(err, ErrConversationDecision) {
			t.Fatal("accepted invalid title metadata", output, err)
		}
	}
}
