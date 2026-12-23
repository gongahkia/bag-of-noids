package memorysynthesis

import (
	"encoding/json"
	"sort"
	"time"

	"github.com/gongahkia/bag-of-noids/internal/knowledge"
	"github.com/gongahkia/bag-of-noids/internal/memory"
)

type source struct {
	Title    string          `json:"title,omitempty"`
	Context  *memory.Context `json:"applicability,omitempty"`
	ID       string          `json:"id"`
	Scope    string          `json:"scope"`
	Text     string          `json:"text"`
	Revision string          `json:"revision"`
	Updated  time.Time       `json:"updated"`
	Chat     string          `json:"-"`
}

func (s Store) sources() (all []source, err error) {
	mem, e := memory.Open(s.state)
	if e != nil {
		return nil, e
	}
	records, e := mem.ListAll(false)
	if e != nil {
		return nil, e
	}
	for _, r := range records {
		if !r.Recallable() || len(r.Text) > 8192 {
			continue
		}
		v := source{ID: r.ID, Scope: r.GoalID, Text: r.Text, Context: r.Context, Revision: r.Revision(), Updated: r.UpdatedAt}
		if r.Origin != nil {
			v.Chat = r.Origin.ConversationID
		}
		all = append(all, v)
	}
	notes, e := knowledge.Open(s.state)
	if e != nil {
		return nil, e
	}
	documents, e := notes.ListAllNotes()
	if e != nil {
		return nil, e
	}
	for _, d := range documents {
		if len(d.Dependencies) > 0 || d.SourceIssue != "" || d.Policy != nil && d.Policy.SnoozedUntil.After(time.Now()) {
			continue
		}
		// ListAllNotes is metadata-only; inference and revision pins need the body.
		d, e = notes.LoadNote(d.ID)
		if e != nil {
			return nil, e
		}
		if len(d.Dependencies) > 0 || d.SourceIssue != "" {
			continue
		}
		all = append(all, source{ID: d.ID, Scope: d.GoalID, Text: d.Body, Title: d.Title, Revision: d.SourceRevision(), Updated: d.UpdatedAt})
	}
	sort.Slice(all, func(i, j int) bool {
		if all[i].Scope != all[j].Scope {
			return all[i].Scope < all[j].Scope
		}
		return all[i].ID < all[j].ID
	})
	return all, nil
}

// History is supporting context, never a new personal fact or permission. Only
// known source chats in the same scope pass the existing withdrawal screen.
func (s Store) history(batch []source) ([]memory.HistoryFragment, []knowledge.Dependency, error) {
	notes, e := knowledge.Open(s.state)
	if e != nil {
		return nil, nil, e
	}
	seen := map[string]bool{}
	fragments := []memory.HistoryFragment{}
	deps := []knowledge.Dependency{}
	for _, item := range batch {
		if item.Chat == "" || seen[item.Chat] || len(seen) >= 2 {
			continue
		}
		seen[item.Chat] = true
		dep, page, e := notes.CaptureHistory(item.Chat, item.Scope)
		if e != nil {
			continue
		}
		if len(page) == 0 {
			continue
		}
		fragments = append(fragments, page...)
		deps = append(deps, dep)
	}
	return fragments, deps, nil
}
func sourceIDs(batch []source) []string {
	ids := make([]string, len(batch))
	for i, v := range batch {
		ids[i] = v.ID
	}
	return ids
}
func batchJSON(batch []source, history []memory.HistoryFragment) string {
	b, _ := json.Marshal(struct {
		Sources []source                 `json:"saved_sources"`
		History []memory.HistoryFragment `json:"supporting_history,omitempty"`
	}{batch, history})
	return string(b)
}
