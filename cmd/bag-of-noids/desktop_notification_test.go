package main

import (
	"context"
	"encoding/base64"
	"errors"
	"os/exec"
	"runtime"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/gongahkia/bag-of-noids/internal/inbox"
)

func TestDesktopNotificationTextCannotBecomeAppleScript(t *testing.T) {
	payload := `\"); do shell script "touch SHOULD_NEVER_RUN" --`
	name, args, err := desktopNotificationCommand("darwin", payload, payload)
	if err != nil || name != "osascript" || len(args) != 5 || strings.Contains(args[1], payload) || args[2] != "--" || args[3] != payload || args[4] != "Bag of Noids: "+payload {
		t.Fatal("notification text was interpolated into program", args, err)
	}
	if runtime.GOOS == "darwin" {
		// Exercise native argument parsing without displaying a notification or
		// evaluating the payload as program text.
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		out, err := exec.CommandContext(ctx, "osascript", "-e", "on run argv\nreturn item 1 of argv\nend run", "--", payload).Output()
		if err != nil || strings.TrimSuffix(string(out), "\n") != payload {
			t.Fatal("native argv isolation failed", err)
		}
	}
	_, args, err = desktopNotificationCommand("linux", "--help", "--icon=bad")
	if err != nil || args[0] != "--" {
		t.Fatal("notification text can become command options")
	}
}

func TestDesktopNotificationRetryUsesOnlyAdmittedUnreadUpdates(t *testing.T) {
	state := t.TempDir()
	s, _ := inbox.Open(state)
	add := func(title string) inbox.Entry {
		e, err := s.Add(inbox.Entry{Kind: "job", Title: title, Status: "completed"})
		if err != nil {
			t.Fatal(err)
		}
		return e
	}
	e := add("Queued")
	_ = add("Historical unread")
	now := time.Now()
	if err := sendJobNotification(context.Background(), state, e.ID, now, func(context.Context, string, inbox.Entry) error { return errors.New("unavailable") }); err == nil {
		t.Fatal("failed handoff accepted")
	}
	calls := 0
	send := func(_ context.Context, _ string, entry inbox.Entry) error {
		calls++
		if entry.Title != "Queued" {
			t.Fatal("historical update was newly admitted")
		}
		return nil
	}
	retryJobNotifications(context.Background(), state, now.Add(time.Second), send)
	if calls != 0 {
		t.Fatal("retry backoff bypassed")
	}
	retryJobNotifications(context.Background(), state, now.Add(time.Minute), send)
	retryJobNotifications(context.Background(), state, now.Add(time.Hour), send)
	if calls != 1 {
		t.Fatal("retry did not deduplicate successful OS handoff", calls)
	}
}

func TestWindowsToastKeepsUntrustedTextOutOfTheScript(t *testing.T) {
	payload := "'; Remove-Item C:\\ -Recurse; '\" $(calc)"
	name, args, err := desktopNotificationCommand("windows", payload, payload)
	if err != nil || name != "powershell.exe" || args[len(args)-2] != "-EncodedCommand" {
		t.Fatal(name, args, err)
	}
	raw, err := base64.StdEncoding.DecodeString(args[len(args)-1])
	if err != nil || len(raw)%2 != 0 {
		t.Fatal(err)
	}
	units := make([]uint16, len(raw)/2)
	for i := range units {
		units[i] = uint16(raw[2*i]) | uint16(raw[2*i+1])<<8
	}
	script := string(utf16.Decode(units))
	if strings.Contains(script, "Remove-Item") || strings.Contains(script, "calc") || !strings.Contains(script, base64.StdEncoding.EncodeToString([]byte(payload))) {
		t.Fatalf("untrusted text reached the script: %s", script)
	}
}
