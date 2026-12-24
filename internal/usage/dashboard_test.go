package usage

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDashboardAggregatesRetainedUTCWindowAndProviderModels(t *testing.T) {
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 11, 24, 1, 0, 0, 0, time.FixedZone("east", 14*60*60))
	utc := now.UTC()
	for _, charge := range []struct {
		offset   int
		provider string
		tokens   int64
		reported bool
	}{
		{0, "openai/gpt-5-mini", 20, true}, {0, "openai/gpt-5-mini", 30, false}, {0, "anthropic/claude", 10, true}, {-6, "openai/gpt-5-mini", 40, true}, {-7, "excluded/model", 100, true},
	} {
		reservation, err := store.Reserve(utc.AddDate(0, 0, charge.offset), "chat", charge.provider, 100)
		if err != nil {
			t.Fatal(err)
		}
		if err := reservation.Finish(charge.tokens, charge.reported, false, nil); err != nil {
			t.Fatal(err)
		}
	}
	result, err := store.Dashboard(now)
	if err != nil {
		t.Fatal(err)
	}
	if result.Day != "2026-11-23" || result.Requests != 3 || len(result.History) != 7 || result.History[0].Requests != 1 || result.History[6].Requests != 3 || result.History[1].Requests != 0 {
		t.Fatalf("incorrect UTC history: %+v", result)
	}
	if len(result.Providers) != 2 || result.Providers[0].Name != "openai/gpt-5-mini" || result.Providers[0].Requests != 2 || result.Providers[0].EstimatedRequests != 1 {
		t.Fatalf("incorrect provider aggregates: %+v", result.Providers)
	}
	var tokens int64
	for _, value := range result.Providers {
		tokens += value.Tokens
	}
	if tokens != result.Tokens || result.History[6].Tokens != result.Tokens {
		t.Fatal("charts and totals disagree")
	}
	empty, err := store.Dashboard(now.AddDate(0, 0, 8))
	if err != nil || len(empty.History) != 7 || empty.Requests != 0 || len(empty.Providers) != 0 {
		t.Fatalf("empty period: %+v %v", empty, err)
	}
}

func TestDaysAreOnTheLocalClock(t *testing.T) {
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	zone := time.FixedZone("ahead", 8*3600)
	now := time.Date(2026, 11, 23, 10, 0, 0, 0, zone)
	early := time.Date(2026, 11, 23, 1, 30, 0, 0, zone) // still the 22nd in UTC
	ledger, err := json.Marshal(Day{Date: "2026-11-22", Charges: map[string]Charge{"a": {Category: "chat", Provider: "openai/gpt", StartedAt: early.UTC(), Tokens: 50, Failed: true}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(store.root, "days"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(store.root, "days", "2026-11-22.json"), ledger, 0o600); err != nil {
		t.Fatal(err)
	}
	days, err := store.Days(now, 7)
	if err != nil {
		t.Fatal(err)
	}
	if len(days) != 1 || days[0].Day != "2026-11-23" || days[0].HourRequests[1] != 1 || days[0].HourTokens[1] != 50 || days[0].Failed != 1 || days[0].Categories["chat"] != 1 {
		t.Fatalf("%+v", days)
	}
}
