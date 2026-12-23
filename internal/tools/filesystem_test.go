package tools

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gongahkia/bag-of-noids/internal/fileaccess"
	"github.com/gongahkia/bag-of-noids/internal/workchange"
)

func TestFilesystemLastReadIsWorkerScopedAndRejectsConcurrentChanges(t *testing.T) {
	store, err := fileaccess.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	task, err := fileaccess.NewTask(store, false, func(_ context.Context, _ fileaccess.Review) (string, error) {
		return "once", nil
	})
	if err != nil {
		t.Fatal(err)
	}
	first := LiveFilesystem(task, false, workchange.Recorder{})
	second := LiveFilesystem(task, false, workchange.Recorder{})
	path := filepath.Join(t.TempDir(), "notes.md")
	save := func(value string) {
		if err := os.WriteFile(path, []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
	}
	args := func(operation string) json.RawMessage {
		input := map[string]string{"operation": operation, "path": path}
		if operation == "write" {
			input["content"] = "# Updated by the worker"
			input["expected_sha256"] = "last_read"
		}
		data, err := json.Marshal(input)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	save("# Before")
	if _, err := first.Execute(t.Context(), args("read")); err != nil {
		t.Fatal(err)
	}
	if _, err := second.Execute(t.Context(), args("write")); err == nil || !strings.Contains(err.Error(), "current worker") {
		t.Fatalf("another worker reused a read version: %v", err)
	}
	save("# Concurrent change")
	if _, err := first.Execute(t.Context(), args("write")); err == nil || !strings.Contains(err.Error(), "file was not changed") {
		t.Fatalf("stale read version was accepted: %v", err)
	}
	if current, err := os.ReadFile(path); err != nil || string(current) != "# Concurrent change" {
		t.Fatalf("concurrent edit was lost: %q (%v)", current, err)
	}
	if _, err := first.Execute(t.Context(), args("read")); err != nil {
		t.Fatal(err)
	}
	if _, err := first.Execute(t.Context(), args("write")); err != nil {
		t.Fatal(err)
	}
	if current, err := os.ReadFile(path); err != nil || string(current) != "# Updated by the worker" {
		t.Fatalf("worker edit was not saved: %q (%v)", current, err)
	}
}
