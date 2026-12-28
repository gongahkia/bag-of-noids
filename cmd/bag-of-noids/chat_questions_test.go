package main

import (
	"testing"
	"time"

	"github.com/gongahkia/bag-of-noids/internal/config"
	"github.com/gongahkia/bag-of-noids/internal/continuity"
	"github.com/gongahkia/bag-of-noids/internal/workapp"
	"github.com/gongahkia/bag-of-noids/internal/worksession"
)

func TestAQuestionTheNoidAskedReachesTheModelOnce(t *testing.T) {
	sessions, err := worksession.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	main, err := sessions.CreateChat(t.TempDir(), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	questions := []config.ChatQuestion{{ConversationID: main.ID, At: now, Text: "Want a brief?"}, {ConversationID: "another", At: now, Text: "Not here"}, {ConversationID: main.ID, At: now.Add(time.Hour), Text: "Too late"}}
	input := workapp.ConversationInput{ConversationID: main.ID, BeforeTime: now.Add(time.Minute)}
	got, err := withChatQuestions(sessions, questions, input, continuity.Context{})
	if err != nil || len(got.Recent) != 1 || got.Recent[0].Text != "Want a brief?" || got.Recent[0].Role != "assistant" {
		t.Fatal(got.Recent, err)
	}
	if again, err := withChatQuestions(sessions, questions, input, got); err != nil || len(again.Recent) != 1 {
		t.Fatal(again.Recent, err)
	}
	var desktop config.DesktopSettings
	for range 25 {
		desktop.Ask(questions[0])
	}
	if len(desktop.Questions) != 20 {
		t.Fatal(len(desktop.Questions))
	}
}
