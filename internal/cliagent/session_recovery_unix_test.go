//go:build darwin || linux

package cliagent

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
)

func TestSessionRecoversOnlyAfterItsProcessStopped(t *testing.T) {
	dir, binding := sessionFixture(t)
	s := readySession(t, dir, binding)
	id := s.record.ID
	if _, err := s.admit("one", "send", []byte("edit")); err != nil {
		t.Fatal(err)
	}
	s.record.ProcessOpen, s.record.ProcessGroup = true, os.Getpid()
	if group, err := syscall.Getpgid(os.Getpid()); err == nil {
		s.record.ProcessGroup = group
	}
	if err := s.saveLocked(); err != nil {
		t.Fatal(err)
	}
	s.Close()
	binding.Recover = true
	if _, err := openSession(dir, id, binding); !errors.Is(err, ErrSessionReconciliation) {
		t.Fatalf("recovered beside a live worker: %v", err)
	}
	stopped := exec.Command("true")
	stopped.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := stopped.Run(); err != nil {
		t.Skip(err)
	}
	path := filepath.Join(dir, id, "session.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var record SessionRecord
	if err := json.Unmarshal(raw, &record); err != nil {
		t.Fatal(err)
	}
	record.ProcessGroup = stopped.Process.Pid
	raw, _ = json.Marshal(record)
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	recovered, err := openSession(dir, id, binding)
	if err != nil {
		t.Fatal(err)
	}
	if recovered.record.ProcessOpen || recovered.record.Commands[0].Status != "interrupted" {
		t.Fatalf("recovery left an uncertain record: %+v", recovered.record)
	}
	recovered.Close()
	binding.Recover = false
	again, err := openSession(dir, id, binding)
	if err != nil {
		t.Fatal("a recovered session cannot be continued normally", err)
	}
	again.Close()
}
