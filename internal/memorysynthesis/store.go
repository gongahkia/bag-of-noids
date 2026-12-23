// Package memorysynthesis synthesizes saved reference data without replacing sources.
package memorysynthesis

import (
	"encoding/json"
	"errors"
	"github.com/gongahkia/bag-of-noids/internal/names"
	"os"
	"path/filepath"
	"time"

	"github.com/gongahkia/bag-of-noids/internal/filelock"
	"github.com/gongahkia/bag-of-noids/internal/privatefs"
	"github.com/gongahkia/bag-of-noids/internal/workspace"
)

const MinItems = 40
const MinBytes = 32 * 1024
const Interval = 24 * time.Hour

type Report struct {
	Version          int                  `json:"version"`
	Status           string               `json:"status"`
	EligibleItems    int                  `json:"eligible_items"`
	EligibleBytes    int                  `json:"eligible_bytes"`
	LastAttempt      time.Time            `json:"last_attempt,omitempty"`
	LastSuccess      time.Time            `json:"last_success,omitempty"`
	NextAttempt      time.Time            `json:"next_attempt,omitempty"`
	Batches          int                  `json:"batches"`
	OversizedSources int                  `json:"oversized_sources,omitempty"`
	Suggestions      []string             `json:"suggestions,omitempty"`
	Notes            []string             `json:"notes,omitempty"`
	Error            string               `json:"error,omitempty"`
	Processed        map[string]time.Time `json:"processed,omitempty"`
}
type Store struct{ state, directory string }

func Open(state string) (Store, error) {
	if !filepath.IsAbs(state) {
		return Store{}, errors.New("memory synthesis storage must be absolute")
	}
	s := Store{state: state, directory: filepath.Join(state, names.Data(state), "memory-synthesis")}
	return s, privatefs.MkdirAll(s.directory)
}
func (s Store) Status() (Report, error) {
	r, e := workspace.Open(s.directory)
	if e != nil {
		return Report{}, e
	}
	b, e := r.ReadRegularFile("status.json", 128*1024)
	if errors.Is(e, os.ErrNotExist) {
		return Report{Version: 1, Status: "waiting", Processed: map[string]time.Time{}}, nil
	}
	if e != nil {
		return Report{}, e
	}
	var p Report
	if json.Unmarshal(b, &p) != nil || p.Version != 1 || len(p.Processed) > 512 {
		return Report{}, errors.New("invalid memory synthesis status")
	}
	if p.Processed == nil {
		p.Processed = map[string]time.Time{}
	}
	return p, nil
}
func (s Store) save(p Report) error {
	r, e := workspace.Open(s.directory)
	if e != nil {
		return e
	}
	b, e := json.Marshal(p)
	if e != nil {
		return e
	}
	return r.WriteRegularFileAtomic("status.json", b, 128*1024)
}
func (s Store) lock() (func(), error) {
	r, e := os.OpenRoot(s.directory)
	if e != nil {
		return nil, e
	}
	f, e := filelock.OpenRootFile(r, ".lock", os.O_CREATE|os.O_RDWR, 0600)
	r.Close()
	if e != nil {
		return nil, e
	}
	if e = filelock.Lock(f, filelock.Exclusive|filelock.Nonblocking); e != nil {
		f.Close()
		return nil, e
	}
	return func() { _ = filelock.Unlock(f); _ = f.Close() }, nil
}
