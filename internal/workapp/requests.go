package workapp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gongahkia/hot-cross-buns/internal/filelock"
	"github.com/gongahkia/hot-cross-buns/internal/worksession"
)

func (m Model) retainsRequests() bool { return m.config.SessionStore != nil && m.conversation != "" }

func copyRequests(j worksession.RequestJournal) worksession.RequestJournal {
	j.Requests = append([]worksession.Request(nil), j.Requests...)
	for i := range j.Requests {
		j.Requests[i].Plan = j.Requests[i].Plan.Clone()
	}
	return j
}

func (m *Model) saveRequests(j worksession.RequestJournal) error {
	// Keep bounded terminal receipts for diagnosis. Pending work is never pruned.
	for len(j.Requests) > worksession.MaxRetainedRequests {
		removed := false
		for i, r := range j.Requests {
			if !r.Pending() && !r.AwaitingRecovery() {
				j.Requests = append(j.Requests[:i], j.Requests[i+1:]...)
				removed = true
				break
			}
		}
		if !removed {
			return errors.New("too many retained pending messages")
		}
	}
	next, err := m.config.SessionStore.SaveRequests(m.conversation, j)
	if err != nil {
		m.requestsIssue = "Couldn't save message state: " + err.Error()
		return errors.New(m.requestsIssue)
	}
	m.requests = next
	return nil
}

const requestsBusyIssue = "This chat is still working in another window of Hot Cross Buns. It opens here when that finishes."

func (m *Model) restoreRequests() {
	m.requests, m.activeRequest, m.nextRequest = worksession.RequestJournal{Version: 1}, "", ""
	m.requestsIssue, m.requestsRecovered = "", false
	if !m.retainsRequests() {
		return
	}
	j, err := m.config.SessionStore.LoadRequests(m.conversation)
	if err != nil {
		m.requestsIssue = "Couldn't restore messages: " + err.Error()
		return
	}
	m.requests = j
	lease, err := m.config.SessionStore.AcquireExecution(m.conversation)
	if err != nil {
		if errors.Is(err, filelock.ErrWouldBlock) {
			m.requestsIssue = requestsBusyIssue
		} else {
			m.requestsIssue = "Couldn't check interrupted work: " + err.Error()
		}
		return
	}
	defer lease.Close()
	changed := false
	for i := range j.Requests {
		r := &j.Requests[i]
		wasRunning := r.State == "running"
		// After a day away the person decides whether the task still makes sense.
		recent := time.Since(r.UpdatedAt) < 24*time.Hour
		if wasRunning {
			r.State, r.UpdatedAt = "interrupted", time.Now().UTC()
			r.Issue = "The session ended before completion was confirmed. Check retained work before sending again."
			changed = true
			if r.StopRequested {
				r.Issue = "The session disconnected while stopping this request. Check retained work before retrying."
			}
		}
		if r.Plan != nil {
			if r.State == "queued" && r.Plan.Phase == "revising" && r.Plan.Edit != nil {
				r.Plan = r.Plan.Clone()
				r.Plan.Phase, r.Plan.Edit.State = "review", "failed"
				if r.Plan.Content == nil || r.Plan.DrainingRun != "" {
					r.Plan.Phase, r.State = "interrupted", "interrupted"
				}
				r.Plan.Edit.Issue = "The session ended while preparing the revised plan. It will not replay automatically."
				r.Issue = r.Plan.Edit.Issue
				r.UpdatedAt = time.Now().UTC()
				changed = true
			}
			if r.State == "interrupted" || r.State == "queued" && r.Plan.Phase == "preparing" {
				r.Plan = r.Plan.Clone()
				r.Plan.Phase = "interrupted"
				r.State = "interrupted"
				r.UpdatedAt = time.Now().UTC()
				r.Issue = "Plan preparation or execution ended without a confirmed result. Review retained work and prepare a new plan; it will not replay automatically."
				changed = true
			}
			continue
		}
		if !r.Pending() {
			continue
		}
		var options RunOptions
		if err := json.Unmarshal(r.Options, &options); err != nil {
			m.requestsIssue = "Couldn't restore the settings of a retained message."
			return
		}
		item := m.restoredRequest(*r, options)
		item.autoResume = wasRunning && recent && item.resume && item.needs == ""
		item.recovered = true
		m.queue = append(m.queue, item)
		m.queueSequence = max(m.queueSequence, r.Edit)
	}
	if changed {
		if err := m.saveRequests(j); err != nil {
			for i := range m.queue {
				m.queue[i].autoResume = false
			}
		}
	}
	if m.requestsIssue == "" {
		for _, r := range m.requests.Requests {
			if r.Plan != nil && r.Plan.Edit != nil && r.Plan.Edit.State != "preparing" {
				m.publishPlanEditOutcome(r.ID)
			}
		}
	}
	m.requestsRecovered = len(m.queue) > 0
}

// recoveryPending reports whether a message restored after a restart is still
// waiting for the user, which pauses automatic sending of the queue.
func (m Model) recoveryPending() bool {
	if !m.requestsRecovered {
		return false
	}
	for _, item := range m.queue {
		if item.recovered {
			return true
		}
	}
	return false
}

func (m Model) restoredRequest(r worksession.Request, options RunOptions) queuedRun {
	item := queuedRun{id: r.Edit, prompt: r.Text, options: retainedRunOptions(options), requestID: r.ID, interrupted: r.State == "interrupted",
		resume: r.State == "interrupted" && !r.StopRequested && r.ExecutionBoundary != nil && m.config.CanResumeWork != nil && m.config.CanResumeWork(m.source, m.conversation, r.ID, r.Text)}
	if item.resume {
		item.needs = m.resumeNeeds(item.options)
	}
	return item
}

func (m Model) resumeNeeds(options RunOptions) string {
	if m.config.ResumeNeeds == nil {
		return ""
	}
	return m.config.ResumeNeeds(options)
}

// regrant gives an interrupted task the browser tabs or computer access the
// person has just reviewed, in place of the access that ended with the app.
func (m *Model) regrant(index int, review *BridgeBrowserReview) error {
	options := &m.queue[index].options
	if m.resumeNeeds(*options) == "browser" {
		if review == nil && m.options.BrowserSession != "" {
			review = &BridgeBrowserReview{SessionID: m.options.BrowserSession, Policy: m.options.BrowserPolicy}
		}
		if review == nil || m.config.Controls == nil {
			return errors.New("The browser tabs this task used are no longer shared. Share them again in Browser, then resume.")
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		screen, err := m.config.Controls(ctx, "browser", "grant", []string{review.SessionID, review.Policy})
		if err != nil || screen.BrowserGrant == nil || screen.BrowserGrant.SessionID != review.SessionID || screen.BrowserGrant.Policy != review.Policy {
			return errors.New("Browser access changed. Review the current tabs and sites, then resume.")
		}
		options.BrowserSession, options.BrowserPolicy = review.SessionID, review.Policy
		m.options.BrowserSession, m.options.BrowserPolicy = "", ""
	}
	if m.resumeNeeds(*options) == "desktop" {
		if m.options.DesktopSession == "" {
			return errors.New("The computer access this task used has ended. Grant it again in Computer, then resume.")
		}
		options.DesktopSession, options.DesktopPolicy = m.options.DesktopSession, m.options.DesktopPolicy
		m.options.DesktopSession, m.options.DesktopPolicy = "", ""
	}
	if m.resumeNeeds(*options) != "" {
		return errors.New("The access this task needs is not ready. Review it again, then resume.")
	}
	return nil
}

// rebindAccess lets the task run with the access regrant saved; without it the
// store refuses a task whose settings differ from the ones it started with.
func (m *Model) rebindAccess(id string) error {
	if !m.retainsRequests() {
		return nil
	}
	j := copyRequests(m.requests)
	for i := range j.Requests {
		if j.Requests[i].ID == id {
			if err := j.Requests[i].RebindOptions(); err != nil {
				return err
			}
			return m.saveRequests(j)
		}
	}
	return errors.New("the interrupted request is no longer saved")
}

func (m *Model) retainStopRequest() {
	if m.activeRequest == "" || !m.retainsRequests() {
		return
	}
	j := m.requests
	j.Requests = append([]worksession.Request(nil), j.Requests...)
	for i := range j.Requests {
		r := &j.Requests[i]
		if r.ID == m.activeRequest && r.State == "running" && r.Plan == nil {
			r.StopRequested, r.UpdatedAt = true, time.Now().UTC()
			_ = m.saveRequests(j)
			return
		}
	}
}

// persistQueue commits the whole edit/reorder/removal before exposing it. Its
// generation prevents stale controls in another window from restoring consumed
// messages. Captured options and upload references travel with each request.
func (m *Model) persistQueue(queue []queuedRun) error {
	if !m.retainsRequests() {
		m.queue = queue
		return nil
	}
	if m.requestsIssue != "" {
		return errors.New(m.requestsIssue)
	}
	j := copyRequests(m.requests)
	byID := map[string]worksession.Request{}
	for _, r := range j.Requests {
		byID[r.ID] = r
	}
	next := make([]worksession.Request, 0, len(queue))
	queue = append([]queuedRun(nil), queue...)
	for i := range queue {
		q := &queue[i]
		if prior, ok := byID[q.requestID]; ok && prior.Plan != nil {
			return errors.New("use the plan review controls for this task")
		}
		options, err := json.Marshal(retainedRunOptions(q.options))
		if err != nil {
			return err
		}
		r, exists := byID[q.requestID]
		if !exists {
			r, err = worksession.NewRequest(q.prompt, options, time.Now())
			if err != nil {
				return err
			}
			q.requestID = r.ID
			r.ClientID = m.submissionID
		}
		r.Text, r.Edit, r.Options, r.UpdatedAt = q.prompt, q.id, options, time.Now().UTC()
		next = append(next, r)
	}
	j.Requests = nil
	for _, r := range m.requests.Requests {
		if r.Plan != nil {
			j.Requests = append(j.Requests, r)
			continue
		}
		if r.State == "queued" || r.State == "interrupted" {
			kept := false
			for _, q := range queue {
				if q.requestID == r.ID {
					kept = true
					break
				}
			}
			if kept {
				continue
			}
			r.State, r.UpdatedAt = "discarded", time.Now().UTC()
		}
		j.Requests = append(j.Requests, r)
	}
	j.Requests = append(j.Requests, next...)
	if err := m.saveRequests(j); err != nil {
		return err
	}
	m.queue = queue
	return nil
}

func (m *Model) admitRun(prompt string, options RunOptions) (func(), error) {
	if !m.retainsRequests() {
		if options.PlanFirst {
			return nil, errors.New("plan-first execution requires durable request admission")
		}
		return func() {}, nil
	}
	if m.requestsIssue != "" {
		return nil, errors.New(m.requestsIssue)
	}
	lease, err := m.config.SessionStore.AcquireExecution(m.conversation)
	if err != nil {
		return nil, fmt.Errorf("this chat already has active work or cannot acquire ownership: %w", err)
	}
	release := func() { _ = lease.Close() }
	j := copyRequests(m.requests)
	index := -1
	for i, r := range j.Requests {
		if r.ID == m.nextRequest {
			index = i
			break
		}
	}
	if index < 0 {
		if m.nextRequest != "" {
			release()
			return nil, errors.New("this queued message has changed; reopen the chat")
		}
		pending := 0
		for _, r := range j.Requests {
			if r.Pending() {
				pending++
			}
		}
		if pending >= 17 {
			release()
			return nil, errors.New("review or remove a retained message before sending another")
		}
		data, err := json.Marshal(retainedRunOptions(options))
		if err != nil {
			release()
			return nil, err
		}
		r, err := worksession.NewRequest(prompt, data, time.Now())
		if err != nil {
			release()
			return nil, err
		}
		j.Requests = append(j.Requests, r)
		index = len(j.Requests) - 1
		j.Requests[index].ClientID = m.submissionID
	}
	retained := &j.Requests[index]
	var boundOptions RunOptions
	if json.Unmarshal(retained.Options, &boundOptions) != nil {
		release()
		return nil, errors.New("invalid retained request settings")
	}
	if retained.Plan != nil || options.PlanFirst || boundOptions.PlanFirst {
		if prompt != retained.Text {
			release()
			return nil, errors.New("reviewed task text changed; prepare a new plan")
		}
		if retained.Plan == nil || retained.State != "queued" {
			release()
			return nil, worksession.ErrPlanChanged
		}
		if err := m.config.SessionStore.CheckPlanDispatch(m.conversation, *retained); err != nil {
			release()
			return nil, err
		}
		if !reflect.DeepEqual(retainedRunOptions(options), retainedRunOptions(boundOptions)) {
			release()
			return nil, errors.New("reviewed task settings changed; prepare a new plan")
		}
		retained.Plan = retained.Plan.Clone()
		retained.Plan.Phase = "dispatching"
	}
	consumed := m.nextRequest
	if j.Requests[index].State == "interrupted" {
		prior := &j.Requests[index]
		// A resumed task reads its own receipts and is told what went through.
		if err := m.checkInterruptedActionReceipts(*prior); err != nil && !options.ResumeCheckpoint {
			release()
			return nil, err
		}
		if options.ResumeCheckpoint {
			if prior.StopRequested || prior.ExecutionBoundary == nil || prior.Text != prompt || m.config.CanResumeWork == nil ||
				!reflect.DeepEqual(retainedRunOptions(options), retainedRunOptions(boundOptions)) ||
				!m.config.CanResumeWork(m.source, m.conversation, prior.ID, prior.Text) {
				release()
				return nil, errors.New("the exact interrupted request or its checkpoint is unavailable")
			}
		} else {
			retry, err := worksession.NewRequest(prompt, prior.Options, time.Now())
			if err != nil {
				release()
				return nil, err
			}
			retry.RetryOf = prior.ID
			prior.State, prior.UpdatedAt = "retried", time.Now().UTC()
			j.Requests = append(j.Requests, retry)
			index = len(j.Requests) - 1
		}
	} else if options.ResumeCheckpoint {
		release()
		return nil, errors.New("select an interrupted request")
	}
	if j.Requests[index].Plan == nil && !options.ResumeCheckpoint {
		boundary, err := m.config.SessionStore.ExecutionBoundary(m.conversation, j.Requests[index])
		if err != nil {
			release()
			return nil, err
		}
		j.Requests[index].ExecutionBoundary = &boundary
	}
	j.Requests[index].State, j.Requests[index].UpdatedAt = "running", time.Now().UTC()
	if err := m.saveRequests(j); err != nil {
		release()
		return nil, err
	}
	m.activeRequest = j.Requests[index].ID
	for i, q := range m.queue {
		if q.requestID == consumed {
			m.queue = append(append([]queuedRun(nil), m.queue[:i]...), m.queue[i+1:]...)
			break
		}
	}
	m.nextRequest = ""
	return release, nil
}

func (m *Model) finishRequest(value runDone, stopped bool) {
	if !m.retainsRequests() || m.activeRequest == "" {
		return
	}
	j := copyRequests(m.requests)
	for i := range j.Requests {
		r := &j.Requests[i]
		if r.ID != m.activeRequest {
			continue
		}
		if r.Plan != nil && r.Plan.DrainingRun != "" {
			retained, err := m.config.SessionStore.RetainDrainedPlanRun(m.conversation, r.ID, r.Plan.Revision, r.Plan.Digest, m.lastWorkID, value.RevisionID)
			if err == nil {
				m.requests = retained
				m.activeRequest = ""
				return
			}
			r.Plan = r.Plan.Clone()
			r.State, r.Plan.Phase = "interrupted", "interrupted"
			r.Plan.Edit.State, r.Plan.Edit.Issue = "failed", "Could not verify the stopped execution and its remaining budget: "+err.Error()
			r.Issue = r.Plan.Edit.Issue
			r.WorkID, r.RevisionID = m.lastWorkID, value.RevisionID
			r.UpdatedAt = time.Now().UTC()
			_ = m.saveRequests(j)
			m.activeRequest = ""
			return
		}
		if value.ResumeRejected && !stopped {
			r.State, r.Issue, r.UpdatedAt = "interrupted", value.Error, time.Now().UTC()
			var options RunOptions
			if json.Unmarshal(r.Options, &options) == nil {
				item := m.restoredRequest(*r, options)
				item.resume = item.needs != ""
				m.queue = append([]queuedRun{item}, m.queue...)
			}
			break
		}
		r.Recovery = value.Recovery
		r.State = "completed"
		if value.Error != "" {
			r.State = "failed"
		}
		if stopped {
			r.State = "stopped"
		}
		if r.Plan != nil {
			r.Plan = r.Plan.Clone()
			if r.Plan.Approval != nil {
				r.Plan.Phase = "finished"
			} else {
				r.Plan.Phase = "interrupted"
			}
		}
		r.WorkID, r.RevisionID = m.lastWorkID, value.RevisionID
		r.UpdatedAt = time.Now().UTC()
		// Full model/provider errors remain in their existing evidence stores.
		// The admission receipt only needs a bounded diagnostic.
		r.Issue = value.Error
		if len(r.Issue) > 4096 {
			r.Issue = r.Issue[:4096]
		}
		break
	}
	_ = m.saveRequests(j)
	m.activeRequest = ""
}

func (m Model) runQueued(index int) (tea.Model, tea.Cmd) {
	next := m.queue[index]
	if m.retainsRequests() {
		m.nextRequest = next.requestID
	} else {
		m.queue = append(m.queue[:index], m.queue[index+1:]...)
	}
	m.home = false
	m.messages = append(m.messages, message{role: "You", text: next.prompt, createdAt: time.Now().UTC(), replyToUpdateID: next.options.ReplyToUpdateID})
	m.running = true
	m.status = "Working…"
	if next.options.ResumeCheckpoint {
		m.status = "Resuming work…"
	} else {
		next.options.PreviousArtifacts = m.previousArtifactPaths()
	}
	return m.startWork(m.source, m.conversation, next.prompt, next.options)
}

func (m *Model) admissionFailed(err error) {
	m.running = false
	m.bridgeNotice = "Message not sent: " + err.Error()
	if m.bridgeUploadResult != nil {
		m.bridgeUploadResult.Error = m.bridgeNotice
	}
	if m.bridgeQueueResult != nil {
		m.bridgeQueueResult.Error = m.bridgeNotice
	}
	if len(m.messages) > 0 && m.messages[len(m.messages)-1].role == "You" {
		m.messages = m.messages[:len(m.messages)-1]
	}
}
