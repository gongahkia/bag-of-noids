// Package approvalgrant keeps the user's "Always allow" answers for approval
// kinds that have no dedicated permission store (commands, connected-service
// reads, web research access and app settings changes), and counts repeated
// "Allow once" answers so the app can offer to stop asking.
//
// It also keeps "Never allow" answers, for any kind, whether the second check
// is on, and what that check recently allowed (docs/APPROVALS.md).
package approvalgrant

import (
	"encoding/json"
	"errors"
	"github.com/gongahkia/bag-of-noids/internal/names"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"
)

// SuggestAfter is how many identical "Allow once" answers trigger the offer
// to always allow.
const SuggestAfter = 3

type Grant struct {
	Kind      string    `json:"kind"`
	Scope     string    `json:"scope"`
	Label     string    `json:"label"`
	CreatedAt time.Time `json:"created_at"`
	// Never turns the rule round: this is refused without asking.
	Never bool `json:"never,omitempty"`
}

// Checked is one step the second check allowed without asking.
type Checked struct {
	What   string    `json:"what"`
	Reason string    `json:"reason,omitempty"`
	At     time.Time `json:"at"`
}

const maxChecked = 20

type tally struct {
	Kind  string    `json:"kind"`
	Scope string    `json:"scope"`
	Count int       `json:"count"`
	Last  time.Time `json:"last"`
}

type file struct {
	Version int     `json:"version"`
	Grants  []Grant `json:"grants"`
	Tallies []tally `json:"tallies,omitempty"`
	// CheckOff is stored negated so the second check is on for a new profile.
	CheckOff bool      `json:"second_check_off,omitempty"`
	Checked  []Checked `json:"checked,omitempty"`
}

type Store struct{ path string }

var mu sync.Mutex

func Open(stateDir string) (Store, error) {
	if stateDir == "" {
		return Store{}, errors.New("state directory is required")
	}
	dir := filepath.Join(stateDir, names.Data(stateDir), "approval-grants")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return Store{}, err
	}
	return Store{path: filepath.Join(dir, "grants.json")}, nil
}

func ValidChoice(choice string) bool { return choice == "once" || choice == "always" }

// NeverChoice goes with a refusal, not an approval.
const NeverChoice = "never"

func (s Store) load() (file, error) {
	var value file
	data, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return file{Version: 1}, nil
	}
	if err != nil {
		return value, err
	}
	if err := json.Unmarshal(data, &value); err != nil || value.Version != 1 {
		return file{}, errors.New("saved approval rules are unreadable")
	}
	return value, nil
}

func (s Store) save(value file) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	temporary := s.path + ".tmp"
	if err := os.WriteFile(temporary, data, 0o600); err != nil {
		return err
	}
	return os.Rename(temporary, s.path)
}

func (s Store) Allows(kind, scope string) bool { return s.has(kind, scope, false) }

// Denies reports a saved "Never allow".
func (s Store) Denies(kind, scope string) bool { return s.has(kind, scope, true) }

func (s Store) has(kind, scope string, never bool) bool {
	mu.Lock()
	defer mu.Unlock()
	value, err := s.load()
	return err == nil && slices.ContainsFunc(value.Grants, func(g Grant) bool { return g.Kind == kind && g.Scope == scope && g.Never == never })
}

// CheckOn reports whether the second check is on. Rules that cannot be read
// turn it off, so everything asks.
func (s Store) CheckOn() bool {
	mu.Lock()
	defer mu.Unlock()
	value, err := s.load()
	return err == nil && !value.CheckOff
}

func (s Store) SetCheck(on bool) error {
	mu.Lock()
	defer mu.Unlock()
	value, err := s.load()
	if err != nil {
		return err
	}
	value.CheckOff = !on
	return s.save(value)
}

func (s Store) NoteChecked(entry Checked) error {
	mu.Lock()
	defer mu.Unlock()
	value, err := s.load()
	if err != nil {
		return err
	}
	value.Checked = append([]Checked{entry}, value.Checked...)
	value.Checked = value.Checked[:min(len(value.Checked), maxChecked)]
	return s.save(value)
}

func (s Store) RecentlyChecked() ([]Checked, error) {
	mu.Lock()
	defer mu.Unlock()
	value, err := s.load()
	return value.Checked, err
}

func (s Store) Add(kind, scope, label string, now time.Time) error {
	return s.put(Grant{Kind: kind, Scope: scope, Label: label, CreatedAt: now.UTC()})
}

// Refuse saves a "Never allow". The latest answer for a scope wins.
func (s Store) Refuse(kind, scope, label string, now time.Time) error {
	return s.put(Grant{Kind: kind, Scope: scope, Label: label, CreatedAt: now.UTC(), Never: true})
}

func (s Store) put(grant Grant) error {
	mu.Lock()
	defer mu.Unlock()
	value, err := s.load()
	if err != nil {
		return err
	}
	value.Grants = append(slices.DeleteFunc(value.Grants, func(g Grant) bool { return g.Kind == grant.Kind && g.Scope == grant.Scope }), grant)
	value.Tallies = slices.DeleteFunc(value.Tallies, func(t tally) bool { return t.Kind == grant.Kind && t.Scope == grant.Scope })
	return s.save(value)
}

// NoteOnce counts an "Allow once" answer and returns the new count.
func (s Store) NoteOnce(kind, scope string, now time.Time) (int, error) {
	mu.Lock()
	defer mu.Unlock()
	value, err := s.load()
	if err != nil {
		return 0, err
	}
	for i := range value.Tallies {
		if value.Tallies[i].Kind == kind && value.Tallies[i].Scope == scope {
			value.Tallies[i].Count++
			value.Tallies[i].Last = now.UTC()
			return value.Tallies[i].Count, s.save(value)
		}
	}
	value.Tallies = append(value.Tallies, tally{Kind: kind, Scope: scope, Count: 1, Last: now.UTC()})
	if len(value.Tallies) > 512 {
		slices.SortFunc(value.Tallies, func(a, b tally) int { return b.Last.Compare(a.Last) })
		value.Tallies = value.Tallies[:512]
	}
	return 1, s.save(value)
}

// Repeats reports how many times this exact scope was allowed once.
func (s Store) Repeats(kind, scope string) int {
	mu.Lock()
	defer mu.Unlock()
	value, err := s.load()
	if err != nil {
		return 0
	}
	for _, t := range value.Tallies {
		if t.Kind == kind && t.Scope == scope {
			return t.Count
		}
	}
	return 0
}

func (s Store) List() ([]Grant, error) {
	mu.Lock()
	defer mu.Unlock()
	value, err := s.load()
	return value.Grants, err
}

func (s Store) Revoke(kind, scope string) error {
	mu.Lock()
	defer mu.Unlock()
	value, err := s.load()
	if err != nil {
		return err
	}
	before := len(value.Grants)
	value.Grants = slices.DeleteFunc(value.Grants, func(g Grant) bool { return g.Kind == kind && g.Scope == scope })
	if len(value.Grants) == before {
		return errors.New("this rule is no longer saved")
	}
	return s.save(value)
}

func (s Store) RevokeAll() error {
	mu.Lock()
	defer mu.Unlock()
	value, err := s.load()
	if err != nil {
		return err
	}
	value.Grants = slices.DeleteFunc(value.Grants, func(g Grant) bool { return !g.Never }) // refusals stay
	return s.save(value)
}
