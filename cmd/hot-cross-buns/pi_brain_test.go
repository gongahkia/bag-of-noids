package main

import (
	"bufio"
	"encoding/json"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/gongahkia/hot-cross-buns/internal/cliagent"
	"github.com/gongahkia/hot-cross-buns/internal/config"
)

func TestPiPickerHelperProcess(t *testing.T) {
	if os.Getenv("HCB_PI_PICKER_FAKE") != "1" {
		return
	}
	out := json.NewEncoder(os.Stdout)
	out.Encode(map[string]any{"ready": true})
	scanner := bufio.NewScanner(os.Stdin)
	for scanner.Scan() {
		var request map[string]any
		json.Unmarshal(scanner.Bytes(), &request)
		if request["op"] == "models" {
			out.Encode(map[string]any{"id": request["id"], "models": []map[string]any{
				{"provider": "openai-codex", "id": "gpt-5.6-luna", "context_window": 272000, "max_tokens": 128000},
				{"provider": "llama-cpp", "id": "qwen3", "context_window": 32768, "local": true},
			}})
		}
	}
	os.Exit(0)
}

// Every model the installed Pi is signed in to appears in the picker and
// runs through HCB's loop; local-only mode keeps only Pi's local servers.
func TestPiModelsAreSelectableLikeAnyProvider(t *testing.T) {
	t.Setenv("HOT_CROSS_BUNS_PI", "")
	findPi = func() (cliagent.PiInstall, error) { return cliagent.PiInstall{Index: "fixture"}, nil }
	newPiBridge = func(cliagent.PiInstall) *cliagent.PiBridge {
		return &cliagent.PiBridge{Command: func() *exec.Cmd {
			cmd := exec.Command(os.Args[0], "-test.run=^TestPiPickerHelperProcess$")
			cmd.Env = append(os.Environ(), "HCB_PI_PICKER_FAKE=1")
			return cmd
		}}
	}
	t.Cleanup(func() {
		findPi = func() (cliagent.PiInstall, error) { return cliagent.FindPi() }
		newPiBridge = func(install cliagent.PiInstall) *cliagent.PiBridge { return &cliagent.PiBridge{Install: install} }
		piState.Lock()
		if piState.bridge != nil {
			piState.bridge.Close()
		}
		piState.bridge, piState.index, piState.models, piState.checked = nil, "", nil, time.Time{}
		piState.Unlock()
	})
	store, err := config.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	settings := config.Default()
	settings.InferenceMode = "allow_cloud"
	if err := store.Save(settings); err != nil {
		t.Fatal(err)
	}
	listed := func() map[string]string {
		choices, err := workComposerModels(store, t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		found := map[string]string{}
		for _, choice := range choices {
			if choice.Provider == piBrain {
				found[choice.Model] = choice.Unavailable
			}
		}
		return found
	}
	if found := listed(); len(found) != 2 || found["openai-codex/gpt-5.6-luna"] != "" || found["llama-cpp/qwen3"] != "" {
		t.Fatal("Pi models are not selectable", found)
	}
	if err := (workModelDefaults{settings: store}).SetDefaults(piBrain, "openai-codex/gpt-5.6-luna"); err != nil {
		t.Fatal(err)
	}
	if err := (workModelDefaults{settings: store}).SetDefaults(piBrain, "openai-codex/not-signed-in"); err == nil {
		t.Fatal("saved a model Pi has no login for")
	}
	saved, _ := store.Load()
	if workers := configuredWorkWorkers(store, t.TempDir(), "pi/openai-codex/gpt-5.6-luna", nil, false); len(workers) != 1 {
		t.Fatal("unselected Pi models joined automatic worker routing", len(workers))
	}
	if _, name, err := resolveConfiguredProviderWith(saved, piBrain, ""); err != nil || name != "openai-codex/gpt-5.6-luna" {
		t.Fatal("an unspecified Pi model must mean the saved selection", name, err)
	}
	if policy, err := configuredModelContext(saved, piBrain, "openai-codex/gpt-5.6-luna"); err != nil || policy.Window != 272000 || policy.Source != "Pi reported model limit" {
		t.Fatal("Pi context window not used", policy, err)
	}
	status, _ := workModelStatusForSettings(saved, t.TempDir())
	if status.Issue != "" || status.Processing.Kind != "remote" || status.Access != "Local Pi · openai-codex login" {
		t.Fatalf("%+v", status)
	}
	saved.InferenceMode = "local_only"
	if err := store.Save(saved); err != nil {
		t.Fatal(err)
	}
	// Local Only was removed on 17 December 2026; a saved flag is ignored.
	if found := listed(); len(found) != 2 {
		t.Fatal("a saved Local Only flag hid a signed-in Pi model", found)
	}
	if err := piIssue(saved, "openai-codex/gpt-5.6-luna"); err != nil {
		t.Fatal("a saved Local Only flag blocked a signed-in Pi model", err)
	}
}
