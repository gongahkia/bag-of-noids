package memory

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode"
)

// ExpiredGrace is how long an expired memory stays in place before upkeep
// archives it. Expired memories are already excluded from recall.
const ExpiredGrace = 30 * 24 * time.Hour

// UpkeepReport lists what one upkeep pass moved to the archive.
type UpkeepReport struct {
	Duplicates []string `json:"duplicates,omitempty"`
	Expired    []string `json:"expired,omitempty"`
	Archive    string   `json:"archive,omitempty"`
}

func (r UpkeepReport) Count() int { return len(r.Duplicates) + len(r.Expired) }

// Upkeep compacts saved memory without losing anything:
//   - exact duplicates (same kind, scope, subject and text, ignoring case,
//     spacing and trailing punctuation) keep the most recently confirmed or
//     updated copy;
//   - memories expired for longer than ExpiredGrace leave the store.
//
// Removed records are moved, byte for byte, into an archive folder beside the
// store, and RestoreArchived puts one back. Unlike Forget, upkeep records no
// withdrawal and blocks no subject: a duplicate's topic stays remembered.
func (s Store) Upkeep() (UpkeepReport, error) {
	release, err := s.lock()
	if err != nil {
		return UpkeepReport{}, err
	}
	defer release()
	records, err := s.list("", true, s.loadUnlocked, true)
	if err != nil && ReadWarning(err) == "" {
		return UpkeepReport{}, err
	}
	now := s.clock()
	var report UpkeepReport
	groups := map[string][]Record{}
	for _, record := range records {
		if !record.ExpiresAt.IsZero() && !record.ExpiresAt.Add(ExpiredGrace).After(now) {
			report.Expired = append(report.Expired, record.ID)
			continue
		}
		key := record.Kind + "\x00" + record.GoalID + "\x00" + CanonicalSubject(record.Subject) + "\x00" + normalizedText(record.Text)
		groups[key] = append(groups[key], record)
	}
	for _, group := range groups {
		if len(group) < 2 {
			continue
		}
		sort.Slice(group, func(i, j int) bool {
			a, b := latest(group[i]), latest(group[j])
			if a.Equal(b) {
				return group[i].ID < group[j].ID
			}
			return a.After(b)
		})
		for _, duplicate := range group[1:] {
			report.Duplicates = append(report.Duplicates, duplicate.ID)
		}
	}
	if report.Count() == 0 {
		return report, nil
	}
	report.Archive = s.archiveDirectory()
	if err := os.MkdirAll(report.Archive, 0o700); err != nil {
		return UpkeepReport{}, err
	}
	sort.Strings(report.Duplicates)
	sort.Strings(report.Expired)
	byID := map[string]Record{}
	for _, record := range records {
		byID[record.ID] = record
	}
	for _, id := range append(append([]string(nil), report.Duplicates...), report.Expired...) {
		if err := os.Rename(s.path(id), filepath.Join(report.Archive, id+".json")); err != nil {
			return report, err
		}
		s.notifyHistoryCache(id, byID[id].GoalID, nil)
		if err := s.dropRecall(id); err != nil {
			return report, err
		}
	}
	return report, nil
}

// RestoreArchived moves one archived memory back into the store.
func (s Store) RestoreArchived(id string) error {
	if !validID(id) {
		return errors.New("invalid memory ID")
	}
	release, err := s.lock()
	if err != nil {
		return err
	}
	defer release()
	source := filepath.Join(s.archiveDirectory(), id+".json")
	data, err := os.ReadFile(source)
	if err != nil {
		return err
	}
	var record Record
	if json.Unmarshal(data, &record) != nil || record.ID != id || validate(record) != nil {
		return errors.New("the archived memory is unreadable")
	}
	if _, err := os.Lstat(s.path(id)); err == nil {
		return errors.New("this memory is already in the store")
	}
	return os.Rename(source, s.path(id))
}

// ArchivedMemories lists memories upkeep moved aside, newest first.
func (s Store) ArchivedMemories() ([]Record, error) {
	entries, err := os.ReadDir(s.archiveDirectory())
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var records []Record
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(s.archiveDirectory(), entry.Name()))
		if err != nil {
			continue
		}
		var record Record
		if json.Unmarshal(data, &record) == nil && validID(record.ID) {
			records = append(records, record)
		}
	}
	sort.Slice(records, func(i, j int) bool { return records[i].UpdatedAt.After(records[j].UpdatedAt) })
	return records, nil
}

func (s Store) archiveDirectory() string {
	return filepath.Join(filepath.Dir(s.root), "memory-upkeep-archive")
}

func latest(r Record) time.Time {
	if r.LastConfirmedAt.After(r.UpdatedAt) {
		return r.LastConfirmedAt
	}
	return r.UpdatedAt
}

func normalizedText(text string) string {
	text = strings.ToLower(strings.Join(strings.Fields(text), " "))
	return strings.TrimRightFunc(text, func(r rune) bool { return unicode.IsPunct(r) || unicode.IsSpace(r) })
}
