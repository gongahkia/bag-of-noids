package main

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/gongahkia/hot-cross-buns/internal/auth"
	"github.com/gongahkia/hot-cross-buns/internal/config"
	"github.com/gongahkia/hot-cross-buns/internal/connector"
)

func TestNativeEmailPermissionPublicationRestoresPriorGrantOnStaleConfig(t *testing.T) {
	_, d, credentials := nativeConnectionFixture(t, "https://example.com")
	old := auth.Credential{Type: "oauth", Access: "old-access", Refresh: "old-refresh"}
	if err := credentials.Put(d.CredentialRef(), old); err != nil {
		t.Fatal(err)
	}
	store, _ := config.DefaultStore()
	if err := store.Update(func(s *config.Settings) error { s.Connectors[0].Name = "Concurrent edit"; return nil }); err != nil {
		t.Fatal(err)
	}
	next, err := gmailSendingDescriptor(d, true)
	if err != nil {
		t.Fatal(err)
	}
	err = publishGooglePermission(d, next, credentials, &old, auth.Credential{Type: "oauth", Access: "new-access", Refresh: "new-refresh"})
	if err == nil {
		t.Fatal("stale publication accepted")
	}
	current, found, _ := credentials.Read(d.CredentialRef())
	if !found || !reflect.DeepEqual(current, old) {
		t.Fatal("failed settings publication left replacement grant")
	}
	configured, _, _ := configuredConnector(d.ID)
	if configured.Name != "Concurrent edit" || slices.Contains(strings.Fields(configured.OAuthScopes), connector.GoogleSendOAuthScope) {
		t.Fatal("concurrent settings edit overwritten")
	}
}
