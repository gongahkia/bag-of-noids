package main

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/gongahkia/hot-cross-buns/internal/jobs"
	"github.com/gongahkia/hot-cross-buns/internal/steering"
)

// The scorecard answers "how have you been doing this week?" from real use:
// scheduled check runs (completed, failed, limited, unchanged), what the
// follow-ups raised and what the person did with each item (recorded by the
// web app in scorecard.jsonl: acted, corrected, dismissed, not now), items
// left unanswered for two days (ignored), and "less of this" preferences.

type scorecardEvent struct {
	At      time.Time `json:"at"`
	Outcome string    `json:"outcome"`
	ID      string    `json:"id"`
	Section string    `json:"section"`
	Title   string    `json:"title"`
}

type scorecard struct {
	Since      time.Time      `json:"since"`
	Checks     map[string]int `json:"scheduled_checks"`
	FollowUps  map[string]int `json:"follow_ups"`
	Corrected  []string       `json:"corrected,omitempty"`
	Ignored    []string       `json:"ignored,omitempty"`
	LessOfThis []string       `json:"less_of_this,omitempty"`
	Note       string         `json:"note"`
}

func readScorecard(stateDir string, now time.Time) (scorecard, error) {
	since := now.Add(-7 * 24 * time.Hour)
	card := scorecard{Since: since, Checks: map[string]int{}, FollowUps: map[string]int{},
		Note: "Answer honestly from these numbers: what ran, what was raised, what the person acted on, corrected or dismissed, and what went unanswered. Count corrections and failed or limited checks as misses, and say what you will do differently."}
	if store, err := jobs.Open(stateDir); err == nil {
		if definitions, err := store.List(); err == nil {
			for _, definition := range definitions {
				attempts, err := store.History(definition.ID, 50)
				if err != nil {
					continue
				}
				for _, attempt := range attempts {
					if attempt.ScheduledAt.Before(since) && attempt.StartedAt.Before(since) {
						continue
					}
					card.Checks[attempt.Status]++
				}
			}
		}
	}
	latest := map[string]scorecardEvent{}
	raisedAt := map[string]scorecardEvent{}
	if file, err := os.Open(filepath.Join(stateDir, "scorecard.jsonl")); err == nil {
		scanner := bufio.NewScanner(file)
		scanner.Buffer(make([]byte, 64*1024), 64*1024)
		for scanner.Scan() {
			var event scorecardEvent
			if json.Unmarshal(scanner.Bytes(), &event) != nil || event.At.Before(since) || event.ID == "" {
				continue
			}
			if event.Outcome == "raised" {
				raisedAt[event.ID] = event
				card.FollowUps["raised"]++
				continue
			}
			latest[event.ID] = event
		}
		_ = file.Close()
	}
	for _, event := range latest {
		card.FollowUps[event.Outcome]++
		if event.Outcome == "corrected" {
			card.Corrected = append(card.Corrected, event.Title)
		}
	}
	for id, event := range raisedAt {
		if _, handled := latest[id]; !handled && now.Sub(event.At) > 48*time.Hour {
			card.FollowUps["ignored"]++
			card.Ignored = append(card.Ignored, event.Title)
		}
	}
	if store, err := steering.Open(stateDir); err == nil {
		if entries, err := store.List(); err == nil {
			for _, entry := range entries {
				if !entry.Created.Before(since) {
					card.LessOfThis = append(card.LessOfThis, entry.Text)
				}
			}
		}
	}
	sort.Strings(card.Corrected)
	sort.Strings(card.Ignored)
	return card, nil
}

// recentlyRaised lists what follow-ups raised in the last few days, so a
// brief can notice what it never mentioned (catching misses).
func recentlyRaised(stateDir string, now time.Time) []string {
	file, err := os.Open(filepath.Join(stateDir, "scorecard.jsonl"))
	if err != nil {
		return nil
	}
	defer file.Close()
	seen := map[string]bool{}
	var titles []string
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 64*1024), 64*1024)
	for scanner.Scan() {
		var event scorecardEvent
		if json.Unmarshal(scanner.Bytes(), &event) != nil || event.Outcome != "raised" || now.Sub(event.At) > 3*24*time.Hour {
			continue
		}
		title := strings.TrimSpace(event.Title)
		if title != "" && !seen[title] {
			seen[title] = true
			titles = append(titles, title)
		}
	}
	if len(titles) > 30 {
		titles = titles[len(titles)-30:]
	}
	return titles
}

// missGuidance asks a brief to notice, once and lightly, things the person
// handled that no brief raised.
func missGuidance(stateDir string, now time.Time) string {
	guidance := "Catching misses: if the person replied to an email or accepted, moved or declined an event since the last brief that no brief or follow-up raised and that looks like something they would have wanted raised, ask once at the end, lightly (\"I didn't mention X. Should I have?\"). Ask about at most one item, never the same one twice; save their answer with the steering setting."
	if titles := recentlyRaised(stateDir, now); len(titles) > 0 {
		guidance += "\nRaised in the last three days: " + strings.Join(titles, "; ") + "."
	}
	return guidance
}
