package main

import (
	"testing"
	"time"

	"github.com/gongahkia/bag-of-noids/internal/memory"
)

func TestMemoryUpkeepRunsAtMostDailyAndArchivesDuplicates(t *testing.T) {
	stateDir := t.TempDir()
	store, err := memory.Open(stateDir)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if _, err := store.Add("preference", "Likes tea.", "", "chat", time.Time{}); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now()
	ran, err := runDueMemoryUpkeep(stateDir, now)
	if err != nil || !ran {
		t.Fatalf("first run: %v %v", ran, err)
	}
	if archived, _ := store.ArchivedMemories(); len(archived) != 1 {
		t.Fatalf("archived %d", len(archived))
	}
	if ran, _ := runDueMemoryUpkeep(stateDir, now.Add(time.Hour)); ran {
		t.Fatal("upkeep ran twice in a day")
	}
	if ran, _ := runDueMemoryUpkeep(stateDir, now.Add(25*time.Hour)); !ran {
		t.Fatal("upkeep did not run the next day")
	}
}
