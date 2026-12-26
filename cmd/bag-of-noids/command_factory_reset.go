package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/gongahkia/bag-of-noids/internal/names"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/gongahkia/bag-of-noids/internal/config"
	"github.com/gongahkia/bag-of-noids/internal/keychain"
	"github.com/gongahkia/bag-of-noids/internal/state"
)

// factoryResetCommand permanently deletes everything this profile holds: every
// chat, memory, scheduled task, connection and setting, and the connection
// keys in the Keychain. The app that runs it stops its own runtime first and
// clears its own files after (web/factory-reset.mjs). Sign-ins of Codex, Claude
// Code and other agent tools live in their own folders and stay.
//
// Nothing is deleted while other work uses the profile or the background
// checker is running, the same checks an update makes (desktop_update.go).
func factoryResetCommand(args []string, out io.Writer) error {
	if len(args) != 1 || args[0] != "--yes" {
		return errors.New("usage: bag-of-noids factory-reset --yes; this permanently deletes all chats, memory, scheduled runs, connections and settings")
	}
	root, err := state.ResolveDir("")
	if err != nil {
		return err
	}
	release, err := state.Guard(root, true)
	if err != nil {
		return errors.New("Bag of Noids is still working on something; finish or stop it, then try again")
	}
	defer release()
	profile := filepath.Join(root, names.Data(root))
	if payload, err := os.ReadFile(filepath.Join(profile, "jobs", "supervisor.lock")); err == nil {
		if pid, parseErr := strconv.Atoi(strings.TrimSpace(string(payload))); parseErr == nil && pid > 0 && processAlive(pid) {
			return errors.New("background checks are still running; turn off start at login in Settings › Scheduled runs, then try again")
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("cannot inspect background checks: %w", err)
	}
	configuration, err := config.ResolveDir("")
	if err != nil {
		return err
	}
	settings, err := config.New(configuration)
	if err != nil {
		return err
	}
	removed := 0
	entries, err := os.ReadDir(profile)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		// The guard held above stays; everything else in the profile goes.
		if entry.Name() == ".data-lock" {
			continue
		}
		if err := os.RemoveAll(filepath.Join(profile, entry.Name())); err != nil {
			return fmt.Errorf("removed %d items before stopping: %w", removed, err)
		}
		removed++
	}
	if err := os.Remove(settings.Path()); err == nil {
		removed++
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("removed %d items before stopping: %w", removed, err)
	}
	if err := keychain.Clear(keychain.ForProcess()); err != nil {
		return err
	}
	return json.NewEncoder(out).Encode(map[string]any{"reset": true, "removed": removed})
}
