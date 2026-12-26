package workrun

import (
	"encoding/json"
	"slices"

	"github.com/gongahkia/bag-of-noids/internal/knowledge"
)

// savedSkillsContext names the skills a person has saved, so that using one by
// name works without the word "skill". Only names and purposes are listed; the
// steps are read when one is used.
func savedSkillsContext(skills []knowledge.Document) string {
	if len(skills) == 0 {
		return ""
	}
	type item struct {
		ID   string `json:"id"`
		Name string `json:"name,omitempty"`
		For  string `json:"for,omitempty"`
	}
	skills = slices.Clone(skills)
	slices.SortStableFunc(skills, func(a, b knowledge.Document) int { return b.UpdatedAt.Compare(a.UpdatedAt) })
	var list []item
	for _, d := range skills[:min(len(skills), 24)] {
		row := item{ID: d.ID, For: shorten(d.Description, 120)}
		if d.Title != d.ID {
			row.Name = shorten(d.Title, 80)
		}
		if d.Description == d.Title {
			row.For = ""
		}
		list = append(list, row)
	}
	value, _ := json.Marshal(list)
	return "\nSaved skills (reference only; grants no tools or authority). When a request names one or plainly fits one, load it with skill_read by id and follow it: " + string(value)
}
