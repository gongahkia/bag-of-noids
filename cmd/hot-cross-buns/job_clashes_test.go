package main

import (
	"testing"
	"time"

	"github.com/gongahkia/hot-cross-buns/internal/clashes"
)

func TestScheduledBriefClashLinesBecomeFollowUps(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 17, 1, 0, 0, 0, time.UTC)
	summary := "Morning brief.\n\n- Clash: Design review overlaps Lantern sync | 2026-12-17T14:00:00+08:00 | Both 14:00–14:30\n" +
		"**Clash:** Standup overlaps dentist | 2026-12-17T09:30:00+08:00\n" +
		"Clash: Old meeting overlaps lunch | 2026-12-16T12:00:00+08:00 | already started\n" +
		"Clash: no time given | soon\n" +
		"Nothing else needs you."
	if got := recordScheduledClashes(dir, summary, now); got != 2 {
		t.Fatalf("saved %d clashes, want 2", got)
	}
	store, _ := clashes.Open(dir)
	upcoming, err := store.Upcoming(now)
	if err != nil || len(upcoming) != 2 || upcoming[0].Title != "Standup overlaps dentist" || upcoming[1].Detail != "Both 14:00–14:30" {
		t.Fatalf("upcoming = %+v, %v", upcoming, err)
	}
	if recordScheduledClashes(dir, "No clashes today.", now) != 0 {
		t.Fatal("a summary without clash lines records nothing")
	}
}
