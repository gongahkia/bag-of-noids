package main

import (
	"encoding/json"
	"slices"
	"testing"
	"time"
)

func TestBasketEventsLeaveOutWhatIsNotBusy(t *testing.T) {
	start := time.Date(2030, 5, 6, 0, 0, 0, 0, time.UTC)
	pages := []string{
		`{"timeZone":"UTC","nextPageToken":"next","items":[
			{"summary":"Dentist","start":{"dateTime":"2030-05-06T09:00:00Z"},"end":{"dateTime":"2030-05-06T10:00:00Z"}},
			{"summary":"Surprise party","visibility":"private","start":{"dateTime":"2030-05-06T18:00:00Z"},"end":{"dateTime":"2030-05-06T20:00:00Z"}},
			{"summary":"Gone","status":"cancelled"},
			{"summary":"Birthday","transparency":"transparent","start":{"date":"2030-05-06"},"end":{"date":"2030-05-07"}}]}`,
		`{"timeZone":"UTC","items":[
			{"summary":"Turned down","attendees":[{"self":true,"responseStatus":"declined"}],"start":{"dateTime":"2030-05-06T11:00:00Z"},"end":{"dateTime":"2030-05-06T12:00:00Z"}},
			{"summary":"Trip","start":{"date":"2030-05-07"},"end":{"date":"2030-05-08"}}]}`,
	}
	calls := 0
	events, err := readBasketEvents(start, start.AddDate(0, 0, 2), func(json.RawMessage) (json.RawMessage, error) {
		calls++
		return json.RawMessage(pages[calls-1]), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	var titles []string
	for _, event := range events {
		titles = append(titles, event.Title)
	}
	if !slices.Equal(titles, []string{"Dentist", "Busy", "Trip"}) {
		t.Fatalf("shared %v", titles)
	}
	if _, err := readBasketEvents(start, start.AddDate(0, 0, 1), func(json.RawMessage) (json.RawMessage, error) {
		return json.RawMessage(`{"nextPageToken":"more"}`), nil
	}); err == nil {
		t.Fatal("a calendar read in part was reported as complete")
	}
}
