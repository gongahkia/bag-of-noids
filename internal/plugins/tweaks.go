package plugins

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"maps"
	"time"

	"github.com/gongahkia/bag-of-noids/internal/extension"
)

// UndoSteps is how many earlier states of one plugin are kept.
const UndoSteps = 20

// ErrTweaked means a plugin was changed after it was last read.
var ErrTweaked = errors.New("this plugin changed since it was opened; look at it again first")

// Shape is everything about a plugin that can be changed while the app runs.
type Shape struct {
	extension.Tweak
	Settings map[string]json.RawMessage `json:"settings,omitempty"`
}

// Step is an earlier shape, kept so that a change can be undone.
type Step struct {
	At    time.Time `json:"at"`
	Shape Shape     `json:"shape"`
}

func (r record) shape() Shape {
	return Shape{Tweak: extension.Tweak{Texts: maps.Clone(r.Texts), Added: r.Added}, Settings: maps.Clone(r.Settings)}
}

func (r *record) take(shape Shape) {
	r.Texts, r.Added, r.Settings = shape.Texts, shape.Added, shape.Settings
}

// Digest names one exact shape, so a change says what it was made to.
func (s Shape) Digest() string {
	if len(s.Texts) == 0 {
		s.Texts = nil
	}
	if len(s.Settings) == 0 {
		s.Settings = nil
	}
	data, _ := json.Marshal(s)
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// reshape keeps the earlier shape for undo and takes the new one.
func (r *record) reshape(next Shape, now time.Time) {
	before := r.shape()
	if before.Digest() == next.Digest() {
		return
	}
	r.Undo = append(r.Undo, Step{At: now.UTC(), Shape: before})
	if len(r.Undo) > UndoSteps {
		r.Undo = r.Undo[len(r.Undo)-UndoSteps:]
	}
	r.take(next)
}

// Shape returns how a plugin is now and the steps that can be undone.
func (s State) Shape(plugin string) (Shape, []Step, error) {
	value, err := s.view(plugin)
	return value.shape(), value.Undo, err
}

// Reshape saves a change to a plugin made to the shape named by expected.
func (s State) Reshape(plugin string, next Shape, expected string, now time.Time) error {
	stale := false
	err := s.change(plugin, func(r *record) {
		if stale = r.shape().Digest() != expected; !stale {
			r.reshape(next, now)
		}
	})
	if err == nil && stale {
		err = ErrTweaked
	}
	return err
}

// UndoLast puts back how a plugin was before its last change.
func (s State) UndoLast(plugin, expected string) error {
	var problem error
	err := s.change(plugin, func(r *record) {
		switch {
		case r.shape().Digest() != expected:
			problem = ErrTweaked
		case len(r.Undo) == 0:
			problem = errors.New("there is no change to undo")
		default:
			r.take(r.Undo[len(r.Undo)-1].Shape)
			r.Undo = r.Undo[:len(r.Undo)-1]
		}
	})
	return errors.Join(err, problem)
}

// Tweaks returns the changed words of every plugin.
func (s State) Tweaks() (map[string]extension.Tweak, error) {
	release, err := lockDirectory(s.directory)
	if err != nil {
		return nil, err
	}
	defer release()
	all, err := s.load()
	if err != nil {
		return nil, err
	}
	tweaks := map[string]extension.Tweak{}
	for id, value := range all {
		if tweak := value.shape().Tweak; !tweak.Empty() {
			tweaks[id] = tweak
		}
	}
	return tweaks, nil
}
