package main

import (
	"bytes"
	"errors"
	"os"
	"strings"
	"testing"

	noidsbrowser "github.com/gongahkia/bag-of-noids/internal/browser"
	"github.com/gongahkia/bag-of-noids/internal/state"
)

func TestBrowserStopRevokesUnavailableSession(t *testing.T) {
	stateDir := t.TempDir()
	t.Setenv("BAG_OF_NOIDS_STATE_DIR", stateDir)
	resolvedStateDir, err := state.ResolveDir(stateDir)
	if err != nil {
		t.Fatalf("ResolveStateDir: %v", err)
	}
	store, err := noidsbrowser.Open(resolvedStateDir)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	session, err := store.Start(noidsbrowser.StartOptions{})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	if _, _, err := noidsbrowser.CreateToken(store, session.ID); err != nil {
		t.Fatalf("CreateToken: %v", err)
	}
	var output bytes.Buffer
	if err := browserCommand([]string{"stop", session.ID}, &output); err != nil {
		t.Fatalf("browser stop: %v", err)
	}
	stopped, err := store.Get(session.ID)
	if err != nil || stopped.State != noidsbrowser.StateStopped {
		t.Fatalf("stopped session = %#v, %v", stopped, err)
	}
	if _, err := os.Stat(noidsbrowser.TokenPath(store, session.ID)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unavailable session token remained: %v", err)
	}
	if !strings.Contains(output.String(), "Revoked unavailable browser session") {
		t.Fatalf("browser stop output = %q", output.String())
	}
}

func TestBrowserStatusShowsPrivatePause(t *testing.T) {
	store, err := noidsbrowser.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	session, err := store.Start(noidsbrowser.StartOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.SetPaused(session.ID, true); err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	if err := writeBrowserStatus(&output, store); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), "paused=true") {
		t.Fatalf("private takeover is absent from status: %s", output.String())
	}
}
