package plugins

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"time"

	"github.com/gongahkia/bag-of-noids/internal/names"
	"github.com/gongahkia/bag-of-noids/internal/privatefs"
)

const (
	maximumWaiting   = 50
	maximumEventSize = 32 << 10
	maximumSeen      = 512
	eventKept        = 24 * time.Hour
)

// Event is one thing that happened, handed to a plugin in full. ID is the same
// each time the same thing is found, so a plugin gets it once.
type Event struct {
	ID   string          `json:"id"`
	Kind string          `json:"kind"`
	At   time.Time       `json:"at"`
	Item json.RawMessage `json:"item"`
}

// NewEvent builds an event, shortening long texts so one stays small enough.
func NewEvent(id, kind string, at time.Time, item any) (Event, error) {
	for _, longest := range []int{1 << 20, 8000, 2000, 400} {
		raw, err := json.Marshal(item)
		if err != nil {
			return Event{}, err
		}
		if longest < 1<<20 {
			var value any
			if err := json.Unmarshal(raw, &value); err != nil {
				return Event{}, err
			}
			if raw, err = json.Marshal(shorten(value, longest)); err != nil {
				return Event{}, err
			}
		}
		if len(raw) <= maximumEventSize {
			return Event{ID: id, Kind: kind, At: at.UTC(), Item: raw}, nil
		}
	}
	return Event{}, errors.New("this event is too large to hand to a plugin")
}

func shorten(value any, longest int) any {
	switch value := value.(type) {
	case string:
		if letters := []rune(value); len(letters) > longest {
			return string(letters[:longest]) + "… (shortened)"
		}
	case []any:
		for index := range value {
			value[index] = shorten(value[index], longest)
		}
	case map[string]any:
		for key := range value {
			value[key] = shorten(value[key], longest)
		}
	}
	return value
}

// Events holds what happened inside the app until each plugin that asked for
// it has had it. It is deleted with the chat history.
type Events struct{ directory string }

func OpenEvents(stateDir string) (Events, error) {
	if stateDir == "" {
		return Events{}, errors.New("plugin events need a state directory")
	}
	events := Events{filepath.Join(stateDir, names.Data(stateDir), "plugin-events")}
	return events, privatefs.MkdirAll(events.directory)
}

func (e Events) change(edit func([]Event) []Event) error {
	release, err := lockDirectory(e.directory)
	if err != nil {
		return err
	}
	defer release()
	var waiting []Event
	if err := readJSON(e.directory, "waiting.json", &waiting); err != nil {
		waiting = nil // these are only copies; a damaged file must not stop new ones
	}
	return writeJSON(e.directory, "waiting.json", edit(waiting))
}

// Add keeps an event for the next round of checks.
func (e Events) Add(kind string, now time.Time, item any) error {
	event, err := NewEvent(rand.Text(), kind, now, item)
	if err != nil {
		return err
	}
	return e.change(func(waiting []Event) []Event {
		waiting = append(waiting, event)
		return waiting[max(0, len(waiting)-maximumWaiting):]
	})
}

func (e Events) Waiting(kind string) ([]Event, error) {
	release, err := lockDirectory(e.directory)
	if err != nil {
		return nil, err
	}
	defer release()
	var waiting []Event
	if err := readJSON(e.directory, "waiting.json", &waiting); err != nil {
		return nil, err
	}
	return slices.DeleteFunc(waiting, func(event Event) bool { return event.Kind != kind }), nil
}

// Clear drops events nobody still needs, and any a day old.
func (e Events) Clear(now time.Time, needed func(Event) bool) error {
	return e.change(func(waiting []Event) []Event {
		return slices.DeleteFunc(waiting, func(event Event) bool { return now.Sub(event.At) > eventKept || !needed(event) })
	})
}

// Listens reports whether any switched-on check waits for this kind of event.
func (s State) Listens(kind string) bool {
	release, err := lockDirectory(s.directory)
	if err != nil {
		return false
	}
	defer release()
	all, err := s.load()
	if err != nil {
		return false
	}
	for _, value := range all {
		for _, check := range value.Checks {
			if check.On == kind {
				return true
			}
		}
	}
	return false
}

// Wants reports whether a switched-on check still has to be given an event.
func (c Check) Wants(event Event) bool {
	return c.On == event.Kind && !event.At.Before(c.Since) && !slices.Contains(c.Seen, event.ID)
}

// Looked notes which events a check has had and, unless more are waiting, when
// it last looked.
func (s State) Looked(plugin, check, hash string, now time.Time, had []Event, more bool) error {
	return s.change(plugin, func(r *record) {
		value, on := r.Checks[check]
		if !on || value.Hash != hash {
			return
		}
		if !more {
			value.Looked = now.UTC()
		}
		for _, event := range had {
			if !slices.Contains(value.Seen, event.ID) {
				value.Seen = append(value.Seen, event.ID)
			}
		}
		value.Seen = value.Seen[max(0, len(value.Seen)-maximumSeen):]
		r.Checks[check] = value
	})
}

// Waits notes why a check cannot look yet, such as an account that is not
// connected. That is not the plugin's failure.
func (s State) Waits(plugin, check, hash, why string, now time.Time) error {
	return s.change(plugin, func(r *record) {
		if value, on := r.Checks[check]; on && value.Hash == hash {
			value.Looked, value.Waiting = now.UTC(), plain(why, 300, false)
			r.Checks[check] = value
		}
	})
}
