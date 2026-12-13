package extension

import (
	"encoding/json"
	"net/url"
	"regexp"
	"strings"
)

const withheld = "[withheld]"

var credentialText = regexp.MustCompile(`(?i)(?:\b(?:authorization|password|passphrase|passcode|passwd|api[-_ ]?key|access[-_ ]?token|refresh[-_ ]?token|id[-_ ]?token|token|cookie|secret|client[-_ ]?secret|otp|one[- ]time code|private[-_ ]?key)["']?\s*[:=]|\bbearer\s+\S+|[?&#](?:code|auth|session|signature|sig|x-amz-signature)=|https?://[^/\s?#]*@|-----BEGIN [A-Z ]*PRIVATE KEY-----|\b(?:sk-|github_pat_|gh[pousr]_|eyJ)[\w.-]{10,})`)

func privateDiagnostic(text string) bool {
	if credentialText.MatchString(text) {
		return true
	}
	if strings.Contains(text, "%") {
		if decoded, err := url.QueryUnescape(text); err == nil && credentialText.MatchString(decoded) {
			return true
		}
	}
	if strings.Contains(text, `\`) {
		// Check escaped field names as the tool sees them, including nested objects.
		value, err := DecodeValue([]byte(text))
		if err == nil {
			data, err := json.Marshal(value)
			return err != nil || credentialText.Match(data)
		}
	}
	return false
}

// DiagnosticArguments omits the whole payload if clipping or logging part
// of it could separate a credential from the key that identifies it.
func DiagnosticArguments(arguments json.RawMessage) string {
	if privateDiagnostic(string(arguments)) {
		return withheld
	}
	return string(arguments)
}
