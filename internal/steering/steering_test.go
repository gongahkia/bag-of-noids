package steering

import (
	"strings"
	"testing"
	"time"
)

func TestSteeringAddListRemove(t *testing.T) {
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC)
	if Guidance(nil) != "" {
		t.Fatal("empty guidance should be empty")
	}
	first, err := store.Add("  less about   newsletters ", now)
	if err != nil || first.Text != "less about newsletters" {
		t.Fatalf("first = %+v, %v", first, err)
	}
	again, _ := store.Add("Less about newsletters", now.Add(time.Minute))
	if again.ID != first.ID {
		t.Fatal("saying it again made a duplicate")
	}
	second, _ := store.Add("stop flagging my gym block", now.Add(time.Hour))
	entries, _ := store.List()
	if len(entries) != 2 || entries[0].ID != first.ID {
		t.Fatalf("entries = %+v", entries)
	}
	guidance := Guidance(entries)
	if !strings.Contains(guidance, "- less about newsletters") || !strings.Contains(guidance, "- stop flagging my gym block") {
		t.Fatal(guidance)
	}
	if _, err := store.Remove(second.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Remove(second.ID); err == nil {
		t.Fatal("removed twice")
	}
	entries, _ = store.List()
	if len(entries) != 1 {
		t.Fatalf("entries after undo = %+v", entries)
	}
	if _, err := store.Add("", now); err == nil {
		t.Fatal("empty preference saved")
	}
}
