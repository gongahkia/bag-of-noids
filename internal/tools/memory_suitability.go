package tools

import (
	"errors"
	"regexp"
	"strings"
)

// IntroductionQuoteAllowed uses the same whole-message exclusions as chat
// learning. Other suitability concerns are covered by the exact batch review.
func IntroductionQuoteAllowed(message, quote string) error {
	if negativeRemember.MatchString(message) {
		return errors.New("this message asks not to remember")
	}
	if deny, _ := memorySuitability(message); deny != "" {
		return errors.New(deny)
	}
	return nil
}

// The model judges what is worth keeping and says when it is unsure (the unsure
// argument). Only two things are checked here whatever it says: secrets are
// never saved, and sensitive topics are always confirmed.
var memoryCredential = regexp.MustCompile(`(?i)(\b(password|passphrase|api[_ -]?key|access[_ -]?token|refresh[_ -]?token|private[_ -]?key|seed phrase|recovery phrase|secret key)\b\s*(?:is\b|[:=])|-----BEGIN [A-Z ]*PRIVATE KEY-----|\b(?:sk-[a-z0-9_-]{16,}|gh[pousr]_[a-z0-9]{20,}|AKIA[A-Z0-9]{16})\b)`)
var memorySensitive = regexp.MustCompile(`(?i)\b(?:diagnos(?:ed|is)|medical|health|disease|allerg(?:y|ic)|medication|therapy|religion|religious|political|sexual|salary|income|debt|bank account|passport|social security|ssn)\b`)

func memorySuitability(message string) (deny, review string) {
	// Examine the whole message: extracting a harmless-looking substring cannot
	// strip away a secret or a request not to remember.
	if memoryCredential.MatchString(message) {
		return "credentials belong in a credential store, not personal memory", ""
	}
	for _, negative := range []string{"不要记住", "别记住", "不要保存", "no recuerdes", "no guardes", "jangan ingat", "jangan simpan", "ne mémorise pas", "ne retiens pas"} {
		if strings.Contains(strings.ToLower(message), negative) {
			return "this message asks not to retain memory", ""
		}
	}
	if memorySensitive.MatchString(message) {
		return "", "This looks personal. Save it for future chats?"
	}
	return "", ""
}
