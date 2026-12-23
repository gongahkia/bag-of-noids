package extensionaccess

import (
	"encoding/json"
	"errors"
	"os"
	"time"

	"github.com/gongahkia/bag-of-noids/internal/workspace"
)

// Failure is one failed extension tool call, kept so the user can see what
// went wrong from settings. Arguments are kept short; they stay on this
// device with the rest of Noids' state.
type Failure struct {
	At        time.Time `json:"at"`
	Extension string    `json:"extension"`
	Hash      string    `json:"bundle_sha256"`
	Tool      string    `json:"tool"`
	Arguments string    `json:"arguments,omitempty"`
	Error     string    `json:"error"`
}

const (
	maxFailures       = 20
	maxFailureText    = 4000
	maxFailureArgText = 500
)

// RecordFailure keeps the most recent failures per extension.
func (s Store) RecordFailure(failure Failure) error {
	if failure.Extension == "" {
		return errors.New("failure needs an extension")
	}
	failure.Error = clip(failure.Error, maxFailureText)
	failure.Arguments = clip(failure.Arguments, maxFailureArgText)
	release, err := s.lock()
	if err != nil {
		return err
	}
	defer release()
	all, err := s.loadFailures()
	if err != nil {
		all = nil
	}
	kept := []Failure{failure}
	count := 1
	for _, existing := range all {
		if existing.Extension == failure.Extension {
			if count >= maxFailures {
				continue
			}
			count++
		}
		kept = append(kept, existing)
	}
	if len(kept) > maxFailures*16 {
		kept = kept[:maxFailures*16]
	}
	root, err := workspace.Open(s.directory)
	if err != nil {
		return err
	}
	data, err := json.Marshal(kept)
	if err != nil {
		return err
	}
	return root.WriteRegularFileAtomic("failures.json", data, 2*1024*1024)
}

// Failures returns one extension's recent failures, newest first.
func (s Store) Failures(extension string) ([]Failure, error) {
	release, err := s.lock()
	if err != nil {
		return nil, err
	}
	defer release()
	all, err := s.loadFailures()
	if err != nil {
		return nil, err
	}
	var result []Failure
	for _, failure := range all {
		if failure.Extension == extension {
			result = append(result, failure)
		}
	}
	return result, nil
}

// ClearFailures forgets one extension's failures.
func (s Store) ClearFailures(extension string) error {
	release, err := s.lock()
	if err != nil {
		return err
	}
	defer release()
	all, err := s.loadFailures()
	if err != nil {
		return err
	}
	kept := []Failure{}
	for _, failure := range all {
		if failure.Extension != extension {
			kept = append(kept, failure)
		}
	}
	root, err := workspace.Open(s.directory)
	if err != nil {
		return err
	}
	data, err := json.Marshal(kept)
	if err != nil {
		return err
	}
	return root.WriteRegularFileAtomic("failures.json", data, 2*1024*1024)
}

func (s Store) loadFailures() ([]Failure, error) {
	root, err := workspace.Open(s.directory)
	if err != nil {
		return nil, err
	}
	data, err := root.ReadRegularFile("failures.json", 2*1024*1024)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var failures []Failure
	if err := json.Unmarshal(data, &failures); err != nil {
		return nil, errors.New("invalid extension failure log")
	}
	return failures, nil
}

func clip(value string, limit int) string {
	if len(value) <= limit {
		return value
	}
	return value[:limit] + "…"
}

// RevokeTool drops one tool's grant for one exact bundle.
func (s Store) RevokeTool(scope Scope) error {
	release, err := s.lock()
	if err != nil {
		return err
	}
	defer release()
	policy, err := s.load()
	if err != nil {
		return err
	}
	grants := []Scope{}
	for _, grant := range policy.Grants {
		if grant != scope {
			grants = append(grants, grant)
		}
	}
	policy.Grants = grants
	return s.write(policy)
}
