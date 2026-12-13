package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gongahkia/hot-cross-buns/internal/extension"
	"github.com/gongahkia/hot-cross-buns/internal/extensionaccess"
	"github.com/gongahkia/hot-cross-buns/internal/workrun"
)

func TestExtensionTrialRepairAndStaleApprovals(t *testing.T) {
	t.Setenv("HOT_CROSS_BUNS_DATA_DIR", must(filepath.EvalSymlinks(t.TempDir())))
	c := appControllerForTest(t)
	store := must(extension.DefaultStore())
	grants := must(extensionaccess.Open(c.stateDir))
	proposal := func(action, result, expected string) workrun.AppChange {
		return extensionChange(t, map[string]any{
			"action": action, "id": "counter", "name": "Counter", "storage": true,
			"tools": []map[string]any{{
				"name": "count", "language": "python", "description": "Count records",
				"source": `import json, sys, pathlib
request = json.load(sys.stdin)
path = pathlib.Path(request["data_dir"]) / "state"
assert not path.exists()
path.write_text("temporary")
print(json.dumps({"content": json.dumps(` + result + `)}))
`,
				"parameters":    map[string]string{"type": "object"},
				"output_schema": map[string]any{"type": "integer", "minimum": 0},
				"examples":      []map[string]any{{"arguments": map[string]any{}, "expect_exact": expected}},
			}},
		})
	}
	apply := func(change workrun.AppChange) ExtensionSetupReview {
		t.Helper()
		m := must(c.Prepare(t.Context(), change))
		if !m.Review {
			t.Fatal("missing review")
		}
		if _, err := m.Apply(t.Context()); err != nil {
			t.Fatal(err)
		}
		return m.Preview.(ExtensionSetupReview)
	}
	failed := must(c.Prepare(t.Context(), proposal("trial", "12", "2")))
	if _, err := failed.Apply(t.Context()); err == nil || !strings.Contains(err.Error(), "exact expected") {
		t.Fatalf("accepted a partial match: %v", err)
	}
	envelope := must(c.Prepare(t.Context(), proposal("trial", "12", `{"content":"confidential-test-value"}`)))
	if _, err := envelope.Apply(t.Context()); err == nil || !strings.Contains(err.Error(), "content string") || strings.Contains(err.Error(), "confidential-test-value") {
		t.Fatalf("missing guidance or revealed the reviewed example: %v", err)
	}
	malformed := must(c.Prepare(t.Context(), proposal("trial", "'private-output'", "2")))
	if _, err := malformed.Apply(t.Context()); err == nil || !strings.Contains(err.Error(), "output_schema") || strings.Contains(err.Error(), "private-output") {
		t.Fatalf("passed a malformed response or disclosed its value: %v", err)
	}
	first := apply(proposal("trial", "2", "2"))
	if first.Action != "trial" || first.Hash == "" || len(must(store.List())) != 0 || len(stagedExtensionDrafts(t, store)) != 0 {
		t.Fatalf("trial left a draft or installed a tool: %+v", first)
	}
	active := apply(proposal("create", "2", "2"))
	if active.Hash != first.Hash {
		t.Fatal("different bytes installed for identical proposal")
	}
	installed := must(installedExtension(store, "counter"))
	data, ok := installed.DataDir()
	if !ok {
		t.Fatal("missing storage")
	}
	if err := os.MkdirAll(data, 0700); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(data, "state")
	if err := os.WriteFile(marker, []byte("retained"), 0600); err != nil {
		t.Fatal(err)
	}
	scope := extensionaccess.Scope{Extension: "counter", Hash: active.Hash, Tool: active.Tools[0]}
	if err := grants.Grant(scope); err != nil {
		t.Fatal(err)
	}
	trial := apply(proposal("trial", "3", "3"))
	if trial.FromHash != active.Hash || trial.Replaces || must(installedExtension(store, "counter")).Hash != active.Hash ||
		!must(grants.Get()).Allows(scope) || string(must(os.ReadFile(marker))) != "retained" {
		t.Fatal("trial modified installed state or grants")
	}
	stale := must(c.Prepare(t.Context(), proposal("update", "4", "4")))
	remove := must(c.Prepare(t.Context(), extensionChange(t, map[string]any{"action": "remove", "id": "counter"})))
	updated := apply(proposal("update", "3", "3"))
	if updated.Hash != trial.Hash || updated.FromHash != active.Hash || must(grants.Get()).Allows(scope) {
		t.Fatal("repair ignored review identity or retained obsolete permission")
	}
	for _, change := range []workrun.AppMutation{stale, remove} {
		if _, err := change.Apply(t.Context()); err == nil || !strings.Contains(err.Error(), "changed during review") {
			t.Fatalf("accepted a stale decision: %v", err)
		}
	}
	if must(installedExtension(store, "counter")).Hash != updated.Hash || len(stagedExtensionDrafts(t, store)) != 0 {
		t.Fatal("stale approval mutated the bundle or leaked a draft")
	}
	rollback := apply(extensionChange(t, map[string]any{"action": "rollback", "id": "counter"}))
	if rollback.Hash != first.Hash || must(grants.Get()).Allows(scope) || string(must(os.ReadFile(marker))) != "retained" {
		t.Fatal("rollback resurrected permissions or damaged private storage")
	}
}

func TestExtensionTrialRefusesNetworkAndMissingExamples(t *testing.T) {
	t.Setenv("HOT_CROSS_BUNS_DATA_DIR", t.TempDir())
	c := appControllerForTest(t)
	tool := map[string]any{"name": "check", "source": "print('abc')", "language": "python", "description": "Test"}
	value := map[string]any{"action": "trial", "id": "offline", "name": "Offline", "tools": []map[string]any{tool}}
	if _, err := c.Prepare(t.Context(), extensionChange(t, value)); err == nil || !strings.Contains(err.Error(), "example") {
		t.Fatalf("trial without examples: %v", err)
	}
	tool["examples"] = []map[string]any{{"arguments": map[string]any{}}}
	value["network"] = []string{"example.com"}
	if _, err := c.Prepare(t.Context(), extensionChange(t, value)); err == nil || !strings.Contains(err.Error(), "offline") {
		t.Fatalf("network trial: %v", err)
	}
}
