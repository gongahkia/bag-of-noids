package jobs

import (
	"testing"
	"time"

	"github.com/gongahkia/hot-cross-buns/internal/action"
	"github.com/gongahkia/hot-cross-buns/internal/artifact"
)

func TestCutOffRunStartsOnceMore(t *testing.T) {
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	definition, err := store.Save(Definition{Name: "Daily brief", Enabled: true, Schedule: "0 9 * * *", Timezone: "UTC", SourcePath: t.TempDir(), Objective: "Write brief", Mode: action.Draft, Contract: artifact.DefaultContract("brief.md")})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	slot := now.Add(-time.Hour)
	if _, err := store.Begin(definition, slot); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Reconcile(); err != nil {
		t.Fatal(err)
	}
	history, _ := store.History(definition.ID, 0)
	if again, err := store.RunsAgain(definition, history[0], now); err != nil || !again {
		t.Fatal("a cut-off check was dropped", err)
	}
	if again, _ := store.RunsAgain(definition, history[0], now.Add(48*time.Hour)); again {
		t.Fatal("a two-day-old check ran again")
	}
	paused := definition
	paused.Enabled = false
	if again, _ := store.RunsAgain(paused, history[0], now); again {
		t.Fatal("a paused check ran again")
	}
	if _, _, err := store.BeginAgain(history[0]); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Reconcile(); err != nil {
		t.Fatal(err)
	}
	history, _ = store.History(definition.ID, 0)
	for _, attempt := range history {
		if again, _ := store.RunsAgain(definition, attempt, now); again {
			t.Fatal("a check cut off twice keeps restarting")
		}
	}
}
