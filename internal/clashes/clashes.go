// Package clashes keeps the calendar clashes Hot Cross Buns raised while
// reading the calendar anyway (a brief, a check, a chat), so each one also
// waits in the follow-up list until the earlier meeting starts. Nothing here
// reads a calendar: the assistant records what it already pointed out.
package clashes

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	maxEntries = 200
	maxTitle   = 200
	maxDetail  = 240
)

// Clash is one overlap the assistant pointed out.
type Clash struct {
	ID      string    `json:"id"`
	Title   string    `json:"title"`
	Detail  string    `json:"detail,omitempty"`
	Starts  time.Time `json:"starts"`
	Created time.Time `json:"created"`
}

type file struct {
	Version int     `json:"version"`
	Clashes []Clash `json:"clashes"`
}

// Store is safe for concurrent use within one process.
type Store struct {
	path string
	mu   sync.Mutex
}

func Open(stateDir string) (*Store, error) {
	if stateDir == "" {
		return nil, errors.New("clashes need a state directory")
	}
	return &Store{path: filepath.Join(stateDir, "clashes.json")}, nil
}

func (s *Store) read() (file, error) {
	data, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return file{Version: 1}, nil
	}
	if err != nil {
		return file{}, err
	}
	var saved file
	if err := json.Unmarshal(data, &saved); err != nil || saved.Version != 1 {
		return file{}, errors.New("saved calendar clashes could not be read")
	}
	return saved, nil
}

func (s *Store) write(saved file) error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(saved, "", "  ")
	if err != nil {
		return err
	}
	temporary := s.path + ".tmp"
	if err := os.WriteFile(temporary, data, 0o600); err != nil {
		return err
	}
	return os.Rename(temporary, s.path)
}

func clean(text string, limit int) string {
	text = strings.Join(strings.Fields(text), " ")
	if runes := []rune(text); len(runes) > limit {
		text = string(runes[:limit])
	}
	return text
}

// Add records a clash. The same title and start keep one entry. Clashes
// whose start has passed are dropped as each new one is added.
func (s *Store) Add(title, detail string, starts, now time.Time) (Clash, error) {
	title, detail = clean(title, maxTitle), clean(detail, maxDetail)
	if title == "" || starts.IsZero() {
		return Clash{}, errors.New("a clash needs a short title and the earlier event's start time")
	}
	if !starts.After(now) {
		return Clash{}, errors.New("that clash has already started; there is nothing to follow up")
	}
	digest := sha256.Sum256([]byte(strings.ToLower(title) + "\x00" + starts.UTC().Format(time.RFC3339)))
	entry := Clash{ID: "clash-" + hex.EncodeToString(digest[:6]), Title: title, Detail: detail, Starts: starts.UTC(), Created: now.UTC()}
	s.mu.Lock()
	defer s.mu.Unlock()
	saved, err := s.read()
	if err != nil {
		return Clash{}, err
	}
	kept := saved.Clashes[:0]
	for _, clash := range saved.Clashes {
		if clash.ID == entry.ID {
			return clash, nil
		}
		if clash.Starts.After(now) {
			kept = append(kept, clash)
		}
	}
	if len(kept) >= maxEntries {
		return Clash{}, errors.New("too many saved clashes; some must pass first")
	}
	saved.Clashes = append(kept, entry)
	return entry, s.write(saved)
}

// Upcoming lists clashes that have not started yet, soonest first.
func (s *Store) Upcoming(now time.Time) ([]Clash, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	saved, err := s.read()
	if err != nil {
		return nil, err
	}
	var out []Clash
	for _, clash := range saved.Clashes {
		if clash.Starts.After(now) {
			out = append(out, clash)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Starts.Before(out[j].Starts) })
	return out, nil
}

// Remove forgets one clash (it was resolved).
func (s *Store) Remove(id string) (Clash, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	saved, err := s.read()
	if err != nil {
		return Clash{}, err
	}
	for index, clash := range saved.Clashes {
		if clash.ID == id {
			saved.Clashes = append(saved.Clashes[:index], saved.Clashes[index+1:]...)
			return clash, s.write(saved)
		}
	}
	return Clash{}, errors.New("that clash is no longer saved")
}
