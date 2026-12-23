package worksession

import (
	"encoding/json"
	"path/filepath"

	"github.com/gongahkia/bag-of-noids/internal/noids"
)

// DecisionNoid reads the noid a routing decision gave the work to.
func DecisionNoid(decision json.RawMessage) string {
	var value struct {
		Noid string `json:"noid"`
	}
	if json.Unmarshal(decision, &value) != nil || !noids.ValidID(value.Noid) {
		return ""
	}
	return value.Noid
}

// TaskNoid is the noid a task was started for, or empty. A follow-up stays
// with the noid that did the task.
func (s Store) TaskNoid(child string) string {
	origin, err := s.DialogueTask(child)
	if err != nil || origin == nil {
		return ""
	}
	turn, err := s.ReadDialogue(origin.ParentConversationID, origin.TurnID)
	if err != nil {
		return ""
	}
	return DecisionNoid(turn.Decision)
}

// Noids is the person's saved noids, kept beside the conversations.
func (s Store) Noids() (noids.Store, error) {
	return noids.Open(filepath.Dir(filepath.Dir(s.root)))
}

// TaskBadge is the name and look of a task's noid, or nil without one.
func (s Store) TaskBadge(child string) *noids.Badge {
	id := s.TaskNoid(child)
	if id == "" {
		return nil
	}
	store, err := s.Noids()
	if err != nil {
		return nil
	}
	if noid := store.Find(id); noid != nil {
		return noid.Badge()
	}
	return nil
}
