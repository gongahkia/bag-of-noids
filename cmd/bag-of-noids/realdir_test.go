package main

import (
	"path/filepath"
	"testing"
)

// realTempDir returns a test directory by its resolved path. On macOS
// t.TempDir is under /var, a link to /private/var, and the app stores folders
// by their resolved path.
func realTempDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return dir
}
