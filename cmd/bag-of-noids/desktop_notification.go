package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"github.com/gongahkia/bag-of-noids/internal/names"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"time"
	"unicode/utf16"

	"github.com/gongahkia/bag-of-noids/internal/config"
	"github.com/gongahkia/bag-of-noids/internal/hostproc"
	"github.com/gongahkia/bag-of-noids/internal/inbox"
	"github.com/gongahkia/bag-of-noids/internal/workspace"
)

type desktopSender func(context.Context, string, inbox.Entry) error

type jobNotifications struct {
	override *bool
	send     desktopSender
}

// The supervisor outlives settings changes and a job may run for several minutes.
// Only an explicit --notify flag pins the choice for the life of the process.
func (n jobNotifications) enabled() bool {
	if n.override != nil {
		return *n.override
	}
	settings, err := loadSettings()
	return err == nil && settings.Notifications.Desktop
}

func sendJobNotification(ctx context.Context, stateDir, id string, now time.Time, send desktopSender) error {
	if send == nil {
		return errors.New("desktop sender unavailable")
	}
	store, err := inbox.Open(stateDir)
	if err != nil {
		return err
	}
	_, err = store.SendDesktopNotification(id, now, func(e inbox.Entry) error {
		// A desktop retry can outlive the phone outbox's 50-entry history.
		if e.DesktopDelivery.Attempts == 1 {
			_ = recordPhoneUpdate(stateDir, e)
		}
		bounded, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		return send(bounded, stateDir, e)
	})
	return err
}

// Retry only deliveries already admitted, never every old unread inbox entry.
// Recheck quiet hours and mute policy on every pass. The delivery store also
// rechecks read/resolved state and limits attempts across supervisor restarts.
func retryJobNotifications(ctx context.Context, stateDir string, now time.Time, send desktopSender) {
	store, err := inbox.Open(stateDir)
	if err != nil {
		return
	}
	entries, err := store.List(true, 0)
	if err != nil {
		return
	}
	attempts := 0
	for _, entry := range entries {
		if ctx.Err() != nil || attempts == 4 {
			return
		}
		if !entry.DesktopRetryDue(now) || !goalAllowsDesktopNotification(stateDir, entry.GoalID, now, entry.Urgent) {
			continue
		}
		attempts++
		_ = sendJobNotification(ctx, stateDir, entry.ID, now, send)
	}
}

func desktopNotificationCommand(platform, title, body string) (string, []string, error) {
	switch platform {
	case "darwin":
		// Source is constant. Untrusted model/source text is passed as argv so it
		// cannot end a quoted literal and execute AppleScript commands.
		return "osascript", []string{"-e", "on run argv\ndisplay notification (item 1 of argv) with title (item 2 of argv)\nend run", "--", body, "Bag of Noids: " + title}, nil
	case "linux":
		return "notify-send", []string{"--", "Bag of Noids: " + title, body}, nil
	case "windows":
		return "powershell.exe", []string{"-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-EncodedCommand", windowsToastCommand("Bag of Noids: "+title, body)}, nil
	default:
		return "", nil, errors.New("desktop notifications are unavailable on this platform")
	}
}

func desktopNotification(ctx context.Context, stateDir string, entry inbox.Entry) error {
	if runtime.GOOS == "darwin" {
		if executable, err := os.Executable(); err == nil {
			helper := filepath.Join(filepath.Dir(executable), "NoidsNotifications.app", "Contents", "MacOS", "noids-notifications")
			if info, err := os.Stat(helper); err == nil && info.Mode().IsRegular() {
				path := filepath.Join(stateDir, names.Data(stateDir), "notification-web.json")
				root, err := workspace.Open(filepath.Dir(path))
				if err == nil {
					_, err = root.ReadRegularFile(filepath.Base(path), 8192)
					if err == nil {
						request, err := json.Marshal(map[string]string{"title": entry.Title, "body": entry.Summary, "path": path, "kind": "update", "id": entry.ID})
						if err != nil {
							return err
						}
						command := hostproc.CommandContext(ctx, helper, "--deliver")
						command.Stdin = bytes.NewReader(request)
						command.WaitDelay = time.Second
						return command.Run()
					}
				}
			}
		}
	}
	name, args, err := desktopNotificationCommand(runtime.GOOS, entry.Title, entry.Summary)
	if err != nil {
		return err
	}
	command := hostproc.CommandContext(ctx, name, args...)
	command.WaitDelay = time.Second
	return command.Run()
}

// windowsToastCommand builds a PowerShell toast script. Untrusted title and
// body travel as base64 literals, which contain no quote characters, so they
// cannot end a string and run commands. The AppUserModelID is PowerShell's own,
// which Windows shows without a registered Start-menu shortcut.
func windowsToastCommand(title, body string) string {
	b64 := func(value string) string { return base64.StdEncoding.EncodeToString([]byte(value)) }
	script := "$d={param($v)[Text.Encoding]::UTF8.GetString([Convert]::FromBase64String($v))};" +
		"$t=& $d '" + b64(title) + "';$b=& $d '" + b64(body) + "';" +
		"[Windows.UI.Notifications.ToastNotificationManager,Windows.UI.Notifications,ContentType=WindowsRuntime]|Out-Null;" +
		"$x=[Windows.UI.Notifications.ToastNotificationManager]::GetTemplateContent([Windows.UI.Notifications.ToastTemplateType]::ToastText02);" +
		"$n=$x.GetElementsByTagName('text');$n.Item(0).AppendChild($x.CreateTextNode($t))|Out-Null;$n.Item(1).AppendChild($x.CreateTextNode($b))|Out-Null;" +
		"[Windows.UI.Notifications.ToastNotificationManager]::CreateToastNotifier('{1AC14E77-02E7-4E5D-B744-2EB1AE5198B7}\\WindowsPowerShell\\v1.0\\powershell.exe').Show([Windows.UI.Notifications.ToastNotification]::new($x))"
	// -EncodedCommand takes UTF-16LE base64.
	encoded := make([]byte, 0, len(script)*2)
	for _, r := range utf16.Encode([]rune(script)) {
		encoded = append(encoded, byte(r), byte(r>>8))
	}
	return base64.StdEncoding.EncodeToString(encoded)
}

// desktopNotificationSetting reads or changes Settings → Notifications for the
// web host: "status", "on" or "off". It prints {"enabled":bool}.
func desktopNotificationSetting(action string, out io.Writer) error {
	store, err := config.DefaultStore()
	if err != nil {
		return err
	}
	switch action {
	case "on", "off":
		if err := store.Update(func(settings *config.Settings) error {
			settings.Notifications.Desktop = action == "on"
			return nil
		}); err != nil {
			return err
		}
	case "status":
	default:
		return errors.New("desktop-notifications takes status, on or off")
	}
	settings, err := store.Load()
	if err != nil {
		return err
	}
	return json.NewEncoder(out).Encode(map[string]bool{"enabled": settings.Notifications.Desktop})
}
