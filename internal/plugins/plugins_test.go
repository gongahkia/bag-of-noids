package plugins

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

var at = time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)

func titles(t *testing.T, store Cards, now time.Time) []string {
	t.Helper()
	cards, err := store.Current(now)
	if err != nil {
		t.Fatal(err)
	}
	out := []string{}
	for _, card := range cards {
		out = append(out, card.Title)
	}
	return out
}

func TestCardsStayUntilTheirTimeAndBelongToOnePlugin(t *testing.T) {
	store, err := OpenCards(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	first, err := store.Add("one", "card", Card{Title: "  Review overlaps\nsync ", Until: at.Add(time.Hour)}, at)
	if err != nil || first.Title != "Review overlaps sync" {
		t.Fatalf("%+v %v", first, err)
	}
	if again, err := store.Add("one", "card", Card{Title: "review overlaps sync", Until: at.Add(time.Hour)}, at); err != nil || again.ID != first.ID {
		t.Fatalf("the same card must keep one entry: %+v %v", again, err)
	}
	if _, err := store.Add("one", "card", Card{Title: "Past", Until: at}, at); err == nil {
		t.Fatal("showed a card whose time had passed")
	}
	if err := store.Replace("two", "list", []Card{{Title: "A"}, {Title: "B"}}, at); err != nil {
		t.Fatal(err)
	}
	if err := store.Remove("two", first.ID, at); err == nil {
		t.Fatal("one plugin removed another's card")
	}
	if err := store.Replace("two", "list", []Card{{Title: "C"}}, at); err != nil {
		t.Fatal(err)
	}
	if got := titles(t, store, at); len(got) != 2 || got[1] != "C" {
		t.Fatalf("a new result must replace the old one: %v", got)
	}
	if got := titles(t, store, at.Add(2*time.Hour)); len(got) != 1 || got[0] != "C" {
		t.Fatalf("a card must leave when its time passes: %v", got)
	}
	if err := store.Clear("two", at); err != nil || len(titles(t, store, at)) != 1 {
		t.Fatal("clear")
	}
}

func TestSavedClashesCarryOverOnce(t *testing.T) {
	dir := t.TempDir()
	old := filepath.Join(dir, "clashes.json")
	if err := os.WriteFile(old, []byte(`{"version":1,"clashes":[{"id":"clash-1","title":"Standup overlaps dentist","detail":"09:30","starts":"2026-12-22T12:00:00Z","created":"2026-12-21T12:00:00Z"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	store, _ := OpenCards(dir)
	cards, err := store.Current(at)
	if err != nil || len(cards) != 1 || cards[0].Plugin != ClashPlugin || cards[0].Detail != "09:30" {
		t.Fatalf("%+v %v", cards, err)
	}
	if _, err := store.Add("one", "card", Card{Title: "Other"}, at); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatal("the old file must go once its clashes moved")
	}
	if got := titles(t, store, at); len(got) != 2 {
		t.Fatalf("%v", got)
	}
}

func TestCardResultsAreCheckedBeforeTheyShow(t *testing.T) {
	store, _ := OpenCards(t.TempDir())
	text, err := store.Accept("one", "list", `{"text":"Two today","cards":[{"title":"Now"},{"title":"Earlier","until":"2026-12-22T08:00:00Z"}]}`, at)
	if err != nil || text != "Two today" || len(titles(t, store, at)) != 1 {
		t.Fatalf("%q %v", text, err)
	}
	for _, bad := range []string{`hello`, `{"text":"x"}`, `{"cards":[{"detail":"no title"}]}`, `{"cards":[{"title":"x","html":"<b>"}]}`} {
		if _, err := store.Accept("one", "list", bad, at); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
	if got := titles(t, store, at); len(got) != 1 || got[0] != "Now" {
		t.Fatal("a bad result must leave the earlier cards alone")
	}
}

func TestAChecksRunsOnlyForTheVersionItWasSwitchedOnForAndStopsAfterThreeFailures(t *testing.T) {
	state, err := OpenState(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if started, _ := state.Started("one", "daily", "v1", at); started {
		t.Fatal("a check ran before anyone switched it on")
	}
	if err := state.TurnOn("one", "daily", "v1", at); err != nil {
		t.Fatal(err)
	}
	if started, _ := state.Started("one", "daily", "v2", at); started {
		t.Fatal("a changed plugin ran unattended")
	}
	failure := errors.New("no answer")
	for round, want := range []struct {
		err error
		off bool
	}{{failure, false}, {failure, false}, {nil, false}, {failure, false}, {failure, false}, {failure, true}} {
		if started, err := state.Started("one", "daily", "v1", at); err != nil || !started {
			t.Fatal(round, started, err)
		}
		if off, err := state.Finished("one", "daily", "v1", want.err); err != nil || off != want.off {
			t.Fatalf("round %d: off=%v, %v", round, off, err)
		}
	}
	if on, _ := state.Checks("one"); len(on) != 0 {
		t.Fatal("still on after three failures in a row")
	}
}
