package main

import (
	"context"
	"strings"
	"testing"

	"github.com/gongahkia/bag-of-noids/internal/basket"
	"github.com/gongahkia/bag-of-noids/internal/extension"
	"github.com/gongahkia/bag-of-noids/internal/extensionaccess"
	"github.com/gongahkia/bag-of-noids/internal/keychain"
)

func TestAFriendsPluginIsAddedOnlyAsShownAndOnlyOnAYes(t *testing.T) {
	c := pluginProfile(t)
	prepared, err := c.Prepare(context.Background(), extensionChange(t, map[string]any{"action": "create", "id": "tides", "name": "Tides", "description": "Shows the tide.", "network": []string{"*"},
		"checks": []map[string]any{{"name": "talk", "title": "After a reply", "tool": "tide", "on": "reply"}},
		"tools":  []map[string]any{{"name": "tide", "description": "Tide.", "language": "shell", "parameters": map[string]any{"type": "object"}, "source": "echo '{\"content\":\"high\"}'"}}}))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := prepared.Apply(context.Background()); err != nil {
		t.Fatal(err)
	}
	item, packed, err := sharedPlugin("tides")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := sharedPlugin("memory"); err == nil {
		t.Fatal("offered one of the app's own plugins")
	}

	// Ben's computer.
	ben := pluginProfile(t)
	mine, err := basket.Open(ben.stateDir, keychain.Directory(t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	ana, err := basket.Open(t.TempDir(), keychain.Directory(t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	box := &basket.Memory{}
	deliver := func(bags ...*basket.Basket) {
		t.Helper()
		for _, bag := range bags {
			if err := bag.Deliver(context.Background(), box, nil); err != nil {
				t.Fatal(err)
			}
		}
	}
	code, _ := mine.Invite("Ben")
	friend, err := ana.Accept(code, "Ana")
	if err != nil {
		t.Fatal(err)
	}
	deliver(ana, mine)
	view, _ := mine.View()
	if err := mine.Confirm(view.Friends[0].ID()); err != nil {
		t.Fatal(err)
	}
	deliver(mine, ana)
	if _, err := ana.Send(friend.ID(), basket.Request{Kind: basket.Gift, Text: "Harmless", Plugin: packed}); err != nil {
		t.Fatal(err)
	}
	deliver(ana, mine)
	view, _ = mine.View()
	store, _ := extension.DefaultStore()
	if installed, _ := store.List(); len(installed) != 0 {
		t.Fatal("a plugin installed itself")
	}
	screen, err := giftScreen(context.Background(), "Ana", view.Incoming[0])
	if err != nil {
		t.Fatal(err)
	}
	text := panelText(screen)
	for _, want := range []string{"Tides", "any website", "every chat message you send", "high", "tools/tide.sh"} {
		if !strings.Contains(text, want) {
			t.Fatalf("the look hides %q: %s", want, text)
		}
	}
	if installed, _ := store.List(); len(installed) != 0 || len(stagedExtensionDrafts(t, store)) != 0 {
		t.Fatal("looking at a plugin left it behind")
	}
	if _, err := addGift(context.Background(), ben.stateDir, mine, view.Incoming[0].ID, "other"); err == nil {
		t.Fatal("added something other than what was shown")
	}
	name, err := addGift(context.Background(), ben.stateDir, mine, view.Incoming[0].ID, item.Hash)
	if err != nil || name != "Tides" {
		t.Fatal(name, err)
	}
	access, _ := extensionaccess.Open(ben.stateDir)
	if policy, _ := access.Get(); !policy.Allows(extensionaccess.Scope{Extension: "tides", Hash: item.Hash, Tool: extension.ToolName("tides", "tide")}) {
		t.Fatal("one yes was not enough")
	}
	if view, _ = mine.View(); len(view.Incoming) != 0 {
		t.Fatal("it still waits")
	}
}
