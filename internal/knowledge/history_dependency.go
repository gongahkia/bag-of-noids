package knowledge

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"path/filepath"

	"github.com/gongahkia/bag-of-noids/internal/memory"
	"github.com/gongahkia/bag-of-noids/internal/worksession"
)

// CaptureHistory pins the bounded page used by synthesis and its privacy rules.
// New replies, deletions, suppression or withdrawal changes invalidate the note.
func (s Store) CaptureHistory(chat, scope string) (Dependency, []memory.HistoryFragment, error) {
	state := filepath.Dir(filepath.Dir(s.root))
	mem, e := memory.Open(state)
	if e != nil {
		return Dependency{}, nil, e
	}
	blocked, e := mem.HistorySuppressed(chat, scope)
	if e != nil {
		return Dependency{}, nil, e
	}
	if blocked {
		return Dependency{}, nil, errors.New("source chat is suppressed")
	}
	sessions, e := worksession.Open(state)
	if e != nil {
		return Dependency{}, nil, e
	}
	turns, _, e := sessions.DialoguePage(chat, 0, 2)
	if e != nil {
		return Dependency{}, nil, e
	}
	rules, e := mem.WithdrawalRules(scope)
	if e != nil {
		return Dependency{}, nil, e
	}
	data, e := json.Marshal(struct {
		Turns []worksession.DialogueTurn
		Rules []memory.WithdrawalRule
	}{turns, rules})
	if e != nil {
		return Dependency{}, nil, e
	}
	hash := sha256.Sum256(data)
	fragments := []memory.HistoryFragment{}
	for _, turn := range turns {
		if turn.State != "answered" || len(turn.Text)+len(turn.Response) > 8192 {
			continue
		}
		fragments = append(fragments, memory.HistoryFragment{ID: turn.ID, At: turn.CreatedAt, MetadataAt: turn.CreatedAt, User: turn.Text, Assistant: turn.Response})
	}
	return Dependency{Kind: "history", ID: chat, Revision: hex.EncodeToString(hash[:])}, fragments, nil
}
