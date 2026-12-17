package main

import (
	"strings"
	"testing"

	"github.com/gongahkia/hot-cross-buns/internal/connector"
)

func TestCalendarPermissionModePreservesOtherServicesAndRejectsInvalidMode(t *testing.T) {
	d := connector.Descriptor{Kind: connector.KindGoogle, Authentication: connector.AuthOAuth, OAuthScopes: "openid " + connector.GoogleDailyOAuthScopes + " " + connector.GoogleSendOAuthScope}
	next, err := calendarDescriptor(d, "write")
	if err != nil || !strings.Contains(next.OAuthScopes, connector.GoogleSendOAuthScope) {
		t.Fatal(next, err)
	}
	if _, err := calendarDescriptor(d, "all"); err == nil {
		t.Fatal("unknown calendar permission mode accepted")
	}
	for _, mode := range []string{"read", "off"} {
		narrow, err := calendarDescriptor(next, mode)
		if err != nil || strings.Contains(narrow.OAuthScopes, connector.GoogleCalendarWriteScope) {
			t.Fatal("calendar write access retained", narrow, err)
		}
	}
}
