package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/gongahkia/hot-cross-buns/internal/connector"
	"github.com/gongahkia/hot-cross-buns/internal/jobs"
)

// subscriptionResult wraps data the way the Codex bridge returns a tool
// result: structured content when given, else JSON text.
func subscriptionResult(structured string, asText bool) json.RawMessage {
	if asText {
		text, _ := json.Marshal(structured)
		return json.RawMessage(`{"content":[{"type":"text","text":` + string(text) + `}]}`)
	}
	return json.RawMessage(`{"content":[{"type":"text","text":"ok"}],"structured":` + structured + `}`)
}

func TestSubscriptionMailWatchReadsIDsAndPages(t *testing.T) {
	created := time.Now().Add(-time.Hour)
	trigger := &jobs.AccountTrigger{Kind: "new_mail", Connection: "gmail", Tool: "gmail.search_email_ids"}
	for _, asText := range []bool{false, true} {
		var calls []map[string]any
		read := func(args map[string]any) (json.RawMessage, error) {
			calls = append(calls, args)
			if args["next_page_token"] == "p2" {
				return subscriptionResult(`{"message_ids":["m3"]}`, asText), nil
			}
			return subscriptionResult(`{"message_ids":["m1",{"id":"m2","subject":"Lantern"}],"next_page_token":"p2"}`, asText), nil
		}
		first, err := observeAccountTrigger(trigger, created, time.Now(), nil, read)
		if err != nil || len(first.ids) != 3 || !strings.Contains(first.payload, `"ids":["m1","m2","m3"]`) {
			t.Fatalf("asText=%v: %+v, %v", asText, first, err)
		}
		if query, _ := calls[0]["query"].(string); !strings.HasPrefix(query, "in:inbox after:") || calls[0]["max_results"] != 100 || calls[0]["limit"] != nil {
			t.Fatalf("subscription search used the wrong arguments: %v", calls[0])
		}
		again, err := observeAccountTrigger(trigger, created, time.Now(), &jobs.Attempt{StartedAt: time.Now(), AccountTriggerIDs: first.ids}, read)
		if err != nil || again.payload != "" {
			t.Fatalf("seen mail must not repeat: %+v, %v", again, err)
		}
	}
}

func TestSubscriptionReadsFailClosed(t *testing.T) {
	now := time.Now()
	for name, raw := range map[string]string{
		"not connected": `{"content":[{"type":"text","text":"Gmail is not connected"}]}`,
		"unknown shape": `{"structured":{"something":"else"}}`,
		"not json":      `nope`,
	} {
		read := func(map[string]any) (json.RawMessage, error) { return json.RawMessage(raw), nil }
		mailTrigger := &jobs.AccountTrigger{Kind: "new_mail", Connection: "gmail", Tool: "gmail.search_email_ids"}
		if _, err := observeAccountTrigger(mailTrigger, now, now, nil, read); err == nil {
			t.Fatalf("%s: an unreadable search must not read as no new mail", name)
		}
		reply := &jobs.AccountTrigger{Kind: "reply_by", Connection: "gmail", Tool: "gmail.read_email_thread", Resource: "thread", Sender: "a@example.test", Since: now.Add(-time.Hour), Deadline: now.Add(time.Hour)}
		if _, err := observeAccountTrigger(reply, now, now, nil, read); err == nil {
			t.Fatalf("%s: an unreadable thread must not read as no reply", name)
		}
	}
}

func TestSubscriptionMeetingCheckUsesWindowAndSkipsAllDay(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	trigger := &jobs.AccountTrigger{Kind: "before_meeting", Connection: "google-calendar", Resource: "primary", Minutes: 30, Tool: "google_calendar.search_events"}
	start := now.Add(20 * time.Minute).Format(time.RFC3339)
	read := func(args map[string]any) (json.RawMessage, error) {
		if args["calendar_id"] != "primary" || args["time_min"] != now.Format(time.RFC3339) || args["time_max"] != now.Add(30*time.Minute).Format(time.RFC3339) {
			t.Fatalf("unexpected calendar scope: %v", args)
		}
		return subscriptionResult(fmt.Sprintf(`{"events":[
			{"id":"meeting","title":"Lantern roadmap","start":{"date_time":%q}},
			{"id":"plain","summary":"Standup","start":%q},
			{"id":"gone","summary":"Cancelled","status":"cancelled","start":%q},
			{"id":"all-day","start":{"date":"2026-12-01"}}]}`, start, start, start), false), nil
	}
	observed, err := observeAccountTrigger(trigger, now, now, nil, read)
	if err != nil || !strings.Contains(observed.payload, `"ids":["meeting","plain"]`) || !strings.Contains(observed.recallTerms, "Lantern roadmap") {
		t.Fatalf("%+v, %v", observed, err)
	}
}

func TestSubscriptionReplyDeadlineReadsThreadShapes(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	trigger := &jobs.AccountTrigger{Kind: "reply_by", Connection: "gmail", Tool: "gmail.read_email_thread", Resource: "thread-1", Sender: "person@example.test", Since: now.Add(-time.Hour), Deadline: now}
	read := func(messages string) func(map[string]any) (json.RawMessage, error) {
		return func(args map[string]any) (json.RawMessage, error) {
			if args["thread_id"] != "thread-1" {
				t.Fatalf("poll did not use the reviewed thread: %v", args)
			}
			return subscriptionResult(`{"thread":{"messages":[`+messages+`]}}`, true), nil
		}
	}
	old := fmt.Sprintf(`{"internal_date":"%d","headers":[{"name":"From","value":"person@example.test"}]}`, now.Add(-2*time.Hour).UnixMilli())
	draft := fmt.Sprintf(`{"label_ids":["DRAFT"],"date":%q,"from":"person@example.test"}`, now.Format(time.RFC3339))
	other := fmt.Sprintf(`{"date":%q,"from":{"name":"Other","email":"other@example.test"}}`, now.Format(time.RFC1123Z))
	reply := fmt.Sprintf(`{"payload":{"headers":{"From":"Person <Person@example.test>","Date":%q}}}`, now.Format(time.RFC1123Z))

	missing, err := observeAccountTrigger(trigger, trigger.Since, now, nil, read(old+","+draft+","+other))
	if err != nil || missing.finished || !strings.Contains(missing.payload, "Draft a follow-up") {
		t.Fatalf("should request a reviewable draft: %+v, %v", missing, err)
	}
	done, err := observeAccountTrigger(trigger, trigger.Since, now, nil, read(old+","+other+","+reply))
	if err != nil || !done.finished || done.payload != "" {
		t.Fatalf("a matching reply must end the watch: %+v, %v", done, err)
	}
	if _, err := observeAccountTrigger(trigger, trigger.Since, now, nil, read(`{"from":"person@example.test"}`)); err == nil {
		t.Fatal("a message without a time must not count as no reply")
	}
}

func TestAccountTriggerBindsSubscriptionTool(t *testing.T) {
	descriptors := map[string]connector.Descriptor{}
	for _, descriptor := range subscriptionDescriptors("codex") {
		descriptors[descriptor.ID] = descriptor
	}
	mail := &jobs.AccountTrigger{Kind: "new_mail", Connection: "gmail"}
	if err := bindAccountTriggerSource(mail, descriptors["gmail"]); err != nil || mail.Tool != "gmail.search_email_ids" || mail.Operation() != "read" {
		t.Fatalf("mail: %+v, %v", mail, err)
	}
	meeting := &jobs.AccountTrigger{Kind: "before_meeting", Connection: "google-calendar", Resource: "primary", Minutes: 15}
	if err := bindAccountTriggerSource(meeting, descriptors["google-calendar"]); err != nil || meeting.Tool != "google_calendar.search_events" {
		t.Fatalf("meeting: %+v, %v", meeting, err)
	}
	if err := bindAccountTriggerSource(&jobs.AccountTrigger{Kind: "new_mail", Connection: "google-calendar"}, descriptors["google-calendar"]); err == nil {
		t.Fatal("mail must not bind to the calendar service")
	}
	if err := bindAccountTriggerSource(&jobs.AccountTrigger{Kind: "new_mail", Connection: "old"}, connector.Descriptor{ID: "old", Kind: connector.KindGoogle}); err == nil || !strings.Contains(err.Error(), "removed") {
		t.Fatalf("a retired Google connection must say so: %v", err)
	}
	task := &jobs.AccountTrigger{Kind: "new_task", Connection: "todoist", Resource: "p", Tool: "x"}
	if err := bindAccountTriggerSource(task, connector.Descriptor{ID: "todoist", Kind: connector.KindTodoist}); err != nil || task.Tool != "" || task.Operation() != "tasks_list" {
		t.Fatalf("todoist: %+v, %v", task, err)
	}
}
