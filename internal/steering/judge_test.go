package steering

import "testing"

func TestJudgeAppliesPlainPreferences(t *testing.T) {
	entries := []Entry{
		{Text: "less about newsletters"},
		{Text: "stop flagging my gym block"},
		{Text: "always tell me about invoices"},
		{Text: "don't mention calendar clashes"},
		{Text: "be nicer"},
	}
	for item, want := range map[string]int{
		"Weekly newsletter from Lantern":           Muted,
		"Gym block overlaps the design review":     Muted,
		"Invoice 2231 is overdue":                  Raised,
		"Calendar clash: standup overlaps 1:1":     Muted,
		"Review the roadmap draft":                 0,
		"Gym session moved":                        0, // only part of "gym block"
		"Newsletter invoice for the design studio": Muted,
	} {
		if got := Judge(entries, item); got != want {
			t.Errorf("%q: got %d, want %d", item, got, want)
		}
	}
	if Judge(nil, "anything") != 0 {
		t.Fatal("no preferences must change nothing")
	}
}
