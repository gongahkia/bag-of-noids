package personalization

import (
	"testing"

	"github.com/gongahkia/bag-of-noids/internal/knowledge"
)

func TestMemorySkillsAcrossConversationsAndProfiles(t *testing.T) {
	dir := t.TempDir()
	create := CatalogAction{Action: "skill_create", RequestID: "one", ConversationID: "first", Name: "Meeting report", Text: "Report dates and owners."}
	r := ApplyMemoryCatalog(dir, create)
	if r.Error == "" || r.RequestID != "one" || len(r.Skills) > 0 || r.Catalog != nil {
		t.Fatal("only the live skill offer can create a text skill through chat", r)
	}
	store, err := knowledge.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	saved, err := store.ReviewTextSkill("create", "", "", create.Name, create.Text)
	if err != nil {
		t.Fatal(err)
	}
	first := textSkill(saved)
	if !first.Enabled || first.Text != "" {
		t.Fatal(first)
	}
	page := ApplyMemoryCatalog(dir, CatalogAction{Action: "list", Category: "Routines", ConversationID: "next", Query: "meeting"})
	if page.Error != "" || page.Catalog == nil || len(page.Catalog.Entries) != 1 {
		t.Fatal(page)
	}
	entry := page.Catalog.Entries[0]
	if entry.ID != first.ID || entry.Revision != first.Revision || entry.Kind != "skill" || entry.Title != first.Name || entry.Text != create.Text || entry.Status != "Enabled" || entry.Editable {
		t.Fatal(entry)
	}
	list := CatalogAction{Action: "skill_list", ConversationID: "next"}
	if got := ApplyMemoryCatalog(dir, list); got.Error != "" || len(got.Skills) != 1 || got.Skills[0] != first || got.Catalog != nil {
		t.Fatal(got)
	}
	read := CatalogAction{Action: "skill_read", ConversationID: "next", ID: first.ID, Revision: first.Revision}
	if got := ApplyMemoryCatalog(dir, read); got.Error != "" || len(got.Skills) != 1 || got.Skills[0].Text != create.Text {
		t.Fatal(got)
	}
	other := t.TempDir()
	if got := ApplyMemoryCatalog(other, list); got.Error != "" || len(got.Skills) != 0 {
		t.Fatal(got)
	}
	if got := ApplyMemoryCatalog(other, read); got.Error == "" || len(got.Skills) > 0 {
		t.Fatal(got)
	}
	disabled, err := store.SetSkillEnabledReviewed(first.ID, first.Revision, false)
	if err != nil {
		t.Fatal(err)
	}
	if got := ApplyMemoryCatalog(dir, list); got.Error != "" || len(got.Skills) != 0 {
		t.Fatal(got)
	}
	for _, action := range []string{"skill_read", "skill_edit", "skill_forget", "skill_enable", "skill_trigger"} {
		bad := read
		bad.Action, bad.Name, bad.Text = action, "Revised", "New instructions"
		if got := ApplyMemoryCatalog(dir, bad); got.Error == "" || len(got.Skills) > 0 {
			t.Fatal(action, got)
		}
	}
	edit := CatalogAction{Action: "skill_edit", ID: first.ID, Revision: disabled.Revision(), Name: "Revised", Text: "Check for unresolved items."}
	got := ApplyMemoryCatalog(dir, edit)
	if got.Error != "" || len(got.Skills) != 1 || got.Skills[0].Enabled || got.Skills[0].Name != edit.Name || got.Skills[0].ID != first.ID {
		t.Fatal(got)
	}
	back, err := store.SetSkillEnabledReviewed(first.ID, got.Skills[0].Revision, true)
	if err != nil || back.Body != edit.Text {
		t.Fatal(back, err)
	}
	if got := ApplyMemoryCatalog(dir, CatalogAction{Action: "skill_forget", ID: first.ID, Revision: back.Revision()}); got.Error != "" || len(got.Skills) != 0 {
		t.Fatal(got)
	}
	if got := ApplyMemoryCatalog(dir, list); got.Error != "" || len(got.Skills) > 0 {
		t.Fatal(got)
	}
}

func TestMemorySkillsKeepSourceAndRoutineReviews(t *testing.T) {
	dir := t.TempDir()
	s, _ := knowledge.Open(dir)
	note, err := s.AddNote("Owner note", "Summarize in two lines.", "")
	if err != nil {
		t.Fatal(err)
	}
	deps, _, err := s.CaptureDependencies([]string{note.ID}, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	derived, err := s.AddSkillWithDependencies("derived", "", "Derived", "Summarize in two lines.", nil, deps)
	if err != nil {
		t.Fatal(err)
	}
	routine, err := s.AddSkillWithRoutine("tracked", "Prepare", "Check the weather.", &knowledge.Routine{Effects: []string{"read"}, MaxRequests: 2, MaxTokens: 2000})
	if err != nil {
		t.Fatal(err)
	}
	if got := ApplyMemoryCatalog(dir, CatalogAction{Action: "skill_list"}); got.Error != "" || len(got.Skills) != 0 {
		t.Fatal(got)
	}
	for _, d := range []knowledge.Document{note, routine, derived} {
		for _, action := range []string{"skill_read", "skill_edit", "skill_forget"} {
			bad := CatalogAction{Action: action, ID: d.ID, Revision: d.Revision(), Name: "New name", Text: "New text"}
			if got := ApplyMemoryCatalog(dir, bad); got.Error == "" || len(got.Skills) > 0 {
				t.Fatal(d.ID, action, got)
			}
		}
	}
}
