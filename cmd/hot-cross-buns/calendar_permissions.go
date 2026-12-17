package main

import (
	"errors"
	"strings"

	"github.com/gongahkia/hot-cross-buns/internal/connector"
)

func calendarDescriptor(d connector.Descriptor, mode string) (connector.Descriptor, error) {
	if d.Kind != connector.KindGoogle || d.Authentication != connector.AuthOAuth {
		return d, errors.New("calendar permissions require a Google browser connection")
	}
	if mode != "off" && mode != "read" && mode != "write" {
		return d, errors.New("choose read, write or off calendar access")
	}
	scopes := []string{}
	for _, scope := range strings.Fields(d.OAuthScopes) {
		if scope != "https://www.googleapis.com/auth/calendar" && !strings.HasPrefix(scope, "https://www.googleapis.com/auth/calendar.") {
			scopes = append(scopes, scope)
		}
	}
	if mode != "off" {
		scopes = append(scopes, connector.GoogleCalendarReadScope)
	}
	if mode == "write" {
		scopes = append(scopes, connector.GoogleCalendarWriteScope)
	}
	next := strings.Join(scopes, " ")
	if next == strings.Join(strings.Fields(d.OAuthScopes), " ") {
		return d, errors.New("calendar permissions already match; refresh the connection")
	}
	d.OAuthScopes = next
	return d, nil
}
