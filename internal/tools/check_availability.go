package tools

import (
	"context"
	"encoding/json"
	"time"

	"github.com/gongahkia/bag-of-noids/internal/agent"
	"github.com/gongahkia/bag-of-noids/internal/goal"
)

// CheckAvailability verifies a slot against explicitly supplied busy blocks.
// It neither reads a calendar nor books anything.
type CheckAvailability struct{}

type AvailabilityBlock struct {
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
}

type AvailabilityResult struct {
	Proposed  AvailabilityBlock   `json:"proposed"`
	Busy      []AvailabilityBlock `json:"busy"`
	Conflicts []int               `json:"conflicts"`
}

func (CheckAvailability) Definition() agent.ToolDefinition {
	return agent.ToolDefinition{
		Name:        "check_availability",
		Description: "Check the whole proposed slot against all supplied busy blocks. Conflicts lists their zero-based indices. Use full timestamps with an explicit UTC offset from the relevant user or source details. When given a duration, pass duration_minutes and let the tool compute the end. Ask for missing times, dates, or timezones. An unrelated previous answer is not evidence.",
		Parameters: json.RawMessage(`{"type":"object","additionalProperties":false,"required":["proposed_start","busy"],"properties":{
			"proposed_start":{"type":"string","description":"Start timestamp, e.g. 2033-11-04T10:20:00+08:00."},
			"proposed_end":{"type":"string","description":"End timestamp, e.g. 2033-11-04T10:40:00+08:00."},
			"duration_minutes":{"type":"integer","minimum":1,"maximum":44640,"description":"Elapsed slot length in minutes. Give at least one of proposed_end or duration_minutes. If supplied together, they must agree."},
			"busy":{"type":"array","minItems":1,"maxItems":64,"description":"All busy blocks to compare. Give both endpoints for each block.","items":{"type":"object","additionalProperties":false,"required":["start","end"],"properties":{"start":{"type":"string"},"end":{"type":"string"}}}}
		}}`),
	}
}

func (CheckAvailability) Execute(ctx context.Context, raw json.RawMessage) (agent.ToolResult, error) {
	if err := ctx.Err(); err != nil {
		return agent.ToolResult{}, err
	}
	var args struct {
		Start    string `json:"proposed_start"`
		End      string `json:"proposed_end"`
		Duration *int   `json:"duration_minutes"`
		Busy     []struct {
			Start string `json:"start"`
			End   string `json:"end"`
		} `json:"busy"`
	}
	if err := decodeArguments(raw, &args); err != nil {
		return agent.ToolResult{}, invalidCalculationArguments(err.Error())
	}
	start, err := parseCalculationTime(args.Start)
	if err != nil {
		return agent.ToolResult{}, invalidCalculationArguments("proposed_start requires a full date, time, and UTC offset")
	}
	var end time.Time
	switch {
	case args.End != "":
		end, err = parseCalculationTime(args.End)
	case args.Duration != nil && *args.Duration > 0 && *args.Duration <= 44640:
		end = start.Add(time.Duration(*args.Duration) * time.Minute)
	default:
		return agent.ToolResult{}, invalidCalculationArguments("give proposed_end or a positive duration_minutes within 31 days")
	}
	if err != nil || !end.After(start) {
		return agent.ToolResult{}, invalidCalculationArguments("proposed_end requires a full date, time, and UTC offset later than proposed_start")
	}
	if args.Duration != nil && (*args.Duration < 1 || *args.Duration > 44640 || !end.Equal(start.Add(time.Duration(*args.Duration)*time.Minute))) {
		return agent.ToolResult{}, invalidCalculationArguments("duration_minutes must be positive, within 31 days, and agree with proposed_end if given")
	}
	if len(args.Busy) == 0 || len(args.Busy) > 64 {
		return agent.ToolResult{}, invalidCalculationArguments("supply 1–64 busy blocks with both start and end")
	}
	result := AvailabilityResult{
		Proposed:  AvailabilityBlock{Start: start, End: end},
		Busy:      make([]AvailabilityBlock, 0, len(args.Busy)),
		Conflicts: []int{},
	}
	for i, block := range args.Busy {
		busyStart, startErr := parseCalculationTime(block.Start)
		busyEnd, endErr := parseCalculationTime(block.End)
		if startErr != nil || endErr != nil || !busyEnd.After(busyStart) {
			return agent.ToolResult{}, invalidCalculationArguments("each busy block requires a full start timestamp and a later end timestamp, both with offsets")
		}
		result.Busy = append(result.Busy, AvailabilityBlock{Start: busyStart, End: busyEnd})
		if goal.TimeBlocksOverlap(start, end, busyStart, busyEnd) {
			result.Conflicts = append(result.Conflicts, i)
		}
	}
	content, err := success(result)
	return agent.ToolResult{Content: content}, err
}
