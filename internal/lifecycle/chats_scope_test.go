package lifecycle

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// "Chats and memory" deletes transcripts and what was learned from them
// together, and keeps scheduled tasks, snapshots and settings.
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
	for _, path := range removed {
		if _, err := os.Stat(filepath.Join(root, "hot-cross-buns", path)); !os.IsNotExist(err) {
			t.Fatalf("%s survived", path)
		}
	}
	for _, path := range kept {
		if _, err := os.Stat(filepath.Join(root, "hot-cross-buns", path)); err != nil {
			t.Fatalf("%s was deleted: %v", path, err)
		}
	}
}
