package workapp

import (
	"context"
	"testing"
	"time"

	"github.com/gongahkia/bag-of-noids/internal/workrun"
	"github.com/gongahkia/bag-of-noids/internal/worksession"
)

func TestTypedYesStartsOnlyThePlanItAnswered(t *testing.T) {
	config, _ := dialogueConfig(t)
	config.PreparePlan = func(context.Context, worksession.Request) (worksession.PlanContent, error) {
		content := dialoguePlanContent()
		content.Questions = nil
		return content, nil
	}
	config.RouteConversation = func(_ context.Context, request workrun.ConversationRequest, _ ConversationInput) (workrun.ConversationDecision, error) {
		if len(request.Tasks) != 1 || !request.Tasks[0].CanApprove {
			t.Error("the waiting plan could not be answered", request.Tasks)
			return workrun.ConversationDecision{Kind: "reply", Text: "?"}, nil
		}
		return workrun.ConversationDecision{Kind: "approve", Target: request.Tasks[0].ID}, nil
	}
	m := New(config).ConfigureDialogueHost(DialogueHost{CanStart: true})
	next, prepare := m.SubmitBridgeUploads(BridgeUploadSubmission{RequestID: "yes-plan-0001", Context: "conversation:" + m.conversation, Text: "Compare venues", PlanFirst: true})
	next, _ = next.(Model).Update(prepare())
	m = next.(Model)
	m.background = true // a plan's own chat is not the one on screen
	task, _ := m.localConversationTask(m.requests.Requests[0])
	if _, _, err := m.approveInWords("plan-stale"); err == nil {
		t.Fatal("an older version of the plan was approved")
	}
	if approved, _, err := m.approveInWords(task.ReviewControlID); err != nil || approved.requests.Requests[0].Plan.Approval == nil {
		t.Fatal("a yes did not start the plan", err)
	}
}

func TestTypedYesNeverAnswersALaterCard(t *testing.T) {
	config, _ := dialogueConfig(t)
	var seen workrun.ConversationRequest
	config.RouteConversation = func(_ context.Context, request workrun.ConversationRequest, _ ConversationInput) (workrun.ConversationDecision, error) {
		seen = request
		return workrun.ConversationDecision{Kind: "reply", Text: "OK."}, nil
	}
	for name, at := range map[string]time.Time{"before": time.Now().Add(time.Hour), "after": time.Now().Add(-time.Hour)} {
		m := New(config).ConfigureDialogueHost(DialogueHost{CanStart: true, Peers: nil})
		m.running, m.activeRequest = true, "0123456789abcdef0123456789abcdef"
		m.requests.Requests = []worksession.Request{{ID: m.activeRequest, Text: "remind me", State: "running"}}
		m.interaction, m.interactionAt = &workrun.Interaction{ID: 1, Kind: "schedule_change"}, at
		m, command := dialogueSubmit(t, m, "yes-timing-"+name, "yes")
		routeDialogue(t, m, command)
		if len(seen.Tasks) != 1 || seen.Tasks[0].CanApprove != (name == "after") {
			t.Fatal("wrong card could be answered", name, seen.Tasks)
		}
	}
}

func TestTypedYesLeavesSendsToTheirButton(t *testing.T) {
	m := Model{running: true, activeRequest: "one", interaction: &workrun.Interaction{ID: 1, Kind: "action"}}
	task, ok := m.localConversationTask(worksession.Request{ID: "one", Text: "email mina", State: "running"})
	if !ok || task.CanApprove {
		t.Fatal("a send could be approved in words", task)
	}
}
