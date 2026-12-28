package workrun

import (
	"context"
	"strings"
	"testing"

	"github.com/gongahkia/bag-of-noids/internal/agent"
)

func TestAgreeingToWorkStartsIt(t *testing.T) {
	model := &conversationModel{turn: agent.Turn{Text: `{"kind":"reply","text":"I'll set it up.","title":"","reaction":"","target":"","instruction":"","tool":"","card":"setup:brief","card_answer":"accept"}`}}
	got, err := RouteConversation(context.Background(), model, ConversationRequest{Text: "yes", CanWork: true, Cards: []ConversationCard{{ID: "setup:brief", Title: "Want a brief?", Yes: true, Work: true}}})
	if err != nil || got != (ConversationDecision{Kind: "work"}) {
		t.Fatalf("%+v %v", got, err)
	}
}

func TestReplyCanPutAwayOnlyACardOnScreen(t *testing.T) {
	cards := []ConversationCard{{ID: "setup:google-check", Section: "Setup", Title: "Gmail isn't answering yet", Button: "Check again"}, {ID: "setup:google", Title: "Want me to connect Gmail?", Yes: true}, {ID: "setup:notifications", Title: "Turn on notifications?", Laptop: true}}
	for name, test := range map[string]struct {
		cards               []ConversationCard
		reply, card, answer string
	}{
		"turned down":     {cards, `"card":"setup:google-check","card_answer":"dismiss"`, "setup:google-check", "dismiss"},
		"another time":    {cards, `"card":"setup:google-check","card_answer":"later"`, "setup:google-check", "later"},
		"agreed":          {cards, `"card":"setup:google","card_answer":"accept"`, "setup:google", "accept"},
		"laptop only":     {cards, `"card":"setup:notifications","card_answer":"accept"`, "", ""},
		"has a button":    {cards, `"card":"setup:google-check","card_answer":"accept"`, "", ""},
		"unrelated":       {cards, `"card":"","card_answer":""`, "", ""},
		"no such card":    {cards, `"card":"needs:invoice","card_answer":"dismiss"`, "", ""},
		"no answer given": {cards, `"card":"setup:google-check","card_answer":""`, "", ""},
		"none on screen":  {nil, `"card":"setup:google-check","card_answer":"dismiss"`, "", ""},
	} {
		t.Run(name, func(t *testing.T) {
			model := &conversationModel{turn: agent.Turn{Text: `{"kind":"reply","text":"No problem.","title":"","reaction":"","target":"","instruction":"","tool":"",` + test.reply + `}`}}
			if test.cards == nil { // the answer format has no such fields then
				model.turn.Text = `{"kind":"reply","text":"No problem.","title":"","reaction":"","target":"","instruction":"","tool":""}`
			}
			got, err := RouteConversation(context.Background(), model, ConversationRequest{Text: "nah", Cards: test.cards})
			if err != nil || got.Text != "No problem." || got.Card != test.card || got.CardAnswer != test.answer {
				t.Fatalf("%+v %v", got, err)
			}
			if told := strings.Contains(model.request.System, "cards lists"); told != (test.cards != nil) {
				t.Fatal("cards explained:", told)
			}
			if test.cards != nil && !strings.Contains(model.request.Messages[0].Content, "Gmail isn't answering yet") {
				t.Fatal("the card did not reach the model")
			}
		})
	}
}
