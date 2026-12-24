package workrun

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestAutoAsksForALevelOnlyWhileOn(t *testing.T) {
	for _, on := range []bool{false, true} {
		request := ConversationRequest{Auto: on}
		schema := request.withChoices(conversationOutput).Schema
		if !json.Valid(schema) || strings.Contains(string(schema), `"level"`) != on || strings.Contains(request.addedGuidance(), "set level") != on {
			t.Fatal(on, string(schema))
		}
	}
}

func TestDecisionDropsModelsTheHostDidNotChoose(t *testing.T) {
	got := normalizeConversationDecision(ConversationDecision{Kind: "work", Level: "extreme", AutoProvider: "x", AutoModel: "y"}, false)
	if got.Level != "" || got.AutoProvider != "" || got.AutoModel != "" {
		t.Fatalf("%+v", got)
	}
	if normalizeConversationDecision(ConversationDecision{Kind: "work", Level: "high"}, false).Level != "high" {
		t.Fatal("a listed level is kept")
	}
}
