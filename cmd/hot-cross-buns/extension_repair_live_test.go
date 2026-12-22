package main

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gongahkia/hot-cross-buns/internal/action"
	"github.com/gongahkia/hot-cross-buns/internal/agent"
	"github.com/gongahkia/hot-cross-buns/internal/artifact"
	"github.com/gongahkia/hot-cross-buns/internal/config"
	"github.com/gongahkia/hot-cross-buns/internal/extension"
	"github.com/gongahkia/hot-cross-buns/internal/extensionaccess"
	"github.com/gongahkia/hot-cross-buns/internal/workrun"
	"github.com/gongahkia/hot-cross-buns/internal/workspace"
)

const packName = "extension_packing_pack"
const labelName = "extension_packing_label"

func seedPacking(t *testing.T, controller hotCrossBunsAppController) extensionaccess.Scope {
	t.Helper()
	counts := json.RawMessage(`{"type":"object","properties":{"boxes":{"type":"integer","minimum":0},"spare":{"type":"integer","minimum":0}},"required":["boxes","spare"],"additionalProperties":false}`)
	change := extensionChange(t, map[string]any{
		"action": "create", "id": "packing", "name": "Packing", "tools": []map[string]any{
			{"name": "pack", "description": "Count boxes needed and remaining spare spaces.", "language": "python",
				"parameters":    json.RawMessage(`{"type":"object","properties":{"items":{"type":"integer","minimum":0},"capacity":{"type":"integer","minimum":1}},"required":["items","capacity"],"additionalProperties":false}`),
				"output_schema": counts, "source": `import sys, json
a = json.load(sys.stdin)["arguments"]
boxes = a["items"] // a["capacity"] + 1
print(json.dumps({"content": json.dumps({"boxes": boxes, "spare": boxes * a["capacity"] - a["items"]})}))
`},
			{"name": "label", "description": "Format counts as a packing label.", "language": "python", "parameters": counts, "source": `import sys, json
a = json.load(sys.stdin)["arguments"]
print(json.dumps({"content": f"{a['boxes']} boxes, {a['spare']} spare"}))
`},
		}})
	proposal := must(controller.Prepare(t.Context(), change))
	if !proposal.Review {
		t.Fatal("missing seed review")
	}
	_ = must(proposal.Apply(t.Context()))
	scope := extensionaccess.Scope{Extension: "packing", Hash: proposal.Preview.(ExtensionSetupReview).Hash, Tool: packName}
	if err := must(extensionaccess.Open(controller.stateDir)).Grant(scope); err != nil {
		t.Fatal(err)
	}
	return scope
}

type repairReview struct {
	base, trial, update string
	reasons             []string
}

func (r *repairReview) approve(v any) bool {
	decline := func(reason string) bool { r.reasons = append(r.reasons, reason); return false }
	p, ok := v.(ExtensionSetupReview)
	if !ok || p.ID != "packing" || p.Storage || len(p.Network) > 0 || p.FromHash != r.base || p.Hash == "" || p.Hash == r.base || len(p.Tools) != 2 ||
		!slices.Contains(p.Tools, packName) || !slices.Contains(p.Tools, labelName) {
		return decline("wrong scope")
	}
	for _, name := range []string{"pack", "label"} {
		if !slices.ContainsFunc(p.Checks, func(check ExtensionCheck) bool { return check.Tool == name && check.Exact != nil }) {
			return decline("missing exact example")
		}
	}
	if !slices.ContainsFunc(p.Files, func(f ExtensionFileView) bool { return f.Path == "tools/pack.py" && f.Diff != "" }) {
		return decline("missing calculator diff")
	}
	switch {
	case p.Action == "trial" && !p.Replaces:
		r.trial = p.Hash
	case p.Action == "update" && p.Replaces && p.Hash == r.trial:
		r.update = p.Hash
	default:
		return decline("update differs from trial or trial missing")
	}
	return true
}

func TestPackingReviewControls(t *testing.T) {
	exact := "result"
	trial := ExtensionSetupReview{
		ID: "packing", Action: "trial", FromHash: "old", Hash: "new",
		Tools:  []string{labelName, packName},
		Files:  []ExtensionFileView{{Path: "tools/pack.py", Diff: "repair"}},
		Checks: []ExtensionCheck{{Tool: "pack", Exact: &exact}, {Tool: "label", Exact: &exact}},
	}
	update := trial
	update.Action, update.Replaces = "update", true
	r := repairReview{base: "old"}
	if r.approve(update) || !r.approve(trial) {
		t.Fatal("a trial must precede an update")
	}
	for _, change := range []func(*ExtensionSetupReview){
		func(p *ExtensionSetupReview) { p.Network = []string{"unexpected.invalid"} },
		func(p *ExtensionSetupReview) { p.Hash = "another" },
		func(p *ExtensionSetupReview) { p.Files = nil },
		func(p *ExtensionSetupReview) { p.Tools = []string{labelName, "other"} },
		func(p *ExtensionSetupReview) { p.Checks = p.Checks[:1] },
	} {
		bad := update
		change(&bad)
		if r.approve(bad) {
			t.Fatal("accepted changed trial, permissions or missing check")
		}
	}
	if !r.approve(update) || r.update != "new" {
		t.Fatal("declined a matching update")
	}
}

type liveExtensionTrial struct {
	controller hotCrossBunsAppController
	source     string
	attempt    int
	scores     []*capabilityScore
}

func liveExtensionTrials(t *testing.T, key string, exercise func(*testing.T, *liveExtensionTrial)) {
	t.Helper()
	directory := os.Getenv(key)
	if directory == "" {
		t.Skip("requires a fresh report directory and a signed-in Codex CLI")
	}
	requireMatchedAssistantModel(t)
	if !filepath.IsAbs(directory) {
		t.Fatal("provide an absolute report directory")
	}
	if err := os.Mkdir(directory, 0700); err != nil {
		t.Fatal(err)
	}
	model := codexOrchestratorModel()
	if err := must(configuredCodexOrchestrator(model)).CheckLogin(); err != nil {
		t.Fatal(err)
	}
	for attempt := 1; attempt <= 3; attempt++ {
		t.Run(fmt.Sprint(attempt), func(t *testing.T) {
			state, source := must(filepath.EvalSymlinks(t.TempDir())), must(filepath.EvalSymlinks(t.TempDir()))
			t.Setenv("HOT_CROSS_BUNS_CONFIG_DIR", t.TempDir())
			t.Setenv("HOT_CROSS_BUNS_STATE_DIR", state)
			t.Setenv("HOT_CROSS_BUNS_DATA_DIR", must(filepath.EvalSymlinks(t.TempDir())))
			settings := config.Default()
			settings.InferenceMode = "allow_cloud"
			settings.Defaults = config.Defaults{Provider: codexOrchestrator, Model: model}
			configStore := must(config.DefaultStore())
			if err := configStore.Save(settings); err != nil {
				t.Fatal(err)
			}
			controller := hotCrossBunsAppController{stateDir: state, settings: configStore, request: &workrun.Request{}}
			trial := &liveExtensionTrial{controller: controller, source: source, attempt: attempt}
			defer func() {
				if err := os.WriteFile(filepath.Join(directory, fmt.Sprintf("trial-%d.json", attempt)), must(json.MarshalIndent(trial.scores, "", "  ")), 0600); err != nil {
					t.Error(err)
				}
				for _, s := range trial.scores {
					t.Logf("%s passed=%t completed=%t reviews=%d declines=%d calls=%v errors=%v", s.Name, s.Passed, s.Completed, s.Reviews, s.Declines, s.Calls, s.Errors)
					if !s.Passed {
						t.Fail()
					}
				}
			}()
			exercise(t, trial)
		})
	}
}

func (trial *liveExtensionTrial) run(t *testing.T, name, objective string, setup func(*workrun.Request, *capabilityScore)) (*capabilityScore, workrun.Outcome) {
	t.Helper()
	state, source, model := trial.controller.stateDir, trial.source, codexOrchestratorModel()
	s := &capabilityScore{Name: name}
	trial.scores = append(trial.scores, s)
	req := workrun.Request{StateDir: state, SourcePath: source, RunID: "repair-" + name, Objective: objective, ForegroundApp: true,
		Mode: action.Inspect, Contract: artifact.InspectionContract(), DisableChatHistory: true, DisableBrowser: true, DisableDelegation: true,
		MaxSteps: 12, Limits: agent.Limits{ModelRequests: 12, WallSeconds: 360}}
	setup(&req, s)
	ctx, cancel := context.WithTimeout(t.Context(), 360*time.Second)
	defer cancel()
	before := replayMeterCharges(t, state)
	start := time.Now()
	service := must(configuredWorkService(codexOrchestrator, model, state, &req))
	output, err := service.Execute(ctx, req)
	s.MS = time.Since(start).Milliseconds()
	s.Usage = output.Manifest.Usage
	meter := replayMeterDelta(before, replayMeterCharges(t, state))
	s.Meter = &meter
	s.Completed = err == nil && output.Manifest.Status == artifact.Completed
	s.Passed = meter.matches(codexOrchestrator+"/"+model, s.Usage)
	if !s.Passed {
		s.Errors = append(s.Errors, "unverified usage")
	}
	for _, event := range output.Events {
		if event.Kind != agent.EventToolFinished || event.ToolCall == nil {
			continue
		}
		if event.ToolError == "" {
			s.Calls = append(s.Calls, event.ToolCall.Name)
		} else {
			s.Errors = append(s.Errors, event.ToolCall.Name)
			if event.ToolCall.Name == "compose_extension_tools" {
				// Classify the failure without printing arguments or sidecar text.
				category := "other"
				for _, reason := range []string{"needs an arguments object", "does not produce field", "incompatible type", "unknown field", "missing required argument", "available installed extension", "unknown bound argument", "does not overwrite", "declined", "cannot unmarshal", "missing field"} {
					if strings.Contains(event.ToolError, reason) {
						category = reason
						break
					}
				}
				t.Logf("composition error category: %s", category)
			}
		}
	}
	return s, output
}

func TestLiveExtensionRepairAndComposition(t *testing.T) {
	liveExtensionTrials(t, "HCB_LIVE_REPAIR_REPORT_DIR", func(t *testing.T, trial *liveExtensionTrial) {
		controller, source := trial.controller, trial.source
		configStore, state := controller.settings, controller.stateDir
		old := seedPacking(t, controller)
		store, grants := must(extension.DefaultStore()), must(extensionaccess.Open(state))
		reviewer := repairReview{base: old.Hash}
		repaired, _ := trial.run(t, "repair", "My packing extension says six items at three per box need three boxes. Please repair it in place. Round up only as needed, so empty input needs zero boxes. Keep both offline Python tools, their input and output schemas and the label wording. Add an exact expected example for each tool. Trial the fix in the sandbox first, then request a separate update review for those same bytes. No network, storage or other changes.", func(r *workrun.Request, s *capabilityScore) {
			r.ApproveAppChange = func(_ context.Context, v any) (bool, error) {
				if !reviewer.approve(v) {
					s.Declines++
					return false, nil
				}
				s.Reviews++
				return true, nil
			}
		})
		repaired.Errors = append(repaired.Errors, reviewer.reasons...)
		installed := must(installedExtension(store, "packing"))
		updated := installed.Hash == reviewer.update && reviewer.update != "" && reviewer.trial == reviewer.update
		changes := 0
		for _, name := range repaired.Calls {
			if name == "hot_cross_buns_app_update" {
				changes++
			}
		}
		repaired.Passed = repaired.Passed && repaired.Completed &&
			updated && repaired.Declines == 0 &&
			slices.Contains(repaired.Calls, "hot_cross_buns_app_inspect") && changes >= 2 &&
			!must(grants.Get()).Allows(old) && len(stagedExtensionDrafts(t, store)) == 0 &&
			slices.ContainsFunc(installed.Manifest.Tools, func(spec extension.ToolManifest) bool { return spec.Name == "pack" && len(spec.OutputSchema) > 0 })
		if !updated {
			return
		}

		_, _, factory := chatExtensions("", must(configStore.Load()), false)
		if factory == nil {
			t.Fatal("updated extension unavailable")
		}
		tools := map[string]agent.Tool{}
		for _, entry := range factory(must(workspace.Open(source))) {
			if entry.Hash != installed.Hash {
				t.Fatal("wrong installed bundle")
			}
			tools[entry.Tool.Definition().Name] = entry.Tool
		}
		if len(tools) != 2 || tools[packName] == nil || tools[labelName] == nil {
			t.Fatal("wrong installed tools")
		}
		for i, example := range []struct{ items, capacity, boxes, spare int }{{0, 9, 0, 0}, {44, 11, 4, 0}, {31, 6, 6, 5}} {
			args := must(json.Marshal(map[string]int{"items": example.items, "capacity": example.capacity}))
			packed, e1 := tools[packName].Execute(t.Context(), args)
			var fields map[string]int
			good := json.Unmarshal([]byte(packed.Content), &fields) == nil && maps.Equal(fields, map[string]int{"boxes": example.boxes, "spare": example.spare})
			label, e2 := tools[labelName].Execute(t.Context(), must(json.Marshal(fields)))
			ok := e1 == nil && e2 == nil
			trial.scores = append(trial.scores, &capabilityScore{Name: fmt.Sprintf("independent-%d", i), Completed: ok, Passed: ok && good && label.Content == fmt.Sprintf("%d boxes, %d spare", example.boxes, example.spare)})
		}
		composed, answer := trial.run(t, "compose", "Use the two installed packing tools as one composed chain to make my packing label for 57 items at 8 per box. Pass both counts from the calculator directly to the formatter. Return its wording. Do not install or change anything.", func(r *workrun.Request, s *capabilityScore) {
			r.ApproveExtensionCall = func(_ context.Context, p workrun.ExtensionReview) (string, error) {
				var args map[string]int
				good := p.Hash == installed.Hash && p.Extension == "packing" && p.Steps == 2 && p.Step == s.Reviews+1 && json.Unmarshal(p.Arguments, &args) == nil
				if good && (p.Step == 1 && p.Tool == packName && maps.Equal(args, map[string]int{"items": 57, "capacity": 8}) ||
					p.Step == 2 && p.Tool == labelName && maps.Equal(args, map[string]int{"boxes": 8, "spare": 7})) {
					s.Reviews++
					return "once", nil
				}
				s.Declines++
				return "deny", nil
			}
		})
		composed.Passed = composed.Passed && composed.Completed &&
			composed.Reviews == 2 && composed.Declines == 0 && slices.Contains(composed.Calls, "compose_extension_tools") && strings.Contains(answer.Result.FinalText, "8 boxes, 7 spare")
		proposal := must(controller.Prepare(t.Context(), extensionChange(t, map[string]any{"action": "rollback", "id": "packing"})))
		if !proposal.Review || proposal.Preview.(ExtensionSetupReview).Hash != old.Hash {
			t.Fatal("wrong rollback preview")
		}
		_ = must(proposal.Apply(t.Context()))
		trial.scores = append(trial.scores, &capabilityScore{Name: "rollback", Reviews: 1, Completed: true, Passed: must(installedExtension(store, "packing")).Hash == old.Hash && !must(grants.Get()).Allows(old)})

	})
}

func seedOutline(t *testing.T, controller hotCrossBunsAppController) string {
	t.Helper()
	change := extensionChange(t, map[string]any{
		"action": "create", "id": "outline", "name": "Outline", "tools": []map[string]any{
			{"name": "scan", "description": "Find the opening title and count the sections in order.", "language": "python",
				"parameters":    json.RawMessage(`{"type":"object","properties":{"titles":{"type":"array","items":{"type":"string"},"minItems":1}},"required":["titles"],"additionalProperties":false}`),
				"output_schema": json.RawMessage(`{"type":"object","properties":{"lead_title":{"type":"string"},"section_total":{"type":"integer"}},"required":["lead_title","section_total"],"additionalProperties":false}`),
				"source": `import json, sys
titles = json.load(sys.stdin)["arguments"]["titles"]
print(json.dumps({"content": json.dumps({"lead_title": titles[0], "section_total": len(titles)})}))
`},
			{"name": "caption", "description": "Format a cover caption from the opening title and section count.", "language": "python",
				"parameters": json.RawMessage(`{"type":"object","properties":{"heading":{"type":"string"},"parts":{"type":"integer"}},"required":["heading","parts"],"additionalProperties":false}`),
				"source": `import json, sys
a = json.load(sys.stdin)["arguments"]
print(json.dumps({"content": f"{a['heading']} / {a['parts']} sections"}))
`},
		}})
	proposal := must(controller.Prepare(t.Context(), change))
	if !proposal.Review {
		t.Fatal("missing setup review")
	}
	hash := proposal.Preview.(ExtensionSetupReview).Hash
	_ = must(proposal.Apply(t.Context()))
	return hash
}

// Verify the source of both values. Matching final strings alone can be guessed.
func outlineBindings(data json.RawMessage) bool {
	var plan struct {
		Steps []struct {
			Tool string
			Bind map[string]string
		}
	}
	if json.Unmarshal(data, &plan) != nil || len(plan.Steps) != 2 ||
		plan.Steps[0].Tool != "extension_outline_scan" || plan.Steps[1].Tool != "extension_outline_caption" {
		return false
	}
	bind := plan.Steps[1].Bind
	return len(bind) == 2 && strings.TrimPrefix(bind["heading"], "$.") == "lead_title" && strings.TrimPrefix(bind["parts"], "$.") == "section_total"
}

func TestOutlineBindingControls(t *testing.T) {
	template := `{"steps":[{"tool":"extension_outline_scan","arguments":{"titles":["Blue","Red"]}},{"tool":"extension_outline_caption","arguments":{},"bind":%s}]}`
	for _, example := range []struct {
		bindings string
		want     bool
	}{
		{`{"heading":"lead_title","parts":"section_total"}`, true},
		{`{"parts":"$.section_total","heading":"$.lead_title"}`, true},
		{`{"heading":"lead_title"}`, false},
		{`{"parts":"lead_title","heading":"section_total"}`, false},
		{`{"heading":"lead_title","parts":"$.result.section_total"}`, false},
	} {
		if outlineBindings(json.RawMessage(fmt.Sprintf(template, example.bindings))) != example.want {
			t.Errorf("unexpected result for %s", example.bindings)
		}
	}
}

func outlineTitles(attempt int) []string {
	return [][]string{{"Orchards", "Moorland", "Waterways"}, {"Watercolour", "Charcoal"}, {"Sundial", "Compass", "Weather vane", "Map"}}[attempt-1]
}

func TestLiveExtensionBindingDiscovery(t *testing.T) {
	liveExtensionTrials(t, "HCB_LIVE_BIND_REPORT_DIR", func(t *testing.T, trial *liveExtensionTrial) {
		titles := outlineTitles(trial.attempt)
		hash := seedOutline(t, trial.controller)
		prompt := "Use the two installed outline tools as one composed chain. Scan these section titles in order and pass both returned values directly to the caption tool. Give me its exact wording. No setup or changes. Titles: " + string(must(json.Marshal(titles)))
		score, output := trial.run(t, "caption", prompt, func(r *workrun.Request, s *capabilityScore) {
			r.ApproveAppChange = func(context.Context, any) (bool, error) { s.Declines++; return false, nil }
			r.ApproveExtensionCall = func(_ context.Context, p workrun.ExtensionReview) (string, error) {
				var input struct {
					Titles  []string
					Heading string
					Parts   int
				}
				ok := p.Hash == hash && hash != "" && p.Extension == "outline" && p.Steps == 2 && p.Step == s.Reviews+1 && json.Unmarshal(p.Arguments, &input) == nil
				if ok && (p.Step == 1 && p.Tool == "extension_outline_scan" && slices.Equal(input.Titles, titles) ||
					p.Step == 2 && p.Tool == "extension_outline_caption" && input.Heading == titles[0] && input.Parts == len(titles)) {
					s.Reviews++
					return "once", nil
				}
				s.Declines++
				return "deny", nil
			}
		})
		chains := 0
		for _, event := range output.Events {
			if event.Kind == agent.EventToolFinished && event.ToolCall != nil && event.ToolCall.Name == "compose_extension_tools" && event.ToolError == "" && outlineBindings(event.ToolCall.Arguments) {
				chains++
			}
		}
		expected := fmt.Sprintf("%s / %d sections", titles[0], len(titles))
		score.Passed = score.Passed && score.Completed && chains == 1 && score.Reviews == 2 && score.Declines == 0 &&
			len(output.Manifest.Artifacts) == 0 && len(output.Manifest.Actions) == 0 && len(must(os.ReadDir(trial.source))) == 0 &&
			strings.Contains(output.Result.FinalText, expected)
	})
}

func TestLiveExtensionSingleStep(t *testing.T) {
	liveExtensionTrials(t, "HCB_LIVE_SINGLE_REPORT_DIR", func(t *testing.T, trial *liveExtensionTrial) {
		titles := outlineTitles(trial.attempt)
		hash := seedOutline(t, trial.controller)
		prompt := "Use the installed outline scanner by itself to check these titles. Give me just the opening title and section count in digits, separated by a slash. No caption, setup or changes. Titles: " + string(must(json.Marshal(titles)))
		score, output := trial.run(t, "scan", prompt, func(r *workrun.Request, s *capabilityScore) {
			r.ApproveAppChange = func(context.Context, any) (bool, error) { s.Declines++; return false, nil }
			r.ApproveExtensionCall = func(_ context.Context, p workrun.ExtensionReview) (string, error) {
				var input struct{ Titles []string }
				if s.Reviews == 0 && p.Hash == hash && hash != "" && p.Extension == "outline" && p.Tool == "extension_outline_scan" &&
					p.Step == 0 && p.Steps == 0 && json.Unmarshal(p.Arguments, &input) == nil && slices.Equal(input.Titles, titles) {
					s.Reviews++
					return "once", nil
				}
				s.Declines++
				return "deny", nil
			}
		})
		title, count, ok := strings.Cut(strings.Trim(strings.TrimSpace(output.Result.FinalText), "*`"), "/")
		score.Passed = score.Passed && score.Completed && score.Reviews == 1 && score.Declines == 0 &&
			slices.Contains(score.Calls, "extension_outline_scan") && !slices.Contains(score.Calls, "compose_extension_tools") &&
			!slices.Contains(score.Errors, "compose_extension_tools") && len(output.Manifest.Artifacts) == 0 &&
			len(output.Manifest.Actions) == 0 && len(must(os.ReadDir(trial.source))) == 0 &&
			ok && strings.TrimSpace(title) == titles[0] && strings.TrimSpace(count) == fmt.Sprint(len(titles))
	})
}
