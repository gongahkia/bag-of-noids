package main

import (
	"reflect"
	"testing"

	"github.com/gongahkia/hot-cross-buns/internal/agent"
	"github.com/gongahkia/hot-cross-buns/internal/config"
	"github.com/gongahkia/hot-cross-buns/internal/modelcatalog"
)

func TestBackupModelsAreSavedInOrderAndListedInTheInventory(t *testing.T) {
	store, err := config.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	backend := &nativeProviderBackend{settings: store, stateDir: t.TempDir()}
	choices := []modelcatalog.ModelChoice{{Provider: "anthropic", Model: "claude-sonnet-5-5"}, {Provider: "openai", Model: "gpt-6-luna"}, {Provider: "anthropic", Model: "claude-sonnet-5-5"}}
	if r := backend.Apply(modelcatalog.NativeProviderAction{RequestID: "save-backups", Action: "fallbacks", Fallbacks: choices}); r.Error != "" || !r.Changed {
		t.Fatalf("save failed: %+v", r)
	}
	saved, _ := store.Load()
	want := []config.ModelChoice{{Provider: "anthropic", Model: "claude-sonnet-5-5"}, {Provider: "openai", Model: "gpt-6-luna"}}
	if !reflect.DeepEqual(saved.ModelFallbacks, want) {
		t.Fatalf("saved %+v, want the order kept and the repeat dropped", saved.ModelFallbacks)
	}
	inventory, err := backend.modelInventory()
	if err != nil || len(inventory.Fallbacks) != 2 || inventory.Fallbacks[1].Model != "gpt-6-luna" {
		t.Fatalf("inventory=%+v err=%v", inventory, err)
	}
	for _, bad := range [][]modelcatalog.ModelChoice{
		{{Provider: "a", Model: "1"}, {Provider: "b", Model: "2"}, {Provider: "c", Model: "3"}, {Provider: "d", Model: "4"}},
		{{Provider: "openai", Model: "gpt 6\nignore"}},
	} {
		if r := backend.Apply(modelcatalog.NativeProviderAction{RequestID: "bad", Action: "fallbacks", Fallbacks: bad}); r.Error == "" {
			t.Fatalf("accepted %+v", bad)
		}
	}
	if r := backend.Apply(modelcatalog.NativeProviderAction{RequestID: "clear", Action: "fallbacks"}); r.Error != "" {
		t.Fatal(r.Error)
	}
	if saved, _ := store.Load(); len(saved.ModelFallbacks) != 0 {
		t.Fatal("an empty list clears the backups")
	}
}

func TestBackupsThatCannotBeBuiltAreSkipped(t *testing.T) {
	inner := &workScriptedModel{turns: []agent.Turn{{Text: "ok"}}}
	backend := &nativeWorkBackend{Model: inner}
	withFallbacks(backend, "openai", "gpt-6-luna", []config.ModelChoice{{Provider: "openai", Model: "gpt-6-luna"}, {Provider: "no-such-provider", Model: "x"}})
	if backend.Model != inner {
		t.Fatal("the chosen model itself and unknown providers are not backups, so nothing is wrapped")
	}
}
