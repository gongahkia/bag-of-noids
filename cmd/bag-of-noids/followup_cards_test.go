package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gongahkia/bag-of-noids/internal/workrun"
	"github.com/gongahkia/bag-of-noids/internal/worksession"
)

func TestCardsReachOnlyTheMainChatAndAnswersAreNoted(t *testing.T) {
	root := t.TempDir()
	sessions, err := worksession.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	main, err := sessions.CreateChat(t.TempDir(), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err := sessions.BindPrimary(main.ID); err != nil {
		t.Fatal(err)
	}
	if got := shownCards(root, main.ID); got != nil {
		t.Fatal("cards without a file", got)
	}
	if err := os.WriteFile(filepath.Join(root, "cards-shown.json"), []byte(`{"version":1,"cards":[{"id":"setup:google","section":"Setup","title":"Connect Gmail","button":"Connect"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := shownCards(root, main.ID); len(got) != 1 || got[0].ID != "setup:google" || got[0].Button != "Connect" {
		t.Fatal(got)
	}
	if got := shownCards(root, "another-chat"); got != nil {
		t.Fatal("cards reached another chat", got)
	}
	decision, err := answerCard(root, workrun.ConversationDecision{Kind: "reply", Text: "Okay.", Card: "setup:google", CardAnswer: "dismiss"})
	if err != nil || decision != (workrun.ConversationDecision{Kind: "reply", Text: "Okay."}) {
		t.Fatal(decision, err)
	}
	data, err := os.ReadFile(filepath.Join(root, "card-answers.jsonl"))
	if err != nil || !strings.Contains(string(data), `"answer":"dismiss"`) || !strings.Contains(string(data), `"id":"setup:google"`) {
		t.Fatal(string(data), err)
	}
}
