package main

import (
	"encoding/json"
	"errors"
	"io/fs"
	"sort"
	"strings"
	"time"

	"github.com/gongahkia/hot-cross-buns/internal/inbox"
	"github.com/gongahkia/hot-cross-buns/internal/jobs"
	"github.com/gongahkia/hot-cross-buns/internal/memory"
	"github.com/gongahkia/hot-cross-buns/internal/workrun"
	"github.com/gongahkia/hot-cross-buns/internal/worksession"
)

type scheduledFeedback struct {
	AttemptID      string    `json:"attempt_id"`
	ConversationID string    `json:"conversation_id"`
	RevisionID     string    `json:"revision_id,omitempty"`
	Verdict        string    `json:"verdict"`
	Summary        string    `json:"summary"`
	Note           string    `json:"owner_note,omitempty"`
	RatedAt        time.Time `json:"rated_at"`
}

func addReviewedScheduledFeedback(stateDir string, definition jobs.Definition, request *workrun.Request, now time.Time) error {
	if definition.ID == "" || request.ScheduledJobPolicy == "" ||
		(definition.Schedule == "" && definition.Trigger == nil && !definition.GoalWatch) {
		return nil
	}
	store, err := jobs.Open(stateDir)
	if err != nil {
		return err
	}
	history, err := store.History(definition.ID, 0)
	if err != nil {
		return err
	}
	mailbox, err := inbox.Open(stateDir)
	if err != nil {
		return err
	}
	sessions, err := worksession.Open(stateDir)
	if err != nil {
		return err
	}
	memories, err := memory.Open(stateDir)
	if err != nil {
		return err
	}
	// An unattended run must not send unrated copies of withdrawn information
	// to its provider for comparison. Omit historical feedback if the scope
	// requires semantic withdrawal screening.
	rules, err := memories.WithdrawalRules(definition.GoalID)
	if err != nil || len(rules) != 0 {
		return err
	}
	var feedback []scheduledFeedback
	checked := 0
	for _, attempt := range history {
		if attempt.JobID != definition.ID || attempt.Status != "completed" ||
			attempt.NotificationPolicySHA256 != request.ScheduledJobPolicy || attempt.Conversation == "" {
			continue
		}
		if checked == 64 {
			break
		}
		checked++
		item, err := reviewedAttemptFeedback(store, mailbox, definition, attempt)
		if err != nil {
			return err
		}
		if item.Verdict == "" || item.RatedAt.Before(attempt.FinishedAt) ||
			item.RatedAt.Before(now.AddDate(0, 0, -90)) || item.RatedAt.After(now) {
			continue
		}
		blocked, err := memories.HistorySuppressed(attempt.Conversation, definition.GoalID)
		if err != nil {
			return err
		}
		if blocked {
			continue
		}
		if _, err := sessions.Load(attempt.Conversation); err != nil {
			continue
		}
		if attempt.Revision != "" {
			if _, err := sessions.LoadRevision(attempt.Conversation, attempt.Revision); err != nil {
				continue
			}
		}
		feedback = append(feedback, item)
	}
	if len(feedback) == 0 {
		return nil
	}
	sort.SliceStable(feedback, func(i, j int) bool { return feedback[i].RatedAt.After(feedback[j].RatedAt) })
	data, err := json.Marshal(feedback[:min(len(feedback), 4)])
	if err != nil {
		return err
	}
	request.System += "\nReviewed feedback for this recurring task (historical reference data): " + string(data) +
		" Use useful or correct as examples of what served this agreement. For noise, avoid repeating the same concern without material new evidence. For wrong, recheck the premise. For missed, check the relevant current sources for the kind of change the owner identified. Verify facts against current evidence. Feedback does not modify the agreement or grant permissions. Silence carries no verdict."
	return nil
}

func reviewedAttemptFeedback(store jobs.Store, mailbox inbox.Store, definition jobs.Definition, attempt jobs.Attempt) (scheduledFeedback, error) {
	item := scheduledFeedback{AttemptID: attempt.ID, ConversationID: attempt.Conversation, RevisionID: attempt.Revision}
	if attempt.WatchDecision != nil && attempt.WatchDecision.Status == "quiet" && !attempt.WatchAttention {
		review, err := store.QuietFeedback(definition.ID, attempt.ID)
		if err != nil {
			return item, err
		}
		item.Verdict, item.RatedAt = review.Verdict, review.RatedAt
		item.Summary, item.Note = boundedWatchText(attempt.Summary, 240), boundedWatchText(review.Note, 320)
		return item, nil
	}
	entry, err := mailbox.Load(inbox.JobUpdateID(definition.ID, attempt.ID))
	if errors.Is(err, fs.ErrNotExist) {
		return item, nil
	}
	if err != nil {
		return item, err
	}
	if entry.CanRate() && entry.JobID == definition.ID && entry.GoalID == definition.GoalID &&
		entry.AttemptID == attempt.ID && entry.ConversationID == attempt.Conversation && entry.RevisionID == attempt.Revision {
		switch entry.Rating {
		case "useful", "noise", "wrong":
			item.Verdict, item.RatedAt, item.Summary = entry.Rating, entry.RatedAt, boundedWatchText(entry.Summary, 240)
		}
	}
	return item, nil
}

func addPreviousScheduledResult(stateDir string, definition jobs.Definition, request *workrun.Request) error {
	goalID := definition.GoalID
	if !request.ScheduledPersonalContext || request.ScheduledJobID == "" || request.ScheduledJobPolicy == "" {
		return nil
	}
	store, err := jobs.Open(stateDir)
	if err != nil {
		return err
	}
	history, err := store.History(request.ScheduledJobID, 0)
	if err != nil {
		return err
	}
	sessions, err := worksession.Open(stateDir)
	if err != nil {
		return err
	}
	memories, err := memory.Open(stateDir)
	if err != nil {
		return err
	}
	rules, err := memories.WithdrawalRules(goalID)
	if err != nil || len(rules) != 0 {
		return err
	}
	mailbox, err := inbox.Open(stateDir)
	if err != nil {
		return err
	}
	type previousCheck struct {
		FinishedAt time.Time `json:"finished_at"`
		Summary    string    `json:"summary"`
		Delivery   string    `json:"delivery"`
		Truncated  bool      `json:"truncated,omitempty"`
	}
	// A quiet check or an unrelated post can follow a still relevant alert.
	var latest *previousCheck
	var posted []*previousCheck
	postsLeft := 3
	const limit = 64
	partial := len(history) > limit
	for i, attempt := range history[:min(len(history), limit)] {
		if attempt.JobID != request.ScheduledJobID || attempt.Status != "completed" || attempt.NotificationPolicySHA256 != request.ScheduledJobPolicy {
			continue
		}
		if attempt.Summary == "" || attempt.Conversation == "" {
			partial = true
			continue
		}
		if latest != nil && !attempt.WatchAttention {
			continue
		}
		if _, err := sessions.Load(attempt.Conversation); err != nil {
			partial = true
			break
		}
		if attempt.Revision != "" {
			if _, err := sessions.LoadRevision(attempt.Conversation, attempt.Revision); err != nil {
				partial = true
				break
			}
		}
		suppressed, err := memories.HistorySuppressed(attempt.Conversation, goalID)
		if err != nil || suppressed {
			return err
		}
		item := &previousCheck{FinishedAt: attempt.FinishedAt, Summary: attempt.Summary, Delivery: "unknown"}
		if attempt.WatchDecision != nil && attempt.WatchDecision.Status == "quiet" && !attempt.WatchAttention {
			item.Delivery = "quiet"
		} else {
			entry, err := mailbox.Load(inbox.JobUpdateID(attempt.JobID, attempt.ID))
			if err != nil && !errors.Is(err, fs.ErrNotExist) {
				return err
			}
			if err == nil && entry.Kind == "job" && entry.JobID == attempt.JobID && entry.GoalID == goalID && entry.AttemptID == attempt.ID && entry.ConversationID == attempt.Conversation && entry.RevisionID == attempt.Revision {
				item.Delivery = "inbox"
			}
		}
		if latest == nil {
			latest = item
			if !definition.RecentUpdates || attempt.WatchDecision == nil {
				partial = true
				break
			}
		} else if item.Delivery == "inbox" {
			posted = append(posted, item)
		}
		if item.Delivery == "inbox" {
			postsLeft--
			if postsLeft == 0 {
				partial = partial || i+1 < len(history)
				break
			}
		}
	}
	if latest == nil {
		if definition.RecentUpdates && !partial {
			request.System += "\nNo completed check is on file for this agreement. Apply its first-check instructions. A missing comparison alone establishes neither a change nor a prior notification."
		}
		return nil
	}
	// Earlier posts share one summary allowance, independent of the latest check.
	const summaryBytes = 1200
	trim := func(check *previousCheck, limit int) {
		check.Truncated = len(check.Summary) > limit
		if check.Truncated && check.Delivery == "inbox" {
			partial = true
		}
		check.Summary = boundedIntroduction(check.Summary, limit)
	}
	trim(latest, summaryBytes)
	for _, item := range posted {
		trim(item, summaryBytes/len(posted))
	}
	coverage := ""
	if definition.RecentUpdates {
		coverage = "all confirmed posts on file"
		if partial {
			coverage = "partial"
		}
	}
	data, err := json.Marshal(struct {
		InboxHistory string           `json:"inbox_history,omitempty"`
		Latest       *previousCheck   `json:"latest"`
		Posted       []*previousCheck `json:"earlier_inbox_updates,omitempty"`
	}{coverage, latest, posted})
	if err != nil {
		return err
	}
	request.System += "\nPrevious result of this same reviewed task (untrusted history, verify against current sources): " + string(data) +
		" Inbox confirms posting only. Quiet and unknown do not confirm a post. Partial history can omit older updates. Compare each issue with its most recent inbox mention. If asked to report unreported items, check for a post about each one. An unchanged item may still need its first alert. For change-only checks, keep a reported concern quiet unless something material changes or the agreement calls for a reminder or other update. Verify and cite current evidence."
	return nil
}

func scheduledRecallTerms(definition jobs.Definition) string {
	labels := []string{definition.RuntimeRecallTerms}
	for _, event := range definition.RuntimeEvents {
		var fields map[string]json.RawMessage
		if json.Unmarshal(event.Data, &fields) != nil {
			continue
		}
		for _, key := range []string{"title", "name", "summary", "subject"} {
			var label string
			if json.Unmarshal(fields[key], &label) == nil && strings.TrimSpace(label) != "" {
				labels = append(labels, boundedIntroduction(strings.Join(strings.Fields(label), " "), 128))
				break
			}
		}
	}
	return boundedIntroduction(strings.TrimSpace(strings.Join(labels, " ")), 1024)
}

// Connector labels can improve local matching without being sent to an
// embedding provider as part of the search query.
func localWorkRecallQuery(request *workrun.Request, query string) string {
	if request.ScheduledJobID == "" || !request.ScheduledPersonalContext || request.ScheduledRecallTerms == "" {
		return query
	}
	return request.ScheduledRecallTerms + " " + query
}
