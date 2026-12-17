package branding

import "testing"

func TestMentionedMatchesDistinctiveNamesAsWholeWords(t *testing.T) {
	for text, want := range map[string]string{
		"Check NVIDIA stock next week":      "nvidia",
		"Review the GitHub Copilot invoice": "github-copilot",
		"Star the repo on GitHub.":          "github",
		"Hugging Face model release":        "huggingface",
		"Check nvidia stock":                "",
		"NVIDIAN news":                      "",
		"Take some slack time":              "",
		"Pack a box of books":               "",
		"Weekly inbox review":               "",
		"":                                  "",
	} {
		if got := Mentioned(text); got != want {
			t.Errorf("Mentioned(%q) = %q, want %q", text, got, want)
		}
	}
}
