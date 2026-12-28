package workrun

import (
	"testing"

	"github.com/gongahkia/bag-of-noids/internal/fileaccess"
)

func TestOnlyUndoableCardsCanBeAnsweredInWords(t *testing.T) {
	for kind, preview := range map[string]any{
		"schedule_change": nil, "web_access": nil, "connected_read": nil,
		"file_access": fileaccess.Review{Access: "write"},
		"app_change":  map[string]any{"setting": "memory", "action": "forget"},
	} {
		if asks, ok := ApprovableInWords(kind, preview); !ok || asks == "" {
			t.Fatal("a yes was refused for", kind)
		}
	}
	for _, kind := range []string{"action", "browser", "command", "desktop", "mcp_call", "extension_call", "something_new"} {
		if _, ok := ApprovableInWords(kind, nil); ok {
			t.Fatal("a typed yes could approve", kind)
		}
	}
	for _, setting := range []string{"extension_setup", "mcp_setup", "connections", "data_action", "folder", "usage_limits", "retention"} {
		if _, ok := ApprovableInWords("app_change", map[string]any{"setting": setting, "action": "set"}); ok {
			t.Fatal("a typed yes could change", setting)
		}
	}
}

func TestApproveNeedsAnExactAnswerableTask(t *testing.T) {
	request := ConversationRequest{Text: "ya thats fine", Tasks: []ConversationTask{{ID: "one", Title: "Remind me", State: "waiting for review", CanApprove: true}, {ID: "two", Title: "Email Mina", State: "review"}}}
	yes := ConversationDecision{Kind: "approve", Target: "one"}
	if err := yes.Validate(request); err != nil {
		t.Fatal(err)
	}
	if err := (ConversationDecision{Kind: "approve", Target: "two"}).Validate(request); err == nil {
		t.Fatal("approved a card that needs its button")
	}
	if err := (ConversationDecision{Kind: "approve", Target: "one", Instruction: "at 11"}).Validate(request); err == nil {
		t.Fatal("approved with a change")
	}
	request.HasFiles = true
	if err := yes.Validate(request); err == nil {
		t.Fatal("approved with new files")
	}
}
