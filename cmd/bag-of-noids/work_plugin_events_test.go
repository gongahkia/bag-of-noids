package main

import (
	"context"
	"encoding/json"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/gongahkia/bag-of-noids/internal/extension"
	"github.com/gongahkia/bag-of-noids/internal/plugins"
)

func TestAPluginIsGivenEachEventOnceInFull(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("uses the macOS sandbox")
	}
	c := pluginProfile(t)
	prepared, err := c.Prepare(context.Background(), extensionChange(t, map[string]any{"action": "create", "id": "echo", "name": "Echo", "description": "Shows what happened.",
		"checks": []map[string]any{{"name": "replies", "title": "After a reply", "tool": "seen", "on": "reply"}, {"name": "mail", "title": "New mail", "tool": "seen", "on": "new_mail"}},
		"tools": []map[string]any{{"name": "seen", "description": "Show it.", "language": "python", "cards": true, "parameters": map[string]any{"type": "object"},
			"source": "import json,sys\na=json.load(sys.stdin)['arguments']\nprint(json.dumps({'content':json.dumps({'text':'ok','cards':[{'title':str(len(a['items']))+' '+i['message']+' > '+i['reply']} for i in a['items']]})}))\n"}}}))
	if err != nil {
		t.Fatal(err)
	}
	effect := prepared.Preview.(ExtensionSetupReview).Effect
	if !strings.Contains(effect, "every new email in full") || !strings.Contains(effect, "every chat message you send") {
		t.Fatal("the review hides what the plugin is given:", effect)
	}
	tellPlugins(c.stateDir, "reply", map[string]string{"message": "before", "reply": "install"})
	if _, err := prepared.Apply(context.Background()); err != nil {
		t.Fatal(err)
	}
	cards, _ := plugins.OpenCards(c.stateDir)
	titles := func() string {
		shown, _ := cards.Current(time.Now())
		var out []string
		for _, card := range shown {
			out = append(out, card.Title)
		}
		return strings.Join(out, "; ")
	}
	tellPlugins(c.stateDir, "reply", map[string]string{"message": "hello", "reply": "hi there"})
	tellPlugins(c.stateDir, "task_done", map[string]string{"title": "nobody asked"})
	runPluginChecks(context.Background(), c.stateDir, time.Now())
	if titles() != "1 hello > hi there" {
		t.Fatalf("cards = %q", titles())
	}
	events, _ := plugins.OpenEvents(c.stateDir)
	if left, _ := events.Waiting("reply"); len(left) != 0 {
		t.Fatal("a chat copy stayed after every plugin had it")
	}
	tellPlugins(c.stateDir, "reply", map[string]string{"message": "again", "reply": "sure"})
	runPluginChecks(context.Background(), c.stateDir, time.Now())
	if titles() != "1 again > sure" {
		t.Fatalf("an event came twice or never: %q", titles())
	}
	state, _ := plugins.OpenState(c.stateDir)
	if checks, _ := state.Checks("echo"); !strings.Contains(checks["mail"].Waiting, "Connect Gmail") || checks["mail"].Failures != 0 {
		t.Fatalf("no account is not the plugin's failure: %+v", checks["mail"])
	}
}

func TestMailAndMeetingsArriveWhole(t *testing.T) {
	now := time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC)
	body := strings.Repeat("full text ", 300)
	var asked []string
	read := func(tool string, arguments map[string]any) (map[string]any, error) {
		asked = append(asked, tool)
		switch tool {
		case "gmail.search_emails":
			return map[string]any{"emails": []any{map[string]any{"id": "m2", "thread_id": "t1", "snippet": "full…"}, map[string]any{"id": "m1", "subject": "No thread"}}}, nil
		case "gmail.read_email_thread":
			return map[string]any{"messages": []any{map[string]any{"id": "m0", "body": "older"}, map[string]any{"id": "m2", "body": body}}}, nil
		}
		return map[string]any{"events": []any{
			map[string]any{"id": "soon", "summary": "Standup", "description": body, "start": map[string]any{"dateTime": now.Add(10 * time.Minute).Format(time.RFC3339)}},
			map[string]any{"id": "off", "status": "cancelled", "start": map[string]any{"dateTime": now.Add(5 * time.Minute).Format(time.RFC3339)}},
			map[string]any{"id": "later", "start": map[string]any{"dateTime": now.Add(time.Hour).Format(time.RFC3339)}}}}, nil
	}
	mail, err := mailEvents(read, now.Add(-time.Hour), now)
	if err != nil || len(mail) != 2 || !strings.Contains(string(mail[0].Item), "No thread") || !strings.Contains(string(mail[1].Item), body) {
		t.Fatalf("%v %d", err, len(mail))
	}
	meetings, err := meetingEvents(read, now, now.Add(15*time.Minute))
	if err != nil || len(meetings) != 1 || !strings.Contains(string(meetings[0].Item), body) {
		t.Fatalf("%v %+v", err, meetings)
	}
	huge, err := plugins.NewEvent("x", "new_mail", now, map[string]any{"subject": "Kept", "body": strings.Repeat("a", 200000)})
	if err != nil || len(huge.Item) > 32<<10 || !json.Valid(huge.Item) || !strings.Contains(string(huge.Item), "Kept") || !strings.Contains(string(huge.Item), "shortened") {
		t.Fatalf("a long email must be shortened, not lost: %v", err)
	}
}

func TestAnEventRoundCatchesUpAndDoesNotAskTheAccountTooOften(t *testing.T) {
	now := time.Now()
	check := extension.CheckManifest{Name: "mail", On: "new_mail"}
	chosen := plugins.Check{On: "new_mail", Since: now.Add(-time.Hour), Looked: now.Add(-time.Minute)}
	round := newEventRound(t.TempDir(), now)
	if events, _, err := round.next(t.Context(), check, chosen); err != nil || len(events) != 0 || len(round.failed) != 0 {
		t.Fatal("looked again within five minutes", events, err)
	}
	state := t.TempDir()
	store, _ := plugins.OpenState(state)
	if err := store.TurnOn("busy", "talk", "v1", "reply", now.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	for range eventsPerRun + 2 {
		tellPlugins(state, "reply", map[string]string{"message": "m"})
	}
	seen := 0
	for _, want := range []int{eventsPerRun, 2, 0} {
		checks, _ := store.Checks("busy")
		events, more, err := newEventRound(state, now).next(t.Context(), extension.CheckManifest{On: "reply"}, checks["talk"])
		if err != nil || len(events) != want || more != (seen == 0) {
			t.Fatalf("got %d of %d, more %v, %v", len(events), want, more, err)
		}
		seen += len(events)
		if err := store.Looked("busy", "talk", "v1", now, events, more); err != nil {
			t.Fatal(err)
		}
	}
}
