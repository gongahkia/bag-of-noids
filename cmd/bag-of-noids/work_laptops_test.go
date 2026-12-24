package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gongahkia/bag-of-noids/internal/basket"
	"github.com/gongahkia/bag-of-noids/internal/inbox"
	"github.com/gongahkia/bag-of-noids/internal/jobs"
	"github.com/gongahkia/bag-of-noids/internal/keychain"
	"github.com/gongahkia/bag-of-noids/internal/workrun"
)

type twoLaptops struct {
	t          *testing.T
	mail       *basket.Memory
	home, work *basket.Laptops
	homeState  string
	workState  string
	toWork     string
}

func (p twoLaptops) deliver() {
	p.t.Helper()
	for range 3 {
		for _, l := range []*basket.Laptops{p.home, p.work} {
			if err := l.Deliver(context.Background(), p.mail); err != nil {
				p.t.Fatal(err)
			}
		}
	}
}

func pairedLaptops(t *testing.T) twoLaptops {
	t.Helper()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(os.Getenv("HOME"), ".config"))
	p := twoLaptops{t: t, mail: &basket.Memory{}, homeState: t.TempDir(), workState: t.TempDir()}
	// A round the app starts by itself reaches no real relay, and ends before
	// its folder goes.
	t.Setenv("BAG_OF_NOIDS_BASKET_RELAYS", "ws://127.0.0.1:9")
	t.Cleanup(func() { laptopMail.mu.Lock(); laptopMail.mu.Unlock() }) //nolint:staticcheck
	var err error
	p.home, err = basket.OpenLaptops(p.homeState, keychain.Directory(t.TempDir()))
	must(err)
	p.work, err = basket.OpenLaptops(p.workState, keychain.Directory(t.TempDir()))
	must(err)
	code, err := p.home.PairingCode("Home")
	must(err)
	_, err = p.work.UseCode(code, "Work")
	must(err)
	p.deliver()
	view, err := p.home.View()
	must(err)
	p.toWork = view.Laptops[0].ID()
	must(p.home.Confirm(p.toWork))
	p.deliver()
	return p
}

func TestLaptopTaskRunsAsABoundedJobAndComesBack(t *testing.T) {
	p := pairedLaptops(t)
	folder, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := p.work.SetFolders([]basket.Folder{{Name: "Reports", Path: folder}}); err != nil {
		t.Fatal(err)
	}
	p.deliver()
	asked, err := p.home.Give("", "chat-1", basket.Task{Title: "Sum up", Prompt: "Sum up the reports.", Folder: "Reports", File: "sum.md"})
	if err != nil {
		t.Fatal(err)
	}
	p.deliver()
	now := time.Now()
	if err := doLaptopWork(p.workState, p.work, now); err != nil {
		t.Fatal(err)
	}
	store, err := jobs.Open(p.workState)
	if err != nil {
		t.Fatal(err)
	}
	definition, err := store.Load(laptopJobPrefix + asked.ID)
	if err != nil {
		t.Fatal(err)
	}
	if definition.SourcePath != folder || definition.Mode != "draft" || definition.Contract.ExternalActions != "forbid" || len(definition.ConnectorIDs) != 0 || definition.PersonalContext || definition.EnableCode {
		t.Fatalf("the task got more than its folder: %+v", definition)
	}
	if _, due, err := jobs.Due(definition, now); err != nil || !due {
		t.Fatalf("it does not start now: %v %v", due, err)
	}
	request, err := preparedJobWorkRequest(definition, p.workState)
	if err != nil || request.System != laptopTaskGuidance || request.ForegroundApp {
		t.Fatalf("%v %q", err, request.System)
	}
	// It runs, and ends without a result of its own.
	claimed, attempt, ok, err := store.ClaimBegin(definition.ID, definition.RunAt)
	if err != nil || !ok {
		t.Fatal(ok, err)
	}
	if err := doLaptopWork(p.workState, p.work, now); err != nil {
		t.Fatal(err)
	}
	if view, _ := p.work.View(); len(view.Work) != 1 {
		t.Fatal("a running task was given up")
	}
	attempt.Status, attempt.Error, attempt.FinishedAt = "failed", "no model is set up", time.Now().UTC()
	if err := store.Record(attempt); err != nil {
		t.Fatal(err)
	}
	if entry, err := recordJobInbox(p.workState, claimed, attempt); err != nil || entry.ID != "" {
		t.Fatalf("the laptop that did it was told as well: %+v %v", entry, err)
	}
	for range 2 {
		if err := doLaptopWork(p.workState, p.work, now); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := store.Load(definition.ID); !os.IsNotExist(err) {
		t.Fatalf("the finished job is still there: %v", err)
	}
	p.deliver()
	for range 2 { // telling twice changes nothing
		if err := tellLaptopResults(p.homeState, p.home); err != nil {
			t.Fatal(err)
		}
	}
	updates, err := inbox.Open(p.homeState)
	if err != nil {
		t.Fatal(err)
	}
	entries, err := updates.ForConversation("chat-1", 0)
	if err != nil || len(entries) != 1 || entries[0].Status != "failed" || !strings.Contains(entries[0].Summary, "no model is set up") || entries[0].Title != "Sum up · from Work" {
		t.Fatalf("%+v %v", entries, err)
	}
}

func TestLaptopResultBringsItsFile(t *testing.T) {
	p := pairedLaptops(t)
	asked, err := p.home.Give(p.toWork, "chat-1", basket.Task{Title: "List", Prompt: "List.", File: "list.csv"})
	if err != nil {
		t.Fatal(err)
	}
	p.deliver()
	if err := p.work.Finish(asked.ID, basket.Result{Text: sendable("Here\x00 it is\u202e."), File: &basket.File{Name: "list.csv", Data: []byte("a,b\n")}}); err != nil {
		t.Fatal(err)
	}
	p.deliver()
	if err := tellLaptopResults(p.homeState, p.home); err != nil {
		t.Fatal(err)
	}
	view, err := p.home.View()
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"list.csv", "list 2.csv"} {
		saved, err := saveLaptopFile(p.homeState, view, asked.ID)
		if err != nil || filepath.Base(saved) != want {
			t.Fatalf("%q %v", saved, err)
		}
		if data, _ := os.ReadFile(saved); string(data) != "a,b\n" {
			t.Fatalf("%q", data)
		}
	}
}

func TestOnlyOrdinaryFoldersAreShared(t *testing.T) {
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	state := filepath.Join(home, "Library", "state")
	for _, path := range []string{"Documents/Reports", ".ssh", "Library/state", "Documents/.private/x"} {
		if err := os.MkdirAll(filepath.Join(home, path), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(filepath.Join(home, ".ssh"), filepath.Join(home, "Documents", "keys")); err != nil {
		t.Fatal(err)
	}
	if got, err := shareableFolder(state, "~/Documents/Reports"); err != nil || got != filepath.Join(home, "Documents", "Reports") {
		t.Fatal(got, err)
	}
	for _, path := range []string{home, "/", "~/.ssh", "~/Documents/keys", "~/Library", "~/Library/state", "~/Documents/.private/x", "~/missing", "relative"} {
		if got, err := shareableFolder(state, path); err == nil {
			t.Errorf("shared %s as %s", path, got)
		}
	}
}

func TestChatGivesATaskToAnotherLaptop(t *testing.T) {
	p := pairedLaptops(t)
	c := appController{stateDir: p.homeState}
	prepare := func(value map[string]any) (workrun.AppMutation, error) {
		raw, _ := json.Marshal(value)
		return c.prepareLaptop(workrun.AppChange{Setting: "laptop", ConversationID: "chat-1", Value: raw})
	}
	mutation, err := prepare(map[string]any{"action": "give", "laptop": p.toWork, "title": "Look", "prompt": "Look."})
	if err != nil || mutation.Review || mutation.Summary != "Give “Look” to Work" {
		t.Fatalf("%+v %v", mutation, err)
	}
	for _, bad := range []map[string]any{
		{"action": "give", "title": "Look"},
		{"action": "give", "laptop": "someone", "title": "Look", "prompt": "Look."},
		{"action": "pair", "title": "x"},
		{"action": "cancel", "task": "nope"},
	} {
		if _, err := prepare(bad); err == nil {
			t.Errorf("accepted %v", bad)
		}
	}
	if notes := c.laptopNotes(); !strings.Contains(notes, `"name":"Work"`) {
		t.Fatal(notes)
	}
	screen, err := laptopControl(context.Background(), p.homeState, "inspect", []string{p.toWork})
	if err != nil || screen.Panel.Title != "Work" {
		t.Fatal(screen.Panel.Title, err)
	}
}
