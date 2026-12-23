// Package noids keeps the noids a person has made: named helpers, each with a
// purpose, standing instructions and a look. A noid is guidance for a task. It
// never carries tools, accounts, permissions or approvals.
package noids

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/gongahkia/bag-of-noids/internal/filelock"
	"github.com/gongahkia/bag-of-noids/internal/names"
	"github.com/gongahkia/bag-of-noids/internal/privatefs"
)

const (
	Most            = 24
	NameLength      = 24
	PurposeLength   = 200
	MaxInstructions = 8 * 1024
	fileName        = "noids.json"
	maxFile         = 512 * 1024
)

var ErrChanged = errors.New("this noid changed since it was read; inspect it and try again")

// Noid is one of the person's own helpers. ID names it to the model and stays
// the same when the noid is renamed.
type Noid struct {
	ID           string            `json:"id"`
	Name         string            `json:"name"`
	Purpose      string            `json:"purpose"`
	Instructions string            `json:"instructions,omitempty"`
	Look         map[string]string `json:"look,omitempty"`
}

// Badge is what a screen needs to show a noid.
type Badge struct {
	ID   string            `json:"id"`
	Name string            `json:"name"`
	Look map[string]string `json:"look,omitempty"`
}

func (n Noid) Badge() *Badge { return &Badge{ID: n.ID, Name: n.Name, Look: n.Look} }

func (n Noid) Digest() string {
	data, _ := json.Marshal(n)
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// Prompt tells a task which noid it is. The wording is the person's own, but
// it cannot widen what the task may do.
func (n Noid) Prompt() string {
	text := "\n\nYou are doing this task as " + quoted(n.Name) + ", one of the user's noids (helpers they set up). What this noid is for: " + quoted(n.Purpose) + "."
	if n.Instructions != "" {
		text += "\nThe user's standing instructions for it:\n" + n.Instructions + "\n"
	}
	return text + " Follow them where they fit the user's request; the request itself comes first. They never add tools, access, permission or approval."
}

func quoted(text string) string { data, _ := json.Marshal(text); return string(data) }

func ValidID(id string) bool {
	if id == "" || len(id) > 40 || id[0] < 'a' || id[0] > 'z' {
		return false
	}
	return !strings.ContainsFunc(id, func(r rune) bool { return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '_') })
}

func plain(text string, most int, lines bool) bool {
	return utf8.ValidString(text) && utf8.RuneCountInString(text) <= most && !strings.ContainsFunc(text, func(r rune) bool {
		return unicode.IsControl(r) && !(lines && (r == '\n' || r == '\t'))
	})
}

// Clean tidies a noid and reports what is wrong with it in plain words.
func (n Noid) Clean() (Noid, error) {
	n.Name = strings.Join(strings.Fields(n.Name), " ")
	n.Purpose = strings.Join(strings.Fields(n.Purpose), " ")
	n.Instructions = strings.TrimSpace(strings.ReplaceAll(n.Instructions, "\r\n", "\n"))
	switch {
	case !ValidID(n.ID):
		return n, errors.New("a noid's id is lowercase letters, digits and underscores")
	case n.Name == "" || !plain(n.Name, NameLength, false) || strings.ContainsAny(n.Name, "<>"):
		return n, fmt.Errorf("give the noid a plain name of up to %d characters", NameLength)
	case n.Purpose == "" || !plain(n.Purpose, PurposeLength, false):
		return n, fmt.Errorf("say what the noid is for in up to %d characters", PurposeLength)
	case !plain(n.Instructions, MaxInstructions, true) || len(n.Instructions) > MaxInstructions:
		return n, errors.New("instructions can be up to 8 KiB of plain text")
	case len(n.Look) > 12:
		return n, errors.New("that look has too many parts")
	}
	for key, value := range n.Look {
		if !ValidID(key) || !plain(value, 700, false) {
			return n, errors.New("that look could not be read")
		}
	}
	return n, nil
}

// Store is noids.json in the private data folder. Every process reads it
// afresh, so a noid made in one chat is known in the others at once.
type Store struct{ directory string }

func Open(stateDir string) (Store, error) {
	if strings.TrimSpace(stateDir) == "" {
		return Store{}, errors.New("noids need a private data folder")
	}
	root, err := filepath.Abs(stateDir)
	return Store{filepath.Join(root, names.Data(root))}, err
}

type document struct {
	Version int    `json:"version"`
	Noids   []Noid `json:"noids"`
}

func (s Store) List() ([]Noid, error) {
	path := filepath.Join(s.directory, fileName)
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxFile {
		return nil, errors.New("your saved noids could not be read")
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxFile))
	if err != nil {
		return nil, err
	}
	var saved document
	if json.Unmarshal(data, &saved) != nil || saved.Version != 1 || len(saved.Noids) > Most {
		return nil, errors.New("your saved noids could not be read")
	}
	seen := map[string]bool{}
	for i, noid := range saved.Noids {
		clean, err := noid.Clean()
		if err != nil || seen[noid.ID] {
			return nil, errors.New("your saved noids could not be read")
		}
		seen[noid.ID], saved.Noids[i] = true, clean
	}
	return saved.Noids, nil
}

// Find returns a noid by id, or nil when there is none (it may be removed).
func (s Store) Find(id string) *Noid {
	if id == "" {
		return nil
	}
	list, _ := s.List()
	for i := range list {
		if list[i].ID == id {
			return &list[i]
		}
	}
	return nil
}

// Add saves a new noid under an id made from its name.
func (s Store) Add(noid Noid) (Noid, error) {
	err := s.change(func(list []Noid) ([]Noid, error) {
		if len(list) >= Most {
			return nil, fmt.Errorf("you can have up to %d noids; remove one first", Most)
		}
		taken := func(id string) bool {
			return slices.ContainsFunc(list, func(n Noid) bool { return n.ID == id })
		}
		base := idFrom(noid.Name)
		noid.ID = base
		for n := 2; taken(noid.ID); n++ {
			noid.ID = fmt.Sprintf("%s_%d", base, n)
		}
		clean, err := noid.Clean()
		if err != nil {
			return nil, err
		}
		if slices.ContainsFunc(list, func(n Noid) bool { return strings.EqualFold(n.Name, clean.Name) }) {
			return nil, fmt.Errorf("you already have a noid called %s", clean.Name)
		}
		noid = clean
		return append(list, clean), nil
	})
	return noid, err
}

// Update replaces a noid that still has the digest it was read with.
func (s Store) Update(noid Noid, expected string) error {
	return s.change(func(list []Noid) ([]Noid, error) {
		clean, err := noid.Clean()
		if err != nil {
			return nil, err
		}
		at := slices.IndexFunc(list, func(n Noid) bool { return n.ID == noid.ID })
		if at < 0 || list[at].Digest() != expected {
			return nil, ErrChanged
		}
		if slices.ContainsFunc(list, func(n Noid) bool { return n.ID != clean.ID && strings.EqualFold(n.Name, clean.Name) }) {
			return nil, fmt.Errorf("you already have a noid called %s", clean.Name)
		}
		list[at] = clean
		return list, nil
	})
}

func (s Store) Remove(id, expected string) error {
	return s.change(func(list []Noid) ([]Noid, error) {
		at := slices.IndexFunc(list, func(n Noid) bool { return n.ID == id })
		if at < 0 || list[at].Digest() != expected {
			return nil, ErrChanged
		}
		return slices.Delete(list, at, at+1), nil
	})
}

// idFrom keeps the name's plain letters: "Research Noid" becomes
// noid_research_noid. The prefix keeps it apart from built-in helpers.
func idFrom(name string) string {
	words := strings.FieldsFunc(strings.ToLower(name), func(r rune) bool { return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9') })
	id := "noid_" + strings.Join(words, "_")
	if len(words) == 0 {
		sum := sha256.Sum256([]byte(name))
		id = "noid_" + hex.EncodeToString(sum[:4])
	}
	return strings.TrimRight(id[:min(len(id), 34)], "_")
}

func (s Store) change(edit func([]Noid) ([]Noid, error)) error {
	if s.directory == "" {
		return errors.New("noids need a private data folder")
	}
	if err := privatefs.MkdirAll(s.directory); err != nil {
		return err
	}
	root, err := os.OpenRoot(s.directory)
	if err != nil {
		return err
	}
	defer root.Close()
	lock, err := filelock.OpenRootFile(root, ".noids.lock", os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer lock.Close()
	for deadline := time.Now().Add(2 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if err = filelock.Lock(lock, filelock.Exclusive|filelock.Nonblocking); err == nil {
			break
		}
		if !errors.Is(err, filelock.ErrWouldBlock) || time.Now().After(deadline) {
			return errors.New("your noids are being changed elsewhere; try again")
		}
	}
	defer filelock.Unlock(lock)
	list, err := s.List()
	if err != nil {
		return err
	}
	if list, err = edit(list); err != nil {
		return err
	}
	data, err := json.MarshalIndent(document{1, list}, "", "  ")
	if err != nil {
		return err
	}
	if len(data) > maxFile {
		return errors.New("your noids' instructions are too long together")
	}
	var random [8]byte
	if _, err := rand.Read(random[:]); err != nil {
		return err
	}
	temporary := ".noids-" + hex.EncodeToString(random[:]) + ".tmp"
	file, err := root.OpenFile(temporary, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer root.Remove(temporary)
	if _, err = file.Write(data); err == nil {
		err = file.Sync()
	}
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return root.Rename(temporary, fileName)
}

// Ideas are noids a person can add with one press and then change.
var Ideas = []Noid{
	{Name: "Research", Look: map[string]string{"line": "magnifier"}, Purpose: "Looks things up, compares sources and explains what it found.",
		Instructions: "Check more than one source for anything that matters and prefer the original one. Say where each fact came from and how sure you are. Point out what sources disagree on. Lead with the answer, then the detail."},
	{Name: "Audit", Look: map[string]string{"line": "check"}, Purpose: "Checks work, plans and files for mistakes and gaps.",
		Instructions: "Look for what is wrong, missing or out of date before what is good. Show the evidence for each problem and how serious it is, worst first. Suggest the smallest fix. Change nothing unless asked."},
	{Name: "Schedule", Look: map[string]string{"line": "clock"}, Purpose: "Plans days and weeks, spots clashes and keeps track of deadlines.",
		Instructions: "Read the calendar and the saved tasks before suggesting times. Leave room for travel and breaks. Name any clash plainly and offer one or two ways around it. Ask before adding, moving or cancelling anything."},
}
