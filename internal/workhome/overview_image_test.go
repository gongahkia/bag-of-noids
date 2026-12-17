package workhome

import (
	"context"
	"testing"
	"time"

	"github.com/gongahkia/hot-cross-buns/internal/inbox"
)

func TestOverviewItemsCarryAPictureWhenOneFits(t *testing.T) {
	root := t.TempDir()
	store, err := inbox.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	for _, entry := range []inbox.Entry{
		{Kind: "job", Title: "Check NVIDIA stock next week", Summary: "Up **3%**", Status: "completed", CreatedAt: now.Add(-time.Minute)},
		{Kind: "job", Title: "Coffee beans restock", Summary: "Back in stock", Status: "completed", Image: "https://example.com/beans.png", CreatedAt: now.Add(-2 * time.Minute)},
		{Kind: "job", Title: "Weekly inbox review", Summary: "Nothing new", Status: "completed", CreatedAt: now.Add(-3 * time.Minute)},
	} {
		if _, err := store.Add(entry); err != nil {
			t.Fatal(err)
		}
	}
	view, err := ReadOverview(context.Background(), root, true, now)
	if err != nil {
		t.Fatal(err)
	}
	images := map[string]string{}
	for _, item := range findSection(t, view, "needs").Items {
		images[item.Title] = item.Image
	}
	want := map[string]string{"Check NVIDIA stock next week": "brand:nvidia", "Coffee beans restock": "https://example.com/beans.png", "Weekly inbox review": ""}
	for title, image := range want {
		if got, ok := images[title]; !ok || got != image {
			t.Errorf("%s: image %q, want %q (items %v)", title, got, image, images)
		}
	}
}
