package knowledge

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gongahkia/hot-cross-buns/internal/privatefs"
	"github.com/gongahkia/hot-cross-buns/internal/retrieval"
)

// ApplyNoteUpdate edits one inspected note and preserves its identity and scope.
// The receipt makes retrying acceptance safe if suggestion resolution was interrupted.
func (s Store) ApplyNoteUpdate(id, goalID, revision, mutationID, title, body string, refs []string) (Document, error) {
	return s.ApplyNoteUpdateWithDependencies(id, goalID, revision, mutationID, title, body, refs, nil)
}

func (s Store) ApplyNoteUpdateWithDependencies(id, goalID, revision, mutationID, title, body string, refs []string, deps []Dependency) (Document, error) {
	if !strings.HasPrefix(mutationID, "suggestion-") || len(mutationID) != 35 {
		return Document{}, errors.New("note update requires a suggestion identity")
	}
	if _, err := hex.DecodeString(mutationID[11:]); err != nil {
		return Document{}, errors.New("invalid suggestion identity")
	}
	release, err := s.lock(false)
	if err != nil {
		return Document{}, err
	}
	defer release()
	d, err := s.load("note", id)
	if err != nil {
		return Document{}, err
	}
	if d.GoalID != goalID {
		return Document{}, errors.New("note update scope changed")
	}
	input, _ := json.Marshal([]any{id, goalID, revision, title, body, refs, deps})
	digest := sha256.Sum256(input)
	inputHash := hex.EncodeToString(digest[:])
	if d.LastUpdate != nil && d.LastUpdate.ID == mutationID {
		if d.LastUpdate.InputHash == inputHash && d.LastUpdate.ContentHash == noteContentRevision(d) {
			return d, nil
		}
		return Document{}, errors.New("accepted note changed; inspect it again before proposing an update")
	}
	if revision == "" || d.Revision() != revision {
		return Document{}, errors.New("this note changed; read its current saved revision before updating")
	}
	if len(deps) > 0 {
		if err := ValidateDependencies(deps); err != nil {
			return Document{}, err
		}
		d.Dependencies = deps
		d.Version = 2
		if issue := s.dependencyIssue(d); issue != "" {
			return Document{}, errors.New(issue)
		}
	}
	d.Title, d.Body, d.UpdatedAt = strings.TrimSpace(title), strings.TrimSpace(body), s.nextUpdate(d.UpdatedAt)
	for _, ref := range refs {
		if !slices.Contains(d.SourceRefs, ref) {
			d.SourceRefs = append(d.SourceRefs, ref)
		}
	}
	d.LastUpdate = &NoteUpdateReceipt{ID: mutationID, InputHash: inputHash, ContentHash: noteContentRevision(d)}
	if err := validate(d); err != nil {
		return Document{}, err
	}
	if err := s.write(d); err != nil {
		return Document{}, err
	}
	return d, nil
}

func noteContentRevision(d Document) string { d.LastUpdate = nil; return d.Revision() }

// The store lock and journal cover the Markdown body and metadata together.
// A reader can finish either interrupted write before exposing the revision.
type documentUpdateJournal struct {
	Before     Document `json:"before"`
	BeforeBody string   `json:"before_body"`
	After      Document `json:"after"`
	AfterBody  string   `json:"after_body"`
}

func (s Store) writeDocumentUpdate(before, after Document) error {
	journal := documentUpdateJournal{Before: before, BeforeBody: before.Body, After: after, AfterBody: after.Body}
	data, err := json.Marshal(journal)
	if err != nil {
		return err
	}
	dir := s.dir(after.Kind, after.ID)
	if err := writeAtomic(filepath.Join(dir, "update.json"), data); err != nil {
		return err
	}
	if err := syncNoteDirectory(dir); err != nil {
		return err
	}
	return s.recoverDocumentUpdate(after.Kind, after.ID)
}

func (s Store) recoverDocumentUpdate(kind, id string) error {
	dir := s.dir(kind, id)
	path := filepath.Join(dir, "update.json")
	data, err := readRegular(path, 12*maxNoteBytes+2*maxMetadataBytes)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	var j documentUpdateJournal
	if err := json.Unmarshal(data, &j); err != nil {
		return err
	}
	j.Before.Body, j.After.Body = j.BeforeBody, j.AfterBody
	if j.Before.ID != id || j.After.ID != id || j.Before.Kind != kind || j.After.Kind != kind || j.Before.GoalID != j.After.GoalID || validate(j.Before) != nil || validate(j.After) != nil {
		return errors.New("invalid pending document update")
	}
	if kind == "skill" {
		// Text edits may never activate a disabled skill or change a routine.
		if !j.Before.StandaloneSkill() || !j.After.StandaloneSkill() || j.Before.Enabled != j.After.Enabled {
			return errors.New("invalid pending skill edit")
		}
	}
	current, err := s.loadRaw(kind, id)
	if err != nil {
		return err
	}
	partial := j.Before
	partial.Body = j.After.Body
	reversePartial := j.After
	reversePartial.Body = j.Before.Body
	// A direct file edit during downtime is never overwritten by recovery.
	if current.Revision() != j.Before.Revision() && current.Revision() != partial.Revision() && current.Revision() != reversePartial.Revision() && current.Revision() != j.After.Revision() {
		return errors.New("document changed outside an interrupted update; preserve the files and resolve update.json before continuing")
	}
	if err := writeFiles(dir, j.After); err != nil {
		return err
	}
	if err := syncNoteDirectory(dir); err != nil {
		return err
	}
	if kind == "note" {
		if err := retrieval.InvalidateID(filepath.Dir(filepath.Dir(s.root)), id); err != nil {
			return err
		}
	}
	if err := os.Remove(path); err != nil {
		return err
	}
	return syncNoteDirectory(dir)
}

func syncNoteDirectory(path string) error {
	dir, err := os.Open(path)
	if err != nil {
		return err
	}
	defer dir.Close()
	return privatefs.SyncDir(dir)
}
