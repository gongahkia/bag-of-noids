package tools

import (
	"fmt"
	"regexp"
	"strings"
)

// RecordedStep is one tool call a run actually made, from its activity
// record: the tool's name and whether it worked. Arguments are never kept.
type RecordedStep struct {
	Tool   string
	Failed bool
}

// Tools about the conversation itself are not steps of the task.
var bookkeepingTools = map[string]bool{
	"update_todo": true, "suggest_change": true, "skill_list": true, "skill_read": true, "skill_prepare": true,
	"hot_cross_buns_app_inspect": true, "hot_cross_buns_app_update": true, "hot_cross_buns_request_access": true,
	"memory_remember": true, "memory_forget": true, "memory_propose": true, "memory_enrich_project": true,
	"knowledge_search": true, "knowledge_read": true, "knowledge_consolidate": true, "check_claims": true,
}

// recordedProcedure lists the steps that worked, in order, with repeats of
// the same tool in a row folded together. Empty when nothing was recorded.
func recordedProcedure(steps []RecordedStep) []string {
	var out []string
	last := ""
	for _, step := range steps {
		if step.Failed || step.Tool == "" || bookkeepingTools[step.Tool] {
			continue
		}
		if step.Tool == last {
			continue
		}
		out = append(out, step.Tool)
		last = step.Tool
	}
	return out
}

var toolNameInText = regexp.MustCompile(`\b[a-z][a-z0-9]*(?:_[a-z0-9]+)+\b|\b[a-z][a-z0-9_]*\.[a-z][a-z0-9_]+\b`)

// checkRecordedSkill grounds a "remember how you did that" skill in what the
// run did: a body may name only tools the run actually called, and HCB adds
// the recorded steps itself. known reports whether a word is a tool name in
// this run's tool list, so ordinary snake_case words are not mistaken for
// tools.
func checkRecordedSkill(body string, steps []RecordedStep, known func(string) bool) (string, error) {
	procedure := recordedProcedure(steps)
	if len(procedure) == 0 {
		return body, nil
	}
	used := map[string]bool{}
	for _, tool := range procedure {
		used[tool] = true
	}
	for _, name := range toolNameInText.FindAllString(body, -1) {
		if known(name) && !used[name] && !bookkeepingTools[name] {
			return "", fmt.Errorf("the skill names %s, which this task never called; describe only the steps it actually took: %s", name, strings.Join(procedure, ", "))
		}
	}
	var lines []string
	for index, tool := range procedure {
		lines = append(lines, fmt.Sprintf("%d. %s", index+1, tool))
	}
	return strings.TrimSpace(body) + "\n\nSteps recorded when this was done (tools, in order):\n" + strings.Join(lines, "\n"), nil
}
