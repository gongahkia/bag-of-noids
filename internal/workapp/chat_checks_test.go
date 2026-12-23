package workapp

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/gongahkia/bag-of-noids/internal/jobs"
	"github.com/gongahkia/bag-of-noids/internal/workhome"
)

func TestChatCheckHealthKeepsOriginAndReportsStaleCoverage(t *testing.T) {
	m := New(Config{})
	m.conversation = "origin"
	now := time.Now().UTC().Truncate(time.Second)
	checks := []workhome.Check{{ID: "job-one", Title: "Project", State: "offline", LastSuccess: now, Unsuccessful: 3, CoverageGap: jobs.CoverageGap{From: now.Add(-time.Hour), To: now}, Definition: jobs.Definition{OriginConversationID: "origin"}}, {ID: "job-other", Title: "Private other", Definition: jobs.Definition{OriginConversationID: "other"}}}
	next, _ := m.Update(checksRefreshed{Checks: checks})
	m = next.(Model)
	p := m.BridgeState().ChatChecks
	if len(p) != 1 || p[0].ID != "job-one" || p[0].NextDue != "" || p[0].LastSuccess == "" || p[0].GapFrom == "" || p[0].Unsuccessful != 3 {
		t.Fatal("untruthful health projection", p)
	}
	next, _ = m.Update(checksRefreshed{Err: errors.New("unavailable")})
	m = next.(Model)
	if state := m.BridgeState(); len(state.ChatChecks) != 1 || state.ChatChecksIssue == "" {
		t.Fatal("failed refresh lost last known state")
	}
	m.conversation = "new-chat"
	if len(m.BridgeState().ChatChecks) != 0 || m.BridgeState().ChatChecksIssue != "" {
		t.Fatal("health leaked into another chat")
	}
	m.config.Jobs = append(m.config.Jobs, jobs.Definition{OriginConversationID: "new-chat"})
	if m.BridgeState().ChatChecksIssue == "" {
		t.Fatal("known check with no loaded health was silently omitted")
	}
}

func TestChatQuietChecksReviewInlineWithoutChangingTheAgreement(t *testing.T) {
	check := cardCheck(t)
	check.Definition.OriginConversationID = "work-owner"
	finished := time.Date(2026, 12, 15, 1, 1, 0, 0, time.UTC)
	reviews := map[string]jobs.QuietReview{}
	audit := func() jobs.QuietAudit {
		attempt := jobs.Attempt{ID: "attempt-quiet-1", JobID: check.ID, Status: "completed", FinishedAt: finished, Summary: "raw",
			WatchDecision: &jobs.WatchDecision{Summary: "Nothing material changed.", Rationale: "Finance sign-off is still pending.", Evidence: []string{"local-tracker-1"}}}
		return jobs.QuietAudit{Total: 1, Entries: []jobs.QuietAuditEntry{{Attempt: attempt, Review: reviews[attempt.ID]}}}
	}
	var saved []string
	m := New(Config{BridgeMode: true, CurrentFolder: t.TempDir(),
		ReadChecks:      func() ([]workhome.Check, bool, error) { return []workhome.Check{check}, true, nil },
		ReadQuietChecks: func(jobID string) (jobs.QuietAudit, error) { return audit(), nil },
		ReviewQuietCheck: func(jobID, attemptID, verdict, note, revision string) error {
			if revision != reviews[attemptID].Revision() {
				return errors.New("this quiet check review changed")
			}
			saved = append(saved, jobID+" "+attemptID+" "+verdict+" "+note)
			if verdict == "clear" {
				delete(reviews, attemptID)
			} else {
				reviews[attemptID] = jobs.QuietReview{Version: 2, Sequence: uint64(len(saved)), JobID: jobID, AttemptID: attemptID, Verdict: verdict, Note: note, RatedAt: finished}
			}
			return nil
		},
	})
	m.conversation = "work-owner"
	next, _ := m.Update(checksRefreshed{Checks: []workhome.Check{check}, Running: true})
	m = next.(Model)
	quiet := m.BridgeState().ChatChecks[0].Quiet
	if len(quiet) != 1 || quiet[0].Attempt != "attempt-quiet-1" || quiet[0].Summary != "Nothing material changed." || quiet[0].Rationale == "" || len(quiet[0].Evidence) != 1 || quiet[0].Verdict != "" {
		t.Fatalf("quiet check was not projected into its chat: %+v", quiet)
	}
	review := func(verdict, note, revision string) string {
		next, command := m.ApplyBridgeCheck(BridgeCheckAction{RequestID: "quiet-" + verdict, ID: check.ID, Action: "quiet_review", Attempt: "attempt-quiet-1", Verdict: verdict, Note: note, Revision: revision})
		m = next.(Model)
		if command != nil {
			next, _ = m.Update(command())
			m = next.(Model)
		}
		return m.bridgeCheckResult.Error
	}
	if err := review("missed", "", quiet[0].Revision); !strings.Contains(err, "Describe the change") {
		t.Fatalf("missed feedback without a note was accepted: %q", err)
	}
	if err := review("missed", "Portal maintenance moves the cutoff to 12:00 SGT.", quiet[0].Revision); err != "" {
		t.Fatal(err)
	}
	quiet = m.BridgeState().ChatChecks[0].Quiet
	if quiet[0].Verdict != "missed" || !strings.Contains(quiet[0].Note, "12:00") || m.followupSaving {
		t.Fatalf("missed feedback was not shown inline: %+v", quiet)
	}
	if err := review("correct", "", strings.Repeat("0", 64)); !strings.Contains(err, "changed") {
		t.Fatalf("stale review overwrote newer feedback: %q", err)
	}
	if err := review("clear", "", quiet[0].Revision); err != "" || m.BridgeState().ChatChecks[0].Quiet[0].Verdict != "" {
		t.Fatalf("clearing feedback failed: %q", err)
	}
	revision := m.BridgeState().ChatChecks[0].Quiet[0].Revision
	m.conversation = "work-other"
	if err := review("correct", "", revision); err == "" {
		t.Fatal("another chat reviewed this check")
	}
	if len(saved) != 2 {
		t.Fatalf("unexpected review writes: %v", saved)
	}
}
