package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestDoctorReportsConfiguredWebSearchWithoutToken(t *testing.T) {
	t.Setenv("HOT_CROSS_BUNS_CONFIG_DIR", t.TempDir())
	t.Setenv("BRAVE_SEARCH_API_KEY", "do-not-print-this-search-token")
	t.Setenv("HOT_CROSS_BUNS_WEB_SEARCH_PROVIDER", "brave")
	var output bytes.Buffer
	if err := doctor(nil, &output); err != nil {
		t.Fatalf("doctor: %v", err)
	}
	text := output.String()
	if !strings.Contains(text, "Web search: configured") || !strings.Contains(text, "review web access in chat") || strings.Contains(text, "do-not-print-this-search-token") {
		t.Fatalf("doctor web search output = %q", text)
	}
}

func TestWebResearchEnvironmentSelectsProvidersWithoutExposingKeys(t *testing.T) {
	for _, name := range []string{"HOT_CROSS_BUNS_WEB_SEARCH_PROVIDER", "BRAVE_SEARCH_API_KEY", "TINYFISH_API_KEY", "EXA_API_KEY", "TAVILY_API_KEY"} {
		t.Setenv(name, "")
	}
	for provider, key := range map[string]string{"tinyfish": "TINYFISH_API_KEY", "exa": "EXA_API_KEY", "tavily": "TAVILY_API_KEY", "brave": "BRAVE_SEARCH_API_KEY"} {
		t.Setenv("HOT_CROSS_BUNS_WEB_SEARCH_PROVIDER", provider)
		t.Setenv(key, "test-private-search-key")
		p, err := webResearchOptionsFromEnvironment().SearchStatus()
		if err != nil || p != provider {
			t.Fatal("environment selection failed", p, err)
		}
	}
	t.Setenv("HOT_CROSS_BUNS_WEB_SEARCH_PROVIDER", "")
	if _, err := webResearchOptionsFromEnvironment().SearchStatus(); err == nil {
		t.Fatal("ambiguous environment silently chose vendor")
	}
}

func TestDoctorStructuredResultCarriesDiagnosticState(t *testing.T) {
	t.Setenv("HOT_CROSS_BUNS_CONFIG_DIR", t.TempDir())
	result, err := doctorResult(nil)
	if err != nil {
		t.Fatalf("doctor result: %v", err)
	}
	if result.Title != "Hot Cross Buns doctor" || len(result.Sections) < 3 || result.Sections[0].Title != "Environment" || result.Sections[1].Title != "Dependencies" {
		t.Fatalf("doctor result = %#v", result)
	}
	for _, section := range result.Sections {
		if strings.Contains(section.Title, "local model") || strings.Contains(section.Title, "Local model") {
			t.Fatalf("doctor still reports local models: %#v", section)
		}
	}
}
