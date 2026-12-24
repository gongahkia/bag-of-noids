package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/gongahkia/bag-of-noids/internal/lifecycle"
	"github.com/gongahkia/bag-of-noids/internal/names"
	"github.com/gongahkia/bag-of-noids/internal/workapp"
)

func TestDataKeepsShorterTimesOnlyAfterReview(t *testing.T) {
	root := t.TempDir()
	old := filepath.Join(root, names.Data(root), "memory", "old.json")
	if err := os.MkdirAll(filepath.Dir(old), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(old, []byte(`{"id":"old","updated_at":"2020-01-01T00:00:00Z"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	store, err := lifecycle.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	saved := func() int {
		view, err := store.Inventory(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		return view.Policy.KnowledgeDays
	}
	press := func(screen workapp.ControlScreen, label string) workapp.ControlScreen {
		for _, a := range screen.Actions {
			if a.Label == label {
				next, err := dataControl(context.Background(), root, a.Action, a.Args)
				if err != nil {
					t.Fatal(label, err)
				}
				return next
			}
		}
		t.Fatal("no action ", label, screen.Actions)
		return screen
	}
	screen, err := dataControl(context.Background(), root, "status", nil)
	if err != nil {
		t.Fatal(err)
	}
	review := press(screen, "Memories: 30 days")
	if saved() != 0 || review.Panel.Kind != "keep-review" {
		t.Fatal("a shorter time was saved without a review", saved(), review.Panel)
	}
	screen = press(review, "Delete after 30 days")
	if saved() != 30 {
		t.Fatal("the reviewed time was not saved", saved())
	}
	press(screen, "Memories: 1 year") // longer: nothing to review
	if saved() != 365 {
		t.Fatal("a longer time was not saved", saved())
	}
}
