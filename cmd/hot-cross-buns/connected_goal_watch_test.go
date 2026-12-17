package main

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gongahkia/hot-cross-buns/internal/goal"
	"github.com/gongahkia/hot-cross-buns/internal/jobs"
)

func TestRetiredCalendarWatchFailsBeforeAnyNetworkAccess(t *testing.T) {
	definition := jobs.Definition{WatchSources: []jobs.WatchSource{{ConnectorID: "old-google", Operation: "calendar_events", Days: 14}}}
	// No profile, credentials, or local workspace: retirement must be checked first.
	_, err := connectedGoalWatchHash(context.Background(), definition, t.TempDir(), time.Now())
	if err == nil || !strings.Contains(err.Error(), "Calendar change-only watches are unavailable") {
		t.Fatalf("retired Calendar watch = %v", err)
	}
}

func TestConnectedJSONGoalWatchSkipsUnchangedPollAfterRestart(t *testing.T) {
	t.Setenv("HOT_CROSS_BUNS_CONFIG_DIR", t.TempDir())
	state := t.TempDir()
	t.Setenv("HOT_CROSS_BUNS_STATE_DIR", state)
	value := "available"
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write([]byte(`{"venue":"` + value + `"}`))
	}))
	defer server.Close()
	if err := connectorCommandWithIO([]string{"add", "planning", "--url", server.URL}, strings.NewReader(""), &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	goals, err := goal.Open(state)
	if err != nil {
		t.Fatal(err)
	}
	record, err := goals.Add("Plan offsite", "Decide on a venue", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := goalCommand([]string{"watch", record.ID, "--connector", "planning"}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	store, err := jobs.Open(state)
	if err != nil {
		t.Fatal(err)
	}
	definitions, err := store.List()
	if err != nil || len(definitions) != 1 || definitions[0].Schedule != "*/5 * * * *" || len(definitions[0].WatchSources) != 1 {
		t.Fatalf("connected watch = %#v, %v", definitions, err)
	}
	now := time.Now().UTC().Truncate(5 * time.Minute).Add(5 * time.Minute)
	calls := 0
	execute := func(_ context.Context, current jobs.Definition, _ string, _ ...string) (jobResult, error) {
		calls++
		request := jobWorkRequest(current)
		if calls == 1 && !strings.Contains(request.System, `"kind":"added"`) || calls == 2 && !strings.Contains(request.System, `"kind":"updated"`) {
			t.Errorf("model was not told which watched item changed: %s", request.System)
		}
		return jobResult{Status: "completed", Summary: "Checked venue", ResultSHA256: "result", WatchAttention: false}, nil
	}
	runDueJobsContextWith(context.Background(), store, state, false, now, execute)
	if calls != 1 {
		t.Fatalf("first poll called model %d times", calls)
	}
	store, err = jobs.Open(state) // supervisor restart
	if err != nil {
		t.Fatal(err)
	}
	runDueJobsContextWith(context.Background(), store, state, false, now.Add(5*time.Minute), execute)
	if calls != 1 {
		t.Fatalf("unchanged remote source called model %d times", calls)
	}
	value = "cancelled"
	runDueJobsContextWith(context.Background(), store, state, false, now.Add(10*time.Minute), execute)
	if calls != 2 {
		t.Fatalf("changed remote source called model %d times", calls)
	}
	history, err := store.History(definitions[0].ID, 0)
	if err != nil || len(history) != 3 || history[0].Status != "completed" || history[1].Status != "unchanged" || history[1].InputSHA256 == "" {
		t.Fatalf("durable connected watch history = %#v, %v", history, err)
	}
	if len(history[0].WatchChanges) != 1 || history[0].WatchChanges[0].Source != "planning/fetch" || history[0].WatchChanges[0].Kind != "updated" {
		t.Fatalf("item-level change was not retained: %#v", history[0].WatchChanges)
	}
}

func TestRetiredGmailWatchFailsBeforeAnyNetworkAccess(t *testing.T) {
	definition := jobs.Definition{WatchSources: []jobs.WatchSource{{ConnectorID: "old-google", Operation: "gmail_list", Query: "is:unread"}}}
	_, err := connectedGoalWatchHash(context.Background(), definition, t.TempDir(), time.Now())
	if err == nil || !strings.Contains(err.Error(), "new-mail trigger") {
		t.Fatalf("retired Gmail watch = %v", err)
	}
}
