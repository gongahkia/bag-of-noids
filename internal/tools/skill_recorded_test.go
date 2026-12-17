package tools

import (
	"strings"
	"testing"
)

func TestRememberedSkillUsesTheStepsTheTaskTook(t *testing.T) {
	steps := []RecordedStep{
		{Tool: "hot_cross_buns_app_inspect"}, {Tool: "search_web"}, {Tool: "search_web"},
		{Tool: "http_fetch", Failed: true}, {Tool: "http_fetch"}, {Tool: "filesystem"}, {Tool: "suggest_change"},
	}
	known := func(name string) bool {
		return name == "search_web" || name == "http_fetch" || name == "filesystem" || name == "delegate_agents"
	}
	body, err := checkRecordedSkill("Search for the venue, fetch its page, then save a summary file.", steps, known)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(body, "1. search_web\n2. http_fetch\n3. filesystem") {
		t.Fatalf("recorded steps not appended in order: %q", body)
	}
	if _, err := checkRecordedSkill("Use delegate_agents to split the search.", steps, known); err == nil || !strings.Contains(err.Error(), "never called") {
		t.Fatalf("a tool the task never used must be refused: %v", err)
	}
	if body, err := checkRecordedSkill("Keep a snake_case_note of it.", steps, known); err != nil || !strings.Contains(body, "search_web") {
		t.Fatalf("ordinary words are not tools: %q %v", body, err)
	}
	if body, err := checkRecordedSkill("Just do it.", nil, known); err != nil || body != "Just do it." {
		t.Fatalf("with nothing recorded the body is unchanged: %q %v", body, err)
	}
}
