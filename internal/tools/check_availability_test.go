package tools

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"github.com/gongahkia/bag-of-noids/internal/agent"
)

func TestCheckAvailabilityFullSlot(t *testing.T) {
	for _, tc := range []struct {
		name, args, end string
		conflicts       []int
	}{
		{"touching blocks and later conflict", `{"proposed_start":"2033-11-04T10:20:00+08:00","duration_minutes":20,"busy":[{"start":"2033-11-04T10:00:00+08:00","end":"2033-11-04T10:20:00+08:00"},{"start":"2033-11-04T10:30:00+08:00","end":"2033-11-04T10:35:00+08:00"},{"start":"2033-11-04T10:40:00+08:00","end":"2033-11-04T11:00:00+08:00"}]}`, "2033-11-04T10:40:00+08:00", []int{1}},
		{"explicit end and matching instants across offsets", `{"proposed_start":"2033-11-04T23:50:00+08:00","proposed_end":"2033-11-05T00:10:00+08:00","duration_minutes":20,"busy":[{"start":"2033-11-04T15:20:00Z","end":"2033-11-04T15:50:00Z"}]}`, "2033-11-05T00:10:00+08:00", []int{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result, err := (CheckAvailability{}).Execute(context.Background(), json.RawMessage(tc.args))
			var receipt struct {
				OK     bool               `json:"ok"`
				Result AvailabilityResult `json:"result"`
			}
			if err != nil || json.Unmarshal([]byte(result.Content), &receipt) != nil || !receipt.OK {
				t.Fatalf("invalid receipt %s, %v", result.Content, err)
			}
			if got := receipt.Result.Proposed.End.Format("2006-01-02T15:04:05Z07:00"); got != tc.end || !reflect.DeepEqual(receipt.Result.Conflicts, tc.conflicts) {
				t.Fatalf("wrong full-slot result: %s", result.Content)
			}
		})
	}
}

func TestCheckAvailabilityRejectsIncompleteIntervals(t *testing.T) {
	const start = `"proposed_start":"2033-11-04T10:20:00+08:00"`
	const busy = `"busy":[{"start":"2033-11-04T10:30:00+08:00","end":"2033-11-04T10:35:00+08:00"}]`
	for _, args := range []string{
		start + "," + busy,
		start + `,"duration_minutes":0,` + busy,
		start + `,"duration_minutes":15,"proposed_end":"2033-11-04T10:40:00+08:00",` + busy,
		start + `,"proposed_end":"2033-11-04T10:40:00",` + busy,
		start + `,"proposed_end":"2033-11-04T10:20:00+08:00",` + busy,
		start + `,"duration_minutes":20,"busy":[]`,
		start + `,"duration_minutes":20,"busy":[{"start":"2033-11-04T10:30:00+08:00"}]`,
	} {
		if _, err := (CheckAvailability{}).Execute(context.Background(), json.RawMessage("{"+args+"}")); !errors.Is(err, agent.ErrInvalidToolArguments) {
			t.Errorf("accepted incomplete interval %s: %v", args, err)
		}
	}
}
