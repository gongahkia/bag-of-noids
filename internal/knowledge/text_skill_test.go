package knowledge

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReviewedTextSkillOwnsOnePersistentRevision(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	create := func(name, body string) (Document, error) {
		return s.ReviewTextSkill("create", "", "", name, body)
	}
	for _, bad := range []string{"", "  ", "line\nbreak", "left\u202eright", strings.Repeat("a", 257)} {
		if _, err := create(bad, "Draft a reply"); err == nil {
			t.Fatal("accepted invalid name")
		}
	}
	for _, bad := range []string{"", " \n", strings.Repeat("a", maxSkillBytes+1)} {
		if _, err := create("Replies", bad); err == nil {
			t.Fatal("accepted invalid instructions")
		}
	}
	d, err := create("  Sort / receipts 🍞 ", "Review duplicates first.")
	if err != nil || d.Title != "Sort / receipts 🍞" || d.Title != d.Description || !d.Enabled || !d.StandaloneSkill() || strings.Contains(d.ID, "/") {
		t.Fatal(d, err)
	}
	if _, err := create("SORT / receipts 🍞", "Replacement"); err == nil {
		t.Fatal("created a duplicate under a different case")
	}
	if _, err := s.ReviewTextSkill("create", d.ID, d.Revision(), d.Title, "Replacement"); err == nil {
		t.Fatal("create replaced an existing skill")
	}
	results := make(chan error, 2)
	for _, text := range []string{"Ask for a month.", "Ask for a year."} {
		go func() {
			_, err := s.ReviewTextSkill("edit", d.ID, d.Revision(), "Receipt review", text)
			results <- err
		}()
	}
	if first, second := <-results, <-results; (first == nil) == (second == nil) {
		t.Fatal("expected exactly one successful edit", first, second)
	}
	s, err = Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	edited, err := s.LoadSkill(d.ID)
	if err != nil || edited.Title != "Receipt review" || edited.Description != edited.Title || !strings.HasPrefix(edited.Body, "Ask for") || edited.Revision() == d.Revision() {
		t.Fatal(edited, err)
	}
	if _, err := s.ReviewTextSkill("forget", d.ID, d.Revision(), "", ""); err == nil {
		t.Fatal("stale deletion")
	}
	path, err := s.SkillPath(d.ID)
	if err != nil || filepath.Base(path) != "SKILL.md" {
		t.Fatal(path, err)
	}
	if err := os.WriteFile(path, []byte("A later direct edit."), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ReviewTextSkill("edit", d.ID, edited.Revision(), "Old review", "Old text"); err == nil {
		t.Fatal("lost external edit")
	}
	latest, err := s.LoadSkill(d.ID)
	if err != nil || latest.Body != "A later direct edit." {
		t.Fatal(latest, err)
	}
	if _, err := s.ReviewTextSkill("forget", latest.ID, latest.Revision(), "", ""); err != nil {
		t.Fatal(err)
	}
	newer, err := create(latest.Title, latest.Body)
	if err != nil || newer.ID == d.ID {
		t.Fatal(newer, err)
	}
	if _, err := s.ReviewTextSkill("forget", latest.ID, latest.Revision(), "", ""); err == nil {
		t.Fatal("old deletion applied to a replacement")
	}
}

func TestSkillEditRecoversBodyAndMetadataWithoutChangingAvailability(t *testing.T) {
	for _, phase := range []string{"body-written", "external-edit", "activation"} {
		t.Run(phase, func(t *testing.T) {
			state := t.TempDir()
			s, _ := Open(state)
			d, err := s.AddSkill("report", "Reports", "Old instructions")
			if err != nil {
				t.Fatal(err)
			}
			before, err := s.SetSkillEnabledReviewed(d.ID, d.Revision(), false)
			if err != nil {
				t.Fatal(err)
			}
			after := before
			after.Title, after.Body, after.UpdatedAt = "New title", "New instructions", s.nextUpdate(before.UpdatedAt)
			after.Enabled = phase == "activation"
			data, err := json.Marshal(documentUpdateJournal{Before: before, BeforeBody: before.Body, After: after, AfterBody: after.Body})
			if err != nil {
				t.Fatal(err)
			}
			dir := s.dir("skill", d.ID)
			if err := os.WriteFile(filepath.Join(dir, "update.json"), data, 0600); err != nil {
				t.Fatal(err)
			}
			body := after.Body
			if phase == "external-edit" {
				body = "Edited by owner"
			}
			path := filepath.Join(dir, "SKILL.md")
			if err := os.WriteFile(path, []byte(body), 0600); err != nil {
				t.Fatal(err)
			}
			restarted, _ := Open(state)
			got, err := restarted.LoadSkill(d.ID)
			if phase == "body-written" {
				if err != nil || got.Revision() != after.Revision() || got.Enabled {
					t.Fatal(got, err)
				}
				return
			}
			if err == nil {
				t.Fatal("unsafe recovery")
			}
			if saved, err := os.ReadFile(path); err != nil || string(saved) != body {
				t.Fatal("lost owner edit")
			}
		})
	}
}
