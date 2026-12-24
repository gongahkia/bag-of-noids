package main

import (
	"context"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/gongahkia/bag-of-noids/internal/approvalgrant"
	"github.com/gongahkia/bag-of-noids/internal/workapp"
)

func TestPermissionsListsAllowedRulesAndAsksAgain(t *testing.T) {
	c := followupControllerForTest(t)
	grants, err := approvalgrant.Open(c.stateDir)
	if err != nil {
		t.Fatal(err)
	}
	if err := grants.Add("command", "git\x00status", "Run `git status` without asking", time.Now()); err != nil {
		t.Fatal(err)
	}
	screen, err := permissionControl(context.Background(), c.stateDir, "status", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !permissionLists(screen, "Allowed", "git status") {
		t.Fatal("Allowed list missing", screen.Panel.Blocks)
	}
	for _, a := range screen.Actions {
		if a.Action == "allowed-revoke" {
			next, err := permissionControl(context.Background(), c.stateDir, a.Action, a.Args)
			if err != nil {
				t.Fatal(err)
			}
			if grants.Allows("command", "git\x00status") || !strings.Contains(next.Panel.Notice, "asks again") {
				t.Fatal("rule survived Ask again")
			}
			if _, err := permissionControl(context.Background(), c.stateDir, a.Action, a.Args); err == nil {
				t.Fatal("stale Ask again accepted")
			}
			return
		}
	}
	t.Fatal("no Ask again action")
}

func permissionLists(screen workapp.ControlScreen, title, text string) bool {
	for _, block := range screen.Panel.Blocks {
		if block.Title == title {
			return strings.Contains(strings.Join(block.Lines, "\n"), text)
		}
	}
	return false
}

func TestPermissionsSwitchesTheSecondCheckAndListsRefusals(t *testing.T) {
	c := followupControllerForTest(t)
	grants, err := approvalgrant.Open(c.stateDir)
	if err != nil {
		t.Fatal(err)
	}
	for kind, label := range map[string]string{"desktop": "Control this computer", "schedule": "Change scheduled runs"} {
		if err := grants.Refuse(kind, "all", label, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	if err := grants.NoteChecked(approvalgrant.Checked{What: "Run `git status`", Reason: "Only reads", At: time.Now()}); err != nil {
		t.Fatal(err)
	}
	screen, err := permissionControl(context.Background(), c.stateDir, "check-off", nil)
	if err != nil {
		t.Fatal(err)
	}
	if grants.CheckOn() || !permissionLists(screen, "Second check", "Run `git status` · Only reads") || !permissionLists(screen, "Never allowed", "Change scheduled runs") || permissionLists(screen, "Never allowed", "Control this computer") || permissionLists(screen, "Allowed", "Change scheduled runs") {
		t.Fatal("switch or lists wrong", screen.Panel.Blocks)
	}
	for _, a := range screen.Actions {
		if a.Action == "refused-revoke" {
			if _, err := permissionControl(context.Background(), c.stateDir, a.Action, a.Args); err != nil {
				t.Fatal(err)
			}
		}
	}
	if grants.Denies("schedule", "all") {
		t.Fatal("refusal survived Ask again")
	}
	if _, err := permissionControl(context.Background(), c.stateDir, "check-on", nil); err != nil || !grants.CheckOn() {
		t.Fatal("second check did not turn back on", err)
	}
}

func TestPermissionsSetsAppsOnThisMacToNever(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("apps can only be shared on a Mac")
	}
	c := followupControllerForTest(t)
	grants, err := approvalgrant.Open(c.stateDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, step := range []struct {
		action string
		never  bool
	}{{"computer-ask", false}, {"computer-never", true}, {"computer-never", true}, {"computer-ask", false}} {
		screen, err := permissionControl(context.Background(), c.stateDir, step.action, nil)
		if err != nil {
			t.Fatal(step.action, err)
		}
		if grants.Denies("desktop", "all") != step.never {
			t.Fatal(step.action, "was not saved")
		}
		for _, a := range screen.Actions {
			if a.Group == "Computer" && (a.State == "chosen") != (a.Action == step.action) {
				t.Fatal("wrong choice shown", a)
			}
		}
	}
}
