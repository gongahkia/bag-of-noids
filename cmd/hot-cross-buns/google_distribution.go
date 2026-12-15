package main

import (
	"errors"
	"regexp"

	"github.com/gongahkia/hot-cross-buns/internal/connector"
	"github.com/gongahkia/hot-cross-buns/internal/uisnapshot"
	"github.com/gongahkia/hot-cross-buns/internal/workapp"
)

// Set only by the distributor at build time. Desktop OAuth client material is
// extractable from the executable; it is never a user token or a web-app secret.
var googleDesktopClientID string
var googleDesktopClientSecret string

func bundledGoogleAvailable() bool {
	return regexp.MustCompile(`^[A-Za-z0-9_-]+\.apps\.googleusercontent\.com$`).MatchString(googleDesktopClientID) &&
		len(googleDesktopClientID) <= 256 && len(googleDesktopClientSecret) <= 256 &&
		regexp.MustCompile(`^[A-Za-z0-9_-]+$`).MatchString(googleDesktopClientSecret)
}

func usesBundledGoogle(d connector.Descriptor) bool {
	return bundledGoogleAvailable() && d.Kind == connector.KindGoogle && d.Authentication == connector.AuthOAuth &&
		d.OAuthClientID == googleDesktopClientID && d.Resource == "https://www.googleapis.com" &&
		d.OAuthAuthorizeURL == connector.GoogleOAuthAuthorizeURL && d.OAuthTokenURL == connector.GoogleOAuthTokenURL &&
		d.OAuthRedirectURL == connector.GoogleOAuthRedirectURL
}

func bundledGoogleAction() workapp.ControlAction {
	return workapp.ControlAction{Key: "G", Label: "Connect Google", Icon: connector.KindGoogle, Detail: "Read Gmail and your calendar in one sign-in; sending stays optional.", Action: "add-google-bundled", Review: true,
		Description: "Use this distribution's Google desktop sign-in. Reads email and, if you choose, your calendar; sending, event changes and document editing are not requested. After saving, sign in in your browser once.",
		Fields:      []workapp.ControlField{{Label: "Connection ID", Value: "google", Help: "Choose a different name for an additional account."}, {Label: "Display name", Value: "Google"}, googleAccessField()}}
}

const (
	googleAccessEmail         = "email"
	googleAccessEmailCalendar = "email-calendar"
)

// googleAccessField lets one sign-in cover both read permissions a daily
// assistant needs, instead of a second consent later for the calendar.
func googleAccessField() workapp.ControlField {
	return workapp.ControlField{Label: "Access", Kind: "select", Value: googleAccessEmailCalendar, Help: "Read only. Sending and event changes are separate, reviewed steps.", Options: []uisnapshot.Option{
		{Value: googleAccessEmailCalendar, Label: "Read email and calendar"},
		{Value: googleAccessEmail, Label: "Read email only"},
	}}
}

func googleSignInScopes(access string) (string, error) {
	scopes := "openid https://www.googleapis.com/auth/userinfo.email " + connector.GoogleDailyOAuthScopes
	switch access {
	case googleAccessEmail:
		return scopes, nil
	case googleAccessEmailCalendar:
		return scopes + " " + connector.GoogleCalendarReadScope, nil
	}
	return "", errors.New("choose email, or email and calendar")
}
