package main

import (
	"github.com/gongahkia/bag-of-noids/internal/names"
	"os"
	"path/filepath"

	"github.com/gongahkia/bag-of-noids/internal/config"
	"github.com/gongahkia/bag-of-noids/internal/privatefs"
	"github.com/gongahkia/bag-of-noids/internal/state"
)

func preparePlatformProfile() error {
	root, err := state.ResolveDir("")
	if err != nil {
		return err
	}
	if err := privatefs.MkdirAll(filepath.Join(root, names.Data(root))); err != nil {
		return err
	}
	configuration, err := config.ResolveDir("")
	if err != nil {
		return err
	}
	if err := privatefs.MkdirAll(filepath.Join(configuration, names.Data(configuration))); err != nil {
		return err
	}
	if drafts := os.Getenv("BAG_OF_NOIDS_DESKTOP_DRAFT_DIR"); drafts != "" {
		return privatefs.MkdirAll(drafts)
	}
	return nil
}
