package main

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/gongahkia/bag-of-noids/internal/inbox"
	"github.com/gongahkia/bag-of-noids/internal/jobs"
	"github.com/gongahkia/bag-of-noids/internal/scheduleaccess"
	"github.com/gongahkia/bag-of-noids/internal/tools"
)

const fixtureWatchPage = "https://venue.example/registration"

type watchFixtureResolver struct{}

func (watchFixtureResolver) LookupIPAddr(context.Context, string) ([]net.IPAddr, error) {
	return []net.IPAddr{{IP: net.ParseIP("93.184.215.14")}}, nil
}

type watchFixtureHTTP func(*http.Request) (*http.Response, error)

func (f watchFixtureHTTP) Do(r *http.Request) (*http.Response, error) { return f(r) }

func watchFixtureOptions(t *testing.T, page *string, hits *int) tools.HTTPFetchOptions {
	return tools.HTTPFetchOptions{Resolver: watchFixtureResolver{}, Client: watchFixtureHTTP(func(r *http.Request) (*http.Response, error) {
		t.Helper()
		if r.Method != http.MethodGet || r.URL.String() != fixtureWatchPage || r.Header.Get("Authorization") != "" {
			t.Errorf("unexpected site request: %s %s", r.Method, r.URL)
		}
		*hits++
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/plain"}}, Body: io.NopCloser(strings.NewReader(*page))}, nil
	})}
}

func watchScheduleValue() map[string]any {
	return map[string]any{
		"action": "create", "title": "Registration watch", "cron": "* * * * *", "timezone": "UTC",
		"prompt":    "Use the current captured page to decide whether venue registration has opened. Follow the notification agreement.",
		"watch_url": fixtureWatchPage, "alert_when": "The current source explicitly says registration is OPEN. When it says CLOSED, stay quiet. Cite the current evidence ID when open.",
	}
}

func pollFixturePage(t *testing.T, store jobs.Store, definition jobs.Definition, at time.Time, state string, run func(context.Context, jobs.Definition, string, ...string) (jobResult, error), web tools.HTTPFetchOptions) jobs.Attempt {
	t.Helper()
	dueAt, due, err := jobs.Due(definition, at)
	if err != nil || !due {
		t.Fatalf("check due: %v %v", due, err)
	}
	claimed, intent, ok, err := store.ClaimBegin(definition.ID, dueAt)
	if err != nil || !ok {
		t.Fatalf("claim scheduled check: %v %v", ok, err)
	}
	result := executeJobAttempt(context.Background(), claimed, intent, state, false, run, web)
	if err := store.Record(result); err != nil {
		t.Fatal(err)
	}
	if _, err := recordJobInbox(state, claimed, result); err != nil {
		t.Fatal(err)
	}
	return result
}

func TestScheduledWebWatchExactReviewAndQuietIdenticalCapture(t *testing.T) {
	c := followupControllerForTest(t)
	policy, err := scheduleaccess.Open(c.stateDir)
	if err != nil {
		t.Fatal(err)
	}
	current, _ := policy.Get()
	if _, err := policy.Set(current.Revision, true); err != nil {
		t.Fatal(err)
	}
	value := watchScheduleValue()
	mutation, err := c.Prepare(context.Background(), scheduleToolChange(c, value))
	if err != nil || !mutation.Review || !strings.Contains(strings.Join(mutation.ScheduleReview.Lines, " "), fixtureWatchPage) {
		t.Fatalf("exact review missing: %v", err)
	}
	d := requireSchedule(t, c, value, "once")
	if d.WatchURL != fixtureWatchPage {
		t.Fatal("reviewed page was lost")
	}
	value["watch_url"] = "https://127.0.0.1/private"
	if _, err := c.Prepare(context.Background(), scheduleToolChange(c, value)); err == nil {
		t.Fatal("approved a private address")
	}
	store, err := jobs.Open(c.stateDir)
	if err != nil {
		t.Fatal(err)
	}
	page := "Registration CLOSED"
	calls, hits := 0, 0
	web := watchFixtureOptions(t, &page, &hits)
	run := func(_ context.Context, definition jobs.Definition, _ string, _ ...string) (jobResult, error) {
		calls++
		request := jobWorkRequest(definition)
		if request.ScheduledWebPage == nil || request.ScheduledWebPage.Body != page || len(request.WebOrigins) != 0 || request.ForegroundApp {
			return jobResult{}, fmt.Errorf("frozen evidence or approval boundary lost")
		}
		alert := page == "Registration OPEN"
		return jobResult{Status: "completed", Summary: page, WatchAttention: alert}, nil
	}
	now := time.Now().UTC().Truncate(time.Minute).Add(time.Minute)
	for i, want := range []string{"completed", "unchanged", "completed", "unchanged"} {
		if i == 2 {
			page = "Registration OPEN"
		}
		d, err = store.Load(d.ID)
		if err != nil {
			t.Fatal(err)
		}
		result := pollFixturePage(t, store, d, now.Add(time.Duration(i)*time.Minute), c.stateDir, run, web)
		if result.Status != want {
			t.Fatalf("poll %d: got %s (%s), want %s", i, result.Status, result.Error, want)
		}
	}
	box, _ := inbox.Open(c.stateDir)
	entries, err := box.List(false, 10)
	if err != nil || len(entries) != 1 || entries[0].Summary != page || hits != 4 || calls != 2 {
		t.Fatalf("inbox=%+v hits=%d model runs=%d err=%v", entries, hits, calls, err)
	}
}
