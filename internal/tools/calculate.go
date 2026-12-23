package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"math/big"
	"regexp"
	"strings"
	"time"

	"github.com/gongahkia/bag-of-noids/internal/agent"
	"github.com/gongahkia/bag-of-noids/internal/goal"
)

// Calculate checks exact user- or source-supplied values without reading or
// modifying a calendar, file, or account.
type Calculate struct{}

func (Calculate) Definition() agent.ToolDefinition {
	return agent.ToolDefinition{
		Name:        "calculate",
		Description: "Exact read-only calculation from verified inputs. sum accepts signed decimal strings. shift adds elapsed minutes to start. overlap compares start/end with other_start/other_end, or checks start alone as an instant. Use RFC3339 times with explicit offsets and the latest known values. End boundaries are exclusive.",
		Parameters: json.RawMessage(`{"type":"object","properties":{
			"operation":{"enum":["sum","shift","overlap"]},
			"values":{"description":"Only for sum. Signed decimal strings. Omit for time operations.","type":"array","maxItems":128,"items":{"type":"string","maxLength":40}},
			"start":{"description":"For shift or overlap. Full date, time, and offset, e.g. 2032-01-25T09:15:00-05:00.","type":"string"},
			"end":{"description":"Only for overlap between two ranges. Full RFC3339 timestamp. Omit when checking one proposed instant.","type":"string"},
			"other_start":{"description":"For overlap only. Start of the reference range as a full RFC3339 timestamp.","type":"string"},
			"other_end":{"description":"For overlap only. End of the reference range as a full RFC3339 timestamp.","type":"string"},
			"minutes":{"description":"Only for shift. Signed elapsed minutes.","type":"integer","minimum":-44640,"maximum":44640}
		},"required":["operation"],"additionalProperties":false}`),
	}
}

var decimalOperand = regexp.MustCompile(`^[+-]?\d+(?:\.\d+)?$`)

func invalidCalculationArguments(message string) error {
	return fmt.Errorf("%w: %s", agent.ErrInvalidToolArguments, message)
}

func (Calculate) Execute(ctx context.Context, raw json.RawMessage) (agent.ToolResult, error) {
	if err := ctx.Err(); err != nil {
		return agent.ToolResult{}, err
	}
	var args struct {
		Operation  string   `json:"operation"`
		Values     []string `json:"values"`
		Start      string   `json:"start"`
		End        string   `json:"end"`
		OtherStart string   `json:"other_start"`
		OtherEnd   string   `json:"other_end"`
		Minutes    *int     `json:"minutes"`
	}
	if err := decodeArguments(raw, &args); err != nil {
		return agent.ToolResult{}, invalidCalculationArguments(err.Error())
	}
	switch args.Operation {
	case "sum":
		if len(args.Values) == 0 || len(args.Values) > 128 || args.Start != "" || args.End != "" ||
			args.OtherStart != "" || args.OtherEnd != "" || args.Minutes != nil {
			return agent.ToolResult{}, invalidCalculationArguments("sum requires only 1–128 decimal operands")
		}
		return sumDecimals(args.Values)
	case "shift", "overlap":
		if len(args.Values) != 0 {
			return agent.ToolResult{}, invalidCalculationArguments("time calculations do not accept decimal operands")
		}
	default:
		return agent.ToolResult{}, invalidCalculationArguments("choose sum, shift or overlap")
	}
	if args.Operation == "overlap" {
		if args.Minutes != nil {
			return agent.ToolResult{}, invalidCalculationArguments("overlap does not accept elapsed minutes")
		}
		return overlapTimes(args.Start, args.End, args.OtherStart, args.OtherEnd)
	}
	start, err := parseCalculationTime(args.Start)
	if err != nil {
		return agent.ToolResult{}, invalidCalculationArguments("start requires an ISO 8601 date and time with an explicit offset")
	}
	if args.Minutes == nil || *args.Minutes < -44640 || *args.Minutes > 44640 ||
		args.End != "" || args.OtherStart != "" || args.OtherEnd != "" {
		return agent.ToolResult{}, invalidCalculationArguments("shift requires only start and minutes within ±31 days")
	}
	at := start.Add(time.Duration(*args.Minutes) * time.Minute)
	content, err := success(map[string]any{"start": args.Start, "minutes": *args.Minutes, "result": at.Format(time.RFC3339Nano)})
	return agent.ToolResult{Content: content}, err
}

func overlapTimes(startValue, endValue, otherStartValue, otherEndValue string) (agent.ToolResult, error) {
	start, err := parseCalculationTime(startValue)
	if err != nil {
		return agent.ToolResult{}, invalidCalculationArguments("the proposed start requires an ISO 8601 date and time with an explicit offset")
	}
	otherStart, startErr := parseCalculationTime(otherStartValue)
	otherEnd, endErr := parseCalculationTime(otherEndValue)
	if startErr != nil || endErr != nil || !otherEnd.After(otherStart) {
		return agent.ToolResult{}, invalidCalculationArguments("overlap requires an explicit other_start and a later other_end")
	}
	overlaps := !start.Before(otherStart) && start.Before(otherEnd)
	if endValue != "" {
		end, err := parseCalculationTime(endValue)
		if err != nil || !end.After(start) {
			return agent.ToolResult{}, invalidCalculationArguments("end must be an explicit RFC3339 time later than start")
		}
		overlaps = goal.TimeBlocksOverlap(start, end, otherStart, otherEnd)
	}
	content, err := success(map[string]any{"start": startValue, "end": endValue, "other_start": otherStartValue, "other_end": otherEndValue, "overlaps": overlaps})
	return agent.ToolResult{Content: content}, err
}

func parseCalculationTime(value string) (time.Time, error) {
	if at, err := time.Parse(time.RFC3339, value); err == nil {
		return at, nil
	}
	return time.Parse("2006-01-02T15:04Z07:00", value)
}

func sumDecimals(values []string) (agent.ToolResult, error) {
	total, err := exactDecimalTotal(values)
	if err != nil {
		return agent.ToolResult{}, err
	}
	content, err := success(map[string]any{"values": values, "total": total})
	return agent.ToolResult{Content: content}, err
}

func validDecimalOperand(text string) bool {
	return len(text) <= 40 && decimalOperand.MatchString(text)
}

func exactDecimalTotal(values []string) (string, error) {
	total := new(big.Rat)
	scale := 0
	for _, text := range values {
		if !validDecimalOperand(text) {
			return "", invalidCalculationArguments("use signed decimal strings without units")
		}
		value, ok := new(big.Rat).SetString(text)
		if !ok {
			return "", invalidCalculationArguments("invalid decimal operand")
		}
		total.Add(total, value)
		if _, fractional, found := strings.Cut(text, "."); found {
			scale = max(scale, len(fractional))
		}
	}
	return total.FloatString(scale), nil
}
