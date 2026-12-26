package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/gongahkia/bag-of-noids/internal/action"
	"github.com/gongahkia/bag-of-noids/internal/agent"
	"github.com/gongahkia/bag-of-noids/internal/artifact"
	"github.com/gongahkia/bag-of-noids/internal/jobs"
	"github.com/gongahkia/bag-of-noids/internal/scheduleaccess"
	"github.com/gongahkia/bag-of-noids/internal/tools"
	"github.com/gongahkia/bag-of-noids/internal/workhome"
	"github.com/gongahkia/bag-of-noids/internal/workrun"
)

type scheduleChange struct {
	AttentionDigest     *bool                     `json:"attention_digest,omitempty"`
	PersonalContext     *bool                     `json:"personal_context,omitempty"`
	AccountTrigger      *jobs.AccountTrigger      `json:"account_trigger,omitempty"`
	ClearAccountTrigger bool                      `json:"clear_account_trigger,omitempty"`
	ClearRoutine        bool                      `json:"clear_routine,omitempty"`
	Trigger             *jobs.EventTrigger        `json:"trigger,omitempty"`
	ConnectorIDs        *[]string                 `json:"connector_ids,omitempty"`
	ReadOperations      *map[string][]string      `json:"read_operations,omitempty"`
	Mode                *action.Mode              `json:"mode,omitempty"`
	Limits              *agent.Limits             `json:"limits,omitempty"`
	Routine             *workrun.RoutineReference `json:"routine,omitempty"`
	AlertWhen           *string                   `json:"alert_when,omitempty"`
	WatchURL            *string                   `json:"watch_url,omitempty"`
	Artifact            *string                   `json:"artifact,omitempty"`
	Action              string                    `json:"action"`
	ID                  string                    `json:"id,omitempty"`
	ExpectedDigest      string                    `json:"expected_digest,omitempty"`
	Title               *string                   `json:"title,omitempty"`
	Prompt              *string                   `json:"prompt,omitempty"`
	Cron                *string                   `json:"cron,omitempty"`
	RunAt               *string                   `json:"run_at,omitempty"`
	Timezone            *string                   `json:"timezone,omitempty"`
	StartsAt            *string                   `json:"starts_at,omitempty"`
	EndsAt              *string                   `json:"ends_at,omitempty"`
	Missed              *string                   `json:"missed,omitempty"`
}
type scheduleView struct {
	AttentionDigest bool                      `json:"attention_digest,omitempty"`
	PersonalContext bool                      `json:"personal_context,omitempty"`
	RecentUpdates   bool                      `json:"recent_task_updates,omitempty"`
	AccountTrigger  *jobs.AccountTrigger      `json:"account_trigger,omitempty"`
	AccountResult   string                    `json:"account_result,omitempty"`
	Trigger         *jobs.EventTrigger        `json:"trigger,omitempty"`
	ConnectorIDs    []string                  `json:"connector_ids,omitempty"`
	ReadOperations  map[string][]string       `json:"read_operations,omitempty"`
	Routine         *workrun.RoutineReference `json:"routine,omitempty"`
	Mode            action.Mode               `json:"mode"`
	Limits          agent.Limits              `json:"limits"`
	AlertWhen       string                    `json:"alert_when,omitempty"`
	WatchURL        string                    `json:"watch_url,omitempty"`
	Artifacts       []artifact.Requirement    `json:"artifacts,omitempty"`
	Provider        string                    `json:"provider,omitempty"`
	Model           string                    `json:"model,omitempty"`
	ID              string                    `json:"id"`
	Digest          string                    `json:"expected_digest"`
	Title           string                    `json:"title"`
	Prompt          string                    `json:"prompt"`
	PromptTruncated bool                      `json:"prompt_truncated,omitempty"`
	Kind            string                    `json:"kind"`
	Timing          string                    `json:"timing"`
	Timezone        string                    `json:"timezone"`
	State           string                    `json:"state"`
	Enabled         bool                      `json:"enabled"`
	NextDue         time.Time                 `json:"next_due,omitzero"`
	Upcoming        []time.Time               `json:"upcoming"`
	Issue           string                    `json:"issue,omitempty"`
	Origin          string                    `json:"origin_conversation_id,omitempty"`
	Source          string                    `json:"source"`
}

func projectSchedule(check workhome.Check, full bool) scheduleView {
	d := check.Definition
	digest, _ := d.PolicyDigest()
	prompt := d.Objective
	truncated := !full && len(prompt) > 240
	if truncated {
		prompt = boundedIntroduction(prompt, 240)
	}
	upcoming, _ := d.Upcoming(time.Now(), 3)
	if check.AccountResult != "" {
		upcoming = nil
	}
	return scheduleView{AttentionDigest: d.AttentionDigest, PersonalContext: d.PersonalContext, RecentUpdates: d.RecentUpdates, AccountTrigger: d.AccountTrigger, AccountResult: boundedIntroduction(check.AccountResult, 512), Trigger: d.Trigger, ConnectorIDs: d.ConnectorIDs, ReadOperations: d.ReadOperations, Routine: d.Routine, Mode: d.Mode, Limits: d.Limits, AlertWhen: d.AlertWhen, WatchURL: d.WatchURL, Artifacts: d.Contract.Artifacts, Upcoming: upcoming, Provider: d.Provider, Model: d.Model, ID: d.ID, Digest: digest, Title: d.Name, Prompt: prompt, PromptTruncated: truncated, Kind: d.ScheduleKind(), Timing: d.Timing(), Timezone: d.Timezone, State: check.State, Enabled: d.Enabled, NextDue: check.NextDue, Issue: check.Issue, Origin: d.OriginConversationID, Source: d.SourcePath}
}
func (c appController) inspectSchedules(query workrun.AppQuery) (any, error) {
	if err := c.followupConversation(query.ConversationID); err != nil {
		return nil, err
	}
	if query.Page < 0 || query.Page > 1000 || len(query.Query) > 256 {
		return nil, errors.New("use a schedule search up to 256 bytes and a page between 1 and 1000")
	}
	checks, online, err := readFollowupChecks(c.stateDir)
	if err != nil {
		return nil, err
	}
	policyStore, err := scheduleaccess.Open(c.stateDir)
	if err != nil {
		return nil, err
	}
	policy, err := policyStore.Get()
	if err != nil {
		return nil, err
	}
	page := max(1, query.Page)
	items := []scheduleView{}
	matched := 0
	for _, check := range checks {
		if query.ID != "" && check.ID != query.ID {
			continue
		}
		if query.Query != "" && !strings.Contains(strings.ToLower(check.Definition.Name+" "+check.ID), strings.ToLower(query.Query)) {
			continue
		}
		matched++
		if query.ID == "" && (matched <= (page-1)*50 || len(items) == 50) {
			continue
		}
		items = append(items, projectSchedule(check, query.ID != ""))
	}
	if query.ID != "" && len(items) == 0 {
		return nil, errors.New("that schedule no longer exists; list schedules again")
	}
	mode := "ask"
	if policy.Always {
		mode = "always"
	}
	return map[string]any{"tasks": items, "total": len(checks), "matched": matched, "page": page, "pages": max(1, (matched+49)/50), "supervisor_running": online, "management_permission": mode, "note": "All saved schedules in this local profile. Inspect an exact id for its complete prompt and expected_digest before editing or canceling. A due time does not mean an offline task ran. Scheduling permission grants no file, account or external-action access."}, nil
}

func (c appController) withSchedulingPermission(m workrun.AppMutation, review scheduleaccess.Review) (workrun.AppMutation, error) {
	store, err := scheduleaccess.Open(c.stateDir)
	if err != nil {
		return workrun.AppMutation{}, err
	}
	policy, err := store.Get()
	if err != nil {
		return workrun.AppMutation{}, err
	}
	apply := m.Apply
	m.Review = m.Review || !policy.Always
	m.ScheduleReview = &review
	m.ApplySchedule = func(ctx context.Context, choice string) (any, error) {
		if m.Review && !scheduleaccess.ValidChoice(choice) {
			return nil, errors.New("this schedule change requires an explicit decision")
		}
		return store.Apply(ctx, policy.Revision, choice, func() (any, error) { return apply(ctx) })
	}
	return m, nil
}

func (c appController) prepareSchedule(ctx context.Context, change workrun.AppChange) (workrun.AppMutation, error) {
	if err := ctx.Err(); err != nil {
		return workrun.AppMutation{}, err
	}
	if c.request == nil || !c.request.ForegroundApp {
		return workrun.AppMutation{}, errors.New("schedule management requires a foreground Noids conversation")
	}
	if err := c.followupConversation(change.ConversationID); err != nil {
		return workrun.AppMutation{}, err
	}
	var v scheduleChange
	if err := workrun.DecodeAppArguments(change.Value, &v); err != nil {
		return workrun.AppMutation{}, err
	}
	if v.Action != "create" && v.Action != "edit" && v.Action != "pause" && v.Action != "resume" && v.Action != "cancel" {
		return workrun.AppMutation{}, errors.New("schedule action must be create, edit, pause, resume or cancel")
	}
	store, err := jobs.Open(c.stateDir)
	if err != nil {
		return workrun.AppMutation{}, err
	}
	settings, err := c.settings.Load()
	if err != nil {
		return workrun.AppMutation{}, err
	}
	now := time.Now().UTC()
	var next jobs.Definition
	if v.Action == "create" {
		if v.ID != "" || v.ExpectedDigest != "" || v.Title == nil || v.Prompt == nil {
			return workrun.AppMutation{}, errors.New("new schedules require title, prompt and timing; do not supply an existing id")
		}
		identity := c.request.RunID
		if identity == "" {
			var random [16]byte
			if _, err := rand.Read(random[:]); err != nil {
				return workrun.AppMutation{}, err
			}
			identity = fmt.Sprintf("%x", random)
		}
		var canonical any
		if err := json.Unmarshal(change.Value, &canonical); err != nil {
			return workrun.AppMutation{}, err
		}
		payload, _ := json.Marshal(canonical)
		digest := sha256.Sum256([]byte(identity + "\n" + change.ConversationID + "\n" + string(payload)))
		next = jobs.Definition{Version: jobs.Version, ID: fmt.Sprintf("job-chat-%x", digest[:16]), Name: strings.TrimSpace(*v.Title), Objective: strings.TrimSpace(*v.Prompt), Enabled: true, SourcePath: filepath.Clean(c.request.SourcePath), OriginConversationID: change.ConversationID, Timezone: settings.JobDefaults.Timezone, Missed: "run_once", Limits: agent.Limits{ModelRequests: 32, Tokens: 100000, WallSeconds: 300}, Mode: action.Inspect, Contract: artifact.InspectionContract(), MaxSteps: 24, Provider: settings.Defaults.Provider, Model: settings.Defaults.Model, RefreshSnapshot: true, CreatedAt: now, UpdatedAt: now}
		if change.Reminder {
			next.Reminder = true
			next.Provider, next.Model = "", ""
			next.RefreshSnapshot = false
		}
		if v.Cron == nil && v.RunAt == nil && v.Trigger == nil && v.AccountTrigger == nil {
			return workrun.AppMutation{}, errors.New("choose a future run_at, recurring cron, or explicit event trigger")
		}
	} else {
		if v.ID == "" || v.ExpectedDigest == "" {
			return workrun.AppMutation{}, errors.New("inspect the exact schedule id and expected_digest first")
		}
		next, err = store.Load(v.ID)
		if err != nil {
			return workrun.AppMutation{}, err
		}
		digest, _ := next.PolicyDigest()
		if digest != v.ExpectedDigest {
			return workrun.AppMutation{}, errors.New("this schedule changed; inspect its current agreement")
		}
	}
	accessChanged := v.AttentionDigest != nil || v.PersonalContext != nil || v.AccountTrigger != nil || v.ClearAccountTrigger || v.ConnectorIDs != nil || v.ReadOperations != nil || v.Mode != nil || v.Limits != nil || v.Routine != nil || v.ClearRoutine || v.WatchURL != nil || v.Artifact != nil
	changes := v.Trigger != nil || accessChanged || v.AlertWhen != nil || v.Title != nil || v.Prompt != nil || v.Cron != nil || v.RunAt != nil || v.Timezone != nil || v.StartsAt != nil || v.EndsAt != nil || v.Missed != nil
	if v.Action == "edit" && !changes {
		return workrun.AppMutation{}, errors.New("specify the fields to edit")
	}
	if v.Action != "create" && v.Action != "edit" && changes {
		return workrun.AppMutation{}, errors.New("pause, resume and cancel accept only id and expected_digest")
	}
	if v.AttentionDigest != nil {
		next.AttentionDigest = *v.AttentionDigest
	}
	if v.PersonalContext != nil {
		next.PersonalContext = *v.PersonalContext
	}
	if v.ClearAccountTrigger {
		if v.AccountTrigger != nil {
			return workrun.AppMutation{}, errors.New("choose an account trigger or clear it")
		}
		if v.Cron == nil && v.RunAt == nil && v.Trigger == nil {
			return workrun.AppMutation{}, errors.New("choose new timing when converting this account trigger, or cancel the schedule to stop it")
		}
		next.AccountTrigger = nil
	}
	if v.AccountTrigger != nil {
		if v.RunAt != nil || v.Trigger != nil {
			return workrun.AppMutation{}, errors.New("account triggers use a recurring poll")
		}
		if err := c.bindAccountTrigger(&next, &v, now); err != nil {
			return workrun.AppMutation{}, err
		}
	}
	if v.AlertWhen != nil {
		next.AlertWhen = strings.TrimSpace(*v.AlertWhen)
	}
	if v.WatchURL != nil {
		next.WatchURL = strings.TrimSpace(*v.WatchURL)
		if next.WatchURL != "" {
			next.WatchURL, err = tools.PublicHTTPURL(next.WatchURL)
			if err != nil {
				return workrun.AppMutation{}, errors.New("choose an exact public HTTPS page to watch")
			}
		}
	}
	if v.Title != nil {
		next.Name = strings.TrimSpace(*v.Title)
	}
	if v.Prompt != nil {
		next.Objective = strings.TrimSpace(*v.Prompt)
	}
	if v.Trigger != nil {
		if v.Cron != nil || v.RunAt != nil {
			return workrun.AppMutation{}, errors.New("choose an event trigger or a timer")
		}
		next.Trigger, next.Schedule, next.RunAt = v.Trigger, "", time.Time{}
	}
	if v.Cron != nil || v.RunAt != nil {
		next.Trigger = nil
	}
	if v.Cron != nil && v.RunAt != nil {
		return workrun.AppMutation{}, errors.New("choose either run_at or cron, not both")
	}
	if v.Cron != nil {
		next.Schedule = strings.TrimSpace(*v.Cron)
		next.RunAt = time.Time{}
	}
	if v.RunAt != nil {
		next.RunAt, err = time.Parse(time.RFC3339, *v.RunAt)
		if err != nil {
			return workrun.AppMutation{}, errors.New("run_at must include a date, time and explicit timezone offset")
		}
		next.Schedule = ""
		if !next.RunAt.After(now.Truncate(time.Minute)) {
			return workrun.AppMutation{}, errors.New("choose a future minute for this one-time task")
		}
	}
	if v.Timezone != nil {
		next.Timezone = *v.Timezone
	}
	if v.Missed != nil {
		next.Missed = *v.Missed
	}
	if v.StartsAt != nil {
		next.StartsAt = time.Time{}
		if *v.StartsAt != "" {
			next.StartsAt, err = time.Parse(time.RFC3339, *v.StartsAt)
			if err != nil {
				return workrun.AppMutation{}, errors.New("starts_at must include an explicit timezone offset")
			}
		}
	}
	if v.EndsAt != nil {
		next.EndsAt = time.Time{}
		if *v.EndsAt != "" {
			next.EndsAt, err = time.Parse(time.RFC3339, *v.EndsAt)
			if err != nil {
				return workrun.AppMutation{}, errors.New("ends_at must include an explicit timezone offset")
			}
		}
	}
	if v.Action == "pause" {
		next.Enabled = false
	}
	if v.Action == "resume" {
		next.Enabled = true
	}
	if next.Enabled && next.Expired(now) && v.Action != "cancel" {
		return workrun.AppMutation{}, errors.New("this task ended; choose a future end date before resuming")
	}
	if v.Action == "resume" && !next.RunAt.IsZero() && !next.RunAt.After(now) && !next.LastScheduledAt.Before(next.RunAt) {
		return workrun.AppMutation{}, errors.New("this one-time task already has an execution attempt; inspect its result or edit run_at to schedule another occurrence")
	}
	if len(next.Objective) > 8192 && v.Prompt != nil {
		return workrun.AppMutation{}, errors.New("keep a scheduled prompt within 8192 bytes")
	}
	// Earlier reviews allowed only the last result. Ordinary edits cannot widen them.
	if !next.PersonalContext || next.AlertWhen == "" || next.Schedule == "" && next.Trigger == nil {
		next.RecentUpdates = false
	} else if v.PersonalContext != nil {
		next.RecentUpdates = true
	}
	accessLines, accessRevision, err := c.prepareScheduledAccess(ctx, &next, v)
	if err != nil {
		return workrun.AppMutation{}, err
	}
	if err := next.Validate(); err != nil {
		return workrun.AppMutation{}, err
	}
	lines := []string{"When: " + next.Timing()}
	if next.Reminder {
		lines = append(lines, "Reminder: "+next.Objective, "Delivery: Your Bag of Noids inbox.")
		if next.Missed == "run_once" {
			lines = append(lines, "If Noids is offline: Deliver once when it returns.")
		} else {
			lines = append(lines, "If Noids is offline: Skip the missed reminder.")
		}
	} else if next.AttentionDigest {
		lines = append(lines, "Delivery: This chat’s Bag of Noids updates.", "Sources: Local reviews, unread updates, due work and blockers. Empty digests stay quiet. No model calls or account reads.")
	} else {
		lines = append(lines, "Prompt: "+next.Objective, "Workspace: "+next.SourcePath, "Missed runs: "+missedCheckLabel(next.Missed), fmt.Sprintf("Limits: Up to %d work steps per run. Existing task budgets, accounts and permissions stay in force.", next.MaxSteps))
		upcoming, _ := next.Upcoming(now, 3)
		location, _ := time.LoadLocation(next.Timezone)
		for i, at := range upcoming {
			lines = append(lines, fmt.Sprintf("Upcoming %d: %s", i+1, at.In(location).Format("Mon Jan 2, 2006 at 3:04 PM MST")))
		}
		lines = append(lines, accessLines...)
		if next.PersonalContext {
			history := "the last result of this task"
			if next.RecentUpdates {
				history += " and up to three recent inbox updates from this task"
			}
			lines = append(lines, "Personal context: The selected model can use applicable saved preferences, relevant saved context and "+history+". When the task is triggered by a source, its observed labels can guide local recall. Source and account access still follow this agreement.")
		}
		if next.AccountTrigger != nil {
			target, _ := json.Marshal(next.AccountTrigger)
			lines = append(lines, "Account trigger: "+string(target), "The scheduler checks this exact source. Unchanged observations stay quiet. Any resulting external action needs foreground review.")
		}
		if next.WatchURL != "" {
			lines = append(lines, "Web page: "+next.WatchURL, "Bag of Noids checks this page on the saved schedule. Identical captures stay quiet without a model call.")
		}
		modelLabel := strings.Trim(next.Provider+"/"+next.Model, "/")
		if modelLabel == "" {
			modelLabel = "Profile default"
		}
		lines = append(lines, "Model: "+modelLabel)
	}
	if v.Action != "create" {
		lines = append([]string{"Task: " + next.ID, "Scope: this saved task only. Run history and the original chat are retained."}, lines...)
	}
	if v.Action == "pause" || v.Action == "cancel" {
		lines = append(lines, "Future runs stop. An already-started run may finish.")
	}
	apply := func(ctx context.Context) (any, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if err := c.followupConversation(change.ConversationID); err != nil {
			return nil, err
		}
		if v.Action == "create" && v.RunAt != nil {
			next.RunAt = onceApproved(next.RunAt, time.Now())
		}
		if v.RunAt != nil && !next.RunAt.After(time.Now()) {
			return nil, errors.New("the reviewed time has passed; choose a new time")
		}
		fresh := next
		_, currentAccess, err := c.prepareScheduledAccess(ctx, &fresh, v)
		if err != nil || currentAccess != accessRevision {
			return nil, errors.New("scheduled access or routine changed during review; inspect and review again")
		}
		var saved jobs.Definition
		switch v.Action {
		case "create":
			saved, err = store.CreateOnce(next)
		case "cancel":
			err = store.RemoveReviewed(next.ID, v.ExpectedDigest)
		default:
			saved, err = store.SaveReviewed(next, v.ExpectedDigest)
		}
		if err != nil {
			return nil, err
		}
		if v.Action == "cancel" {
			return map[string]any{"id": next.ID, "canceled": true, "note": "Future runs canceled. History and the original chat remain. A current run may finish."}, nil
		}
		checks, online, err := readFollowupChecks(c.stateDir)
		if err != nil {
			return map[string]any{"saved": true, "id": saved.ID, "availability": "unknown", "issue": err.Error()}, nil
		}
		for _, check := range checks {
			if check.ID == saved.ID {
				return map[string]any{"saved": true, "task": projectSchedule(check, true), "supervisor_running": online}, nil
			}
		}
		return map[string]any{"saved": true, "id": saved.ID, "note": "Saved; refresh Scheduled runs for its current state."}, nil
	}
	return c.withSchedulingPermission(workrun.AppMutation{Review: next.Reminder || accessChanged || v.Trigger != nil, Summary: scheduleSummaries[v.Action] + next.Name, Apply: apply}, scheduleaccess.Review{Action: v.Action, Title: next.Name, Lines: lines})
}

// scheduleSummaries say what happened to a scheduled run, before the run's name.
var scheduleSummaries = map[string]string{"create": "Scheduled: ", "edit": "Changed: ", "pause": "Paused: ", "resume": "Resumed: ", "cancel": "Stopped: "}

// onceApproved moves a one-time run that came due while its card waited for a
// yes to the next minute, so "in one minute" is not asked again and again.
// More than an hour late, the time is left alone and has to be chosen again.
func onceApproved(at, now time.Time) time.Time {
	if at.After(now) || now.Sub(at) > time.Hour {
		return at
	}
	return now.Truncate(time.Minute).Add(time.Minute).In(at.Location())
}
