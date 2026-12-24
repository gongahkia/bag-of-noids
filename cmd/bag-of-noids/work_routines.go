package main

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"

	"github.com/gongahkia/bag-of-noids/internal/jobs"
	"github.com/gongahkia/bag-of-noids/internal/knowledge"
	"github.com/gongahkia/bag-of-noids/internal/state"
	"github.com/gongahkia/bag-of-noids/internal/uisnapshot"
	"github.com/gongahkia/bag-of-noids/internal/workapp"
)

// routineControl is Settings → Skills: every saved skill with a switch, and one
// skill's page with its steps, which save as they are edited. Each change names
// the exact version it was shown for. (Code and saved files say "routine" for a
// skill that also has inputs and limits.)
func routineControl(ctx context.Context, stateDir, action string, args []string) (workapp.ControlScreen, error) {
	if err := ctx.Err(); err != nil {
		return workapp.ControlScreen{}, err
	}
	release, err := state.Guard(stateDir, false)
	if err != nil {
		return workapp.ControlScreen{}, err
	}
	defer release()
	store, err := knowledge.Open(stateDir)
	if err != nil {
		return workapp.ControlScreen{}, err
	}
	if action == "status" && len(args) == 0 {
		return skillList(store, "")
	}
	if want := map[string]int{"status": 1, "inspect": 1, "enable": 2, "disable": 2, "switch-on": 2, "switch-off": 2, "remove": 2, "set-steps": 3}[action]; want == 0 || len(args) != want {
		return workapp.ControlScreen{}, errors.New("open the skill again before changing it")
	}
	skill, err := store.LoadSkill(args[0])
	if err != nil {
		return workapp.ControlScreen{}, err
	}
	if len(args) > 1 && skill.Revision() != args[1] {
		return workapp.ControlScreen{}, errors.New("this skill changed; open it again")
	}
	notice := ""
	switch action {
	case "enable", "disable", "switch-on", "switch-off":
		on := action == "enable" || action == "switch-on"
		if skill, err = store.SetSkillEnabledReviewed(args[0], args[1], on); err != nil {
			return workapp.ControlScreen{}, err
		}
		if strings.HasPrefix(action, "switch") {
			return skillList(store, "")
		}
	case "set-steps":
		if strings.TrimSpace(args[2]) == strings.TrimSpace(skill.Body) {
			break
		}
		if skill.Routine != nil {
			skill, err = store.UpdateRoutineReviewed(args[0], args[1], nil, &args[2], nil)
		} else {
			skill, err = store.ReviewTextSkill("edit", args[0], args[1], skill.Title, args[2])
		}
		if err != nil {
			return workapp.ControlScreen{}, err
		}
		notice = "Saved."
	case "remove":
		if err := store.RemoveSkillReviewed(args[0], args[1]); err != nil {
			return workapp.ControlScreen{}, err
		}
		return skillList(store, "Removed "+skill.Title+".")
	}
	return skillPage(stateDir, skill, notice)
}

func skillList(store knowledge.Store, notice string) (workapp.ControlScreen, error) {
	skills, err := store.ListSkills(false)
	if err != nil {
		return workapp.ControlScreen{}, err
	}
	screen := workapp.ControlScreen{Panel: uisnapshot.Panel{Kind: "skills", Title: "Skills", Notice: notice}}
	for _, listed := range skills {
		skill, err := store.LoadSkill(listed.ID) // ListSkills omits the steps, which the revision covers
		if err != nil {
			return workapp.ControlScreen{}, err
		}
		detail := skill.Description
		if detail == skill.Title {
			detail = ""
		}
		if skill.SourceIssue != "" {
			detail = skill.SourceIssue
		}
		pin := []string{skill.ID, skill.Revision()}
		toggle := workapp.ControlAction{Group: "Switches", Identity: skill.ID, Label: "Switch on " + skill.Title, Action: "switch-on", Args: pin, State: "off"}
		if skill.Enabled {
			toggle.Label, toggle.Action, toggle.State = "Switch off "+skill.Title, "switch-off", "on"
		}
		screen.Actions = append(screen.Actions, workapp.ControlAction{Group: "Skills", Identity: skill.ID, Label: skill.Title, Detail: detail, Action: "inspect", Args: pin[:1]}, toggle)
	}
	screen.Actions = append(screen.Actions, workapp.ControlAction{Key: "R", Label: "Refresh", Action: "status"})
	return screen, nil
}

func skillPage(stateDir string, skill knowledge.Document, notice string) (workapp.ControlScreen, error) {
	pin := []string{skill.ID, skill.Revision()}
	toggle := workapp.ControlAction{Key: "E", Label: "Enable", Detail: "Off everywhere. Its steps stay.", Action: "enable", Args: pin, State: "off"}
	if skill.Enabled {
		toggle.Label, toggle.Action, toggle.State, toggle.Detail = "Disable", "disable", "on", "On in chats and scheduled runs."
		if skill.Routine != nil {
			toggle.Detail = "In chat, you review the steps before each run."
		}
	}
	editable := skill.Routine != nil && skill.Policy == nil && len(skill.Dependencies) == 0 && skill.SourceIssue == "" || skill.StandaloneSkill()
	panel := uisnapshot.Panel{Kind: "skills", Title: skill.Title, Notice: notice}
	if skill.Description != skill.Title {
		panel.Subtitle = skill.Description
	}
	if skill.SourceIssue != "" {
		panel.Blocks = append(panel.Blocks, uisnapshot.Block{Title: "Needs attention", Lines: []string{skill.SourceIssue}})
	}
	if r := skill.Routine; r != nil {
		var inputs []string
		for _, p := range r.Parameters {
			inputs = append(inputs, p.Name+": "+p.Description)
		}
		if len(inputs) > 0 {
			panel.Blocks = append(panel.Blocks, uisnapshot.Block{Title: "What it asks for", Lines: inputs})
		}
	}
	scheduled, err := skillRuns(stateDir, skill)
	if err != nil {
		return workapp.ControlScreen{}, err
	}
	if len(scheduled.now) > 0 {
		panel.Blocks = append(panel.Blocks, uisnapshot.Block{Title: "Scheduled runs", Lines: append(scheduled.now, "Editing the steps pauses these until you review them again.")})
	}
	if len(scheduled.paused) > 0 {
		panel.Blocks = append(panel.Blocks, uisnapshot.Block{Title: "Paused scheduled runs", Lines: append(scheduled.paused, "This skill was changed or switched off since you agreed to these. Ask in chat to use the new version.")})
	}
	screen := workapp.ControlScreen{Up: "Skills", Location: "skill:" + skill.ID, Panel: panel, Actions: []workapp.ControlAction{
		{Key: "B", Label: "All skills", Action: "status"}, toggle,
		{Group: "Words", Label: "What it does", Action: "set-steps", Args: pin, Inline: true, Fields: []workapp.ControlField{{Label: "What it does", Kind: "multiline", Value: skill.Body, Limit: knowledge.MaxSkillBytes, ReadOnly: !editable}}},
		{Label: "Remove skill", Action: "remove", Args: pin, Review: true, Description: "Remove “" + skill.Title + "” from every chat. Scheduled runs that use it stop. This cannot be undone."}}}
	return screen, nil
}

type skillSchedules struct{ now, paused []string }

// skillRuns names the scheduled runs of one skill: those on this version, and
// those waiting for a review because it changed or is off.
func skillRuns(stateDir string, skill knowledge.Document) (skillSchedules, error) {
	var found skillSchedules
	store, err := jobs.Open(stateDir)
	if err != nil {
		return found, err
	}
	definitions, err := store.List()
	if err != nil {
		return found, err
	}
	for _, definition := range definitions {
		if definition.Routine == nil || definition.Routine.Name != skill.ID || !definition.Enabled {
			continue
		}
		if definition.Routine.Revision == skill.Revision() {
			found.now = append(found.now, definition.Name)
		} else {
			found.paused = append(found.paused, definition.Name)
		}
	}
	slices.Sort(found.now)
	slices.Sort(found.paused)
	return found, nil
}

// skillTitles names the skill a scheduled run uses. A pinned version never
// changes its title, so each is read once.
func skillTitles(stateDir string) func(id, revision string) string {
	var known sync.Map
	return func(id, revision string) string {
		if title, ok := known.Load(id + revision); ok {
			return title.(string)
		}
		title := id
		if store, err := knowledge.Open(stateDir); err == nil {
			if skill, err := store.LoadSkill(id); err == nil && skill.Title != "" {
				title = skill.Title
			}
		}
		known.Store(id+revision, title)
		return title
	}
}
