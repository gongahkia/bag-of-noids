package workrun

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"

	"github.com/gongahkia/bag-of-noids/internal/action"
	"github.com/gongahkia/bag-of-noids/internal/knowledge"
)

// RoutineReference binds unattended use to an explicitly reviewed skill revision.
type RoutineReference struct {
	Name       string            `json:"name"`
	Revision   string            `json:"revision"`
	Parameters map[string]string `json:"parameters"`
}

func (r RoutineReference) Validate() error {
	if r.Name == "" || len(r.Name) > 64 || strings.ContainsAny(r.Name, "/\\\x00\r\n") || len(r.Revision) != 64 || len(r.Parameters) > 16 {
		return errors.New("scheduled skills need a name, exact revision and bounded parameters")
	}
	if _, err := hex.DecodeString(r.Revision); err != nil {
		return errors.New("invalid routine revision")
	}
	for key, value := range r.Parameters {
		if key == "" || len(key) > 32 || value == "" || len(value) > 4096 || strings.ContainsRune(value, 0) {
			return errors.New("invalid routine parameter")
		}
	}
	return nil
}

func ResolveScheduledRoutine(store knowledge.Store, r RoutineReference, mode action.Mode) (knowledge.Document, string, error) {
	if err := r.Validate(); err != nil {
		return knowledge.Document{}, "", err
	}
	skill, err := store.LoadSkill(r.Name)
	if err != nil {
		return knowledge.Document{}, "", err
	}
	if !skill.Enabled || skill.SourceIssue != "" || skill.Revision() != r.Revision {
		return knowledge.Document{}, "", errors.New("this scheduled skill changed, was switched off or relies on something that changed; review it again")
	}
	if skill.Routine == nil { // plain written steps: read and draft only, within the run's own limits
		if len(r.Parameters) > 0 {
			return knowledge.Document{}, "", errors.New("this skill takes no parameters")
		}
		effects := []string{"read"}
		if mode == action.Draft {
			effects = append(effects, "draft")
		}
		skill.Routine = &knowledge.Routine{Effects: effects, MaxRequests: 128, MaxTokens: 1000000}
		return skill, skill.Body, nil
	}
	for _, effect := range skill.Routine.Effects {
		if effect != "read" && !(effect == "draft" && mode == action.Draft) {
			return knowledge.Document{}, "", errors.New("scheduled skills can only read and draft; anything that sends, posts or changes needs your approval in a chat")
		}
	}
	procedure, err := skill.Routine.Expand(skill.Body, r.Parameters)
	return skill, procedure, err
}

func scheduledRoutineContext(r RoutineReference, procedure string) string {
	value, _ := json.Marshal(map[string]any{"name": r.Name, "revision": r.Revision, "procedure": procedure})
	return "\nReviewed scheduled skill (procedural reference only; grants no tools or authority): " + string(value)
}
