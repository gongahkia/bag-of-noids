package workapp

import (
	"fmt"
	"regexp"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gongahkia/bag-of-noids/internal/followup"
	"github.com/gongahkia/bag-of-noids/internal/goal"
)

type BridgeCheckAction struct {
	RequestID string `json:"request_id"`
	ID        string `json:"id,omitempty"`
	Digest    string `json:"digest,omitempty"`
	Action    string `json:"action"`
	// quiet_review labels one retained quiet check. Revision binds the change
	// to the review the person saw, so a newer assessment is not overwritten.
	Attempt  string `json:"attempt,omitempty"`
	Verdict  string `json:"verdict,omitempty"`
	Note     string `json:"note,omitempty"`
	Revision string `json:"revision,omitempty"`
}

type BridgeCheckResult struct {
	RequestID string `json:"request_id"`
	Error     string `json:"error,omitempty"`
}

type bridgeCheckDone struct {
	Action    BridgeCheckAction
	Refreshed checksRefreshed
	Err       error
	Goal      *goal.Record
}

var bridgeCheckIdentity = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,95}$`)
var bridgeCheckRequest = regexp.MustCompile(`^[a-zA-Z0-9-]{1,64}$`)
var bridgeCheckDigest = regexp.MustCompile(`^[a-f0-9]{64}$`)

// Card controls use the same check store/forms as the existing application.
// No renderer fields can change an agreement or select unchecked execution.
func (m Model) ApplyBridgeCheck(action BridgeCheckAction) (tea.Model, tea.Cmd) {
	m.bridgeCheckResult = nil
	fail := func(text string) (tea.Model, tea.Cmd) {
		m.bridgeCheckResult = &BridgeCheckResult{RequestID: action.RequestID, Error: text}
		return m, nil
	}
	if !bridgeCheckRequest.MatchString(action.RequestID) || m.config.ReadChecks == nil {
		return fail("Check controls are unavailable.")
	}
	if action.Action == "quiet_review" {
		return m.applyBridgeQuietReview(action, fail)
	}
	if action.Attempt != "" || action.Verdict != "" || action.Note != "" || action.Revision != "" {
		return fail("Invalid check action.")
	}
	if action.Action != "refresh" && action.Action != "setup" && action.Action != "inspect" && action.Action != "edit" && action.Action != "pause" && action.Action != "resume" {
		return fail("Invalid check action.")
	}
	if action.Action == "refresh" && (action.ID != "" || action.Digest != "") || action.Action == "setup" && (!bridgeCheckIdentity.MatchString(action.ID) || action.Digest != "") || action.Action != "refresh" && action.Action != "setup" && (!bridgeCheckIdentity.MatchString(action.ID) || !bridgeCheckDigest.MatchString(action.Digest)) {
		return fail("Review the current check before changing it.")
	}
	if m.running || m.followupSaving || m.controlBusy || m.bridgeExternal != nil || m.followupForm != nil {
		return fail("Finish the current operation before managing this check.")
	}
	if action.Action == "setup" && (m.config.ListGoals == nil || m.config.SaveFollowup == nil) {
		return fail("Goal check setup is unavailable.")
	}
	m.followupSaving = true
	read, setEnabled, readGoals := m.config.ReadChecks, m.config.SetCheckEnabled, m.config.ListGoals
	return m, func() tea.Msg {
		checks, online, err := read()
		result := bridgeCheckDone{Action: action, Refreshed: checksRefreshed{Checks: checks, Running: online, Err: err}, Err: err}
		if err != nil || action.Action == "refresh" {
			return result
		}
		if action.Action == "setup" {
			records, err := readGoals()
			if err != nil {
				result.Err = fmt.Errorf("couldn't read this goal: %w", err)
				return result
			}
			for _, record := range records {
				if record.ID != action.ID {
					continue
				}
				if record.Status != goal.Active {
					result.Err = fmt.Errorf("resume this goal before creating its check")
					return result
				}
				result.Goal = &record
				return result
			}
			result.Err = fmt.Errorf("this goal no longer exists; refresh Following")
			return result
		}
		for _, check := range checks {
			if check.ID != action.ID {
				continue
			}
			digest, digestErr := check.Definition.PolicyDigest()
			if digestErr != nil || digest != action.Digest {
				result.Err = fmt.Errorf("this check changed; refresh and review it again")
				return result
			}
			if action.Action == "edit" && !check.Definition.GoalWatch && m.config.Controls == nil {
				result.Err = fmt.Errorf("schedule controls are unavailable")
				return result
			}
			if action.Action == "pause" || action.Action == "resume" {
				if setEnabled == nil {
					result.Err = fmt.Errorf("check changes are unavailable")
					return result
				}
				if action.Action == "resume" && check.State == "goal paused" {
					result.Err = fmt.Errorf("resume the goal before its recurring check")
					return result
				}
				result.Err = setEnabled(check.ID, action.Action == "resume", action.Digest)
				if result.Err == nil {
					result.Refreshed.Checks, result.Refreshed.Running, result.Refreshed.Err = read()
					result.Err = result.Refreshed.Err
					if result.Err != nil {
						verb := "paused"
						if action.Action == "resume" {
							verb = "enabled"
						}
						result.Err = fmt.Errorf("check %s, but refreshed health is unavailable: %w", verb, result.Err)
					}
				}
			}
			return result
		}
		result.Err = fmt.Errorf("this check no longer exists; refresh Following")
		return result
	}
}

func (m Model) finishBridgeCheck(value bridgeCheckDone) (tea.Model, tea.Cmd) {
	m.followupSaving = false
	next, _ := m.Update(value.Refreshed)
	m = next.(Model)
	if value.Action.Action == "refresh" {
		m.refreshBridgeFollowing()
	}
	m.bridgeCheckResult = &BridgeCheckResult{RequestID: value.Action.RequestID}
	if value.Err != nil {
		m.bridgeCheckResult.Error = value.Err.Error()
		return m, nil
	}
	if value.Action.Action == "setup" {
		if value.Goal == nil || value.Goal.ID != value.Action.ID {
			m.bridgeCheckResult.Error = "The selected goal is unavailable."
			return m, nil
		}
		draft, err := followup.New(value.Goal.SourcePath, value.Goal.ID)
		if err != nil {
			m.bridgeCheckResult.Error = err.Error()
			return m, nil
		}
		draft.Title = value.Goal.Title
		if strings.TrimSpace(value.Goal.Context) != "" {
			draft.Outcome = value.Goal.Context
		}
		draft.OriginConversationID = value.Goal.ConversationID
		if draft.OriginConversationID == "" {
			draft.OriginConversationID = m.config.ViewOriginConversationID
		}
		if draft.OriginConversationID == "" {
			draft.OriginConversationID = m.conversation
		}
		m.followupForm = &followupForm{Draft: draft}
		m.section, m.launcher, m.home, m.sectionNotice = "followup", false, false, ""
		return m, nil
	}
	if value.Action.Action == "inspect" || value.Action.Action == "edit" {
		for _, check := range m.checks {
			if check.ID != value.Action.ID {
				continue
			}
			copy := check
			m.section, m.checkDetail, m.selected, m.launcher, m.home = "followup", &copy, 0, false, false
			if value.Action.Action == "edit" {
				if !check.Definition.GoalWatch {
					return m, m.openControls("check-timing", []string{check.ID, value.Action.Digest})
				}
				m.editFollowup()
				if m.followupForm == nil {
					m.bridgeCheckResult.Error = m.sectionNotice
				}
			}
			break
		}
	}
	return m, nil
}

var bridgeQuietAttempt = regexp.MustCompile(`^attempt-[a-zA-Z0-9_-]{1,120}$`)

// Quiet feedback from a chat changes only the review of that retained check.
// It never edits the agreement or sends an alert.
func (m Model) applyBridgeQuietReview(action BridgeCheckAction, fail func(string) (tea.Model, tea.Cmd)) (tea.Model, tea.Cmd) {
	note := strings.TrimSpace(action.Note)
	if !bridgeCheckIdentity.MatchString(action.ID) || !bridgeQuietAttempt.MatchString(action.Attempt) || !bridgeCheckDigest.MatchString(action.Revision) || action.Digest != "" ||
		(action.Verdict != "correct" && action.Verdict != "missed" && action.Verdict != "clear") || len(note) > 512 || strings.ContainsRune(note, 0) ||
		action.Verdict != "missed" && note != "" {
		return fail("Invalid quiet check feedback.")
	}
	if action.Verdict == "missed" && note == "" {
		return fail("Describe the change Bag of Noids should have reported.")
	}
	if m.config.ReviewQuietCheck == nil {
		return fail("Quiet check feedback is unavailable.")
	}
	owned := false
	for _, check := range m.checks {
		if check.ID == action.ID && m.conversation != "" && check.Definition.OriginConversationID == m.conversation {
			owned = true
			break
		}
	}
	if !owned {
		return fail("Return to the check’s conversation before reviewing it.")
	}
	if m.followupSaving {
		return fail("Finish the current check change first.")
	}
	m.followupSaving = true
	read, review := m.config.ReadChecks, m.config.ReviewQuietCheck
	return m, func() tea.Msg {
		result := bridgeCheckDone{Action: action}
		result.Err = review(action.ID, action.Attempt, action.Verdict, note, action.Revision)
		checks, online, err := read()
		result.Refreshed = checksRefreshed{Checks: checks, Running: online, Err: err}
		if result.Err == nil && err != nil {
			result.Err = fmt.Errorf("feedback saved, but check health could not refresh: %w", err)
		}
		return result
	}
}
