package main

import (
	"testing"

	"github.com/gongahkia/bag-of-noids/internal/memory"
	"github.com/gongahkia/bag-of-noids/internal/personalization"
)

func TestReopenedIntroductionReturnsSavedAnswers(t *testing.T) {
	state, store, _, intake := introductionFixture(t)
	memories, err := memory.Open(state)
	if err != nil {
		t.Fatal(err)
	}
	if err := memories.SaveIntroduction(map[string]string{"profile.name": "Name: Sam", "preference.tone": "Keep it short, please"}, intake.Revision); err != nil {
		t.Fatal(err)
	}
	result := introductionAction(state, store, personalization.CatalogAction{Action: "intro_status", Timezone: "Asia/Singapore"})
	if result.Error != "" {
		t.Fatal(result.Error)
	}
	intro := result.Introduction
	if intro.Name != "Sam" || intro.NameNote != "" {
		t.Fatalf("form answer not returned for editing: %+v", intro)
	}
	if intro.Style != "" || intro.StyleNote != "Keep it short, please" {
		t.Fatalf("chat wording should be a hint, not an answer: %+v", intro)
	}
}
