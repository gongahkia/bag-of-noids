package main

import (
	"context"
	"time"

	"github.com/gongahkia/bag-of-noids/internal/extension"
	"github.com/gongahkia/bag-of-noids/internal/noids"
	"github.com/gongahkia/bag-of-noids/internal/plugins"
)

// Every plugin has its own noid, drawn from what the plugin does. The app's own
// ones are below; one the person adds is drawn when it is installed. A plugin
// has no say in it: how noids are drawn is a fixed part of the app.
var builtinPluginLooks = map[string]map[string]string{
	"app-window":       {"color": "#2456e6", "reason": "a window", "points": "10 14!, 90 14!, 90 86!, 10 86! / ~ 12 31, 88 31 / @ 35 59, 65 59"},
	"bring-up":         {"color": "#ee5a24", "reason": "a message popping up", "points": "8 12!, 92 12!, 92 70!, 46 70!, 26 92!, 26 70!, 8 70! / @ 35 41, 65 41"},
	"browser-control":  {"color": "#0f8fc0", "reason": "a page under a mouse pointer", "points": "o 44 44 38 38 / 54 54!, 96 70!, 78 78!, 70 96! / @ 30 40, 57 40"},
	"calculations":     {"color": "#3a3848", "reason": "a calculator", "points": "18 6!, 82 6!, 82 94!, 18 94! / ~ 28 76, 44 76 / ~ 36 68, 36 84 / ~ 57 76, 73 76 / @ 36 38, 64 38"},
	"calendar-clashes": {"color": "#e0303a", "reason": "a calendar page", "points": "10 20!, 90 20!, 90 92!, 10 92! / 25 7!, 35 7!, 35 26!, 25 26! / 65 7!, 75 7!, 75 26!, 65 26! / ~ 12 37, 88 37 / @ 36 64, 64 64"},
	"coding":           {"color": "#129a50", "reason": "a building block with code on it", "points": "50 5!, 91 28!, 91 72!, 50 95!, 9 72!, 9 28! / ~ 41 65!, 32 73!, 41 81! / ~ 59 65!, 68 73!, 59 81! / @ 36 42, 64 42"},
	"computer-control": {"color": "#8447e0", "reason": "a computer", "points": "7 10!, 93 10!, 93 68!, 7 68! / 42 66!, 58 66!, 58 86!, 42 86! / 26 82!, 74 82!, 74 93!, 26 93! / @ 35 39, 65 39"},
	"documents":        {"color": "#2456e6", "reason": "a page with its corner folded", "points": "17 5!, 62 5!, 84 27!, 84 95!, 17 95! / ~ 62 7!, 62 27!, 82 27! / ~ 32 73, 69 73 / ~ 32 84, 56 84 / @ 36 49, 64 49"},
	"earlier-chats":    {"color": "#8447e0", "reason": "a chat with a clock in it", "points": "o 50 45 40 38 / 18 62!, 12 95!, 46 78! / ~ 50 57!, 50 69!, 61 74! / @ 35 39, 65 39"},
	"files":            {"color": "#9a5426", "reason": "a folder", "points": "5 18!, 37 18!, 47 30!, 95 30!, 95 86!, 5 86! / ~ 7 42, 93 42 / @ 36 63, 64 63"},
	"goals-and-plans":  {"color": "#e8960c", "reason": "a star to reach for", "points": "50 5!, 64 33!, 95 37!, 72 60!, 78 92!, 50 76!, 22 92!, 28 60!, 5 37!, 36 33! / @ 39 51, 61 51"},
	"helpers":          {"color": "#0f8fc0", "reason": "three noids together", "points": "o 50 38 31 31 / o 22 74 18 18 / o 78 74 18 18 / 24 60!, 76 60!, 76 80!, 24 80! / @ 37 37, 63 37"},
	"memory":           {"color": "#e0337f", "reason": "a brain", "points": "o 36 27 18 17 / o 64 27 18 17 / o 22 50 17 19 / o 78 50 17 19 / o 36 74 19 17 / 45 12, 64 13, 82 46, 74 82, 50 88, 26 82, 18 46, 36 13 / ~ 50 14, 50 32 / ~ 50 67, 50 85 / ~ 26 68, 33 76, 41 70 / ~ 74 68, 67 76, 59 70 / @ 36 49, 64 49"},
	"reply-style":      {"color": "#e8960c", "reason": "a pencil", "points": "50 4!, 77 35!, 77 95!, 23 95!, 23 35! / ~ 25 79, 75 79 / @ 37 54, 63 54"},
	"skills":           {"color": "#74961a", "reason": "a light bulb: a way that worked", "points": "o 50 38 34 33 / 35 60!, 65 60!, 65 94!, 35 94! / ~ 36 79, 64 79 / @ 36 40, 64 40"},
	"to-do-list":       {"color": "#129a50", "reason": "a clipboard with a tick", "points": "14 16!, 86 16!, 86 95!, 14 95! / 36 5!, 64 5!, 64 22!, 36 22! / ~ 35 74!, 46 84!, 67 65! / @ 35 45, 65 45"},
	"visuals":          {"color": "#ee5a24", "reason": "a chart that climbs", "points": "6 50!, 34 50!, 34 30!, 63 30!, 63 8!, 94 8!, 94 92!, 6 92! / ~ 38 79, 50 84, 62 79 / @ 36 63, 64 63"},
	"web-research":     {"color": "#0f8fc0", "line": "magnifier", "reason": "a magnifying glass"},
}

// pluginLook is the noid of one plugin. One that has not been drawn yet gets a
// plain shape worked out from its name, the same every time.
func pluginLook(item extension.Installed, drawn map[string]map[string]string) map[string]string {
	id := item.Manifest.ID
	if look := builtinPluginLooks[id]; item.Builtin && look != nil {
		return look
	}
	if look := drawn[id]; look != nil {
		return look
	}
	return startingLook(item.Manifest.Name, "", nil)
}

func pluginLooks(stateDir string) map[string]map[string]string {
	if store, err := plugins.OpenState(stateDir); err == nil {
		looks, _ := store.Looks()
		return looks
	}
	return nil
}

// drawPlugin gives a newly added plugin its noid. Without an answer from the
// model it keeps the plain shape, so installing never fails on a drawing.
func drawPlugin(ctx context.Context, stateDir string, item extension.Installed) {
	store, err := plugins.OpenState(stateDir)
	if err != nil {
		return
	}
	drawn, err := store.Looks()
	if err != nil || drawn[item.Manifest.ID] != nil {
		return
	}
	others := []noids.Noid{}
	for id, look := range builtinPluginLooks {
		others = append(others, noids.Noid{ID: "plugin_" + id, Look: look})
	}
	for id, look := range drawn {
		others = append(others, noids.Noid{ID: "plugin_" + id, Look: look})
	}
	purpose := item.Manifest.Description
	if purpose == "" {
		purpose = "A plugin called " + item.Manifest.Name + "."
	}
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	start := startingLook(item.Manifest.Name, "", others)
	if look := drawNoid(ctx, stateDir, noids.Noid{Name: item.Manifest.Name, Purpose: purpose, Look: start}, others); look["points"] != "" || look["line"] != start["line"] {
		_ = store.SetLook(item.Manifest.ID, look)
	}
}
