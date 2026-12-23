package fileaccess

import (
	"os"
	"path/filepath"
	"testing"
)

func TestOnlyAnEnginesOwnTemporaryFolderIsRecognised(t *testing.T) {
	own := filepath.Join(os.TempDir(), EngineFolder+"123", "work")
	if !InEngineFolder(own) {
		t.Fatal("the engine's folder was not recognised")
	}
	if resolved, err := filepath.EvalSymlinks(os.TempDir()); err == nil && !InEngineFolder(filepath.Join(resolved, EngineFolder+"123")) {
		t.Fatal("the resolved folder was not recognised")
	}
	for _, path := range []string{os.TempDir(), filepath.Join(os.TempDir(), "notes"), "/Users/someone/" + EngineFolder + "1", own + "/../../notes"} {
		if InEngineFolder(path) {
			t.Fatal("someone's own folder was refused", path)
		}
	}
}
