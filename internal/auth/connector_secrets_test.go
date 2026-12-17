package auth

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gongahkia/hot-cross-buns/internal/keychain"
)

func TestConnectorSecretsLeaveTheFileAndComeBack(t *testing.T) {
	secrets := t.TempDir()
	ConnectorSecrets = keychain.Directory(secrets)
	t.Cleanup(func() { ConnectorSecrets = nil })
	store, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	token, err := NewBearerToken("synthetic-connector-token", time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Put("connector-linear-0011223344556677", token); err != nil {
		t.Fatal(err)
	}
	if err := store.Put("openai", Credential{Type: apiKeyType, Key: "synthetic-provider-key"}); err != nil {
		t.Fatal(err)
	}
	file, _ := os.ReadFile(store.Path())
	if strings.Contains(string(file), "synthetic-connector-token") || !strings.Contains(string(file), inKeychain) {
		t.Fatalf("connector token stayed in the file: %s", file)
	}
	if !strings.Contains(string(file), "synthetic-provider-key") {
		t.Fatal("provider API keys should stay in the private file")
	}
	read, found, err := store.Read("connector-linear-0011223344556677")
	if err != nil || !found || read.Access != "synthetic-connector-token" {
		t.Fatalf("read = %+v %v %v", read, found, err)
	}
	// A missing Keychain entry reads as signed out and is never overwritten.
	_ = os.Remove(filepath.Join(secrets, "connector-linear-0011223344556677"))
	if _, found, _ := store.Read("connector-linear-0011223344556677"); found {
		t.Fatal("a connector whose secret is gone should read as signed out")
	}
	if err := store.Put("openai", Credential{Type: apiKeyType, Key: "synthetic-provider-key-2"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(secrets, "connector-linear-0011223344556677")); err == nil {
		t.Fatal("a placeholder was written over as a secret")
	}
	if err := store.Delete("connector-linear-0011223344556677"); err != nil {
		t.Fatal(err)
	}
}
