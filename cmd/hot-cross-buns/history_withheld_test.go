package main

import (
	"strings"
	"testing"
)

func TestHistoryWithheldContextCarriesNoHistoryAndSaysSo(t *testing.T) {
	got := historyWithheldContext()
	if len(got.Recent) != 0 || len(got.Memories) != 0 || got.Summary != "" || len(got.Notices) != 1 || !strings.Contains(got.Notices[0], "could not be checked") {
		t.Fatal("withheld context released history or gave no notice", got)
	}
}
