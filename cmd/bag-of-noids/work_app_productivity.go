package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/gongahkia/bag-of-noids/internal/inbox"
	"github.com/gongahkia/bag-of-noids/internal/jobs"
	"github.com/gongahkia/bag-of-noids/internal/knowledge"
	"github.com/gongahkia/bag-of-noids/internal/workhome"
	"github.com/gongahkia/bag-of-noids/internal/workrun"
)

func attentionSections(ctx context.Context, stateDir string, online bool, now time.Time, limit int) ([]workhome.OverviewSection, error) {
	overview, err := workhome.ReadOverview(ctx, stateDir, online, now)
	if err != nil {
		return nil, err
	}
	sections := make([]workhome.OverviewSection, 0, 4)
	for _, section := range overview.Sections {
		switch section.ID {
		case "needs", "blocked", "delayed":
		case "next":
			section.ID, section.Title, section.Summary = "due", "Due now", ""
			var due []workhome.OverviewItem
			for _, item := range section.Items {
				if !item.At.IsZero() && !item.At.After(now) {
					due = append(due, item)
				}
			}
			section.Items, section.Total = due, len(due)
		default:
			continue
		}
		if len(section.Items) > limit {
			section.Items = section.Items[:limit]
		}
		// A workspace path is unnecessary for triaging a retained result.
		for i := range section.Items {
			section.Items[i].SourcePath = ""
		}
		sections = append(sections, section)
	}
	return sections, nil
}

func (c appController) inspectAttention(ctx context.Context, id string) (any, error) {
	if id != "" {
		store, err := inbox.Open(c.stateDir)
		if err != nil {
			return nil, err
		}
		entry, err := store.Load(id)
		if err != nil {
			return nil, err
		}
		return map[string]any{"id": entry.ID, "title": entry.Title, "summary": entry.Summary, "expected_version": entry.ResolutionVersion, "snoozed_until": entry.SnoozedUntil, "resolved_at": entry.ResolvedAt}, nil
	}
	online := jobSupervisorRequestAt(c.stateDir, "health", io.Discard) == nil
	sections, err := attentionSections(ctx, c.stateDir, online, time.Now(), 12)
	return map[string]any{"sections": sections, "supervisor_running": online}, err
}

func (c appController) prepareSnooze(change workrun.AppChange) (workrun.AppMutation, error) {
	if err := c.followupConversation(change.ConversationID); err != nil {
		return workrun.AppMutation{}, err
	}
	var input struct {
		ID      string    `json:"id"`
		Version *uint64   `json:"expected_version"`
		Until   time.Time `json:"until"`
	}
	if err := workrun.DecodeAppArguments(change.Value, &input); err != nil {
		return workrun.AppMutation{}, err
	}
	now := time.Now()
	if input.Version == nil || !input.Until.After(now) || input.Until.After(now.AddDate(1, 0, 0)) {
		return workrun.AppMutation{}, errors.New("inspect the exact update and choose a future snooze time within one year")
	}
	store, err := inbox.Open(c.stateDir)
	if err != nil {
		return workrun.AppMutation{}, err
	}
	entry, err := store.Load(input.ID)
	if err != nil {
		return workrun.AppMutation{}, err
	}
	if entry.ResolutionVersion != *input.Version || !entry.ResolvedAt.IsZero() {
		return workrun.AppMutation{}, errors.New("this update changed; inspect its current attention state")
	}
	preview := workrun.AppAgreement{Title: entry.Title, Action: "Snooze update", Lines: []string{"Until " + input.Until.Format(time.RFC1123Z), entry.Summary}}
	return workrun.AppMutation{Summary: "Snooze " + entry.Title, Preview: preview, Review: true, Apply: func(context.Context) (any, error) {
		item, err := store.SnoozeReviewed(input.ID, *input.Version, input.Until, time.Now())
		return map[string]any{"id": item.ID, "snoozed_until": item.SnoozedUntil}, err
	}}, nil
}

func (c appController) inspectRoutines(query workrun.AppQuery) (any, error) {
	if len(query.Examples) > 3 || (len(query.Examples) != 0 && query.ID == "") {
		return nil, errors.New("select one saved routine and up to three examples")
	}
	store, err := knowledge.Open(c.stateDir)
	if err != nil {
		return nil, err
	}
	if query.ID == "" {
		skills, err := store.ListSkills(false)
		if err != nil {
			return nil, err
		}
		routines := []map[string]any{}
		for _, skill := range skills {
			if strings.Contains(strings.ToLower(skill.ID+" "+skill.Title+" "+skill.Description), strings.ToLower(query.Query)) {
				routines = append(routines, map[string]any{"id": skill.ID, "title": skill.Title, "description": skill.Description, "enabled": skill.Enabled, "parameters": skill.Routine != nil && len(skill.Routine.Parameters) > 0})
			}
			if len(routines) == 30 {
				break
			}
		}
		return map[string]any{"routines": routines}, nil
	}
	skill, err := store.LoadSkill(query.ID)
	if err != nil {
		return nil, err
	}
	if skill.Routine == nil && len(query.Examples) > 0 {
		return nil, errors.New("this skill takes no parameters, so it has no examples to preview")
	}
	previews := []string{}
	for i, values := range query.Examples {
		expanded, err := skill.Routine.Expand(skill.Body, values)
		if err != nil {
			return nil, fmt.Errorf("example %d: %w", i+1, err)
		}
		previews = append(previews, expanded)
	}
	bindings, err := routineScheduleBindings(c.stateDir, skill.ID)
	if err != nil {
		return nil, err
	}
	return map[string]any{"id": skill.ID, "revision": skill.Revision(), "description": skill.Description, "body": skill.Body, "routine": skill.Routine, "enabled": skill.Enabled, "source_issue": skill.SourceIssue, "example_previews": previews, "schedules": bindings}, nil
}

func routineScheduleBindings(stateDir, id string) ([]string, error) {
	store, err := jobs.Open(stateDir)
	if err != nil {
		return nil, err
	}
	definitions, err := store.List()
	if err != nil {
		return nil, err
	}
	var bindings []string
	for _, definition := range definitions {
		if definition.Routine != nil && definition.Routine.Name == id {
			bindings = append(bindings, definition.ID)
		}
	}
	return bindings, nil
}

func (c appController) prepareRoutine(change workrun.AppChange) (workrun.AppMutation, error) {
	if err := c.followupConversation(change.ConversationID); err != nil {
		return workrun.AppMutation{}, err
	}
	var input struct {
		ID          string             `json:"id"`
		Revision    string             `json:"expected_revision"`
		Description *string            `json:"description,omitempty"`
		Body        *string            `json:"body,omitempty"`
		Routine     *knowledge.Routine `json:"routine,omitempty"`
	}
	if err := workrun.DecodeAppArguments(change.Value, &input); err != nil {
		return workrun.AppMutation{}, err
	}
	if input.Revision == "" || (input.Body == nil && input.Description == nil && input.Routine == nil) {
		return workrun.AppMutation{}, errors.New("inspect the current routine and specify what to edit")
	}
	store, err := knowledge.Open(c.stateDir)
	if err != nil {
		return workrun.AppMutation{}, err
	}
	current, err := store.LoadSkill(input.ID)
	if err != nil {
		return workrun.AppMutation{}, err
	}
	if current.Revision() != input.Revision || current.Routine == nil {
		return workrun.AppMutation{}, errors.New("routine changed; inspect its current revision before editing")
	}
	next := current
	if input.Description != nil {
		next.Description = strings.TrimSpace(*input.Description)
	}
	if input.Body != nil {
		next.Body = strings.TrimSpace(*input.Body)
	}
	if input.Routine != nil {
		input.Routine.CapturedFrom = current.Routine.CapturedFrom
		next.Routine = input.Routine
	}
	if err := next.Routine.Validate(next.Body); err != nil {
		return workrun.AppMutation{}, err
	}
	bindings, err := routineScheduleBindings(c.stateDir, input.ID)
	if err != nil {
		return workrun.AppMutation{}, err
	}
	preview := map[string]any{
		"action": "Edit saved routine", "id": current.ID, "before": current, "after": next,
		"pinned_schedules": bindings, "effect": "Existing schedules need separate review to use the new revision.",
	}
	return workrun.AppMutation{Summary: "Edit routine " + input.ID, Preview: preview, Review: true, Apply: func(context.Context) (any, error) {
		return store.UpdateRoutineReviewed(input.ID, input.Revision, input.Description, input.Body, input.Routine)
	}}, nil
}

func meetingWorkflow() map[string]any {
	return map[string]any{
		"prep":      "Use the requested meeting and selected calendar. For scheduled prep use before_meeting with the exact calendar and lead minutes. Use the same scheduled Work flow as any other responsibility. Ground the brief in the agenda and selected sources. Bring forward the last confirmed decisions, open commitments, changes and questions worth discussing when supported. Honor applicable saved preferences and label gaps.",
		"follow_up": "Use the user's selected notes or transcript. Draft decisions, unresolved questions, and actions with the owners and due dates explicitly recorded. Flag missing owners and dates. Present drafts in chat. For an external email or task, stage the exact recipients and fields for individual review. A calendar event or meeting note grants no send or write permission.",
	}
}

func executeAttentionDigest(ctx context.Context, stateDir string, attempt jobs.Attempt, now time.Time) jobs.Attempt {
	sections, err := attentionSections(ctx, stateDir, true, now, 4)
	attempt.FinishedAt = time.Now().UTC()
	if err != nil {
		attempt.Status, attempt.Error = "failed", err.Error()
		return attempt
	}
	var summary strings.Builder
	for _, section := range sections {
		if section.Total == 0 {
			continue
		}
		fmt.Fprintf(&summary, "%s (%d)\n", section.Title, section.Total)
		for _, item := range section.Items {
			if section.ID == "delayed" {
				fmt.Fprintf(&summary, "• %s: %s\n", item.Title, item.Detail)
			} else {
				fmt.Fprintf(&summary, "• %s\n", item.Title)
			}
		}
	}
	if summary.Len() == 0 {
		attempt.Status, attempt.Summary = "unchanged", "Nothing needs attention."
	} else {
		attempt.Status, attempt.Summary = "completed", boundedJobError(strings.TrimSpace(summary.String()))
	}
	return attempt
}
