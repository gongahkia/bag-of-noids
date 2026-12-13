package workrun

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/gongahkia/hot-cross-buns/internal/action"
	"github.com/gongahkia/hot-cross-buns/internal/agent"
	"github.com/gongahkia/hot-cross-buns/internal/artifact"
	"github.com/gongahkia/hot-cross-buns/internal/attachment"
	"github.com/gongahkia/hot-cross-buns/internal/tools"
	"github.com/gongahkia/hot-cross-buns/internal/workspace"
)

func TestWorkHarnessDeferredDiscoveryAndPrivateCheckpoint(t *testing.T) {
	t.Run("default context", func(t *testing.T) {
		testWorkHarnessDeferredDiscovery(t, 131072)
	})
	t.Run("64K context with conservative counting", func(t *testing.T) {
		testWorkHarnessDeferredDiscovery(t, 65536)
	})
	t.Run("32K context with conservative counting", func(t *testing.T) {
		testWorkHarnessDeferredDiscovery(t, 32768)
	})
}

func TestCompactWorkExposesTaskToolsAcrossFamilies(t *testing.T) {
	for _, check := range []struct {
		name, objective string
		outputs         []string
		wants           []string
	}{
		{"documents", "Summarize the policy.pdf and write a Word brief", []string{"brief.docx"}, []string{"extract_document", "work_write_document"}},
		{"data", "Compare north.csv and ledger.xlsx", []string{"exceptions.xlsx", "summary.md"}, []string{"inspect_table", "work_write_workbook"}},
		{"extraction", "Extract owners and produce JSON and CSV", []string{"owners.json", "owners.csv"}, []string{"write_json_artifact", "write_table_artifact"}},
		{"presentation", "Build a slide deck", []string{"deck.pptx"}, []string{"work_write_presentation"}},
	} {
		t.Run(check.name, func(t *testing.T) {
			policy := agent.ContextPolicy{Window: 16384}
			request := Request{Mode: action.Draft, Contract: artifact.DefaultContract(check.outputs...), Objective: check.objective}
			backend := agent.WithContextPolicy(guidedDraftModel(func(turn agent.TurnRequest) (agent.Turn, error) {
				if len(turn.Messages) > 1 {
					return agent.Turn{Text: "Done inspecting the tools."}, nil
				}
				for _, name := range check.wants {
					if !slices.ContainsFunc(turn.Tools, func(tool agent.ToolDefinition) bool { return tool.Name == name }) {
						t.Errorf("%s unavailable on the first turn", name)
					}
				}
				if !slices.ContainsFunc(turn.Tools, func(tool agent.ToolDefinition) bool { return tool.Name == "discover_tools" }) {
					t.Error("remaining tools cannot be discovered")
				}
				if policy.RequestTokens(turn) >= policy.InputLimit() {
					t.Error("startup request exceeded the profile")
				}
				return agent.Turn{Text: "Done inspecting the tools."}, nil
			}), policy)
			request.StateDir, request.SourcePath, request.RunID, request.MaxSteps = t.TempDir(), t.TempDir(), "compact-family", 1
			// Output requirements still apply to a model that skips all its writers.
			out, err := (Executor{DeferredTools: true, Model: backend}).Execute(context.Background(), request)
			if err == nil || out.Manifest.Status != artifact.Failed {
				t.Fatalf("required artifacts were not enforced: %s, %v", out.Manifest.Status, err)
			}
		})
	}
}

func TestCompactWorkExposesScheduleInspection(t *testing.T) {
	request := Request{Mode: action.Inspect, ForegroundApp: true, Objective: "what scheduled tasks do i have"}
	initial := []agent.Message{{Role: agent.RoleUser, Content: request.Objective}}
	system, tools := workBootstrap(request, initial, applicationTools(&appControllerFixture{}, request), agent.ContextPolicy{Window: 16384}, true, "")
	if !slices.Contains(tools, "hot_cross_buns_app_inspect") || !strings.Contains(system, `topic "schedules"`) {
		t.Fatalf("schedule inspection missing from compact Work: %v", tools)
	}
	if slices.Contains(tools, "hot_cross_buns_app_update") {
		t.Fatal("a schedule lookup prioritized the mutation tool")
	}
}

func TestWorkRequiresScheduleEvidenceAfterUnsupportedAvailabilityClaim(t *testing.T) {
	calls := 0
	model := agent.WithContextPolicy(guidedDraftModel(func(turn agent.TurnRequest) (agent.Turn, error) {
		calls++
		switch calls {
		case 1:
			return agent.Turn{Text: "I cannot inspect your schedules."}, nil
		case 2:
			if turn.RequiredTool != appInspectionTool {
				t.Fatalf("retry did not require schedule inspection: %q", turn.RequiredTool)
			}
			return dynamicCall(appInspectionTool, map[string]string{"topic": "schedules"}), nil
		default:
			evidence := turn.Messages[len(turn.Messages)-1]
			if evidence.Role != agent.RoleTool || evidence.ToolName != appInspectionTool {
				t.Fatalf("final turn missing inspection result: %+v", evidence)
			}
			return agent.Turn{Text: "I checked the saved schedules."}, nil
		}
	}), agent.ContextPolicy{Window: 16384})
	controller := &appControllerFixture{}
	_, err := (Executor{App: controller, DeferredTools: true, Model: model, StateDir: t.TempDir()}).Execute(context.Background(), Request{
		ForegroundApp: true, SourcePath: t.TempDir(), Objective: "List my reminders", Mode: action.Inspect,
		Contract: artifact.InspectionContract(), MaxSteps: 4,
	})
	if err != nil || calls != 3 || controller.applied != 0 {
		t.Fatalf("expected a confirmed read and no mutation: calls=%d, mutations=%d, err=%v", calls, controller.applied, err)
	}
}

func TestWorkManagerCanChooseDirectWorkOrDelegate(t *testing.T) {
	for _, check := range []struct {
		name     string
		window   int
		disabled bool
		delegate bool
	}{
		{name: "small direct", window: 8192},
		{name: "compact handoff", window: 16384, delegate: true},
		{name: "full direct", window: 131072},
		{name: "full handoff", window: 131072, delegate: true},
		{name: "delegation disabled", window: 16384, disabled: true},
	} {
		t.Run(check.name, func(t *testing.T) {
			const marker = "RELEASE-351"
			policy := agent.ContextPolicy{Window: check.window}
			worker := &scriptedModel{turns: []agent.Turn{
				dynamicCall("read_file", map[string]any{"path": "source/facts.md"}),
				{Text: "The verified marker in source/facts.md is " + marker},
			}}
			manager := agent.WithContextPolicy(guidedDraftModel(func(turn agent.TurnRequest) (agent.Turn, error) {
				if len(turn.Messages) == 1 {
					names := []string{"read_file"}
					if check.window >= 16384 {
						names = append(names, "list_agents", "delegate_agents")
					}
					for _, name := range names {
						visible := slices.ContainsFunc(turn.Tools, func(tool agent.ToolDefinition) bool { return tool.Name == name })
						if want := name == "read_file" || !check.disabled; visible != want {
							t.Errorf("initial visibility of %s = %t, want %t", name, visible, want)
						}
					}
					if guided := strings.Contains(turn.System, workDelegationGuidance); guided == check.disabled {
						t.Error("model received guidance inconsistent with its delegation access")
					}
					if policy.RequestTokens(turn) > policy.InputLimit() {
						t.Error("initial tool surface exceeds the context budget")
					}
					if check.delegate {
						return dynamicCall("list_agents", struct{}{}), nil
					}
					return dynamicCall("read_file", map[string]any{"path": "source/facts.md"}), nil
				}
				last := turn.Messages[len(turn.Messages)-1].Content
				if check.delegate && len(turn.Messages) == 3 {
					if !strings.Contains(last, `"name":"source_researcher"`) {
						t.Fatalf("roster omitted the source specialist: %s", last)
					}
					return dynamicCall("delegate_agents", map[string]any{"tasks": []map[string]string{{"agent": "source_researcher", "task": "Verify the exact marker in facts.md"}}}), nil
				}
				if !strings.Contains(last, marker) {
					t.Fatalf("manager did not receive evidence: %s", last)
				}
				return agent.Turn{Text: marker}, nil
			}), policy)
			out, err := (Executor{Model: manager, DeferredTools: true, RoleModels: map[string]agent.Model{"source_researcher": worker}}).Execute(context.Background(), Request{
				StateDir: t.TempDir(), SourcePath: dynamicSource(t, marker), Objective: "Verify the release marker independently if needed.",
				Mode: action.Inspect, Contract: artifact.InspectionContract(), MaxSteps: 4, DisableBrowser: true, DisableDelegation: check.disabled,
			})
			if err != nil || out.Result.FinalText != marker {
				t.Fatalf("manager failed to verify the marker: %q, %v", out.Result.FinalText, err)
			}
			if check.delegate {
				if len(out.Manifest.Subagents) != 1 || out.Manifest.Subagents[0].Status != "completed" || len(worker.requests) != 2 {
					t.Fatalf("handoff was not verified: %+v, %d specialist requests", out.Manifest.Subagents, len(worker.requests))
				}
			} else if len(out.Manifest.Subagents) != 0 || len(worker.requests) != 0 {
				t.Fatalf("direct route started a specialist: %+v", out.Manifest.Subagents)
			}
		})
	}
}

func TestCompactInspectionReadsCapturedTextWithRoomForEvidence(t *testing.T) {
	const window = 8192
	const fact = "Books return at the south desk."
	policy := agent.ContextPolicy{Window: window}
	model := &scriptedModel{turns: []agent.Turn{
		dynamicCall("read_file", map[string]any{"path": "source/facts.md"}),
		{Text: fact},
	}}
	req := Request{
		StateDir: t.TempDir(), SourcePath: dynamicSource(t, fact), Mode: action.Inspect, Contract: artifact.InspectionContract(),
		Objective:      "Use the current library notice to tell me where to return my books. Check the exact location in facts.md. Include only what the notice confirms. Leave the source alone and do not contact anyone.",
		DisableBrowser: true, MaxSteps: 4,
	}
	out, err := (Executor{Model: agent.WithContextPolicy(model, policy), DeferredTools: true, RoleModels: map[string]agent.Model{"source_researcher": &scriptedModel{}}}).Execute(t.Context(), req)
	if err != nil || out.Result.FinalText != fact || len(model.requests) != 2 {
		t.Fatalf("direct inspection took %d turns: %v", len(model.requests), err)
	}
	if !slices.ContainsFunc(model.requests[0].Tools, func(d agent.ToolDefinition) bool { return d.Name == "read_file" }) {
		t.Error("missing initial reader for captured source")
	}
	for _, turn := range model.requests {
		if policy.RequestTokens(turn) > policy.InputLimit() {
			t.Error("model received an oversized request")
		}
	}
	followup := model.requests[1].Messages
	if !strings.Contains(followup[len(followup)-1].Content, fact) || len(out.Manifest.Evidence) == 0 {
		t.Fatal("second turn lacked the captured evidence")
	}
}

func TestCompactWorkReadsLargeSelectedTextOnDemand(t *testing.T) {
	const reference = "input/1/project notes.txt"
	content := []byte("Decision: Monday pilot.\n" + strings.Repeat("Unrelated earlier discussion.\n", 750))
	for _, window := range []int{8192, 131072} {
		t.Run(fmt.Sprint(window), func(t *testing.T) {
			policy := agent.ContextPolicy{Window: window}
			var calls int
			var firstRequestTokens int
			backend := agent.WithContextPolicy(guidedDraftModel(func(turn agent.TurnRequest) (agent.Turn, error) {
				calls++
				if calls == 1 {
					firstRequestTokens = policy.RequestTokens(turn)
					message := turn.Messages[len(turn.Messages)-1]
					if window > 8192 {
						if len(message.Attachments) != 1 || !bytes.Equal(message.Attachments[0].Data, content) {
							t.Fatal("large profile lost its native attachment")
						}
						return agent.Turn{Text: "Monday pilot."}, nil
					}
					if len(message.Attachments) != 0 || !strings.Contains(message.Content, reference) || strings.Contains(message.Content, "Unrelated earlier") {
						t.Fatal("large attachment still occupied the initial compact prompt")
					}
					if !slices.ContainsFunc(turn.Tools, func(tool agent.ToolDefinition) bool { return tool.Name == "extract_document" }) {
						t.Fatalf("the selected input reader was not exposed (%d/%d tokens, %v)", policy.RequestTokens(turn), policy.InputLimit(), turn.Tools)
					}
					return dynamicCall("extract_document", map[string]any{"path": reference}), nil
				}
				last := turn.Messages[len(turn.Messages)-1].Content
				if !strings.Contains(last, "Monday pilot") || !strings.Contains(last, `"next_offset_bytes"`) || !strings.Contains(last, "extraction/"+reference) {
					t.Fatalf("selected evidence did not return an exact first page: %s", last)
				}
				return agent.Turn{Text: "Monday pilot."}, nil
			}), policy)
			out, err := (Executor{DeferredTools: true, Model: backend}).Execute(context.Background(), Request{
				StateDir: t.TempDir(), SourcePath: t.TempDir(), RunID: "on-demand", Mode: action.Inspect,
				Objective: "What decision did the selected notes record?", Contract: artifact.InspectionContract(),
				Attachments:   []agent.Attachment{{Name: "project notes.txt", MediaType: "text/plain", Data: content}},
				OriginalFiles: []attachment.Original{{Name: "project notes.txt", Data: content}},
			})
			if err != nil || out.Result.FinalText != "Monday pilot." || (window == 8192 && calls != 2) {
				t.Fatalf("read status=%s calls=%d first request tokens=%d error=%v", out.Manifest.Status, calls, firstRequestTokens, err)
			}
		})
	}
}

func testWorkHarnessDeferredDiscovery(t *testing.T, window int) {
	t.Helper()
	state := t.TempDir()
	model := &scriptedModel{turns: []agent.Turn{dynamicCall("discover_tools", map[string]any{"query": "inspect_table"}), {Text: "Ready to inspect a selected table."}}}
	backend := agent.WithContextPolicy(model, agent.ContextPolicy{Window: window})
	out, err := (Service{Executor: Executor{DeferredTools: true, Model: backend, StateDir: state}}).Execute(context.Background(), Request{RunID: "harness-discovery", SourcePath: t.TempDir(), Objective: "Find a tool to inspect tables", Mode: action.Inspect, Contract: artifact.InspectionContract(), ForegroundApp: true})
	if err != nil {
		t.Fatal(err)
	}
	contains := func(request agent.TurnRequest, name string) bool {
		for _, d := range request.Tools {
			if d.Name == name {
				return true
			}
		}
		return false
	}
	if len(model.requests) != 2 || contains(model.requests[0], "inspect_table") || !contains(model.requests[0], "discover_tools") || !contains(model.requests[1], "inspect_table") {
		t.Fatal("tool discovery did not update model surface", model.requests)
	}
	for _, request := range model.requests {
		policy := agent.ContextFor(backend)
		if count := policy.RequestTokens(request); count > policy.InputLimit() {
			t.Fatalf("work turn estimated at %d tokens, budget %d", count, policy.InputLimit())
		}
	}
	raw, err := os.ReadFile(agent.CheckpointPath(filepath.Join(state, "hot-cross-buns", "checkpoints"), out.Work.ID))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"state":"completed"`) || !strings.Contains(string(raw), `"budget"`) {
		t.Fatal(string(raw))
	}
}
func TestOnlyVettedFrozenSourceReadsCanRunTogether(t *testing.T) {
	read := frozenIndependentRead([]agent.Tool{tools.ReadFile{}, tools.ListFiles{}, tools.SearchFiles{}})
	for _, c := range []struct {
		name, path string
		want       bool
	}{{"read_file", "source/a.md", true}, {"search_files", "source", true}, {"list_files", "output", false}, {"read_file", "source/../output/private", false}, {"read_file", "/tmp/file", false}, {"filesystem", "source/file", false}, {"read_file", "source\\file", false}} {
		args, _ := json.Marshal(map[string]any{"path": c.path})
		if read(agent.ToolCall{Name: c.name, Arguments: args}) != c.want {
			t.Fatal(c)
		}
	}
}

func TestWorkCompletionIncludesPostModelPersistenceFailure(t *testing.T) {
	state := t.TempDir()
	injected := false
	out, err := (Executor{Model: &scriptedModel{turns: []agent.Turn{{Text: "done"}}}, StateDir: state}).Execute(context.Background(), Request{RunID: "post-model-failure", SourcePath: t.TempDir(), Objective: "Inspect source", Mode: action.Inspect, Contract: artifact.InspectionContract(), OnEvent: func(event agent.Event) {
		if event.Kind != agent.EventRunFinished {
			return
		}
		walkErr := filepath.WalkDir(filepath.Join(state, "hot-cross-buns", "workspaces"), func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() && entry.Name() == "post-model-failure" {
				work, err := workspace.OpenWork(path)
				if err != nil {
					return err
				}
				injected = true
				return os.Mkdir(work.ManifestPath, 0700)
			}
			return nil
		})
		if walkErr != nil {
			t.Fatal(walkErr)
		}
	}})
	if !injected || err == nil || out.Result.FinalText != "done" || out.Result.Completion.Status != "partial" || !out.Result.Completion.FollowUpRequired {
		t.Fatal(out.Result.Completion, err, injected)
	}
}
