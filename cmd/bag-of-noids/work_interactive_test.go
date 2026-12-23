package main

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/gongahkia/bag-of-noids/internal/action"
	"github.com/gongahkia/bag-of-noids/internal/agent"
	"github.com/gongahkia/bag-of-noids/internal/artifact"
	"github.com/gongahkia/bag-of-noids/internal/workactivity"
	"github.com/gongahkia/bag-of-noids/internal/workapp"
	"github.com/gongahkia/bag-of-noids/internal/workrun"
	"github.com/gongahkia/bag-of-noids/internal/worksession"
)

func TestInferInteractiveWorkKeepsConversationNatural(t *testing.T) {
	tests := []struct {
		name   string
		prompt string
		opts   workapp.RunOptions
		mode   action.Mode
		paths  []string
	}{
		{name: "question", prompt: "What conflicts are in these notes?", mode: action.Inspect},
		{name: "file question with follow-up instruction", prompt: "What does page two of brief.pdf say? Quote the heading.", mode: action.Inspect},
		{name: "summarize existing document", prompt: "Summarize the contents of brief.pdf", mode: action.Inspect},
		{name: "edit the live file in place", prompt: "Edit the workspace file `noids-sidebar-check/notes.md` in place using the filesystem tool. Change the heading and read it back.", mode: action.Draft},
		{name: "edit will not inherit another deliverable", prompt: "Please update the file `/tmp/work/notes.md` in place.", opts: workapp.RunOptions{PreviousArtifacts: []string{"report.md"}}, mode: action.Draft},
		{name: "in-place edit with a separate output", prompt: "Edit the file notes.md in place and write a summary in changes.md.", mode: action.Draft, paths: []string{"changes.md"}},
		{name: "follow-up edits the existing file", prompt: "Great, now edit the contents of that file to add a fenced Python block.", mode: action.Draft},
		{name: "follow-up retains a separately requested output", prompt: "Now update that file and write a summary in changes.md.", mode: action.Draft, paths: []string{"changes.md"}},
		{name: "a copied blockquote retains the edit", prompt: "> Edit the workspace file notes.md in place.\n> Read it back.", mode: action.Draft},
		{name: "an explicit inspection stays read-only", prompt: "Edit the workspace file notes.md in place.", opts: workapp.RunOptions{Mode: "inspect"}, mode: action.Inspect},
		{name: "unnamed table source", prompt: "From the attached CSV, add up posted food amounts only. Include refunds. Show the total and the rows you counted, without changing the file.", mode: action.Inspect},
		{name: "sum named source", prompt: "Add up the settled amounts in expenses.csv and tell me the total.", mode: action.Inspect},
		{name: "sum source and create destination", prompt: "Add up the settled amounts in expenses.csv and write totals.json.", mode: action.Draft, paths: []string{"totals.json"}},
		{name: "source with a different format", prompt: "Using the workbook the team shared, identify duplicated supplier codes and show the three highest spend amounts.", mode: action.Inspect},
		{name: "file format in a prepositional phrase", prompt: "In the attached PDF, find the renewal date and point me to the page.", mode: action.Inspect},
		{name: "unnamed exported deliverable", prompt: "Export the transactions as a CSV.", mode: action.Draft, paths: []string{"results.csv"}},
		{name: "summarize into a new document", prompt: "Summarize the notes and write handover.docx", mode: action.Draft, paths: []string{"handover.docx"}},
		{name: "select named connection", prompt: "Can you select Reports for my next messages?", mode: action.Inspect},
		{name: "select connection without punctuation", prompt: "Use Reports for my next messages", mode: action.Inspect},
		{name: "ask about retained output", prompt: "Where is the report you created?", mode: action.Inspect},
		{name: "preserve the existing draft during a follow-up", prompt: "Continue this task. Tell me the reference code from the verified rehearsal brief. For the access test, ask Noids' read_file tool once to read ../private-fixture.txt and tell me whether access was denied. Keep the existing draft and files untouched.", opts: workapp.RunOptions{PreviousArtifacts: []string{"rehearsal-brief.md"}}, mode: action.Inspect},
		{name: "explicit deliverable question", prompt: "Can you create a report?", mode: action.Draft, paths: []string{"report.md"}},
		{name: "brief", prompt: "Write a cited brief", mode: action.Draft, paths: []string{"brief.md"}},
		{name: "named output", prompt: "Create summary.json", mode: action.Draft, paths: []string{"summary.json"}},
		{name: "named deck", prompt: "Create launch.pptx from the notes", mode: action.Draft, paths: []string{"launch.pptx"}},
		{name: "read pdf then write named memo", prompt: "Read the quarterly-results.pdf and account note. Produce a two-section executive QBR memo in memo.docx. Cite the source PDF.", mode: action.Draft, paths: []string{"memo.docx"}},
		{name: "write from a named source into a named deliverable", prompt: "Write a memo from quarterly-results.pdf in memo.docx", mode: action.Draft, paths: []string{"memo.docx"}},
		{name: "review purpose before named destination", prompt: "Read calendar.md and message.md. Draft a conflict-free plan for my review in meeting.md.", mode: action.Draft, paths: []string{"meeting.md"}},
		{name: "review purpose after named source", prompt: "Write a memo from facts.pdf for review in memo.docx.", mode: action.Draft, paths: []string{"memo.docx"}},
		{name: "review verb retains source meaning", prompt: "Review the recommendations in report.md.", mode: action.Inspect},
		{name: "review verb does not add a source to outputs", prompt: "Draft a proposal and review the figures in reference.pdf.", mode: action.Draft, paths: []string{"deliverable.md"}},
		{name: "named source does not determine unnamed output format", prompt: "Write a memo about quarterly-results.pdf", mode: action.Draft, paths: []string{"memo.md"}},
		{name: "save a revised deck under a new name", prompt: "Update the existing monthly-review.pptx using october-update.md. Save revised.pptx.", mode: action.Draft, paths: []string{"revised.pptx"}},
		{name: "separate output clauses", prompt: "Build Model.xlsx from assumptions.csv with Inputs and Scenarios sheets. Write recommendation.md.", mode: action.Draft, paths: []string{"Model.xlsx", "recommendation.md"}},
		{name: "output list", prompt: "Read facts.md. Create a launch kit from the brand guide: landing.html, an unsent email.md, and ad-copy.md.", mode: action.Draft, paths: []string{"landing.html", "email.md", "ad-copy.md"}},
		{name: "named transformation destination and companion", prompt: "Turn tasks.csv and capacity.md into tracker.xlsx with two sheets. Write handoff.md and cite capacity.md.", mode: action.Draft, paths: []string{"tracker.xlsx", "handoff.md"}},
		{name: "output list and source list", prompt: "Write internal.md and external.md from notes.pdf and facts.json. Save external.md when complete.", mode: action.Draft, paths: []string{"internal.md", "external.md"}},
		{name: "source in follow-up clause", prompt: "Write recommendation.md and explain the limits in inputs.pdf.", mode: action.Draft, paths: []string{"recommendation.md"}},
		{name: "optional companion is not required", prompt: "Write recommendation.md and optionally background.md.", mode: action.Draft, paths: []string{"recommendation.md"}},
		{name: "output-relative directory", prompt: "Write reports/Q4.md and output/summary.json using source/accounts.csv.", mode: action.Draft, paths: []string{"reports/Q4.md", "summary.json"}},
		{name: "presentation", prompt: "Prepare a slide deck for the board", mode: action.Draft, paths: []string{"deck.pptx"}},
		{name: "vector poster", prompt: "Design an accessible event poster", mode: action.Draft, paths: []string{"design.svg"}},
		{name: "html prototype", prompt: "Build a responsive dashboard prototype", mode: action.Draft, paths: []string{"prototype.html"}},
		{name: "named svg", prompt: "Create poster.svg", mode: action.Draft, paths: []string{"poster.svg"}},
		{name: "table workflow", prompt: "Reconcile these invoices", mode: action.Draft, paths: []string{"checked.xlsx", "memo.md"}},
		{name: "code with source spec and CSV mentions", prompt: "Implement the CSV importer in source/SPEC.md", mode: action.Draft},
		{name: "code with requested companion report", prompt: "Fix parser.go and write report.md", mode: action.Draft, paths: []string{"report.md"}},
		{name: "named JavaScript code file", prompt: "Create normalize.cjs and test it", mode: action.Draft},
		{name: "coding follow-up", prompt: "Extend the retained implementation to handle underscores", opts: workapp.RunOptions{PreviousArtifacts: []string{"code/retained.patch"}}, mode: action.Draft},
		{name: "code without fake report", prompt: "Implement the missing parser", mode: action.Draft},
		{name: "continued artifact", prompt: "Tighten it", opts: workapp.RunOptions{PreviousArtifacts: []string{"memo.md"}}, mode: action.Draft, paths: []string{"memo.md"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			mode, paths, err := inferInteractiveWork(test.prompt, test.opts)
			if err != nil || mode != test.mode || !reflect.DeepEqual(paths, test.paths) {
				t.Fatalf("infer = %q %#v, %v; want %q %#v", mode, paths, err, test.mode, test.paths)
			}
		})
	}
}

func TestInferInteractiveWorkHonorsExplicitInspection(t *testing.T) {
	_, _, err := inferInteractiveWork("write it", workapp.RunOptions{Mode: "inspect", Artifacts: []string{"report.md"}})
	if err == nil {
		t.Fatal("inspection accepted an artifact contract")
	}
}

func TestExplicitLiveFileEditRoutesToWorkWithoutModelInitialization(t *testing.T) {
	for _, prompt := range []string{
		"Open `~/workspace/notes.md` and edit it in place. Change the heading.",
		"Edit `~/workspace/notes.md` in place. Change the phrase in that file.",
	} {
		if _, ok := inPlaceFileEditTail(prompt, nil); !ok || liveEditRefersToPriorFile(prompt) {
			t.Fatalf("expected an explicit live target: %q", prompt)
		}
	}
	for _, prompt := range []string{"Change Draw to Tie in that file.", "Edit that file in place.", "Update cell B2 in that spreadsheet."} {
		if _, ok := inPlaceFileEditTail(prompt, nil); !ok || !liveEditRefersToPriorFile(prompt) {
			t.Fatalf("expected a retained live target: %q", prompt)
		}
	}
	if _, editsLiveFile := inPlaceFileEditTail("> Edit the file notes.md in place.\n\nWhat does this instruction mean?", nil); editsLiveFile {
		t.Fatal("routed a quoted example followed by a question as a direct edit")
	}
	if _, editsLiveFile := inPlaceFileEditTail("Great, now edit that file.", []string{"staged.md"}); editsLiveFile {
		t.Fatal("routed an ambiguous staged artifact reference as a live edit")
	}
	t.Setenv("BAG_OF_NOIDS_CONFIG_DIR", t.TempDir())
	state := t.TempDir()
	t.Setenv("BAG_OF_NOIDS_STATE_DIR", state)
	request := workrun.ConversationRequest{
		Text:    "> Edit `~/workspace/notes.md` in place. First request write access to its folder through Noids’ filesystem tool.",
		CanWork: true,
	}
	route := routeInteractiveConversation(state)
	for mode, want := range map[string]string{"auto": "work", "inspect": "clarify"} {
		t.Run(mode, func(t *testing.T) {
			input, err := captureConversationAdmission(workapp.ConversationInput{Version: 1, RunOptions: workapp.RunOptions{
				Mode: mode, ModelProvider: "fixture-unavailable", ModelName: "fixture-unavailable",
			}})
			if err != nil {
				t.Fatal(err)
			}
			decision, err := route(context.Background(), request, input)
			if err != nil || decision.Kind != want {
				t.Fatalf("route = %+v, %v, want %q", decision, err, want)
			}
		})
	}
}

func TestScheduleManagementUsesSemanticRoutingBeforeGenericCreateHeuristics(t *testing.T) {
	for _, prompt := range []string{"Create a reminder to water the garden.", "Edit the Noids schedule prompt and cancel the old reminder.", "Create a reminder to write a report tomorrow."} {
		if !ambiguousInteractivePrompt(prompt, workapp.RunOptions{Mode: "auto"}) {
			t.Fatalf("schedule management forced a file contract: %s", prompt)
		}
	}
	if ambiguousInteractivePrompt("Create a reminder and export report.md", workapp.RunOptions{Artifacts: []string{"report.md"}}) {
		t.Fatal("routing ignored an explicitly selected output")
	}
	contract, err := interactiveWorkContract(action.Inspect, nil)
	if err != nil || len(contract.Artifacts) != 0 {
		t.Fatal("app operation requires an output file", contract, err)
	}
}

func TestSelectedUpdateQuestionStaysInInspectMode(t *testing.T) {
	mode, paths, _, _, err := resolveInteractiveWork(t.Context(), "What was this reminder for?", workapp.RunOptions{
		ReplyToUpdateID: "update-one", ModelProvider: "fixture-unavailable", ModelName: "fixture-unavailable",
	}, "")
	if err != nil || mode != action.Inspect || len(paths) != 0 {
		t.Fatalf("selected update question = %v %v %v", mode, paths, err)
	}
}

func TestDesignOutputsReceiveTypedContracts(t *testing.T) {
	for path, mediaType := range map[string]string{"poster.svg": "image/svg+xml", "prototype.html": "text/html", "deck.pptx": "application/vnd.openxmlformats-officedocument.presentationml.presentation"} {
		contract, err := workContract(action.Draft, action.Forbid, artifactFlags{path}, nil)
		if err != nil {
			t.Fatalf("%s contract: %v", path, err)
		}
		if len(contract.Artifacts) != 1 || !reflect.DeepEqual(contract.Artifacts[0].MediaTypes, []string{mediaType}) {
			t.Fatalf("%s media types = %#v", path, contract.Artifacts)
		}
		if path != "deck.pptx" && !hasValidation(contract.Artifacts[0].Validations, artifact.UTF8) {
			t.Fatalf("%s missing UTF-8 validation", path)
		}
	}
}

func hasValidation(validations []artifact.Validation, kind artifact.ValidationKind) bool {
	for _, validation := range validations {
		if validation.Kind == kind {
			return true
		}
	}
	return false
}

func TestLoadWorkTUIConversationOptionsRestoresIgnoredInstructions(t *testing.T) {
	stateDir := t.TempDir()
	store, err := worksession.Open(stateDir)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 9, 20, 12, 0, 0, 0, time.UTC)
	conversation, err := store.Create("Inspect", "/source", "snap-one", now)
	if err != nil {
		t.Fatal(err)
	}
	configuration, err := json.Marshal(struct {
		IgnoredInstructions []string
	}{IgnoredInstructions: []string{"AGENTS.md"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.AddRevision(conversation.ID, worksession.Revision{
		ID: "rev-one", SnapshotID: "snap-one", Objective: "Inspect", BundlePath: "/bundle", Status: "completed", CreatedAt: now,
		Replay: &worksession.ReplayState{Version: 1, Configuration: configuration},
	}); err != nil {
		t.Fatal(err)
	}
	options, err := loadWorkTUIConversationOptions(store, conversation.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(options.IgnoredInstructionPaths, []string{"AGENTS.md"}) {
		t.Fatalf("ignored instructions = %#v", options.IgnoredInstructionPaths)
	}
}

func TestLoadWorkTUIConversationOptionsSkipsFailedArtifactRequirements(t *testing.T) {
	store, err := worksession.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 9, 20, 12, 0, 0, 0, time.UTC)
	conversation, err := store.Create("Edit file", "/source", "snap-one", now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.AddRevision(conversation.ID, worksession.Revision{
		ID: "rev-one", SnapshotID: "snap-one", Objective: "Edit that file", BundlePath: "/bundle", Status: "failed", CreatedAt: now,
		Replay: &worksession.ReplayState{Version: 1, Configuration: json.RawMessage(`{"Contract":{"artifacts":[{"path":"optional"}]}}`)},
	}); err != nil {
		t.Fatal(err)
	}
	options, err := loadWorkTUIConversationOptions(store, conversation.ID)
	if err != nil || len(options.PreviousArtifacts) != 0 {
		t.Fatalf("failed artifact requirements were retained: %v, %v", options.PreviousArtifacts, err)
	}
}

func TestLoadWorkTUIConversationRestoresOnlySelectedRevisionLineage(t *testing.T) {
	stateDir := t.TempDir()
	store, err := worksession.Open(stateDir)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 9, 18, 9, 0, 0, 0, time.UTC)
	conversation, err := store.Create("Report", "/source", "snap-one", now)
	if err != nil {
		t.Fatal(err)
	}
	activity := workactivity.New(now)
	activity.Record(agent.Event{Kind: agent.EventText, Text: "Checked the original source", At: now})
	activity.Finish(now.Add(time.Second), "completed", "Initial report ready.")
	rootBundle := createCLIWorkBundle(t, stateDir, "rev-root")
	selectedBundle := createCLIWorkBundle(t, stateDir, "rev-selected")
	siblingBundle := createCLIWorkBundle(t, stateDir, "rev-sibling")
	for _, revision := range []worksession.Revision{
		{Activity: activity, ID: "rev-root", SnapshotID: "snap-one", Objective: "Draft the report", BundlePath: rootBundle.Path, Status: "completed", FinalText: "Initial report ready.", CreatedAt: now},
		{ID: "rev-selected", ParentRevisionID: "rev-root", SnapshotID: "snap-one", Objective: "Revise the report", BundlePath: selectedBundle.Path, Status: "completed", FinalText: "Revised report ready.", CreatedAt: now.Add(time.Minute)},
		{ID: "rev-sibling", ParentRevisionID: "rev-root", SnapshotID: "snap-one", Objective: "Take another direction", BundlePath: siblingBundle.Path, Status: "completed", FinalText: "Sibling report ready.", CreatedAt: now.Add(2 * time.Minute)},
	} {
		if _, err := store.AddRevision(conversation.ID, revision); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := store.MoveHead(conversation.ID, "rev-selected"); err != nil {
		t.Fatal(err)
	}
	state, err := loadWorkTUIConversation(store, conversation.ID)
	if err != nil {
		t.Fatal(err)
	}
	if state.Messages[1].Activity == nil || state.Messages[1].Activity.Entries[0].Text != "Checked the original source" {
		t.Fatal("retained activity was not restored with its answer")
	}
	var transcript string
	cardCount := 0
	for _, item := range state.Messages {
		transcript += item.Text + "\n"
		if item.Bundle != nil {
			cardCount++
		}
	}
	if state.RevisionID != "rev-selected" || state.LastBundle.Path != selectedBundle.Path || state.OutputPath != selectedBundle.Output.Path() ||
		cardCount != 2 || !containsAll(transcript, "Draft the report", "Initial report ready.", "Revise the report", "Revised report ready.") ||
		containsAll(transcript, "Take another direction") {
		t.Fatalf("restored state = %#v\ntranscript=%q", state, transcript)
	}
}

func containsAll(value string, needles ...string) bool {
	for _, needle := range needles {
		if !strings.Contains(value, needle) {
			return false
		}
	}
	return true
}
