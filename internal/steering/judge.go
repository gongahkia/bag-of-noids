package steering

import (
	"strings"
	"unicode"
)

// Lists that show items without a model (the follow-up card) cannot read a
// preference the way a brief does, so Judge applies the plain cases: "less
// about X", "stop flagging X", "never mention X" hide an item about X;
// "always tell me about X", "more about X" lift it. X must be named by at
// least one word, and every word of X must appear in the item. Anything
// subtler is left to briefs and checks, which read the preferences in full.

const (
	Muted  = -1
	Raised = 1
)

var muteWords = []string{"less", "stop", "don't", "dont", "do not", "never", "mute", "no more", "ignore", "skip", "quiet", "fewer", "not interested"}
var raiseWords = []string{"more", "always", "prioritise", "prioritize", "important", "make sure", "tell me about", "flag", "remind me"}

var fillerWords = map[string]bool{
	"about": true, "the": true, "my": true, "me": true, "any": true, "all": true, "for": true, "and": true, "with": true,
	"tell": true, "telling": true, "flag": true, "flagging": true, "mention": true, "mentioning": true, "raise": true, "raising": true,
	"show": true, "showing": true, "remind": true, "reminding": true, "notify": true, "notifying": true, "please": true, "things": true,
	"stuff": true, "less": true, "more": true, "stop": true, "never": true, "always": true, "don't": true, "dont": true, "not": true,
	"mute": true, "ignore": true, "skip": true, "quiet": true, "fewer": true, "make": true, "sure": true, "important": true,
	"prioritise": true, "prioritize": true, "interested": true, "from": true, "of": true, "on": true, "in": true, "to": true,
	"this": true, "that": true, "these": true, "those": true, "them": true, "it": true, "you": true, "your": true, "no": true,
}

func words(text string) []string {
	fields := strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '\''
	})
	out := fields[:0]
	for _, field := range fields {
		field = strings.Trim(field, "'")
		if field != "" {
			out = append(out, field)
		}
	}
	return out
}

// stem makes plural and singular match: "newsletters" and "newsletter",
// "clashes" and "clash".
func stem(word string) string {
	switch {
	case len(word) > 4 && strings.HasSuffix(word, "ies"):
		return word[:len(word)-3] + "y"
	case len(word) > 4 && (strings.HasSuffix(word, "ches") || strings.HasSuffix(word, "shes") || strings.HasSuffix(word, "sses") || strings.HasSuffix(word, "xes")):
		return word[:len(word)-2]
	case len(word) > 3 && strings.HasSuffix(word, "s") && !strings.HasSuffix(word, "ss"):
		return word[:len(word)-1]
	}
	return word
}

func contains(text string, phrases []string) bool {
	padded := " " + strings.Join(words(text), " ") + " "
	for _, phrase := range phrases {
		if strings.Contains(padded, " "+phrase+" ") || strings.HasPrefix(strings.TrimSpace(padded), phrase+" ") {
			return true
		}
	}
	return false
}

// polarity of one preference: Muted, Raised or 0, and the subject words.
func polarity(text string) (int, []string) {
	direction := 0
	if contains(text, muteWords) {
		direction = Muted
	} else if contains(text, raiseWords) {
		direction = Raised
	}
	var subject []string
	for _, word := range words(text) {
		if !fillerWords[word] && len(word) > 2 {
			subject = append(subject, stem(word))
		}
	}
	return direction, subject
}

// Judge returns Muted, Raised or 0 for an item's text. A matching mute
// wins over a matching raise.
func Judge(entries []Entry, item string) int {
	have := map[string]bool{}
	for _, word := range words(item) {
		have[stem(word)] = true
	}
	result := 0
	for _, entry := range entries {
		direction, subject := polarity(entry.Text)
		if direction == 0 || len(subject) == 0 {
			continue
		}
		matched := true
		for _, word := range subject {
			if !have[word] {
				matched = false
				break
			}
		}
		if !matched {
			continue
		}
		if direction == Muted {
			return Muted
		}
		result = Raised
	}
	return result
}
