package workrun

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gongahkia/bag-of-noids/internal/agent"
	"github.com/gongahkia/bag-of-noids/internal/artifact"
	"github.com/gongahkia/bag-of-noids/internal/snapshot"
)

type guidedDraftModel func(agent.TurnRequest) (agent.Turn, error)

func (m guidedDraftModel) Complete(_ context.Context, turn agent.TurnRequest) (agent.Turn, error) {
	return m(turn)
}

func guidedDraftRequest(t *testing.T) Request {
	t.Helper()
	source := t.TempDir()
	if err := os.WriteFile(filepath.Join(source, "call.txt"), []byte("Friday was proposed and withdrawn.\nAna owns the Monday pilot.\n"), 0600); err != nil {
		t.Fatal(err)
	}
	return Request{SourcePath: source, StateDir: t.TempDir(), RunID: "guided-test", MaxSteps: 5,
		Objective: "Quick extraction: Turn call.txt into decisions.json with fields owner and day.",
		Contract:  artifact.DefaultContract("decisions.json")}
}

func TestGuidedDraftExtractsAndSealsWithExactCitations(t *testing.T) {
	request := guidedDraftRequest(t)
	calls := 0
	model := guidedDraftModel(func(turn agent.TurnRequest) (agent.Turn, error) {
		calls++
		if turn.Output == nil || len(turn.Tools) != 0 || !strings.Contains(turn.Messages[0].Content, "2 | Ana owns the Monday pilot.") {
			t.Fatal("bounded extraction did not receive the selected source and schema")
		}
		return agent.Turn{Text: `{"owner":{"value":"Ana","location":2,"quote":""},"day":{"value":"Monday","location":2,"quote":"the Monday pilot"}}`}, nil
	})
	outcome, err := (Executor{Model: model}).Execute(context.Background(), request)
	if err != nil || outcome.Manifest.Status != artifact.Completed || calls != 1 {
		t.Fatalf("status=%s calls=%d error=%v", outcome.Manifest.Status, calls, err)
	}
	data, err := outcome.Work.Output.ReadRegularFile("decisions.json", 4096)
	var result map[string]string
	if err != nil || json.Unmarshal(data, &result) != nil || result["owner"] != "Ana" || result["day"] != "Monday" {
		t.Fatalf("output=%s error=%v", data, err)
	}
	for _, evidence := range outcome.Manifest.Evidence {
		if evidence.Locator == "extraction/source/call.txt" {
			return
		}
	}
	t.Fatal("missing extraction receipt")
}

func TestGuidedDraftDerivesAnExactCitationForAWholeIdentifier(t *testing.T) {
	for _, test := range []struct {
		value string
		valid bool
	}{{"ORCHID-53177", true}, {"ORCHID-531", false}, {"ORCHID", false}, {"ROSE-53177", false}} {
		value, err := json.Marshal(test.value)
		if err != nil {
			t.Fatal(err)
		}
		items := map[string]draftCitation{"code": {Value: value, Location: 1}}
		err = validDraftCitations(items, []string{"code"}, []string{"Current shipment code: ORCHID-53177."})
		if (err == nil) != test.valid || test.valid && items["code"].Quote != test.value {
			t.Fatalf("%q citation = %+v, error = %v", test.value, items["code"], err)
		}
	}
}

func TestGuidedDraftRejectsFabricatedCitationAndRequiresReadInFallback(t *testing.T) {
	request := guidedDraftRequest(t)
	var events []agent.Event
	request.OnEvent = func(event agent.Event) { events = append(events, event) }
	calls := 0
	model := guidedDraftModel(func(turn agent.TurnRequest) (agent.Turn, error) {
		calls++
		switch calls {
		case 1:
			return agent.Turn{Text: `{"owner":{"value":"Ben","location":2,"quote":"Ben owns"},"day":{"value":"Tuesday","location":2,"quote":"the Tuesday pilot"}}`}, nil
		case 2:
			if turn.Output != nil || len(turn.Tools) == 0 {
				t.Fatal("fallback did not restore the agent tool surface")
			}
			return agent.Turn{Text: "Done."}, nil
		case 3:
			return agent.Turn{ToolCalls: []agent.ToolCall{{ID: "read", Name: "read_file", Arguments: json.RawMessage(`{"path":"call.txt"}`)}}}, nil
		case 4:
			last := turn.Messages[len(turn.Messages)-1]
			if !strings.Contains(last.Content, "Ana owns the Monday pilot") {
				t.Fatalf("bare source reference did not resolve: %s", last.Content)
			}
			return agent.Turn{ToolCalls: []agent.ToolCall{{ID: "write", Name: "write_json_artifact", Arguments: json.RawMessage(`{"path":"decisions.json","value":{}}`)}}}, nil
		default:
			return agent.Turn{Text: "Done."}, nil
		}
	})
	outcome, err := (Executor{Model: model}).Execute(context.Background(), request)
	if err == nil || !strings.Contains(err.Error(), "missing JSON fields") || outcome.Manifest.Status != artifact.Failed {
		t.Fatalf("status=%s error=%v", outcome.Manifest.Status, err)
	}
	var found, fallback bool
	for _, event := range events {
		found = found || event.Kind == agent.EventCompletionBlocked && strings.Contains(event.Text, "read the requested frozen source")
		fallback = fallback || event.Kind == agent.EventGuidedFallback && event.Failure != nil && event.Failure.Reason == "structured_validation"
	}
	if !found || !fallback {
		t.Fatalf("fallback validation reason observed = %t, source use check observed = %t", fallback, found)
	}
	if _, err := outcome.Work.Output.ReadRegularFile("decisions.json", 4096); err != nil {
		t.Fatalf("the failed draft was not retained: %v", err)
	}
}

func TestGuidedDraftReconcilesWithoutAModelTurn(t *testing.T) {
	request := guidedDraftRequest(t)
	request.Objective = "Reconcile left.csv against right.csv by id and amount. Produce checked.xlsx and memo.md. Calculate decimal amounts exactly, keep unmatched rows, and group duplicate keys."
	request.Contract = artifact.DefaultContract("checked.xlsx", "memo.md")
	for name, data := range map[string]string{"left.csv": "id,amount\nA,0.30\nA,0.30\nB,0.30\n", "right.csv": "id,amount\nA,0.30\nC,0.30\n"} {
		if err := os.WriteFile(filepath.Join(request.SourcePath, name), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	model := guidedDraftModel(func(agent.TurnRequest) (agent.Turn, error) {
		t.Fatal("deterministic reconciliation called the model")
		return agent.Turn{}, nil
	})
	outcome, err := (Executor{Model: model}).Execute(context.Background(), request)
	if err != nil || outcome.Manifest.Status != artifact.Completed || len(outcome.Manifest.Artifacts) != 2 {
		t.Fatalf("status=%s error=%v", outcome.Manifest.Status, err)
	}
	memo, err := outcome.Work.Output.ReadRegularFile("memo.md", 4096)
	if err != nil || !strings.Contains(string(memo), "difference 3/10") {
		t.Fatalf("memo=%s error=%v", memo, err)
	}
	catalog := newCatalog(outcome.Work, snapshot.Manifest{Entries: []snapshot.Entry{
		{Path: "left.csv", Bytes: 1, SHA256: strings.Repeat("a", 64)},
		{Path: "right.csv", Bytes: 1, SHA256: strings.Repeat("b", 64)},
	}})
	request.Objective += " Email the memo."
	if _, ok := parseReconciliationDraft(request, catalog); ok {
		t.Fatal("reconciliation matcher ignored an additional instruction")
	}
}

func TestGuidedDraftKeepsOpenAgentForAdditionalInstructionsAndAmbiguousSource(t *testing.T) {
	for _, scenario := range []string{"ordinary extraction", "additional instruction", "ambiguous source"} {
		t.Run(scenario, func(t *testing.T) {
			request := guidedDraftRequest(t)
			switch scenario {
			case "ordinary extraction":
				request.Objective = strings.TrimPrefix(request.Objective, "Quick extraction: ")
			case "additional instruction":
				request.Objective += " Also research related decisions and cite other sources."
			case "ambiguous source":
				if err := os.Remove(filepath.Join(request.SourcePath, "call.txt")); err != nil {
					t.Fatal(err)
				}
				for _, dir := range []string{"first", "second"} {
					if err := os.Mkdir(filepath.Join(request.SourcePath, dir), 0700); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(filepath.Join(request.SourcePath, dir, "call.txt"), []byte("Ambiguous source"), 0600); err != nil {
						t.Fatal(err)
					}
				}
			}
			calls := 0
			model := guidedDraftModel(func(turn agent.TurnRequest) (agent.Turn, error) {
				if turn.Output != nil || len(turn.Tools) == 0 {
					t.Fatal("open agent was restricted")
				}
				calls++
				if calls == 1 {
					return agent.Turn{ToolCalls: []agent.ToolCall{{ID: "read", Name: "read_file", Arguments: json.RawMessage(`{"path":"call.txt"}`)}}}, nil
				}
				if calls == 2 {
					if scenario == "ambiguous source" && !strings.Contains(turn.Messages[len(turn.Messages)-1].Content, "ambiguous") {
						t.Fatal("source lookup guessed between duplicate basenames")
					}
					return agent.Turn{ToolCalls: []agent.ToolCall{{ID: "write", Name: "write_json_artifact", Arguments: json.RawMessage(`{"path":"decisions.json","value":{"owner":"Ana","day":"Monday"}}`)}}}, nil
				}
				return agent.Turn{Text: "Created decisions.json."}, nil
			})
			outcome, err := (Executor{Model: model}).Execute(context.Background(), request)
			if scenario == "ambiguous source" {
				if err == nil || !strings.Contains(err.Error(), "ambiguous") || outcome.Manifest.Status != artifact.Failed {
					t.Fatalf("ambiguous source: status=%s error=%v", outcome.Manifest.Status, err)
				}
				return
			}
			if err != nil || outcome.Manifest.Status != artifact.Completed || calls != 3 {
				t.Fatalf("status=%s calls=%d error=%v", outcome.Manifest.Status, calls, err)
			}
		})
	}
}
