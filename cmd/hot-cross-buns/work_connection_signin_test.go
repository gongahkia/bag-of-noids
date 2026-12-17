package main

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/gongahkia/hot-cross-buns/internal/auth"
	"github.com/gongahkia/hot-cross-buns/internal/connector"
)

func nativeConnectionFixture(t *testing.T, serverURL string) (string, connector.Descriptor, auth.Store) {
	t.Helper()
	root := t.TempDir()
	t.Setenv("HOT_CROSS_BUNS_STATE_DIR", root)
	t.Setenv("HOT_CROSS_BUNS_CONFIG_DIR", t.TempDir())
	d := connector.Descriptor{Version: 1, ID: "google", Name: "Personal Google", Kind: connector.KindGoogle, Resource: serverURL, Authentication: connector.AuthOAuth, OAuthClientID: "desktop-client", OAuthAuthorizeURL: serverURL + "/authorize", OAuthTokenURL: serverURL + "/token", OAuthRedirectURL: connector.GoogleOAuthRedirectURL, OAuthScopes: "openid https://www.googleapis.com/auth/userinfo.email " + connector.GoogleDailyOAuthScopes}
	if err := addNativeConnection(d); err != nil {
		t.Fatal(err)
	}
	credentials, err := hotCrossBunsCredentials()
	if err != nil {
		t.Fatal(err)
	}
	return root, d, credentials
}
func finishNativeSignIn(t *testing.T, s *connectionSignIn) connectionSignInStatus {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		status := s.Status()
		if status.Done {
			return status
		}
		time.Sleep(time.Millisecond * 5)
	}
	t.Fatal("sign-in did not settle")
	return connectionSignInStatus{}
}
func TestNativeConnectionReviewRejectsStaleDisconnectAndProtectsSecrets(t *testing.T) {
	root, d, credentials := nativeConnectionFixture(t, "https://example.com")
	controller := &connectionControls{stateDir: root}
	old := auth.Credential{Type: "oauth", Access: "old-secret"}
	if err := credentials.Put(d.CredentialRef(), old); err != nil {
		t.Fatal(err)
	}
	screen, err := controller.call(context.Background(), "status", []string{d.ID})
	if err != nil {
		t.Fatal(err)
	}
	var args []string
	for _, a := range screen.Actions {
		if a.Action == "disconnect" {
			args = a.Args
		}
	}
	if len(args) != 3 {
		t.Fatal("disconnect not available")
	}
	if strings.Contains(screen.Panel.Subtitle, "authenticated") {
		t.Fatal("local credentials claimed verified access")
	}
	next := auth.Credential{Type: "oauth", Access: "new-secret"}
	_ = credentials.Put(d.CredentialRef(), next)
	if _, err = controller.call(context.Background(), "disconnect", args); !errors.Is(err, auth.ErrCredentialChanged) {
		t.Fatal("stale disconnect accepted", err)
	}
	current, _, _ := credentials.Read(d.CredentialRef())
	if current.Access != next.Access {
		t.Fatal("new credentials removed")
	}
}
