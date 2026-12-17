package inbox

import (
	"net/url"
	"regexp"
	"strings"

	"github.com/gongahkia/hot-cross-buns/internal/branding"
)

// An update may carry one small picture for its follow-up card: a logo from
// the app's own brand catalog ("brand:nvidia") or an https address of a
// PNG, JPEG, GIF or WebP picture. The browser never loads that address
// itself; the local web server fetches it once, checks its size and type and
// serves its own copy (web/followup-images.mjs).

const maxImageRef = 512

// ImageRef returns the reference in its stored form, or "" when it is not
// one an update may carry.
func ImageRef(value string) string {
	value = strings.TrimSpace(value)
	if value == "" || len(value) > maxImageRef || strings.ContainsAny(value, " \t\r\n\x00") {
		return ""
	}
	if id, ok := strings.CutPrefix(value, "brand:"); ok {
		if branding.Valid(id) {
			return value
		}
		return ""
	}
	address, err := url.Parse(value)
	if err != nil || address.Scheme != "https" || address.Host == "" || address.User != nil || address.Fragment != "" {
		return ""
	}
	if port := address.Port(); port != "" && port != "443" {
		return ""
	}
	return address.String()
}

var imageLine = regexp.MustCompile(`(?m)^[ \t]*(?:[-*•][ \t]*)?\**Image:\**[ \t]*<?([^\s<>]+)>?[ \t]*\n?`)

// TakeImage finds the first "Image: <reference>" line a run wrote and
// returns the reference with the text without that line. A line whose
// reference is not acceptable is still removed, so it never shows as text.
func TakeImage(text string) (string, string) {
	match := imageLine.FindStringSubmatchIndex(text)
	if match == nil {
		return "", text
	}
	reference := ImageRef(text[match[2]:match[3]])
	return reference, strings.TrimSpace(text[:match[0]] + text[match[1]:])
}
