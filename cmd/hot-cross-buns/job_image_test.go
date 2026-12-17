package main

import (
	"testing"

	"github.com/gongahkia/hot-cross-buns/internal/jobs"
)

func TestScheduledResultsKeepTheirPictureForTheFollowupCard(t *testing.T) {
	stateDir := t.TempDir()
	definition := jobs.Definition{ID: "job-nvidia", Name: "Check NVIDIA stock next week"}
	entry, err := recordJobInbox(stateDir, definition, jobs.Attempt{ID: "attempt-1", Status: "completed", Summary: "NVIDIA closed up 3%.", Image: "brand:nvidia"})
	if err != nil || entry.Image != "brand:nvidia" {
		t.Fatalf("entry = %+v, %v", entry, err)
	}
	// A failed run shows its problem, not a logo; a bad reference is dropped.
	failed, err := recordJobInbox(stateDir, definition, jobs.Attempt{ID: "attempt-2", Status: "failed", Error: "OPENAI_API_KEY is required", Image: "brand:nvidia"})
	if err != nil || failed.Image != "" {
		t.Fatalf("failed = %+v, %v", failed, err)
	}
	odd, err := recordJobInbox(stateDir, definition, jobs.Attempt{ID: "attempt-3", Status: "completed", Summary: "Done", Image: "http://tracker.example/p.gif"})
	if err != nil || odd.Image != "" {
		t.Fatalf("odd = %+v, %v", odd, err)
	}
}
