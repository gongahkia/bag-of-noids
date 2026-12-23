package fileaccess

import (
	"os"
	"path/filepath"
	"strings"
)

// EngineFolder names the empty temporary folders a model engine runs in. A
// model that sees one as its working folder may ask for access to it.
const EngineFolder = "noids-codex-model-"

// InEngineFolder reports whether path lies in such a folder. It never holds the
// person's files, so asking them about it would only confuse.
func InEngineFolder(path string) bool {
	roots := []string{os.TempDir()}
	if resolved, err := filepath.EvalSymlinks(roots[0]); err == nil {
		roots = append(roots, resolved)
	}
	for _, root := range roots {
		if inside, err := filepath.Rel(root, filepath.Clean(path)); err == nil && strings.HasPrefix(inside, EngineFolder) {
			return true
		}
	}
	return false
}
