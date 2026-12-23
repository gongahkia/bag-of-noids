// Package plugins keeps what plugins (extensions with cards, settings or
// checks) leave behind: the cards they show among the follow-ups, the values
// the person chose for their settings, and which checks are switched on.
// Plugins only send data. The app draws it and decides when anything runs.
package plugins

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"github.com/gongahkia/bag-of-noids/internal/names"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/gongahkia/bag-of-noids/internal/filelock"
	"github.com/gongahkia/bag-of-noids/internal/privatefs"
	"github.com/gongahkia/bag-of-noids/internal/workspace"
)

const (
	// ClashPlugin is the built-in plugin that took over calendar clashes.
	ClashPlugin = "calendar-clashes"
	// HostTool marks cards the app itself adds about a plugin.
	HostTool = "_app"

	maxCards     = 30 // per plugin
	maxTitle     = 200
	maxDetail    = 240
	maxBody      = 1200
	defaultStay  = 7 * 24 * time.Hour
	longestStay  = 90 * 24 * time.Hour
	maxFileBytes = 2 << 20
)

// Card is one item a plugin shows. Every field is plain text or Markdown the
// app draws in its own card style.
type Card struct {
	ID      string    `json:"id"`
	Title   string    `json:"title"`
	Detail  string    `json:"detail,omitempty"`
	Body    string    `json:"body,omitempty"`
	Until   time.Time `json:"until,omitzero"`
	Plugin  string    `json:"plugin"`
	Tool    string    `json:"tool"`
	Created time.Time `json:"created"`
}

// Cards stores every plugin's cards. Safe across processes.
type Cards struct{ directory, legacy string }

func OpenCards(stateDir string) (Cards, error) {
	if stateDir == "" {
		return Cards{}, errors.New("plugin cards need a state directory")
	}
	store := Cards{directory: filepath.Join(stateDir, names.Data(stateDir), "plugin-cards"), legacy: filepath.Join(stateDir, "clashes.json")}
	return store, privatefs.MkdirAll(store.directory)
}

func plain(text string, limit int, lines bool) string {
	text = strings.Map(func(r rune) rune {
		if r == '\n' && lines {
			return r
		}
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, text)
	if !lines {
		text = strings.Join(strings.Fields(text), " ")
	}
	text = strings.TrimSpace(text)
	if runes := []rune(text); len(runes) > limit {
		text = strings.TrimSpace(string(runes[:limit])) + "…"
	}
	return text
}

func (c *Card) normalize(plugin, tool string, now time.Time) error {
	c.Title, c.Detail, c.Body = plain(c.Title, maxTitle, false), plain(c.Detail, maxDetail, false), plain(c.Body, maxBody, true)
	if c.Title == "" {
		return errors.New("a card needs a title")
	}
	if c.Until.IsZero() {
		c.Until = now.Add(defaultStay)
	}
	if !c.Until.After(now) {
		return errors.New("that card's time has already passed; there is nothing to show")
	}
	if c.Until.After(now.Add(longestStay)) {
		c.Until = now.Add(longestStay)
	}
	key := c.ID
	if key == "" {
		key = strings.ToLower(c.Title) + "\x00" + c.Until.UTC().Format(time.RFC3339)
		if c.Until.Equal(now.Add(defaultStay)) {
			key = strings.ToLower(c.Title)
		}
	}
	digest := sha256.Sum256([]byte(plugin + "\x00" + tool + "\x00" + key))
	c.ID = "card-" + hex.EncodeToString(digest[:8])
	c.Until, c.Created, c.Plugin, c.Tool = c.Until.UTC(), now.UTC(), plugin, tool
	return nil
}

func (s Cards) update(now time.Time, change func([]Card) ([]Card, error)) error {
	release, err := lockDirectory(s.directory)
	if err != nil {
		return err
	}
	defer release()
	cards, err := s.read()
	if err != nil {
		return err
	}
	cards, err = change(cards)
	if err != nil {
		return err
	}
	cards = slices.DeleteFunc(cards, func(card Card) bool { return !card.Until.After(now) })
	if err := writeJSON(s.directory, "cards.json", cards); err != nil {
		return err
	}
	if err := os.Remove(s.legacy); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func (s Cards) read() ([]Card, error) {
	var cards []Card
	if err := readJSON(s.directory, "cards.json", &cards); err != nil {
		return nil, errors.New("saved plugin cards could not be read")
	}
	return append(cards, s.readLegacy()...), nil
}

// readLegacy lists clashes saved before clash warnings became a plugin. The
// first change moves them over and removes the old file.
func (s Cards) readLegacy() []Card {
	data, err := os.ReadFile(s.legacy)
	if err != nil {
		return nil
	}
	var old struct {
		Clashes []struct {
			Title, Detail   string
			Starts, Created time.Time
		}
	}
	if json.Unmarshal(data, &old) != nil {
		return nil
	}
	var cards []Card
	for _, clash := range old.Clashes {
		card := Card{Title: clash.Title, Detail: clash.Detail, Until: clash.Starts}
		if card.normalize(ClashPlugin, "extension_calendar_clashes_card", clash.Created) == nil {
			cards = append(cards, card)
		}
	}
	return cards
}

// Add shows one more card. The same card added twice keeps one entry.
func (s Cards) Add(plugin, tool string, card Card, now time.Time) (Card, error) {
	if err := card.normalize(plugin, tool, now); err != nil {
		return Card{}, err
	}
	return card, s.update(now, func(cards []Card) ([]Card, error) {
		count := 0
		for index, known := range cards {
			if known.ID == card.ID {
				cards[index] = card
				return cards, nil
			}
			if known.Plugin == plugin && known.Until.After(now) {
				count++
			}
		}
		if count >= maxCards {
			return nil, errors.New("this plugin already shows as many cards as it may; remove some first")
		}
		return append(cards, card), nil
	})
}

// Replace swaps every card one tool shows for new ones.
func (s Cards) Replace(plugin, tool string, fresh []Card, now time.Time) error {
	if len(fresh) > maxCards {
		return errors.New("a plugin may show at most 30 cards")
	}
	for index := range fresh {
		if err := fresh[index].normalize(plugin, tool, now); err != nil {
			return err
		}
	}
	return s.update(now, func(cards []Card) ([]Card, error) {
		cards = slices.DeleteFunc(cards, func(card Card) bool { return card.Plugin == plugin && card.Tool == tool })
		return append(cards, fresh...), nil
	})
}

// Remove takes one of a plugin's cards away.
func (s Cards) Remove(plugin, id string, now time.Time) error {
	found := false
	err := s.update(now, func(cards []Card) ([]Card, error) {
		return slices.DeleteFunc(cards, func(card Card) bool {
			match := card.Plugin == plugin && card.ID == id
			found = found || match
			return match
		}), nil
	})
	if err == nil && !found {
		return errors.New("that card is no longer shown")
	}
	return err
}

// Clear removes everything a plugin shows, for example when it is switched off.
func (s Cards) Clear(plugin string, now time.Time) error {
	return s.update(now, func(cards []Card) ([]Card, error) {
		return slices.DeleteFunc(cards, func(card Card) bool { return card.Plugin == plugin }), nil
	})
}

// Current lists the cards to show, soonest end first.
func (s Cards) Current(now time.Time) ([]Card, error) {
	release, err := lockDirectory(s.directory)
	if err != nil {
		return nil, err
	}
	defer release()
	cards, err := s.read()
	if err != nil {
		return nil, err
	}
	cards = slices.DeleteFunc(cards, func(card Card) bool { return !card.Until.After(now) })
	slices.SortStableFunc(cards, func(a, b Card) int { return a.Until.Compare(b.Until) })
	return cards, nil
}

// Accept reads what a card tool returned, shows its cards in place of the
// tool's earlier ones, and gives back the text meant for the assistant.
func (s Cards) Accept(plugin, tool, content string, now time.Time) (string, error) {
	text, cards, err := ParseCards(content, now)
	if err != nil {
		return "", err
	}
	return text, s.Replace(plugin, tool, cards, now)
}

// ParseCards checks a card tool's result. Cards whose time has passed are
// left out: a tool that lists a whole day may include them.
func ParseCards(content string, now time.Time) (string, []Card, error) {
	var result struct {
		Text  string `json:"text"`
		Cards *[]struct {
			ID     string    `json:"id"`
			Title  string    `json:"title"`
			Detail string    `json:"detail"`
			Body   string    `json:"body"`
			Until  time.Time `json:"until"`
		} `json:"cards"`
	}
	decoder := json.NewDecoder(strings.NewReader(content))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&result); err != nil || decoder.More() || result.Cards == nil {
		return "", nil, errors.New(`a card tool's content must be JSON like {"text":"…","cards":[{"title":"…","detail":"…","body":"…","until":"2026-01-02T15:04:05Z","id":"…"}]}; only title is required in a card`)
	}
	cards := make([]Card, 0, len(*result.Cards))
	for _, card := range *result.Cards {
		if strings.TrimSpace(card.Title) == "" {
			return "", nil, errors.New("every card needs a title")
		}
		if card.Until.IsZero() || card.Until.After(now) {
			cards = append(cards, Card{ID: card.ID, Title: card.Title, Detail: card.Detail, Body: card.Body, Until: card.Until})
		}
	}
	if len(cards) > maxCards {
		return "", nil, errors.New("a plugin may show at most 30 cards")
	}
	return result.Text, cards, nil
}

func lockDirectory(directory string) (func(), error) {
	root, err := os.OpenRoot(directory)
	if err != nil {
		return nil, err
	}
	file, err := filelock.OpenRootFile(root, ".lock", os.O_CREATE|os.O_RDWR, 0o600)
	root.Close()
	if err != nil {
		return nil, err
	}
	if err := filelock.Lock(file, filelock.Exclusive); err != nil {
		file.Close()
		return nil, err
	}
	return func() { _ = filelock.Unlock(file); _ = file.Close() }, nil
}

func readJSON(directory, name string, target any) error {
	data, err := os.ReadFile(filepath.Join(directory, name))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	return json.Unmarshal(data, target)
}

func writeJSON(directory, name string, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	root, err := workspace.Open(directory)
	if err != nil {
		return err
	}
	return root.WriteRegularFileAtomic(name, data, maxFileBytes)
}
