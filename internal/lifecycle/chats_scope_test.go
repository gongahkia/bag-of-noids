package lifecycle

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// "Chats and memory" deletes transcripts and what was learned from them
// together, and keeps scheduled runs, snapshots and settings.
func TestChatsScopeDeletesChatsAndMemoryOnly(t *testing.T) {
	root := t.TempDir()
	s, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	removed := []string{"conversations/c1/transcript.jsonl", "memory/facts.json", "learnings/l.json", "traces/t.txt", "retrieval/index.json", "observations/o.json"}
	kept := []string{"goals/g.json", "jobs/definitions/j.json", "snapshots/manifests/s.json", "usage/u.json"}
	for _, path := range append(append([]string(nil), removed...), kept...) {
		text := "synthetic"
		if strings.HasSuffix(path, ".json") {
			text = "{}"
		}
		writeFixture(t, root, path, text)
	}
	writeFixture(t, root, "phone-outbox.json", "{}")
	p, err := s.PreviewDelete(context.Background(), "chats")
	if err != nil {
		t.Fatal(err)
	}
	if p.Scope != "chats" || p.Files != len(removed) {
		t.Fatalf("review selected %d files in %q, want %d", p.Files, p.Scope, len(removed))
	}
	if _, err := s.Apply(context.Background(), p.ID); err != nil {
		t.Fatal(err)
	}
	for _, path := range append(removed, "phone-outbox.json") {
		if _, err := os.Stat(filepath.Join(root, "bag-of-noids", path)); !os.IsNotExist(err) {
			t.Fatalf("%s survived", path)
		}
	}
	for _, path := range kept {
		if _, err := os.Stat(filepath.Join(root, "bag-of-noids", path)); err != nil {
			t.Fatalf("%s was deleted: %v", path, err)
		}
	}
}

// The running app rewrites its own files every few seconds. That must not stop
// a deletion; a chat that arrived since must.
func TestChatsDeletionIgnoresHousekeepingButNotNewChats(t *testing.T) {
	root, ctx := t.TempDir(), context.Background()
	s, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"conversations/c1/transcript.jsonl", "cache/conversations-v1.sqlite", "plugin-events/waiting.json"} {
		writeFixture(t, root, path, "{}")
	}
	p, err := s.PreviewDelete(ctx, "chats")
	if err != nil {
		t.Fatal(err)
	}
	writeFixture(t, root, "conversations/c2/transcript.jsonl", "{}")
	if _, err = s.Apply(ctx, p.ID); !errors.Is(err, ErrChanged) {
		t.Fatalf("a chat nobody reviewed was not refused: %v", err)
	}
	if p, err = s.PreviewDelete(ctx, "chats"); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"cache/conversations-v1.sqlite", "cache/conversations-v1.sqlite-wal", "plugin-events/waiting.json", "conversations/.primary-lock"} {
		writeFixture(t, root, path, `{"later":true}`)
	}
	if _, err = s.Apply(ctx, p.ID); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"conversations/c1", "conversations/c2", "cache/conversations-v1.sqlite", "cache/conversations-v1.sqlite-wal", "plugin-events/waiting.json"} {
		if _, err := os.Stat(filepath.Join(root, "bag-of-noids", path)); !os.IsNotExist(err) {
			t.Fatalf("%s survived", path)
		}
	}
}
