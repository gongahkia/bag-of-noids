package workrun

import (
	"context"
	"testing"
	"time"

	"github.com/gongahkia/bag-of-noids/internal/scheduleaccess"
)

func TestExactRemindersUseUserTextAndAResolvedMinute(t *testing.T) {
	reference := time.Date(2030, 3, 17, 16, 5, 21, 0, time.UTC)
	for _, tc := range []struct{ message, text, zone, want string }{
		{"Remind me tomorrow at 19:20 Asia/Singapore to water the basil. Show the proposed time and text for my approval before you save or enable anything.", "water the basil", "Asia/Singapore", "2030-03-19T19:20:00+08:00"},
		{"Please remind me to pack my charger on 2030-03-21 at 7:45 PM.", "pack my charger", "Europe/London", "2030-03-21T19:45:00Z"},
		{"Remind me in 15 minutes to check the oven.", "check the oven", "Europe/London", "2030-03-17T16:21:00Z"},
		{"Remind me to call Lee in 2 hours.", "call Lee", "Europe/London", "2030-03-17T18:06:00Z"},
	} {
		r, err, matched := ParseOneTimeReminder(tc.message, reference, "Europe/London")
		if err != nil || !matched || r.Text != tc.text || r.Timezone != tc.zone || r.At.Format(time.RFC3339) != tc.want {
			t.Fatalf("%q: %+v, matched=%t, err=%v", tc.message, r, matched, err)
		}
	}
}

func TestReminderLeavesUnknownScopeAndRejectsInvalidTimes(t *testing.T) {
	reference := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	for _, text := range []string{
		"Remind me what the client said",
		"Remind me every Friday to water the basil",
		"Write: remind me tomorrow at 18:00 to call Lee",
		"Remind me tomorrow at 18:00 to call Lee. Then email Sam.",
	} {
		if _, _, matched := ParseOneTimeReminder(text, reference, "UTC"); matched {
			t.Fatalf("unhandled scope matched: %q", text)
		}
	}
	for _, text := range []string{
		"Remind me on 2026-03-08 at 02:30 America/New_York to feed the cat",
		"Remind me on 2026-11-01 at 01:30 America/New_York to feed the cat",
		"Remind me tomorrow at 25:00 to feed the cat",
		"Remind me on 2026-02-28 at 22:00 to feed the cat",
		"Remind me tomorrow at 08:00 Mars/City to feed the cat",
	} {
		if _, err, matched := ParseOneTimeReminder(text, reference, "UTC"); !matched || err == nil {
			t.Fatalf("invalid time was not rejected: %q (%t, %v)", text, matched, err)
		}
	}
}

func TestNativeReminderRequiresReviewUnderStandingSchedulePermission(t *testing.T) {
	reviewed := false
	request := Request{ApproveScheduleChange: func(context.Context, scheduleaccess.Review) (string, error) {
		reviewed = true
		return "deny", nil
	}}
	prepared := AppMutation{
		ScheduleReview: &scheduleaccess.Review{Title: "Bring lunch"},
		ApplySchedule: func(context.Context, string) (any, error) {
			t.Fatal("declined reminder was applied")
			return nil, nil
		},
	}
	_, applied, err := applySchedulingMutation(context.Background(), request, AppChange{Reminder: true}, prepared)
	if err != nil || applied || !reviewed {
		t.Fatalf("unexpected review outcome %t, %t, %v", reviewed, applied, err)
	}
}
