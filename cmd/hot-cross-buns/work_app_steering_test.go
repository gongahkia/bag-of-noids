package main

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/gongahkia/hot-cross-buns/internal/jobs"
	"github.com/gongahkia/hot-cross-buns/internal/steering"
	"github.com/gongahkia/hot-cross-buns/internal/workrun"
)

func TestSteeringIsSavedListedUndoneAndReadByChecks(t *testing.T) {
	c := followupControllerForTest(t)
	change := func(value map[string]any) workrun.AppChange {
		raw, _ := json.Marshal(value)
		return workrun.AppChange{Setting: "steering", ConversationID: c.request.ConversationID, Value: raw}
	}
	mutation, err := c.Prepare(context.Background(), change(map[string]any{"action": "add", "text": "fewer notes about the Lantern mailing list"}))
	if err != nil || mutation.Review {
		t.Fatalf("mutation = %+v, %v", mutation, err)
	}
	saved, err := mutation.Apply(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	listed, err := c.Inspect(context.Background(), workrun.AppQuery{Topic: "steering", ConversationID: c.request.ConversationID})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(listed)
	if !strings.Contains(string(raw), "fewer notes about the Lantern mailing list") {
		t.Fatalf("listed = %s", raw)
	}
	request, err := preparedJobWorkRequest(jobs.Definition{Name: "Morning brief", Objective: "Brief me.", Timezone: "UTC", Schedule: "0 8 * * *"}, c.stateDir)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(request.System, "- fewer notes about the Lantern mailing list") || !strings.Contains(request.System, "Calendar clashes") {
		t.Fatalf("check prompt misses steering or clash guidance: %s", request.System)
	}
	entry := saved.(steering.Entry)
	undo, _ := c.Prepare(context.Background(), change(map[string]any{"action": "remove", "id": entry.ID}))
	if _, err := undo.Apply(context.Background()); err != nil {
		t.Fatal(err)
	}
	request, _ = preparedJobWorkRequest(jobs.Definition{Name: "Morning brief", Objective: "Brief me.", Timezone: "UTC", Schedule: "0 8 * * *"}, c.stateDir)
	if strings.Contains(request.System, "fewer notes about the Lantern mailing list") {
		t.Fatal("an undone preference still steers checks")
	}
}
