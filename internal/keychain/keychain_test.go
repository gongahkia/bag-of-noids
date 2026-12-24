package keychain

import "testing"

// Were this to fail, tests would open the person's own Keychain.
func TestATestNeverReachesTheRealKeychain(t *testing.T) {
	t.Setenv("NOIDS_TEST_SECRETS_DIR", "")
	for name, backend := range map[string]Backend{"System": System(), "ForProcess": ForProcess()} {
		if _, real := backend.(system); real || backend == nil {
			t.Fatalf("%s gave %T", name, backend)
		}
	}
	if err := ForProcess().Set("example", "value"); err != nil {
		t.Fatal(err)
	}
	if value, ok, err := System().Get("example"); value != "value" || !ok || err != nil {
		t.Fatal(value, ok, err)
	}
}
