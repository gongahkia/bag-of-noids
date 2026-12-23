package main

import (
	"strings"
	"testing"
)

func TestBrowserSetupSpeaksToAppUsers(t *testing.T) {
	for problem, want := range map[string]string{
		"runtime is stale; run 'bag-of-noids browser install' to refresh the pinned browser controller":  "An update is available",
		"runtime is not installed; run 'bag-of-noids browser install'":                                   "",
		"Node.js is required; install Node.js 18 or newer before running 'bag-of-noids browser install'": "Install Node.js 18",
	} {
		got := browserSetupDetail(problem)
		if strings.Contains(got, "bag-of-noids browser install") || want == "" && got != "" || want != "" && !strings.HasPrefix(got, want) {
			t.Fatalf("%q -> %q", problem, got)
		}
	}
}
