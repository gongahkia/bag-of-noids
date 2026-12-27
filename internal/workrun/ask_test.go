package workrun

import (
	"strings"
	"testing"

	"github.com/gongahkia/bag-of-noids/internal/action"
	"github.com/gongahkia/bag-of-noids/internal/agent"
	"github.com/gongahkia/bag-of-noids/internal/artifact"
	"github.com/gongahkia/bag-of-noids/internal/extension"
)

func TestQuestionsToTapAreOfferedAtEverySize(t *testing.T) {
	chat := Request{ForegroundApp: true, Mode: action.Inspect, Contract: artifact.InspectionContract()}
	if !strings.Contains(routingSystem(extension.Features{}), askGuidance) || !strings.Contains(systemPrompt(chat, false), askGuidance) {
		t.Error("a quick reply or a task can't ask a question to tap")
	}
	hi := ConversationRequest{Text: "hi", LocalModel: true}
	for _, test := range []struct {
		window int
		offers bool
	}{{2048, false}, {32768, true}, {131072, true}} {
		profile := agent.ContextPolicy{Window: test.window}
		turn, _ := conversationTurn(profile, hi)
		plain := offerAsk(profile, plainConversationTurn(hi), 0)
		for name, system := range map[string]string{"reply": turn.System, "plain": plain.System} {
			if strings.Contains(system, shortAskGuidance) != test.offers || strings.Contains(system, askGuidance) {
				t.Errorf("%s at %d tokens: offered = %t", name, test.window, !test.offers)
			}
		}
	}
}
