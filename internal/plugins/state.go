package plugins

import (
	"encoding/json"
	"errors"
	"github.com/gongahkia/bag-of-noids/internal/names"
	"path/filepath"
	"time"

	"github.com/gongahkia/bag-of-noids/internal/privatefs"
)

// FailuresBeforeOff is how many times in a row a check may fail before the
// app switches it off and says so.
const FailuresBeforeOff = 3

// Check is one switched-on check. Hash pins the exact plugin version the
// person approved: files changed any other way do not run.
type Check struct {
	Hash      string    `json:"bundle_sha256"`
	Since     time.Time `json:"since"`
	LastRun   time.Time `json:"last_run,omitzero"`
	Failures  int       `json:"failures,omitempty"`
	LastError string    `json:"last_error,omitempty"`
	// On is the event the check waits for, if it has no schedule. Seen are the
	// events it has had; Waiting is why it cannot look yet.
	On      string    `json:"on,omitempty"`
	Looked  time.Time `json:"looked,omitzero"`
	Seen    []string  `json:"seen,omitempty"`
	Waiting string    `json:"waiting,omitempty"`
}

type record struct {
	Settings map[string]json.RawMessage `json:"settings,omitempty"`
	Checks   map[string]Check           `json:"checks,omitempty"`
	Texts    map[string]string          `json:"texts,omitempty"`
	Added    string                     `json:"added,omitempty"`
	Undo     []Step                     `json:"undo,omitempty"`
	Look     map[string]string          `json:"look,omitempty"`
}

// State holds each plugin's chosen settings and checks.
type State struct{ directory string }

func OpenState(stateDir string) (State, error) {
	if stateDir == "" {
		return State{}, errors.New("plugin state needs a state directory")
	}
	state := State{filepath.Join(stateDir, names.Data(stateDir), "plugins")}
	return state, privatefs.MkdirAll(state.directory)
}

func (s State) load() (map[string]record, error) {
	all := map[string]record{}
	if err := readJSON(s.directory, "state.json", &all); err != nil {
		return nil, errors.New("saved plugin settings could not be read")
	}
	if all == nil {
		all = map[string]record{}
	}
	return all, nil
}

func (s State) view(plugin string) (record, error) {
	release, err := lockDirectory(s.directory)
	if err != nil {
		return record{}, err
	}
	defer release()
	all, err := s.load()
	return all[plugin], err
}

func (s State) change(plugin string, edit func(*record)) error {
	release, err := lockDirectory(s.directory)
	if err != nil {
		return err
	}
	defer release()
	all, err := s.load()
	if err != nil {
		return err
	}
	value := all[plugin]
	if value.Settings == nil {
		value.Settings = map[string]json.RawMessage{}
	}
	if value.Checks == nil {
		value.Checks = map[string]Check{}
	}
	edit(&value)
	all[plugin] = value
	return writeJSON(s.directory, "state.json", all)
}

// Settings returns the values the person chose; the manifest supplies the rest.
func (s State) Settings(plugin string) (map[string]json.RawMessage, error) {
	value, err := s.view(plugin)
	return value.Settings, err
}

func (s State) SetSetting(plugin, name string, value json.RawMessage) error {
	return s.change(plugin, func(r *record) {
		next := r.shape()
		if next.Settings == nil {
			next.Settings = map[string]json.RawMessage{}
		}
		next.Settings[name] = value
		r.reshape(next, time.Now())
	})
}

func (s State) Checks(plugin string) (map[string]Check, error) {
	value, err := s.view(plugin)
	return value.Checks, err
}

func (s State) TurnOn(plugin, check, hash, event string, now time.Time) error {
	return s.change(plugin, func(r *record) { r.Checks[check] = Check{Hash: hash, Since: now.UTC(), On: event} })
}

func (s State) TurnOff(plugin, check string) error {
	return s.change(plugin, func(r *record) { delete(r.Checks, check) })
}

// Started notes a run before it begins, so one that is cut off waits for its
// next time instead of starting over and over.
func (s State) Started(plugin, check, hash string, now time.Time) (bool, error) {
	started := false
	err := s.change(plugin, func(r *record) {
		if value, on := r.Checks[check]; on && value.Hash == hash {
			value.LastRun, value.Waiting, started = now.UTC(), "", true
			r.Checks[check] = value
		}
	})
	return started, err
}

// Finished records how a run went and reports whether the check was switched
// off for failing too often in a row.
func (s State) Finished(plugin, check, hash string, failure error) (bool, error) {
	off := false
	err := s.change(plugin, func(r *record) {
		value, on := r.Checks[check]
		if !on || value.Hash != hash {
			return
		}
		value.Failures, value.LastError = value.Failures+1, ""
		if failure == nil {
			value.Failures = 0
		} else {
			value.LastError = plain(failure.Error(), 300, false)
		}
		if value.Failures >= FailuresBeforeOff {
			delete(r.Checks, check)
			off = true
			return
		}
		r.Checks[check] = value
	})
	return off, err
}

// StopChecks switches every check of a plugin off.
func (s State) StopChecks(plugin string) error {
	return s.change(plugin, func(r *record) { r.Checks = nil })
}

// Forget removes a plugin's settings and checks.
// SetLook keeps the noid the app drew for a plugin.
func (s State) SetLook(plugin string, look map[string]string) error {
	return s.change(plugin, func(r *record) { r.Look = look })
}

// Looks returns the drawn noids by plugin.
func (s State) Looks() (map[string]map[string]string, error) {
	release, err := lockDirectory(s.directory)
	if err != nil {
		return nil, err
	}
	defer release()
	all, err := s.load()
	looks := map[string]map[string]string{}
	for id, value := range all {
		if value.Look != nil {
			looks[id] = value.Look
		}
	}
	return looks, err
}

func (s State) Forget(plugin string) error {
	return s.change(plugin, func(r *record) { *r = record{} })
}
