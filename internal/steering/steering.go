// Package steering keeps what the person told Hot Cross Buns about what to
// raise: "less about newsletters", "always tell me about invoices", "stop
// flagging my gym block". The brief, follow-up checks and calendar-clash
// flags read them; "what have I told you to mute?" lists them, and each can
// be undone. They are the person's words, kept locally, never instructions
// from sources.
package steering

import (
	"crypto/rand"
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
	maxEntries = 100
	maxText    = 300
)

// Entry is one standing preference about what to raise.
type Entry struct {
	ID      string    `json:"id"`
	Text    string    `json:"text"`
	Created time.Time `json:"created"`
}

type file struct {
	Version int     `json:"version"`
	Entries []Entry `json:"entries"`
}

// Store is safe for concurrent use within one process.
type Store struct {
	path string
	mu   sync.Mutex
}

func Open(stateDir string) (*Store, error) {
	if stateDir == "" {
		return nil, errors.New("steering needs a state directory")
	}
	return &Store{path: filepath.Join(stateDir, "steering.json")}, nil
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
		return file{}, errors.New("saved preferences about what to raise could not be read")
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

// List returns preferences, oldest first.
func (s *Store) List() ([]Entry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	saved, err := s.read()
	if err != nil {
		return nil, err
	}
	sort.SliceStable(saved.Entries, func(i, j int) bool { return saved.Entries[i].Created.Before(saved.Entries[j].Created) })
	return saved.Entries, nil
}

func clean(text string) (string, error) {
	text = strings.Join(strings.Fields(text), " ")
	if text == "" || len(text) > maxText {
		return "", errors.New("say the preference in one short line (up to 300 characters)")
	}
	return text, nil
}

// Add saves a preference in the person's words. Saying the same thing again
// keeps the existing entry.
func (s *Store) Add(text string, now time.Time) (Entry, error) {
	text, err := clean(text)
	if err != nil {
		return Entry{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	saved, err := s.read()
	if err != nil {
		return Entry{}, err
	}
	for _, entry := range saved.Entries {
		if strings.EqualFold(entry.Text, text) {
			return entry, nil
		}
	}
	if len(saved.Entries) >= maxEntries {
		return Entry{}, errors.New("there are already 100 saved preferences; remove one first")
	}
	random := make([]byte, 6)
	if _, err := rand.Read(random); err != nil {
		return Entry{}, err
	}
	entry := Entry{ID: "pref-" + hex.EncodeToString(random), Text: text, Created: now.UTC()}
	saved.Entries = append(saved.Entries, entry)
	return entry, s.write(saved)
}

// Remove undoes one preference.
func (s *Store) Remove(id string) (Entry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	saved, err := s.read()
	if err != nil {
		return Entry{}, err
	}
	for index, entry := range saved.Entries {
		if entry.ID == id {
			saved.Entries = append(saved.Entries[:index], saved.Entries[index+1:]...)
			return entry, s.write(saved)
		}
	}
	return Entry{}, errors.New("that preference is no longer saved; list them again")
}

// Guidance is the text a brief, check or Work run reads, or "" when there
// is nothing saved. It is the person's own direction about what to raise.
func Guidance(entries []Entry) string {
	if len(entries) == 0 {
		return ""
	}
	var lines []string
	for _, entry := range entries {
		lines = append(lines, "- "+entry.Text)
	}
	return "The person's standing preferences about what to raise (their own words; follow them when deciding what to mention, flag or leave out):\n" + strings.Join(lines, "\n")
}
