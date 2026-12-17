package main

import (
	"regexp"
	"strings"
	"time"

	"github.com/gongahkia/hot-cross-buns/internal/clashes"
)

// scheduledClashFormat tells a scheduled check, which has no app tools, how
// to write a clash so it reaches the follow-ups.
const scheduledClashFormat = "In this scheduled check you cannot call hot_cross_buns_app_update; instead write each clash you point out on its own line as: Clash: <event> overlaps <event> | <earlier event start, RFC3339 with offset> | <when, one line>."

var scheduledClashLine = regexp.MustCompile(`(?m)^[ \t]*(?:[-*•][ \t]*)?\**Clash:\**[ \t]*([^|\n]{3,200}?)[ \t]*\|[ \t]*(\S+)[ \t]*(?:\|[ \t]*([^\n]{0,240}))?[ \t]*$`)

// recordScheduledClashes saves the clash lines a completed scheduled check
// wrote. Lines that do not parse, or whose meeting has started, are skipped.
func recordScheduledClashes(stateDir, summary string, now time.Time) int {
	matches := scheduledClashLine.FindAllStringSubmatch(summary, 10)
	if len(matches) == 0 {
		return 0
	}
	store, err := clashes.Open(stateDir)
	if err != nil {
		return 0
	}
	saved := 0
	for _, match := range matches {
		starts, err := time.Parse(time.RFC3339, strings.TrimSpace(match[2]))
		if err != nil {
			continue
		}
		if _, err := store.Add(match[1], match[3], starts, now); err == nil {
			saved++
		}
	}
	return saved
}
