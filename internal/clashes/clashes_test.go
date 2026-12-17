package clashes

import (
	"testing"
	"time"
)

func TestClashesLastUntilTheMeetingStarts(t *testing.T) {
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC)
	first, err := store.Add("Design review overlaps Lantern sync", "Both at 14:00 for 30 minutes.", now.Add(5*time.Hour), now)
	if err != nil {
		t.Fatal(err)
	}
	again, err := store.Add("  design review overlaps   Lantern sync ", "", now.Add(5*time.Hour), now)
	if err != nil || again.ID != first.ID {
		t.Fatalf("the same clash must keep one entry: %+v, %v", again, err)
	}
	if _, err := store.Add("Standup overlaps 1:1", "", now.Add(time.Hour), now); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Add("Old", "", now.Add(-time.Minute), now); err == nil {
		t.Fatal("a clash that already started must be refused")
	}
	upcoming, err := store.Upcoming(now)
	if err != nil || len(upcoming) != 2 || upcoming[0].Title != "Standup overlaps 1:1" {
		t.Fatalf("upcoming = %+v, %v", upcoming, err)
	}
	later, _ := store.Upcoming(now.Add(2 * time.Hour))
	if len(later) != 1 || later[0].ID != first.ID {
		t.Fatalf("a started clash must leave the list: %+v", later)
	}
	if _, err := store.Remove(first.ID); err != nil {
		t.Fatal(err)
	}
	if left, _ := store.Upcoming(now); len(left) != 1 {
		t.Fatalf("after remove: %+v", left)
	}
}
