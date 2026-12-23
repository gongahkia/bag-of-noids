package workapp

import (
	"time"

	"github.com/gongahkia/bag-of-noids/internal/jobs"
	"github.com/gongahkia/bag-of-noids/internal/workhome"
)

// Chat checks are scoped by the reviewed definition's originating chat. A
// supervisor heartbeat gap is never projected as a successful source check.
type BridgeChatCheck struct {
	ID           string `json:"id"`
	Title        string `json:"title"`
	State        string `json:"state"`
	Issue        string `json:"issue,omitempty"`
	NextAction   string `json:"next_action"`
	LastSuccess  string `json:"last_success,omitempty"`
	NextDue      string `json:"next_due,omitempty"`
	GapFrom      string `json:"gap_from,omitempty"`
	GapTo        string `json:"gap_to,omitempty"`
	Unsuccessful int    `json:"unsuccessful"`
	// Recent completed checks that stayed quiet, newest first, so the person
	// can say from the chat that one missed a change.
	Quiet []BridgeQuietCheck `json:"quiet,omitempty"`
}

// A quiet check is a completed, model-evaluated decision not to interrupt.
// Skipped and failed checks never appear here.
type BridgeQuietCheck struct {
	Attempt   string   `json:"attempt"`
	At        string   `json:"at"`
	Summary   string   `json:"summary"`
	Rationale string   `json:"rationale,omitempty"`
	Evidence  []string `json:"evidence,omitempty"`
	Verdict   string   `json:"verdict,omitempty"`
	Note      string   `json:"note,omitempty"`
	Revision  string   `json:"revision"`
}

const chatQuietLimit = 3

// readChatQuiet loads recent quiet decisions for watches started from a chat.
// It runs when check health refreshes, not on every bridge frame.
func (m Model) readChatQuiet(checks []workhome.Check) map[string][]jobs.QuietAuditEntry {
	if m.config.ReadQuietChecks == nil {
		return nil
	}
	result := map[string][]jobs.QuietAuditEntry{}
	for _, check := range checks {
		if check.Definition.OriginConversationID == "" || !check.Definition.GoalWatch && check.Definition.AlertWhen == "" {
			continue
		}
		audit, err := m.config.ReadQuietChecks(check.ID)
		if err != nil || len(audit.Entries) == 0 {
			continue
		}
		result[check.ID] = audit.Entries[:min(chatQuietLimit, len(audit.Entries))]
	}
	return result
}

func bridgeQuietChecks(entries []jobs.QuietAuditEntry) []BridgeQuietCheck {
	var result []BridgeQuietCheck
	for _, entry := range entries {
		at := entry.Attempt.FinishedAt
		if at.IsZero() {
			at = entry.Attempt.StartedAt
		}
		quiet := BridgeQuietCheck{Attempt: entry.Attempt.ID, At: bridgeCheckTime(at), Summary: entry.Attempt.Summary, Verdict: entry.Review.Verdict, Note: entry.Review.Note, Revision: entry.Review.Revision()}
		if decision := entry.Attempt.WatchDecision; decision != nil {
			quiet.Summary, quiet.Rationale, quiet.Evidence = decision.Summary, decision.Rationale, append([]string(nil), decision.Evidence...)
		}
		result = append(result, quiet)
	}
	return result
}

func bridgeCheckTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format(time.RFC3339)
}
