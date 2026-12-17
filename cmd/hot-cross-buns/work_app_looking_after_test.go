package main

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/gongahkia/hot-cross-buns/internal/workrun"
)

func TestLookingAfterListsEverythingInOneRead(t *testing.T) {
	c := followupControllerForTest(t)
	requireSchedule(t, c, createScheduleValue(), "once")
	result, err := c.Inspect(context.Background(), workrun.AppQuery{Topic: "looking_after", ConversationID: c.request.ConversationID})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(result)
	text := string(raw)
	for _, want := range []string{"Garden reminder", `"followups"`, `"attention"`, "how_to_stop", `\"setting\":\"schedule\"`} {
		if !strings.Contains(text, want) {
			t.Errorf("looking_after misses %s: %s", want, text)
		}
	}
}
