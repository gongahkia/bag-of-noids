package workhome

import (
	"context"
	"testing"
	"time"

	"github.com/gongahkia/hot-cross-buns/internal/clashes"
	"github.com/gongahkia/hot-cross-buns/internal/steering"
)

func TestOverviewShowsRaisedClashesAndAppliesPreferences(t *testing.T) {
	root := t.TempDir()
	now := time.Now().UTC().Truncate(time.Second)
	store, _ := clashes.Open(root)
	if _, err := store.Add("Design review overlaps Lantern sync", "Both at 14:00.", now.Add(3*time.Hour), now); err != nil {
		t.Fatal(err)
	}
	view, err := ReadOverview(context.Background(), root, true, now)
	if err != nil {
		t.Fatal(err)
	}
	clash := findItem(view, "clash")
	if clash == nil || clash.Steered != "" || clash.Title != "Calendar clash: Design review overlaps Lantern sync" {
		t.Fatalf("raised clash should wait in What needs me: %+v", view.Sections[1].Items)
	}
	prefs, _ := steering.Open(root)
	if _, err := prefs.Add("less about calendar clashes", now); err != nil {
		t.Fatal(err)
	}
	view, err = ReadOverview(context.Background(), root, true, now)
	if err != nil {
		t.Fatal(err)
	}
	if clash = findItem(view, "clash"); clash == nil || clash.Steered != "muted" {
		t.Fatalf("\"less about calendar clashes\" should mute it: %+v", clash)
	}
	if later, _ := ReadOverview(context.Background(), root, true, now.Add(4*time.Hour)); findItem(later, "clash") != nil {
		t.Fatal("a clash leaves once the meeting has started")
	}
}

func findItem(view Overview, kind string) *OverviewItem {
	for i := range view.Sections {
		for j := range view.Sections[i].Items {
			if view.Sections[i].Items[j].Kind == kind {
				return &view.Sections[i].Items[j]
			}
		}
	}
	return nil
}
