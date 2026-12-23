package main

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/gongahkia/bag-of-noids/internal/approvalgrant"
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
	if screen.Panel.Blocks[0].Title != "Allowed" || !strings.Contains(strings.Join(screen.Panel.Blocks[0].Lines, "\n"), "git status") {
		t.Fatal("Allowed list missing", screen.Panel.Blocks[0])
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
