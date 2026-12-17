package workhome

import (
	"context"
	"strings"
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

func TestOverviewInboxItemsKeepALongerMarkdownBodyForTheCard(t *testing.T) {
	root := t.TempDir()
	store, err := inbox.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	long := strings.Repeat("NVIDIA closed **up 3%** after earnings. ", 8)
	for _, entry := range []inbox.Entry{
		{Kind: "job", Title: "Check NVIDIA stock next week", Summary: long, NextStep: "- Review the guidance\n- Decide on the position", Status: "completed", CreatedAt: now.Add(-time.Minute)},
		{Kind: "job", Title: "Coffee beans restock", Summary: "Back in stock", NextStep: "Order two bags", Status: "completed", CreatedAt: now.Add(-2 * time.Minute)},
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
	items := map[string]OverviewItem{}
	for _, item := range findSection(t, view, "needs").Items {
		items[item.Title] = item
	}
	nvidia := items["Check NVIDIA stock next week"]
	if strings.Contains(nvidia.Detail, "\n") || len([]rune(nvidia.Detail)) > 241 {
		t.Errorf("detail must stay one short line for terminal views: %q", nvidia.Detail)
	}
	if want := strings.TrimSpace(long) + "\n\n**Next:**\n- Review the guidance\n- Decide on the position"; nvidia.Body != want {
		t.Errorf("body %q, want %q", nvidia.Body, want)
	}
	if body := items["Coffee beans restock"].Body; body != "Back in stock\n\n**Next:** Order two bags" {
		t.Errorf("one-line next step body %q", body)
	}
	if body := items["Weekly inbox review"].Body; body != "" {
		t.Errorf("a short one-line summary needs no body, got %q", body)
	}
}

func TestLongformKeepsMarkdownLinesAndCapsLength(t *testing.T) {
	if got := longform("a\x07b  \n\n\n\n- one\t\n- two\n\n"); got != "ab\n\n- one\n- two" {
		t.Errorf("longform %q", got)
	}
	if got := []rune(longform(strings.Repeat("x", BodyLimit+50))); len(got) != BodyLimit+1 || got[BodyLimit] != '…' {
		t.Errorf("longform cap gave %d runes", len(got))
	}
}
