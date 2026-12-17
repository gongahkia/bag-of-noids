package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gongahkia/hot-cross-buns/internal/steering"
)

func TestScorecardCountsWhatHappenedToEachItem(t *testing.T) {
	state := t.TempDir()
	now := time.Date(2026, 12, 17, 18, 0, 0, 0, time.UTC)
	lines := []string{
		`{"at":"2026-12-14T09:00:00Z","outcome":"raised","id":"needs:a","section":"Needs you","title":"Approve invoice LS-2291"}`,
		`{"at":"2026-12-14T09:05:00Z","outcome":"acted","id":"needs:a","title":"Approve invoice LS-2291"}`,
		`{"at":"2026-12-15T09:00:00Z","outcome":"raised","id":"next:b","title":"Call the plumber"}`,
		`{"at":"2026-12-15T09:01:00Z","outcome":"corrected","id":"next:b","title":"Call the plumber"}`,
		`{"at":"2026-12-14T10:00:00Z","outcome":"raised","id":"needs:c","title":"Reply to Sam"}`,
		`{"at":"2026-12-17T17:00:00Z","outcome":"raised","id":"needs:d","title":"Renew passport"}`,
		`{"at":"2026-12-01T09:00:00Z","outcome":"raised","id":"old","title":"Too old"}`,
		`not json`,
	}
	if err := os.WriteFile(filepath.Join(state, "scorecard.jsonl"), []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	store, _ := steering.Open(state)
	if _, err := store.Add("less about newsletters", now.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	card, err := readScorecard(state, now)
	if err != nil {
		t.Fatal(err)
	}
	if card.FollowUps["raised"] != 4 || card.FollowUps["acted"] != 1 || card.FollowUps["corrected"] != 1 || card.FollowUps["ignored"] != 1 {
		t.Fatalf("follow-ups = %+v", card.FollowUps)
	}
	if len(card.Corrected) != 1 || card.Corrected[0] != "Call the plumber" || len(card.Ignored) != 1 || card.Ignored[0] != "Reply to Sam" {
		t.Fatalf("examples = %+v / %+v", card.Corrected, card.Ignored)
	}
	if len(card.LessOfThis) != 1 {
		t.Fatalf("less of this = %+v", card.LessOfThis)
	}
	guidance := missGuidance(state, now)
	if !strings.Contains(guidance, "Should I have?") || !strings.Contains(guidance, "Renew passport") || strings.Contains(guidance, "Too old") {
		t.Fatalf("miss guidance = %s", guidance)
	}
}
