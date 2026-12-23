package tools

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/gongahkia/bag-of-noids/internal/fileaccess"
	"github.com/gongahkia/bag-of-noids/internal/sandbox"
	"github.com/gongahkia/bag-of-noids/internal/workchange"
	"github.com/gongahkia/bag-of-noids/internal/workspace"
)

type visibleRecord struct {
	State   string
	Omitted bool
	Changes []workchange.Change
	Command *workchange.Command
}

func latestVisibleRecord(t *testing.T, state string) visibleRecord {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(state, "bag-of-noids", "agent-changes", "*", "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	for i := len(files) - 1; i >= 0; i-- {
		if strings.HasSuffix(files[i], ".index.json") {
			continue
		}
		data, err := os.ReadFile(files[i])
		if err != nil {
			t.Fatal(err)
		}
		var record visibleRecord
		if err := json.Unmarshal(data, &record); err != nil {
			t.Fatal(err)
		}
		return record
	}
	t.Fatal("missing operation record")
	return visibleRecord{}
}

func visibleCheckout(t *testing.T) workspace.Root {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("requires POSIX shell")
	}
	root, err := workspace.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root.Path(), "note.txt"), []byte("original\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"init", "-q"}, {"add", "note.txt"}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = root.Path()
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git fixture: %s %v", output, err)
		}
	}
	return root
}

func TestVisibleCommandUsesOneExecutionAndTheActualResult(t *testing.T) {
	root := visibleCheckout(t)
	state := t.TempDir()
	argv := []string{"sh", "-c", "printf 'formatted\\n' >> note.txt; printf 'formatter output\\n'; printf 'warning\\n' >&2"}
	tool := RunCommand{Root: root, Policy: CommandPolicy{Allowed: [][]string{argv}, Sandbox: sandbox.Policy{Mode: sandbox.Off},
		Changes: workchange.Open(state, "thread", "run-single")}}
	raw, _ := json.Marshal(map[string][]string{"argv": argv})
	reply, err := tool.Execute(context.Background(), raw)
	if err != nil {
		t.Fatal(err)
	}
	var value struct{ Result CommandResult }
	if err := json.Unmarshal([]byte(reply.Content), &value); err != nil {
		t.Fatal(err)
	}
	record := latestVisibleRecord(t, state)
	if record.State != "committed" || record.Command == nil || record.Command.Output != value.Result.Output || strings.Count(record.Command.Output, "formatter output") != 1 || *record.Command.ExitCode != 0 {
		t.Fatalf("command record does not match tool result: %+v %+v", record, value)
	}
	data, err := os.ReadFile(filepath.Join(root.Path(), "note.txt"))
	if err != nil || string(data) != "original\nformatted\n" {
		t.Fatalf("unexpected worktree content: %q %v", data, err)
	}
	if len(record.Changes) != 1 || record.Changes[0].Path != "note.txt" || string(record.Changes[0].Before.Data) != "original\n" || string(record.Changes[0].After.Data) != string(data) {
		t.Fatalf("incorrect formatter changes: %+v", record.Changes)
	}
}

func TestVisibleCommandPreservesFailureCancellationAndTruncation(t *testing.T) {
	for _, test := range []struct {
		name, script, state string
		timeout             time.Duration
		cancel              bool
		exit                int
		truncated           bool
	}{
		{"exit", "printf 'complete output'; exit 7", "failed", time.Second, false, 7, true},
		{"deadline", "exec sleep 10", "failed", 100 * time.Millisecond, false, -1, false},
		{"cancel", "printf 'started'; exec sleep 10", "cancelled", 5 * time.Second, true, -1, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			root, state := visibleCheckout(t), t.TempDir()
			argv := []string{"sh", "-c", test.script}
			tool := RunCommand{Root: root, Policy: CommandPolicy{Allowed: [][]string{argv}, Timeout: test.timeout, MaxOutputBytes: 8,
				Sandbox: sandbox.Policy{Mode: sandbox.Off}, Changes: workchange.Open(state, "thread", "run-failure")}}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if test.cancel {
				timer := time.AfterFunc(400*time.Millisecond, cancel)
				defer timer.Stop()
			}
			raw, _ := json.Marshal(map[string][]string{"argv": argv})
			reply, err := tool.Execute(ctx, raw)
			if err != nil {
				t.Fatal(err)
			}
			var value struct{ Result CommandResult }
			if err := json.Unmarshal([]byte(reply.Content), &value); err != nil {
				t.Fatal(err)
			}
			record := latestVisibleRecord(t, state)
			if record.State != test.state || record.Command == nil || record.Command.ExitCode == nil || *record.Command.ExitCode != test.exit ||
				record.Command.Output != value.Result.Output || record.Command.Truncated != test.truncated || record.Command.TimedOut != (test.name == "deadline") || len(record.Changes) > 0 {
				t.Fatalf("incorrect result: %+v %+v", record, record.Command)
			}
		})
	}
}

func TestVisiblePatchMoveCapturesBothExactRevisions(t *testing.T) {
	root, state := visibleCheckout(t), t.TempDir()
	tool := ApplyPatch{Root: root, Changes: workchange.Open(state, "thread", "run-patch")}
	diff := "diff --git a/note.txt b/moved note.txt\nsimilarity index 100%\nrename from note.txt\nrename to moved note.txt\n"
	raw, _ := json.Marshal(map[string]string{"patch": diff})
	if _, err := tool.Execute(context.Background(), raw); err != nil {
		t.Fatal(err)
	}
	record := latestVisibleRecord(t, state)
	if record.State != "committed" || len(record.Changes) != 2 || record.Changes[0].Path != "note.txt" || record.Changes[0].After != nil ||
		record.Changes[1].Path != "moved note.txt" || record.Changes[1].Before != nil ||
		record.Changes[0].Before.SHA256 != record.Changes[1].After.SHA256 {
		t.Fatalf("incorrect move record: %+v", record)
	}
}

func TestVisibleCommandAvoidsAttributingOverlappingWrites(t *testing.T) {
	root, state := visibleCheckout(t), t.TempDir()
	argv := []string{"sh", "-c", "printf 'updated\\n' >> note.txt; printf ok"}
	tool := RunCommand{Root: root, Policy: CommandPolicy{Allowed: [][]string{argv}, Sandbox: sandbox.Policy{Mode: sandbox.Off},
		CompetingWrites: func() bool { return true }, Changes: workchange.Open(state, "thread", "run-concurrent")}}
	raw, _ := json.Marshal(map[string][]string{"argv": argv})
	if _, err := tool.Execute(context.Background(), raw); err != nil {
		t.Fatal(err)
	}
	record := latestVisibleRecord(t, state)
	if record.State != "committed" || record.Command.Output != "ok" || len(record.Changes) != 0 || !record.Omitted {
		t.Fatalf("concurrent writes were attributed to the command: %+v", record)
	}
}

func TestVisibleLiveFileChangeRequiresApprovalAndCurrentRevision(t *testing.T) {
	state := t.TempDir()
	store, err := fileaccess.Open(state)
	if err != nil {
		t.Fatal(err)
	}
	folder, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(folder, "note.txt")
	if err := os.WriteFile(path, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	approvals := 0
	task, err := fileaccess.NewTask(store, false, func(context.Context, fileaccess.Review) (string, error) {
		approvals++
		return "once", nil
	})
	if err != nil {
		t.Fatal(err)
	}
	tool := Filesystem{Task: task, Changes: workchange.Open(state, "thread", "live").Actor("Bag of Noids", "Live file")}
	ctx := context.Background()
	read, err := task.Execute(ctx, "read", path, "", "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	write := func(expected, content string) error {
		payload, _ := json.Marshal(map[string]string{"operation": "write", "path": path, "expected_sha256": expected, "content": content})
		_, err := tool.Execute(ctx, payload)
		return err
	}
	if err := write(read.SHA256, "first edit"); err != nil {
		t.Fatal(err)
	}
	record := latestVisibleRecord(t, state)
	if approvals < 2 || record.State != "committed" || len(record.Changes) != 1 ||
		string(record.Changes[0].Before.Data) != "original" || string(record.Changes[0].After.Data) != "first edit" {
		t.Fatalf("verified write not captured: %+v", record)
	}
	if err := write(read.SHA256, "stale edit"); err == nil {
		t.Fatal("stale write succeeded")
	}
	record = latestVisibleRecord(t, state)
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "first edit" || record.State != "failed" || len(record.Changes) != 0 {
		t.Fatalf("stale write produced a visual commit or changed the file: %q %v %+v", data, err, record)
	}
}
