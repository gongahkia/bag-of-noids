package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"github.com/gongahkia/bag-of-noids/internal/continuity"
	"github.com/gongahkia/bag-of-noids/internal/workrun"
	"github.com/gongahkia/bag-of-noids/internal/worksession"
)

// shownCards reads the follow-up cards on screen, which only the main chat
// shows. The web server writes them (web/card-answers.mjs); none are offered
// when the file is missing or cannot be read.
func shownCards(stateDir, conversation string) []workrun.ConversationCard {
	sessions, err := worksession.Open(stateDir)
	if err != nil {
		return nil
	}
	if main, err := sessions.Primary(); err != nil || main == "" || main != conversation {
		return nil
	}
	data, err := os.ReadFile(filepath.Join(stateDir, "cards-shown.json"))
	var shown struct {
		Cards []workrun.ConversationCard `json:"cards"`
	}
	if err != nil || len(data) > 64*1024 || json.Unmarshal(data, &shown) != nil || len(shown.Cards) > 8 {
		return nil
	}
	for i := range shown.Cards {
		shown.Cards[i].Title = continuity.Clip(shown.Cards[i].Title, 200)
	}
	return shown.Cards
}

// answerCard notes the card a reply answered, for the web server to put away.
// The retained decision goes on without it: it is no part of the task.
func answerCard(stateDir string, decision workrun.ConversationDecision) (workrun.ConversationDecision, error) {
	if decision.Card == "" {
		return decision, nil
	}
	line, _ := json.Marshal(map[string]any{"id": decision.Card, "answer": decision.CardAnswer, "at": time.Now().UTC()})
	decision.Card, decision.CardAnswer = "", ""
	file, err := os.OpenFile(filepath.Join(stateDir, "card-answers.jsonl"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return decision, err
	}
	_, err = file.Write(append(line, '\n'))
	if closed := file.Close(); err == nil {
		err = closed
	}
	return decision, err
}
