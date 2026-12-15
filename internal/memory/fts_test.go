package memory

import (
	"database/sql"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

func TestRecallMatchesWordFormsAndRanksByRelevance(t *testing.T) {
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	meeting, err := store.Add("fact", "Weekly planning meetings happen on Tuesday mornings with the design team.", "", "chat", time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Add("fact", "Prefers tea over coffee in the afternoon.", "", "chat", time.Time{}); err != nil {
		t.Fatal(err)
	}
	hits, err := store.Search("Remind me about the planning meeting", "", 5)
	if err != nil || len(hits) != 1 || hits[0].ID != meeting.ID {
		t.Fatalf("a different word form should still match: hits=%+v err=%v", hits, err)
	}
	if _, err := os.Stat(store.recallIndexPath()); err != nil {
		t.Fatalf("the recall index should be written beside the chat index: %v", err)
	}
	if hits, _ := store.Search("coffee", "", 5); len(hits) != 1 {
		t.Fatalf("a one-word query needs one match, got %d", len(hits))
	}
	if hits, _ := store.Search("planning budget review", "", 5); len(hits) != 0 {
		t.Fatalf("one shared word out of several is not enough, got %+v", hits)
	}
}

func TestForgottenMemoryLeavesTheRecallIndexAtOnce(t *testing.T) {
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	record, err := store.Add("fact", "Locker code hint is the blue umbrella story.", "", "chat", time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if hits, _ := store.Search("blue umbrella", "", 5); len(hits) != 1 {
		t.Fatal("expected the memory before forgetting it")
	}
	if err := store.Forget(record.ID); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", recallURL(store.recallIndexPath()))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var rows int
	if err := db.QueryRow(`SELECT count(*) FROM recall WHERE body LIKE '%umbrella%'`).Scan(&rows); err != nil || rows != 0 {
		t.Fatalf("forgotten text must not remain in the cache: rows=%d err=%v", rows, err)
	}
}

func TestRecallFallsBackToWordMatchingWhenTheIndexIsUnusable(t *testing.T) {
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Add("fact", "Dentist appointment reminder on Friday.", "", "chat", time.Time{}); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(store.recallIndexPath(), 0o700); err != nil {
		t.Fatal(err)
	}
	if hits, err := store.Search("dentist appointment", "", 5); err != nil || len(hits) != 1 {
		t.Fatalf("hits=%+v err=%v", hits, err)
	}
}

func TestRankedSearchUsesEveryQueryWord(t *testing.T) {
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Add("preference", "Present unresolved decisions first.", "", "user", time.Time{}); err != nil {
		t.Fatal(err)
	}
	// Words that sort before the matching ones must not push them out, and a
	// query too long for the index still matches exactly.
	for _, count := range []int{30, 70} {
		words := []string{}
		for i := 0; i < count; i++ {
			words = append(words, fmt.Sprintf("aa%02d", i))
		}
		found, err := store.Search(strings.Join(words, " ")+" unresolved decisions", "", 5)
		if err != nil || len(found) != 1 {
			t.Fatalf("%d extra words: found=%v err=%v", count, found, err)
		}
	}
}
