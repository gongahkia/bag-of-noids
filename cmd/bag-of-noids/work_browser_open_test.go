package main

import (
	"testing"

	"github.com/gongahkia/bag-of-noids/internal/workapp"
	"github.com/gongahkia/bag-of-noids/internal/workrun"
)

func TestRequestedBrowserPage(t *testing.T) {
	options := workapp.RunOptions{Mode: "auto"}
	recent := []workrun.ConversationMessage{{Role: "assistant", Text: "Here's the [reference](https://example.com/docs#setup)."}}
	for _, test := range []struct {
		text, want string
		matched    bool
	}{
		{"open google.com in noids's browser", "https://google.com", true},
		{"Can you open the link we talked about in Noids’ browser?", "https://example.com/docs#setup", true},
		{"open it", "https://example.com/docs#setup", true},
		{"open https://example.com/path?a=b", "https://example.com/path?a=b", true},
		{"open file:///etc/passwd in the browser", "", true},
		{"open https://example.com and send a message", "", false},
		{"open notes.md", "", false},
	} {
		got, matched := requestedBrowserPage(test.text, options, recent)
		if got != test.want || matched != test.matched {
			t.Errorf("%q = %q, %v; want %q, %v", test.text, got, matched, test.want, test.matched)
		}
	}
	recent = append(recent, workrun.ConversationMessage{Text: "https://example.org and https://example.net"})
	if got, matched := requestedBrowserPage("open that link", options, recent); got != "" || !matched {
		t.Fatal("ambiguous context must ask for a URL")
	}
}
