package extension

import (
	"strings"
	"testing"

	"github.com/gongahkia/hot-cross-buns/internal/keychain"
)

func TestExtensionKeysAreDeclaredInjectedAndRemovedFromOutput(t *testing.T) {
	for _, bad := range [][]string{{"lowercase"}, {"PATH"}, {"HCB_TOKEN"}, {"DYLD_X"}, {"A_KEY", "A_KEY"}, {"K1", "K2", "K3", "K4", "K5", "K6", "K7", "K8", "K9"}} {
		if validatePermissions(Permissions{Secrets: bad}) == nil {
			t.Fatalf("%v should be refused", bad)
		}
	}
	if err := validatePermissions(Permissions{Secrets: []string{"WEATHER_API_KEY"}}); err != nil {
		t.Fatal(err)
	}

	prior := Secrets
	t.Cleanup(func() { Secrets = prior })
	Secrets = keychain.Directory(t.TempDir())
	if _, _, err := secretEnvironment("weather", []string{"WEATHER_API_KEY"}); err == nil || !strings.Contains(err.Error(), "Settings → Extensions") {
		t.Fatalf("a missing key must say where to paste it: %v", err)
	}
	if SecretSaved("weather", "WEATHER_API_KEY") {
		t.Fatal("nothing saved yet")
	}
	if err := Secrets.Set(SecretName("weather", "WEATHER_API_KEY"), "sk-live-123456"); err != nil {
		t.Fatal(err)
	}
	env, values, err := secretEnvironment("weather", []string{"WEATHER_API_KEY"})
	if err != nil || len(env) != 1 || env[0] != "WEATHER_API_KEY=sk-live-123456" || !SecretSaved("weather", "WEATHER_API_KEY") {
		t.Fatalf("env=%v err=%v", env, err)
	}
	if got := redactSecrets(`{"content":"key is sk-live-123456"}`, values); strings.Contains(got, "sk-live") {
		t.Fatalf("the key leaked: %s", got)
	}
	if !strings.Contains((Permissions{Secrets: []string{"WEATHER_API_KEY"}}).Describe(), "WEATHER_API_KEY") {
		t.Fatal("the review must name the keys")
	}
}
