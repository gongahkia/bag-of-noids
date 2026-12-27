package workrun

import (
	"strings"
	"testing"

	"github.com/gongahkia/bag-of-noids/internal/action"
	"github.com/gongahkia/bag-of-noids/internal/artifact"
	"github.com/gongahkia/bag-of-noids/internal/extension"
)

func TestQuestionsToTapAreOfferedWhereThereIsRoom(t *testing.T) {
	chat := Request{ForegroundApp: true, Mode: action.Inspect, Contract: artifact.InspectionContract()}
	small := plainConversationTurn(ConversationRequest{Text: "hi"}).System + compactSystem(extension.Features{}) + systemPrompt(chat, true)
	if !strings.Contains(routingSystem(extension.Features{}), askGuidance) || !strings.Contains(systemPrompt(chat, false), askGuidance) {
		t.Error("a quick reply or a task can't ask a question to tap")
	}
	if strings.Contains(small, "```ask") {
		t.Error("a small model's prompt spends its room on questions to tap")
	}
}
