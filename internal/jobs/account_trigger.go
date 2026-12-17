package jobs

import (
	"errors"
	"net/mail"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/gongahkia/hot-cross-buns/internal/action"
)

// AccountTrigger binds one account and a read operation to a recurring job.
// The ordinary Work job holds any additional reviewed sources used to draft.
type AccountTrigger struct {
	Kind       string    `json:"kind"`
	Connection string    `json:"connection"`
	Resource   string    `json:"resource,omitempty"`
	Sender     string    `json:"sender,omitempty"`
	Since      time.Time `json:"since,omitzero"`
	Deadline   time.Time `json:"deadline,omitzero"`
	Minutes    int       `json:"minutes,omitempty"`
	// Tool is the read-only subscription tool a check calls, such as
	// gmail.search_email_ids. HCB sets it when the connection reaches Gmail
	// or Calendar through the coding subscription; the check then uses that
	// connection's read operation. Empty means the connection's own
	// operation (Todoist, and Google connections saved before 17 December
	// 2026).
	Tool string `json:"tool,omitempty"`
}

// SubscriptionTriggerTools are the read-only subscription tools each mail
// and meeting trigger calls.
var SubscriptionTriggerTools = map[string]string{
	"new_mail":       "gmail.search_email_ids",
	"reply_by":       "gmail.read_email_thread",
	"before_meeting": "google_calendar.search_events",
}

func (t AccountTrigger) Operation() string {
	if t.Tool != "" {
		return "read"
	}
	switch t.Kind {
	case "reply_by":
		return "gmail_thread_get"
	case "new_mail":
		return "gmail_list"
	case "before_meeting":
		return "calendar_events"
	case "new_task":
		return "tasks_list"
	default:
		return ""
	}
}

var triggerAddress = regexp.MustCompile(`^[A-Za-z0-9._+%-]+@[A-Za-z0-9.-]+\.[A-Za-z0-9-]+$`)

func (t AccountTrigger) Validate() error {
	if t.Operation() == "" || invalidID(t.Connection) || len(t.Resource) > 512 ||
		strings.TrimSpace(t.Resource) != t.Resource || strings.ContainsAny(t.Resource, "\x00\r\n") {
		return errors.New("choose a supported account trigger and exact source")
	}
	if t.Tool != "" && t.Tool != SubscriptionTriggerTools[t.Kind] {
		return errors.New("this account trigger cannot use that tool")
	}
	// A reply deadline always names its sender. A new-mail watch may name one
	// sender, or none to react to any new inbox mail.
	if t.Kind == "reply_by" || t.Kind == "new_mail" && t.Sender != "" {
		if _, err := mail.ParseAddress(t.Sender); err != nil || len(t.Sender) > 254 || !triggerAddress.MatchString(t.Sender) {
			return errors.New("enter the exact email address to watch")
		}
	} else if t.Kind != "new_mail" && t.Sender != "" {
		return errors.New("sender applies only to mail")
	}
	switch t.Kind {
	case "reply_by":
		if t.Resource == "" || t.Since.IsZero() || !t.Deadline.After(t.Since) || t.Minutes != 0 {
			return errors.New("reply tracking needs an exact thread, sent time, sender, and deadline")
		}
	case "new_mail":
		if t.Resource != "" || !t.Since.IsZero() || !t.Deadline.IsZero() || t.Minutes != 0 {
			return errors.New("new mail watches accept a connection and an optional sender")
		}
	case "before_meeting":
		if t.Resource == "" || t.Minutes < 5 || t.Minutes > 1440 || !t.Since.IsZero() || !t.Deadline.IsZero() {
			return errors.New("choose a calendar and a lead time of 5–1440 minutes")
		}
	case "new_task":
		if t.Resource == "" || !t.Since.IsZero() || !t.Deadline.IsZero() || t.Minutes != 0 {
			return errors.New("choose a Todoist project")
		}
	}
	return nil
}

func (d Definition) validateAccountTrigger() error {
	t := d.AccountTrigger
	if t == nil {
		return nil
	}
	if err := t.Validate(); err != nil {
		return err
	}
	if d.Schedule == "" || d.Trigger != nil || d.Reminder || d.GoalWatch || d.ChangeOnly || d.WatchURL != "" ||
		!slices.Contains(d.ConnectorIDs, t.Connection) || !slices.Contains(d.ReadOperations[t.Connection], t.Operation()) {
		return errors.New("an account trigger needs a recurring check and explicit read scope for its selected connection")
	}
	if t.Kind == "reply_by" && (d.Mode != action.Draft || len(d.Contract.Artifacts) == 0 || d.AlertWhen != "") {
		return errors.New("a missing reply must produce a required follow-up draft for review")
	}
	return nil
}

// AccountTriggerFinished applies an observed terminal outcome only to the
// agreement that was running when it was observed.
func (d Definition) AccountTriggerFinished(history []Attempt) bool {
	if d.AccountTrigger == nil || d.AccountTrigger.Kind != "reply_by" {
		return false
	}
	policy, err := d.CheckPolicyDigest()
	if err != nil {
		return false
	}
	return slices.ContainsFunc(history, func(attempt Attempt) bool {
		return attempt.AccountTriggerDone && attempt.NotificationPolicySHA256 == policy
	})
}
