// Package state resolves Bag of Noids' local state root. It deliberately owns only
// the process-wide location policy, not any execution or history model.
package state

import (
	"fmt"
	"github.com/gongahkia/bag-of-noids/internal/names"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// ResolveDir returns the local state root. Callers retain ownership of the
// subdirectory and data model they create below it.
func ResolveDir(override string) (string, error) {
	if strings.TrimSpace(override) != "" {
		return absoluteDirectory(override)
	}
	if configured := os.Getenv("BAG_OF_NOIDS_STATE_DIR"); strings.TrimSpace(configured) != "" {
		return absoluteDirectory(configured)
	}
	if configured := os.Getenv("XDG_STATE_HOME"); strings.TrimSpace(configured) != "" {
		return absoluteDirectory(configured)
	}
	if runtime.GOOS == "windows" {
		base, err := os.UserCacheDir()
		if err != nil {
			return "", fmt.Errorf("resolve local application data: %w", err)
		}
		return filepath.Join(base, names.App(base), "state"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve user state directory: %w", err)
	}
	return filepath.Join(home, ".local", "state"), nil
}

func absoluteDirectory(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("resolve state directory: %w", err)
	}
	return abs, nil
}
