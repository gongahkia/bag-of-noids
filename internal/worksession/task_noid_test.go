package worksession

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/gongahkia/bag-of-noids/internal/noids"
)

func TestATaskKeepsTheNoidItWasGivenTo(t *testing.T) {
	s, _ := Open(t.TempDir())
	saved, err := s.Noids()
	if err != nil {
		t.Fatal(err)
	}
	scout, err := saved.Add(noids.Noid{Name: "Scout", Purpose: "Looks things up.", Look: map[string]string{"shape": "star"}})
	if err != nil {
		t.Fatal(err)
	}
	parent, _ := s.CreateChat(t.TempDir(), time.Now())
	turn := readyTask(t, s, parent.ID)
	turn.Decision = json.RawMessage(`{"kind":"task","noid":"` + scout.ID + `"}`)
	if turn, err = s.UpdateDialogue(turn, turn.Revision); err != nil {
		t.Fatal(err)
	}
	_, child, _, err := s.BindDialogueTask(parent.ID, turn.ID, parent.SourcePath, turn.Revision, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if badge := s.TaskBadge(child.ID); badge == nil || badge.Name != "Scout" || badge.Look["shape"] != "star" {
		t.Fatalf("badge = %+v", badge)
	}
	if s.TaskNoid(parent.ID) != "" {
		t.Fatal("the main chat belongs to a noid")
	}
	if err := saved.Remove(scout.ID, scout.Digest()); err != nil {
		t.Fatal(err)
	}
	if s.TaskBadge(child.ID) != nil {
		t.Fatal("a removed noid still shows")
	}
}
