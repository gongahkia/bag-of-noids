package personalization

import (
	"errors"
	"strings"

	"github.com/gongahkia/hot-cross-buns/internal/knowledge"
)

// The shortcut picker needs a narrow projection of Memory. Only an explicit
// read of the selected revision can include its instructions.
type TextSkill struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Revision string `json:"revision"`
	Text     string `json:"text,omitempty"`
	Enabled  bool   `json:"enabled"`
}

func textSkill(d knowledge.Document) TextSkill {
	return TextSkill{ID: d.ID, Name: d.Title, Revision: d.Revision(), Enabled: d.Enabled}
}

func skillAction(stateDir string, a CatalogAction) ([]TextSkill, error) {
	store, err := knowledge.Open(stateDir)
	if err != nil {
		return nil, err
	}
	switch a.Action {
	case "skill_list":
		docs, err := store.ListSkills(true)
		if err != nil {
			return nil, err
		}
		var rows []TextSkill
		for _, doc := range docs {
			if !doc.StandaloneSkill() {
				continue
			}
			d, err := store.LoadSkill(doc.ID)
			if err != nil || !d.Enabled || !d.StandaloneSkill() {
				continue
			}
			rows = append(rows, textSkill(d))
			if len(rows) == 64 {
				break
			}
		}
		return rows, nil
	case "skill_read":
		d, err := store.LoadSkill(a.ID)
		if err != nil || !d.StandaloneSkill() || a.Revision != d.Revision() {
			return nil, errors.New("the skill changed or is unavailable. Refresh Memory and select it again")
		}
		row := textSkill(d)
		row.Text = d.Body
		return []TextSkill{row}, nil
	case "skill_create", "skill_edit", "skill_forget":
		d, err := store.ReviewTextSkill(strings.TrimPrefix(a.Action, "skill_"), a.ID, a.Revision, a.Name, a.Text)
		if err != nil || a.Action == "skill_forget" {
			return nil, err
		}
		return []TextSkill{textSkill(d)}, nil
	default:
		return nil, errors.New("unknown skill request")
	}
}
