package main

import (
	"context"
	"strings"
	"testing"

	"github.com/gongahkia/bag-of-noids/internal/agent"
	"github.com/gongahkia/bag-of-noids/internal/config"
	"github.com/gongahkia/bag-of-noids/internal/memory"
	"github.com/gongahkia/bag-of-noids/internal/personalization"
	"github.com/gongahkia/bag-of-noids/internal/workapp"
	"github.com/gongahkia/bag-of-noids/internal/workrun"
)

func TestSettingsReopensSavedDetailsAsAChatThatCanReplaceThem(t *testing.T) {
	state, store, _, intake := introductionFixture(t)
	memories, err := memory.Open(state)
	if err != nil {
		t.Fatal(err)
	}
	if err := memories.SaveIntroduction(map[string]string{"profile.name": "Name: Sam"}, intake.Revision); err != nil {
		t.Fatal(err)
	}
	if err := store.Update(func(s *config.Settings) error {
		s.Desktop.Introduction, s.JobDefaults.Timezone = "completed", "Asia/Singapore"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if result := introductionAction(state, store, personalization.CatalogAction{Action: "intro_open", ConversationID: intake.ConversationID}); result.Error != "" || result.Introduction.Status != "started" {
		t.Fatal(result)
	}
	settings, _ := store.Load()
	review := *settings.Desktop.IntroductionChat
	if !review.Review || !strings.Contains(review.Greeting, "What to call you: Sam") || !strings.Contains(review.Greeting, "Time zone: Asia/Singapore") {
		t.Fatal("saved details missing from the opening message", review.Greeting)
	}
	answer := func(reply string) (workrun.ConversationDecision, error) {
		decision, _, err := answerIntroduction(context.Background(), state, store, review, workrun.ConversationRequest{Text: "Call me Alex, and I live in Lisbon now"}, workapp.ConversationInput{}, &workScriptedModel{turns: []agent.Turn{{Text: reply}}})
		return decision, err
	}
	if _, err := answer(`{"kind":"propose","answers":{"schedule.timezone":"Lisbon-ish"}}`); err == nil {
		t.Fatal("unknown time zone accepted")
	}
	if _, err := answer(`{"kind":"propose","answers":{"profile.name":"Alex","schedule.timezone":"Europe/Lisbon"}}`); err != nil {
		t.Fatal(err)
	}
	settings, _ = store.Load()
	if settings.JobDefaults.Timezone != "Asia/Singapore" {
		t.Fatal("time zone changed before it was confirmed")
	}
	if _, _, err := confirmIntroduction(context.Background(), state, store, *settings.Desktop.IntroductionChat); err != nil {
		t.Fatal(err)
	}
	settings, _ = store.Load()
	records, _ := memories.List("", false)
	if settings.JobDefaults.Timezone != "Europe/Lisbon" || settings.Desktop.Introduction != "completed" || len(records) != 1 || records[0].Text != "Alex" {
		t.Fatal("confirmed changes were not saved", settings.JobDefaults.Timezone, records)
	}
}

func TestLeavingAReviewKeepsTheIntroductionCompleted(t *testing.T) {
	state, store, _, intake := introductionFixture(t)
	if result := introductionAction(state, store, personalization.CatalogAction{Action: "intro_open", ConversationID: intake.ConversationID}); result.Error != "" {
		t.Fatal(result.Error)
	}
	settings, _ := store.Load()
	if _, _, err := finishIntroduction(context.Background(), state, store, *settings.Desktop.IntroductionChat, "skip", nil); err != nil {
		t.Fatal(err)
	}
	if settings, _ = store.Load(); settings.Desktop.Introduction != "completed" {
		t.Fatal(settings.Desktop.Introduction)
	}
}
