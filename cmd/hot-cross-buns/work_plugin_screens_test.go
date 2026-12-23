package main

import (
	"context"
	"runtime"
	"strings"
	"testing"

	"github.com/gongahkia/hot-cross-buns/internal/config"
	"github.com/gongahkia/hot-cross-buns/internal/extension"
	"github.com/gongahkia/hot-cross-buns/internal/extensionaccess"
	"github.com/gongahkia/hot-cross-buns/internal/workspace"
)

const packingSource = `import json, os, sys
r = json.load(sys.stdin); a = r["arguments"]
p = os.path.join(r["data_dir"], "list.json")
items = json.load(open(p)) if os.path.exists(p) else {}
if a["name"] == "keep":
    items[a["reply"][:20]] = False
elif a["event"] == "change" and a["item"] == "add":
    items[a["value"]] = False
elif a["event"] == "change":
    items[a["item"]] = a["value"]
elif a["event"] == "press":
    sys.exit("synthetic failure")
json.dump(items, open(p, "w"))
rows = [{"type": "switch", "id": k, "title": k, "on": v} for k, v in items.items()]
print(json.dumps({"content": json.dumps({"message": "Seen " + ",".join(sorted(a)), "page": {"sections": [{"items": rows + [{"type": "field", "id": "add", "title": "Add"}]}]}})}))
`

func TestAPluginPageKeepsItsStateAndGetsOnlyWhatItsReviewSaid(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("uses the macOS sandbox")
	}
	c := pluginProfile(t)
	prepared, err := c.Prepare(context.Background(), extensionChange(t, map[string]any{"action": "create", "id": "packing", "name": "Packing", "storage": true,
		"pages":   []map[string]any{{"name": "list", "title": "Packing list", "tool": "screen"}},
		"buttons": []map[string]any{{"name": "keep", "label": "Pack this", "place": "reply", "tool": "screen"}},
		"tools":   []map[string]any{{"name": "screen", "description": "Draws the list.", "language": "python", "screen": true, "source": packingSource, "examples": []map[string]any{{"arguments": map[string]any{"event": "open", "name": "list"}}}}}}))
	if err != nil {
		t.Fatal(err)
	}
	if review := prepared.Preview.(ExtensionSetupReview); !strings.Contains(review.Effect, "Packing list") || !strings.Contains(review.Effect, "without asking again") {
		t.Fatal(review.Effect)
	}
	if _, err := prepared.Apply(context.Background()); err != nil {
		t.Fatal(err)
	}
	installed, err := screenPlugins()
	if err != nil {
		t.Fatal(err)
	}
	entries := screenEntries(installed)
	if len(entries) != 2 || entries[0].Place != "menu" || entries[0].Icon != "puzzle" || entries[1].Place != "reply" {
		t.Fatalf("%+v", entries)
	}
	press := func(request screenRequest) (string, error) {
		request.Plugin, request.Hash = "packing", entries[0].Hash
		screen, err := runScreen(context.Background(), c.stateDir, installed, request)
		if err != nil {
			return "", err
		}
		out := screen.Message
		for _, item := range screen.Page.Sections[0].Items {
			if item.On != nil && *item.On {
				out += " [x]" + item.Title
			} else if item.On != nil {
				out += " [ ]" + item.Title
			}
		}
		return out, nil
	}
	for _, step := range []struct {
		request screenRequest
		want    string
	}{
		{screenRequest{Kind: "page", Name: "list", Event: "change", Item: "add", Value: "Socks"}, "Seen event,item,name,value [ ]Socks"},
		{screenRequest{Kind: "page", Name: "list", Event: "change", Item: "Socks", Value: true, Draft: "private", Reply: "private"}, "Seen event,item,name,value [x]Socks"},
		{screenRequest{Kind: "button", Name: "keep", Event: "press", Draft: "private", Reply: "Umbrella"}, "Seen event,name,reply [x]Socks [ ]Umbrella"},
	} {
		if got, err := press(step.request); err != nil || got != step.want {
			t.Fatalf("got %q, %v; want %q", got, err, step.want)
		}
	}

	// The assistant is not offered the screen tool.
	root, err := workspace.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if tools := pluginTools(c.stateDir, extension.NewSet(installed...), root); len(tools) != 0 {
		t.Fatal("a screen tool was offered to the assistant")
	}

	// A failure is recorded for repair, without what the person wrote.
	if _, err := press(screenRequest{Kind: "page", Name: "list", Event: "press", Item: "x", Value: "secret words"}); err == nil || strings.Contains(err.Error(), "synthetic") {
		t.Fatal("a failed press must say so plainly", err)
	}
	access, _ := extensionaccess.Open(c.stateDir)
	failures, err := access.Failures("packing")
	if err != nil || len(failures) != 1 || !strings.Contains(failures[0].Error, "synthetic failure") || strings.Contains(failures[0].Arguments, "secret words") {
		t.Fatalf("%+v %v", failures, err)
	}

	stale := screenRequest{Plugin: "packing", Hash: "0000", Kind: "page", Name: "list", Event: "open"}
	if _, err := runScreen(context.Background(), c.stateDir, installed, stale); err == nil {
		t.Fatal("a press for another version ran")
	}
	if err := c.settings.Update(func(settings *config.Settings) error {
		settings.Extensions = setExtensionSetting(settings.Extensions, "packing", false)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if off, err := screenPlugins(); err != nil || len(screenEntries(off)) != 0 {
		t.Fatal("a switched-off plugin still shows", err)
	}
}
