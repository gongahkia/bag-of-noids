package main

import (
	"context"
	"strings"
	"testing"

	"github.com/gongahkia/hot-cross-buns/internal/auth"
	"github.com/gongahkia/hot-cross-buns/internal/connector"
)

func TestBundledGoogleSetupPreservesScopeAndManualOption(t *testing.T) {
	oldID, oldSecret := googleDesktopClientID, googleDesktopClientSecret
	t.Cleanup(func() { googleDesktopClientID, googleDesktopClientSecret = oldID, oldSecret })
	t.Setenv("HOT_CROSS_BUNS_CONFIG_DIR", t.TempDir())
	root := t.TempDir()
	t.Setenv("HOT_CROSS_BUNS_STATE_DIR", root)
	c := &connectionControls{stateDir: root}
	googleDesktopClientID, googleDesktopClientSecret = "", ""
	if _, err := c.call(context.Background(), "add-google-bundled", []string{"google", "Google"}); err == nil {
		t.Fatal("unconfigured build accepted distribution sign-in")
	}
	googleDesktopClientID, googleDesktopClientSecret = "123-fixture.apps.googleusercontent.com", "fixture-only"
	screen, err := c.screen("")
	if err != nil {
		t.Fatal(err)
	}
	manual, bundled := false, false
	for _, a := range screen.Actions {
		manual = manual || a.Action == "add-google"
		bundled = bundled || a.Action == "add-google-bundled" && len(a.Fields) == 3 && a.Fields[2].Label == "Access" && a.Review
	}
	if !manual || !bundled {
		t.Fatal("missing setup option")
	}
	screen, err = c.call(context.Background(), "add-google-bundled", []string{"google", "Personal Google"})
	if err != nil {
		t.Fatal(err)
	}
	d, credentials, err := configuredConnector("google")
	if err != nil {
		t.Fatal(err)
	}
	if !usesBundledGoogle(d) || strings.Contains(d.OAuthScopes, "gmail.send") || strings.Contains(d.OAuthScopes, "/auth/documents") {
		t.Fatal("incorrect client or scope")
	}
	if strings.Contains(d.OAuthScopes, "calendar") {
		t.Fatal("an older two-field form keeps email-only access")
	}
	if _, err := c.call(context.Background(), "add-google-bundled", []string{"google-two", "Work Google", googleAccessEmailCalendar}); err != nil {
		t.Fatal(err)
	}
	if both, _, err := configuredConnector("google-two"); err != nil || !strings.Contains(both.OAuthScopes, connector.GoogleCalendarReadScope) || strings.Contains(both.OAuthScopes, connector.GoogleCalendarWriteScope) {
		t.Fatalf("email and calendar should request read-only calendar access in the same sign-in: %+v %v", both.OAuthScopes, err)
	}
	if _, found, err := credentials.Read(d.CredentialRef()); err != nil || found {
		t.Fatal("setup created credentials", err)
	}
	found := false
	for _, a := range screen.Actions {
		if a.Action == "signin" {
			found = true
			if len(a.Fields) != 0 || len(a.Args) != 3 || !a.Review {
				t.Fatal("bundled sign-in still requests client material")
			}
		}
	}
	if !found {
		t.Fatal("missing sign-in")
	}
	if err := credentials.Put(d.CredentialRef(), auth.Credential{Type: "oauth", Access: "fixture-access"}); err != nil {
		t.Fatal(err)
	}
	screen, err = c.screen(d.ID)
	if err != nil {
		t.Fatal(err)
	}
	enable := sendingControl(t, screen, "enable-email-sending")
	if len(enable.Fields) != 0 || len(enable.Args) != 4 || enable.Args[3] != "" {
		t.Fatal("bundled permission upgrade requests private client material")
	}
	for _, mutate := range []func(*connector.Descriptor){
		func(d *connector.Descriptor) { d.OAuthTokenURL = "https://example.com/token" },
		func(d *connector.Descriptor) { d.OAuthClientID = "another-client" },
		func(d *connector.Descriptor) { d.OAuthAuthorizeURL = "https://example.com/authorize" },
		func(d *connector.Descriptor) { d.Resource = "https://example.com" },
		func(d *connector.Descriptor) { d.OAuthRedirectURL = "http://localhost/elsewhere" },
	} {
		changed := d
		mutate(&changed)
		if usesBundledGoogle(changed) {
			t.Fatal("distribution client material could reach a changed endpoint or client")
		}
	}
}

func TestGoogleSignInCanCoverEmailAndCalendarAtOnce(t *testing.T) {
	both, err := googleSignInScopes(googleAccessEmailCalendar)
	if err != nil || !strings.Contains(both, connector.GoogleDailyOAuthScopes) || !strings.Contains(both, connector.GoogleCalendarReadScope) || strings.Contains(both, connector.GoogleCalendarWriteScope) {
		t.Fatalf("email and calendar should be read-only scopes in one request: %q %v", both, err)
	}
	if only, _ := googleSignInScopes(googleAccessEmail); strings.Contains(only, "calendar") {
		t.Fatalf("email only must not ask for the calendar: %q", only)
	}
	if _, err := googleSignInScopes("everything"); err == nil {
		t.Fatal("an unknown access choice is refused")
	}
	if field := googleAccessField(); field.Value != googleAccessEmailCalendar || len(field.Options) != 2 {
		t.Fatalf("field=%+v", field)
	}
}
