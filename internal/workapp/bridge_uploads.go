package workapp

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gongahkia/hot-cross-buns/internal/attachment"
)

type BridgeUploadSubmission struct {
	BrowserReview   *BridgeBrowserReview `json:"browser_review,omitempty"`
	PreferSteering  bool                 `json:"prefer_steering,omitempty"`
	QueueOnly       bool                 `json:"queue_only,omitempty"`
	PlanFirst       bool                 `json:"plan_first,omitempty"`
	ReplyToTaskID   string               `json:"reply_to_task_id,omitempty"`
	ReplyToUpdateID string               `json:"reply_to_update_id,omitempty"`
	RequestID       string               `json:"request_id"`
	Context         string               `json:"context"`
	Text            string               `json:"text"`
	Files           []string             `json:"files"`
	LocalReply      string               `json:"local_reply,omitempty"`
}

type BridgeBrowserReview struct {
	SessionID string `json:"session_id"`
	Policy    string `json:"policy"`
}
type BridgeUploadResult struct {
	RequestID string `json:"request_id"`
	Error     string `json:"error,omitempty"`
}

func (m Model) SubmitBridgeUploads(request BridgeUploadSubmission) (tea.Model, tea.Cmd) {
	m.bridgeUploadResult = &BridgeUploadResult{RequestID: request.RequestID}
	fail := func(text string) (tea.Model, tea.Cmd) { m.bridgeUploadResult.Error = text; return m, nil }
	chatContext := "workspace:"
	if !m.primary {
		chatContext += "topic:"
	}
	chatContext += m.source
	if m.conversation != "" {
		chatContext = "conversation:" + m.conversation
	}
	if request.Context != chatContext {
		return fail("The conversation changed. Review your attachments before sending.")
	}
	if request.RequestID == "" || len(request.RequestID) > 64 || len(request.Files) > attachment.MaxInputs || len(request.Text) > 128*1024 || len(request.Files) == 0 && strings.TrimSpace(request.Text) == "" {
		return fail("Invalid attachment request.")
	}
	if request.BrowserReview != nil && (request.LocalReply != "" || request.PreferSteering || request.QueueOnly || request.PlanFirst ||
		request.ReplyToTaskID != "" || request.ReplyToUpdateID != "" || len(request.Files) > 0 || m.running ||
		m.options.BrowserSession != "" || m.options.DesktopSession != "" || len(m.options.Attachments) > 0 || len(m.options.Uploads) > 0) {
		return fail("Finish the current task or pending selection in Hot Cross Buns before sending from the side panel.")
	}
	if request.LocalReply != "" {
		if !m.config.ManagedSessions || m.background || !m.retainsRequests() || len(request.LocalReply) > 4096 || len(request.Text) > 8192 ||
			len(request.Files) != 0 || request.QueueOnly || request.PlanFirst || request.PreferSteering || request.ReplyToTaskID != "" || request.ReplyToUpdateID != "" {
			return fail("This interface action could not be recorded in the current chat.")
		}
		if m.config.BeforeLocalCommand != nil {
			release, err := m.config.BeforeLocalCommand()
			if err != nil {
				return fail(err.Error())
			}
			defer release()
		}
		turn, err := m.config.SessionStore.AdmitDialogueReply(m.conversation, request.RequestID, request.Text, request.LocalReply, time.Now())
		if err != nil {
			return fail(err.Error())
		}
		m.rememberDialogue(turn)
		return m, nil
	}
	if m.models != nil || m.launcher || m.section != "" || m.pendingBundleAction != nil || m.bridgeExternal != nil || m.firstRun || m.config.Run == nil {
		return fail("Return to the conversation and choose a model before sending attachments.")
	}
	text := strings.TrimSpace(request.Text)
	if strings.HasPrefix(text, "/") || text == "exit" {
		return fail("Send attachments with a message, rather than a command.")
	}
	if text == "" {
		text = "Please take a look at the attached files."
	}
	// Maintenance cannot delete an aged input between validation and either
	// Work or dialogue admission. The asynchronous run has its own data guard.
	if m.config.BeforeLocalCommand != nil {
		release, err := m.config.BeforeLocalCommand()
		if err != nil {
			return fail(err.Error())
		}
		defer release()
	}
	if retained, err := m.retryDialogueAdmission(request, text); err != nil {
		return fail("Couldn't confirm the retained message: " + err.Error())
	} else if retained {
		return m, nil
	}
	// A transport retry acknowledges the original admission rather than creating
	// a second task. The client retains this identity until it sees acceptance.
	for _, retained := range m.requests.Requests {
		if retained.ClientID != request.RequestID {
			continue
		}
		var options RunOptions
		if json.Unmarshal(retained.OriginalAdmissionOptions(), &options) != nil || retained.Text != text || options.ReplyToUpdateID != request.ReplyToUpdateID || options.ReplyToTaskID != request.ReplyToTaskID || options.PlanFirst != request.PlanFirst || !slices.Equal(options.Uploads, request.Files) {
			return fail("This message identity was already used. Review the retained request before sending a different message.")
		}
		return m, nil
	}
	if err := m.refreshConversationPreferences(); err != nil {
		return fail(err.Error())
	}
	if !m.running {
		previous := m.modelStatus
		m.refreshModelStatus()
		if previous.Provider != m.modelStatus.Provider || previous.Model != m.modelStatus.Model {
			return fail("The selected model changed. Review the model picker before sending again.")
		}
		if issue := m.composerModelIssue(); issue != "" {
			return fail(issue)
		}
	}
	if m.running && (request.QueueOnly || !m.conversationActive()) && len(m.queue) >= 16 {
		return fail("The queue is full. Remove a message before adding another.")
	}
	seen := map[string]bool{}
	if request.ReplyToTaskID != "" {
		valid := false
		for _, task := range m.conversationTasks() {
			valid = valid || task.ID == request.ReplyToTaskID
		}
		if !m.primary || !valid || request.QueueOnly {
			return fail("This task is no longer available in HCB; inspect its current details before replying.")
		}
	}
	if err := m.validateUpdateReply(request.ReplyToUpdateID); err != nil {
		return fail(err.Error())
	}
	for _, id := range request.Files {
		if !attachment.ValidUploadID(id) || seen[id] {
			return fail("Invalid attachment selection.")
		}
		seen[id] = true
	}
	if len(request.Files) > 0 && m.config.ValidateUploads == nil {
		return fail("Attachments are unavailable in this build.")
	}
	if len(request.Files) > 0 {
		if err := m.config.ValidateUploads(m.source, m.options.Attachments, request.Files); err != nil {
			return fail(fmt.Sprintf("Couldn’t attach these files: %v", err))
		}
	}
	if review := request.BrowserReview; review != nil && (review.SessionID != "" || review.Policy != "") {
		if review.SessionID == "" || review.Policy == "" || m.config.Controls == nil {
			return fail("Review the extension tabs and site access again.")
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		screen, err := m.config.Controls(ctx, "browser", "link-grant", []string{review.SessionID, review.Policy})
		if err != nil || screen.BrowserGrant == nil || screen.BrowserGrant.SessionID != review.SessionID || screen.BrowserGrant.Policy != review.Policy {
			return fail("Browser access changed. Review the current tabs and sites before sending.")
		}
		m.options.BrowserSession, m.options.BrowserPolicy = review.SessionID, review.Policy
		next, cmd := m.submitBridgeText(request, text)
		// Failed admissions must not arm an unrelated future message.
		updated := next.(Model)
		updated.options.BrowserSession, updated.options.BrowserPolicy = "", ""
		return updated, cmd
	}
	return m.submitBridgeText(request, text)
}

func (m Model) submitBridgeText(request BridgeUploadSubmission, text string) (tea.Model, tea.Cmd) {
	if (m.conversationActive() || m.canQuickAcknowledge(request, text)) && !request.QueueOnly {
		return m.admitConversation(request, text)
	}
	oldPlanFirst := m.options.PlanFirst
	m.options.PlanFirst = request.PlanFirst
	m.options.Uploads = append([]string(nil), request.Files...)
	m.submissionID = request.RequestID
	m.submissionReply = request.ReplyToUpdateID
	next, command := m.SubmitText(text)
	m = next.(Model)
	m.options.PlanFirst = oldPlanFirst
	m.submissionID = ""
	m.submissionReply = ""
	return m, command
}

func uploadNames(ids []string) []string {
	names := make([]string, 0, len(ids))
	for _, id := range ids {
		names = append(names, filepath.Base(id))
	}
	return names
}
