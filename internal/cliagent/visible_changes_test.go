package cliagent

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gongahkia/bag-of-noids/internal/workchange"
)

func TestLocalCLIReplayUsesVerifiedPrivateCheckout(t *testing.T) {
	state := t.TempDir()
	r := fixtureRequest(t, `printf 'delegated\n' >> note.txt`)
	r.Edit = true
	r.Changes = workchange.Open(state, "thread", "local-run").Actor("codex · task-1", "Staged code")
	result, err := Run(context.Background(), r)
	if err != nil || !strings.Contains(string(result.Patch), "+delegated") {
		t.Fatalf("run: %+v %v", result, err)
	}
	files, err := filepath.Glob(filepath.Join(state, "bag-of-noids", "agent-changes", "*", "*.json"))
	if err != nil || len(files) != 2 {
		t.Fatalf("missing journal: %v %v", files, err)
	}
	for _, file := range files {
		if strings.HasSuffix(file, ".index.json") {
			continue
		}
		bytes, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		var record struct {
			Agent, Scope, State string
			Changes             []workchange.Change
		}
		if err := json.Unmarshal(bytes, &record); err != nil {
			t.Fatal(err)
		}
		if record.State != "committed" || record.Agent != "codex · task-1" || record.Scope != "Staged code" || len(record.Changes) != 1 ||
			string(record.Changes[0].Before.Data) != "original\n" || string(record.Changes[0].After.Data) != "original\ndelegated\n" {
			t.Fatalf("incorrect CLI capture: %+v", record)
		}
	}
	bytes, err := os.ReadFile(filepath.Join(r.Source, "note.txt"))
	if err != nil || string(bytes) != "original\n" {
		t.Fatalf("live source changed: %q %v", bytes, err)
	}
}

func TestLocalCLISessionReplayUsesPreviousTurnAsBaseline(t *testing.T) {
	state := t.TempDir()
	r := fixtureRequest(t, "")
	script, err := os.ReadFile("testdata/codex_rpc.sh")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(r.Config.Executable, script, 0700); err != nil {
		t.Fatal(err)
	}
	r.Edit = true
	r.Changes = workchange.Open(state, "conversation", "native-run").Actor("codex · task-1", "Staged code")
	request := SessionRequest{Request: r, Store: filepath.Join(r.Scratch, "sessions"), Owner: "conversation", Capture: "source-one"}
	for range 2 {
		result, err := RunSession(context.Background(), request)
		if err != nil {
			t.Fatal(err)
		}
		request.SessionID = result.SessionID
	}
	files, err := filepath.Glob(filepath.Join(state, "bag-of-noids", "agent-changes", "*", "*.json"))
	if err != nil || len(files) != 4 {
		t.Fatalf("turn records: %v %v", files, err)
	}
	var captured []workchange.Change
	for _, file := range files {
		if strings.HasSuffix(file, ".index.json") {
			continue
		}
		bytes, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		var record struct {
			State   string
			Changes []workchange.Change
		}
		if err := json.Unmarshal(bytes, &record); err != nil {
			t.Fatal(err)
		}
		if record.State != "committed" || len(record.Changes) != 1 {
			t.Fatalf("incorrect turn: %+v", record)
		}
		captured = append(captured, record.Changes[0])
	}
	if captured[0].After.SHA256 != captured[1].Before.SHA256 || string(captured[1].After.Data) != "after-2\n" {
		t.Fatalf("turn revisions did not compose: %+v", captured)
	}
}
