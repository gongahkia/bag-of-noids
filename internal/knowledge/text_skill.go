package knowledge

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"strings"
	"unicode"
)

// Standalone skills can be edited as plain instructions. A routine or
// derived procedure must keep its own activation and source reviews.
func (d Document) StandaloneSkill() bool {
	return d.Kind == "skill" && d.Routine == nil && d.Policy == nil && len(d.Dependencies) == 0 && d.SourceIssue == ""
}

// ReviewTextSkill checks the exact version on disk under the same lock as
// enable, disable and ordinary skill edits. A display name is never a path.
func (s Store) ReviewTextSkill(action, id, revision, name, body string) (Document, error) {
	release, err := s.lock(false)
	if err != nil {
		return Document{}, err
	}
	defer release()
	var d Document
	switch action {
	case "create":
		if id != "" || revision != "" {
			return d, errors.New("a new skill cannot replace an existing one")
		}
		var random [12]byte
		if _, err := rand.Read(random[:]); err != nil {
			return d, err
		}
		now := s.clock()
		d = Document{Version: Version, ID: "skill-" + hex.EncodeToString(random[:]), Kind: "skill", CreatedAt: now, UpdatedAt: now, Enabled: true}
	case "edit", "forget":
		d, err = s.load("skill", id)
		if err != nil || !d.StandaloneSkill() || d.Revision() != revision {
			return Document{}, errors.New("the skill changed or needs another review. Reopen it in Memory")
		}
		if action == "forget" {
			return Document{}, s.remove("skill", id)
		}
		d.UpdatedAt = s.nextUpdate(d.UpdatedAt)
	default:
		return d, errors.New("unknown text skill change")
	}

	name = strings.TrimSpace(name)
	if err := ValidateTextSkill(name, body); err != nil {
		return Document{}, err
	}
	if d.Title == d.Description {
		d.Description = name
	}
	d.Title, d.Body = name, strings.TrimSpace(body)
	if err := validate(d); err != nil {
		return Document{}, err
	}
	all, err := s.list("skill")
	if err != nil {
		return Document{}, err
	}
	for _, other := range all {
		if other.ID != d.ID && (strings.EqualFold(other.Title, name) || strings.EqualFold(other.ID, name)) {
			return Document{}, errors.New("a skill with this name already exists. Choose a different name or edit the saved skill")
		}
	}
	if action == "create" {
		if len(all) >= maxEntries {
			return Document{}, errors.New("the skill library is full")
		}
		return d, s.create(d)
	}
	return d, s.write(d)
}

func ValidateTextSkill(name, body string) error {
	if name == "" || len(name) > 256 || strings.IndexFunc(name, func(r rune) bool {
		return unicode.IsControl(r) || r == '\u2028' || r == '\u2029' || unicode.Is(unicode.Bidi_Control, r)
	}) >= 0 {
		return errors.New("enter a single readable skill name up to 256 bytes")
	}
	if strings.TrimSpace(body) == "" || len(body) > maxSkillBytes {
		return errors.New("enter skill instructions up to 32 KiB")
	}
	return nil
}
