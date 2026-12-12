package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gongahkia/hot-cross-buns/internal/action"
	"github.com/gongahkia/hot-cross-buns/internal/artifact"
	"github.com/gongahkia/hot-cross-buns/internal/inbox"
	"github.com/gongahkia/hot-cross-buns/internal/jobs"
)

func TestScheduledJobUsesNotificationSettingAtDelivery(t *testing.T) {
	for _, change := range []struct{ before, after string }{{"on", "off"}, {"off", "on"}} {
		t.Run(change.before+"-to-"+change.after, func(t *testing.T) {
			state := t.TempDir()
			t.Setenv("HOT_CROSS_BUNS_STATE_DIR", state)
			t.Setenv("HOT_CROSS_BUNS_CONFIG_DIR", t.TempDir())
			set := func(value string) {
				t.Helper()
				if err := desktopNotificationSetting(value, io.Discard); err != nil {
					t.Fatal(err)
				}
			}
			set(change.before)
			store, err := jobs.Open(state)
			if err != nil {
				t.Fatal(err)
			}
			now := time.Now().UTC()
			if _, err := store.Save(jobs.Definition{
				Name: "Garden", Enabled: true, RunAt: now.Truncate(time.Minute).Add(-time.Minute), Timezone: "UTC", Missed: "run_once",
				SourcePath: t.TempDir(), Objective: "Check the garden", Mode: action.Inspect, Contract: artifact.InspectionContract(),
			}); err != nil {
				t.Fatal(err)
			}
			executed, delivered := false, false
			notifications := jobNotifications{send: func(context.Context, string, inbox.Entry) error {
				delivered = true
				return nil
			}}
			runScheduledJobs(context.Background(), store, state, notifications, now, func(context.Context, jobs.Definition, string, ...string) (jobResult, error) {
				executed = true
				set(change.after)
				return jobResult{Status: "completed", Summary: "Water the basil."}, nil
			})
			want := change.after == "on"
			if !executed || delivered != want {
				t.Fatalf("executed = %t, desktop delivery = %t, want delivery = %t", executed, delivered, want)
			}
			_, err = os.Stat(filepath.Join(state, "hot-cross-buns", phoneOutboxFile))
			if want && err != nil || !want && !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("phone outbox error = %v, want delivery = %t", err, want)
			}
			override := !want
			notifications.override = &override
			if notifications.enabled() != override {
				t.Fatal("explicit --notify override lost")
			}
		})
	}
}

// A delivered job update reaches the phone outbox once, even when the desktop
// notification fails and is retried, and the file keeps only recent updates.
func TestJobNotificationWritesThePhoneOutboxOnce(t *testing.T) {
	state := t.TempDir()
	store, _ := inbox.Open(state)
	entry, err := store.Add(inbox.Entry{Kind: "job", Title: "Morning brief", Summary: strings.Repeat("é", 300), Status: "completed", OriginConversationID: "chat-1"})
	if err != nil {
		t.Fatal(err)
	}
	failing := func(context.Context, string, inbox.Entry) error { return errors.New("no desktop") }
	if err := sendJobNotification(context.Background(), state, entry.ID, time.Now(), failing); err == nil {
		t.Fatal("failed desktop delivery accepted")
	}
	retryJobNotifications(context.Background(), state, time.Now().Add(time.Hour), failing)
	read := func() phoneOutbox {
		data, err := os.ReadFile(filepath.Join(state, "hot-cross-buns", phoneOutboxFile))
		if err != nil {
			t.Fatal(err)
		}
		var outbox phoneOutbox
		if err := json.Unmarshal(data, &outbox); err != nil {
			t.Fatal(err)
		}
		return outbox
	}
	outbox := read()
	if len(outbox.Items) != 1 || outbox.Items[0].ID != entry.ID || outbox.Items[0].Seq != 1 || outbox.Items[0].Conversation != "chat-1" {
		t.Fatalf("outbox = %+v", outbox)
	}
	if body := outbox.Items[0].Body; len(body) > 243 || !strings.HasSuffix(body, "…") || !strings.HasPrefix(body, "é") {
		t.Fatalf("body not bounded on a character boundary: %q", body)
	}
	for i := 0; i < phoneOutboxLimit+5; i++ {
		if err := recordPhoneUpdate(state, inbox.Entry{ID: "extra-" + string(rune('a'+i%26)) + strings.Repeat("x", i), Title: "Extra"}); err != nil {
			t.Fatal(err)
		}
	}
	outbox = read()
	if len(outbox.Items) != phoneOutboxLimit || outbox.Items[len(outbox.Items)-1].Seq != outbox.Next-1 || outbox.Next != phoneOutboxLimit+7 {
		t.Fatalf("outbox not trimmed to recent updates: %d items, next %d", len(outbox.Items), outbox.Next)
	}
	retried := false
	retryJobNotifications(context.Background(), state, time.Now().Add(2*time.Hour), func(context.Context, string, inbox.Entry) error {
		retried = true
		return nil
	})
	if !retried || read().Next != outbox.Next {
		t.Fatal("a desktop retry after eviction must not requeue the old phone update")
	}
}
