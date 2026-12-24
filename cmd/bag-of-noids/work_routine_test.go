package main

import (
	"context"
	"testing"

	"github.com/gongahkia/bag-of-noids/internal/action"
	"github.com/gongahkia/bag-of-noids/internal/artifact"
	"github.com/gongahkia/bag-of-noids/internal/jobs"
	"github.com/gongahkia/bag-of-noids/internal/knowledge"
	"github.com/gongahkia/bag-of-noids/internal/suggestion"
	"github.com/gongahkia/bag-of-noids/internal/workapp"
	"github.com/gongahkia/bag-of-noids/internal/workrun"
)

func TestAcceptedRoutineUsesExistingSkillStoreAndExactMetadata(t *testing.T) {
	state := t.TempDir()
	queue, _ := suggestion.Open(state)
	record, err := queue.Create(suggestion.Record{Kind: "skill", WorkID: "run-capture", SkillID: "brief", Description: "Prepare a brief", Body: "Read {{topic}} and verify dates.", Routine: &knowledge.Routine{Parameters: []knowledge.RoutineParameter{{Name: "topic", Description: "Topic"}}, Sources: []string{"Approved notes"}, Effects: []string{"read"}, MaxRequests: 4, MaxTokens: 8000, CapturedFrom: "run-capture"}})
	if err != nil {
		t.Fatal(err)
	}
	id, err := applySuggestion(state, record)
	if err != nil {
		t.Fatal(err)
	}
	store, _ := knowledge.Open(state)
	saved, err := store.LoadSkill(id)
	if err != nil || saved.Routine == nil || saved.Routine.CapturedFrom != "run-capture" {
		t.Fatal(saved, err)
	}
	if _, err = applySuggestion(state, record); err != nil {
		t.Fatal("exact accepted routine was not idempotent", err)
	}
	record.Routine.MaxRequests = 3
	if _, err = applySuggestion(state, record); err == nil {
		t.Fatal("a different routine silently replaced the accepted definition")
	}
}

func TestRoutineLibraryDisplaysActualProcedureAndPinsAvailabilityChanges(t *testing.T) {
	ctx := context.Background()
	state := t.TempDir()
	store, _ := knowledge.Open(state)
	skill, err := store.AddSkillWithRoutine("brief", "A reusable reading brief", "Read {{topic}}.\nVerify each date.", &knowledge.Routine{Parameters: []knowledge.RoutineParameter{{Name: "topic", Description: "Topic"}}, Effects: []string{"read"}, MaxRequests: 4, MaxTokens: 8000})
	if err != nil {
		t.Fatal(err)
	}
	list, err := routineControl(ctx, state, "status", nil)
	if err != nil {
		t.Fatal(err)
	}
	inspect := browserAction(t, list, "inspect")
	detail, err := routineControl(ctx, state, "inspect", inspect.Args)
	if err != nil {
		t.Fatal(err)
	}
	words := browserAction(t, detail, "set-steps")
	if detail.Up != "Skills" || words.Fields[0].Value != skill.Body || words.Fields[0].ReadOnly {
		t.Fatalf("the page does not show the steps as they are: %+v", detail)
	}
	disable := browserAction(t, detail, "disable")
	saved, err := routineControl(ctx, state, "set-steps", append(words.Args, "Read {{topic}} and verify sources."))
	if err != nil || browserAction(t, saved, "set-steps").Fields[0].Value != "Read {{topic}} and verify sources." {
		t.Fatalf("the steps were not saved in place: %+v %v", saved, err)
	}
	for _, stale := range []workapp.ControlAction{disable, browserAction(t, detail, "remove")} {
		if _, err = routineControl(ctx, state, stale.Action, stale.Args); err == nil {
			t.Fatalf("%s changed a version that was not shown", stale.Action)
		}
	}
	if remove := browserAction(t, saved, "remove"); !remove.Review {
		t.Fatal("removing a skill asks nothing")
	} else if _, err = routineControl(ctx, state, remove.Action, remove.Args); err != nil {
		t.Fatal(err)
	}
	if left, _ := store.ListSkills(false); len(left) != 0 {
		t.Fatal("the skill was not removed")
	}
}

func TestEditingASkillNamesTheScheduledRunsItPauses(t *testing.T) {
	state := t.TempDir()
	store, _ := knowledge.Open(state)
	skill, err := store.AddSkill("weekly-review", "Weekly review", "Look back over the week.")
	if err != nil {
		t.Fatal(err)
	}
	scheduled, err := jobs.Open(state)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := scheduled.CreateOnce(jobs.Definition{ID: "job-friday", Name: "Friday review", Objective: "Review my week", SourcePath: t.TempDir(), RefreshSnapshot: true, Mode: action.Inspect, Contract: artifact.InspectionContract(), Schedule: "0 16 * * 5", Timezone: "UTC", Enabled: true, Routine: &workrun.RoutineReference{Name: skill.ID, Revision: skill.Revision()}}); err != nil {
		t.Fatal(err)
	}
	page, err := skillPage(state, skill, "")
	if err != nil || len(page.Panel.Blocks) != 1 || page.Panel.Blocks[0].Title != "Scheduled runs" || page.Panel.Blocks[0].Lines[0] != "Friday review" {
		t.Fatalf("page = %+v %v", page.Panel, err)
	}
	page, err = routineControl(t.Context(), state, "set-steps", []string{skill.ID, skill.Revision(), "Look back over the month."})
	if err != nil || len(page.Panel.Blocks) != 1 || page.Panel.Blocks[0].Title != "Paused scheduled runs" {
		t.Fatalf("an edit did not say what it paused: %+v %v", page.Panel, err)
	}
}
