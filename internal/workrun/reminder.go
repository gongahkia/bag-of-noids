package workrun

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/gongahkia/bag-of-noids/internal/agent"
)

// OneTimeReminder contains literal notification text and the resolved minute
// that the host will show for approval.
type OneTimeReminder struct {
	Text     string
	At       time.Time
	Timezone string
}

// StartReminder uses the same operation and review receipts as a Work tool.
// The caller has already verified the originating request and chat scope.
func StartReminder(ctx context.Context, request Request, controller AppController, reminder OneTimeReminder) *Operation {
	return (Service{}).start(ctx, request, func(ctx context.Context, request Request) (Outcome, error) {
		if err := request.controlExecutionCheck(); err != nil {
			return Outcome{}, err
		}
		conversation := request.ConversationID
		if request.OriginConversationID != "" {
			conversation = request.OriginConversationID
		}
		value, err := json.Marshal(map[string]string{
			"action": "create", "title": reminder.Text, "prompt": reminder.Text,
			"run_at": reminder.At.Format(time.RFC3339), "timezone": reminder.Timezone,
		})
		if err != nil {
			return Outcome{}, err
		}
		change := AppChange{ConversationID: conversation, Setting: "schedule", Value: value, Reminder: true}
		prepared, err := controller.Prepare(ctx, change)
		if err != nil {
			return Outcome{}, err
		}
		change.Summary = prepared.Summary
		_, applied, err := applySchedulingMutation(ctx, request, change, prepared)
		if err != nil {
			return Outcome{}, err
		}
		text := "Reminder declined."
		if applied {
			text = fmt.Sprintf("Reminder saved for %s (%s).\n\n%s", reminder.At.Format("Monday, January 2, 2006 at 15:04"), reminder.Timezone, reminder.Text)
		}
		return Outcome{ConversationID: request.ConversationID, Result: agent.Result{FinalText: text}}, nil
	})
}

const reminderDate = `(today|tomorrow|(?:on )?\d{4}-\d{2}-\d{2}) at `
const reminderClock = `(\d{1,2}(?::\d{2})? ?(?:am|pm)|\d{1,2}:\d{2})`
const reminderZone = `(?: (UTC|GMT|[a-z][a-z0-9_+\-]*(?:/[a-z0-9_+\-]+)+))?`

var reminderTimingFirst = regexp.MustCompile(`(?i)^(?:please )?remind me ` + reminderDate + reminderClock + reminderZone + ` to (.+)$`)
var reminderTextFirst = regexp.MustCompile(`(?i)^(?:please )?remind me to (.+?) ` + reminderDate + reminderClock + reminderZone + `$`)
var reminderRelative = regexp.MustCompile(`(?i)^(?:please )?remind me in (\d{1,4}) (minutes?|hours?) to (.+)$`)
var reminderRelativeTextFirst = regexp.MustCompile(`(?i)^(?:please )?remind me to (.+?) in (\d{1,4}) (minutes?|hours?)$`)
var reminderReviewRequest = regexp.MustCompile(`(?i)[.!] (?:please )?(?:show [^.!?]{1,100} for (?:my )?approval|ask me(?: to confirm)?|get my approval) before (?:you )?(?:sav(?:e|ing)|enabl(?:e|ing)|creat(?:e|ing))[^.!?]{0,60}[.!]?$`)

// ParseOneTimeReminder recognizes a single explicit notification. Other
// scheduling language stays with the ordinary Work tools.
func ParseOneTimeReminder(text string, reference time.Time, defaultZone string) (OneTimeReminder, error, bool) {
	var result OneTimeReminder
	text = strings.TrimSpace(text)
	if len(text) > 1024 || strings.ContainsFunc(text, unicode.IsControl) {
		return result, nil, false
	}
	text = strings.TrimSuffix(reminderReviewRequest.ReplaceAllString(text, ""), ".")
	var day, clock, zone, amount, unit string
	if fields := reminderTimingFirst.FindStringSubmatch(text); fields != nil {
		day, clock, zone, result.Text = fields[1], fields[2], fields[3], fields[4]
	} else if fields := reminderTextFirst.FindStringSubmatch(text); fields != nil {
		result.Text, day, clock, zone = fields[1], fields[2], fields[3], fields[4]
	} else if fields := reminderRelative.FindStringSubmatch(text); fields != nil {
		amount, unit, result.Text = fields[1], fields[2], fields[3]
	} else if fields := reminderRelativeTextFirst.FindStringSubmatch(text); fields != nil {
		result.Text, amount, unit = fields[1], fields[2], fields[3]
	} else {
		return result, nil, false
	}
	result.Text = strings.TrimSpace(result.Text)
	// Compound requests and quoted text can have a different intent. Leave
	// them with the normal route rather than silently discarding a clause.
	if result.Text == "" || len(result.Text) > 128 || strings.ContainsAny(result.Text, ".!?;:\"`") {
		return OneTimeReminder{}, nil, false
	}
	if zone == "" {
		zone = defaultZone
	}
	if zone == "" {
		zone = "Local"
	}
	loc, err := time.LoadLocation(zone)
	if err != nil {
		return result, errors.New("Choose a recognized timezone, such as Asia/Singapore or UTC."), true
	}
	result.Timezone = zone
	if amount != "" {
		count, _ := strconv.Atoi(amount)
		minutes := count
		if strings.HasPrefix(strings.ToLower(unit), "hour") {
			minutes *= 60
		}
		if minutes == 0 {
			return result, errors.New("Choose a future reminder time."), true
		}
		result.At = reference.In(loc).Add(time.Duration(minutes) * time.Minute)
		if truncated := result.At.Truncate(time.Minute); !result.At.Equal(truncated) {
			result.At = truncated.Add(time.Minute)
		}
		return result, nil, true
	}
	date := reference.In(loc)
	switch strings.ToLower(day) {
	case "today":
	case "tomorrow":
		date = date.AddDate(0, 0, 1)
	default:
		date, err = time.Parse("2006-01-02", strings.TrimPrefix(strings.ToLower(day), "on "))
		if err != nil {
			return result, errors.New("Choose a valid reminder date."), true
		}
	}
	minute, err := parseWallClock(clock)
	if err != nil {
		return result, errors.New("Choose a valid reminder time, such as 19:20 or 7:20 PM."), true
	}
	wall := time.Date(date.Year(), date.Month(), date.Day(), minute.Hour(), minute.Minute(), 0, 0, time.UTC)
	at := time.Date(date.Year(), date.Month(), date.Day(), minute.Hour(), minute.Minute(), 0, 0, loc)
	_, offset := at.Zone()
	if !at.Equal(wall.Add(-time.Duration(offset) * time.Second)) {
		return result, errors.New("That local time is skipped by a clock change. Choose another time."), true
	}
	for _, near := range []time.Time{at.Add(-24 * time.Hour), at.Add(24 * time.Hour)} {
		if _, other := near.Zone(); other != offset {
			alternate := wall.Add(-time.Duration(other) * time.Second).In(loc)
			if _, actual := alternate.Zone(); actual == other {
				return result, errors.New("That local time occurs twice because of a clock change. Choose another time or use UTC."), true
			}
		}
	}
	if !at.After(reference) {
		return result, errors.New("That reminder time has passed. Choose a future time."), true
	}
	result.At = at
	return result, nil, true
}

func parseWallClock(clock string) (time.Time, error) {
	clock = strings.ToUpper(strings.ReplaceAll(clock, " ", ""))
	var err error
	for _, layout := range []string{"15:04", "3:04PM", "3PM"} {
		var minute time.Time
		if minute, err = time.Parse(layout, clock); err == nil {
			return minute, nil
		}
	}
	return time.Time{}, err
}
