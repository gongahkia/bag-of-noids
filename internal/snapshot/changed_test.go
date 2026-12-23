package snapshot

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestChangedSeesEditsWithoutReadingContents(t *testing.T) {
	source := t.TempDir()
	put := func(name, body string) {
		t.Helper()
		path := filepath.Join(source, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	put("notes.txt", "one")
	put("more/list.txt", "two")
	take := func() Manifest {
		t.Helper()
		manifest, err := Create(source, t.TempDir(), Options{})
		if err != nil {
			t.Fatal(err)
		}
		return manifest
	}
	expect := func(step string, manifest Manifest, want bool) {
		t.Helper()
		if got, err := Changed(manifest, Options{}); err != nil || got != want {
			t.Fatalf("%s: changed=%v, %v", step, got, err)
		}
	}
	first := take()
	expect("untouched", first, false)
	// Files a snapshot leaves out don't count.
	put(".env", "KEY=value")
	put("node_modules/pkg/index.js", "x")
	expect("left-out files", first, false)
	// Same size, later time.
	put("notes.txt", "two")
	if err := os.Chtimes(filepath.Join(source, "notes.txt"), time.Now(), time.Now().Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	expect("edited", first, true)
	second := take()
	expect("retaken", second, false)
	put("new.txt", "three")
	expect("added", second, true)
	third := take()
	if err := os.Remove(filepath.Join(source, "more", "list.txt")); err != nil {
		t.Fatal(err)
	}
	expect("removed", third, true)
	if err := os.RemoveAll(source); err != nil {
		t.Fatal(err)
	}
	if _, err := Changed(third, Options{}); err == nil {
		t.Fatal("a missing folder must be an error, not a change")
	}
}
