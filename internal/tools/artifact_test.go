package tools

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/gongahkia/hot-cross-buns/internal/artifact"
	"github.com/gongahkia/hot-cross-buns/internal/workspace"
)

func TestWorkFilesSeparateSourceAndOutput(t *testing.T) {
	sourcePath := t.TempDir()
	outputPath := t.TempDir()
	if err := os.WriteFile(filepath.Join(sourcePath, "notes.txt"), []byte("source evidence\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	source, err := workspace.Open(sourcePath)
	if err != nil {
		t.Fatal(err)
	}
	output, err := workspace.Open(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	surface, err := WorkFiles(source, output, artifact.DefaultContract("report.md"), true)
	if err != nil {
		t.Fatal(err)
	}

	list := toolNamed(t, surface, "list_files")
	listed := executeTool(t, list, `{"path":"source"}`)
	if !strings.Contains(listed, `"source/notes.txt"`) {
		t.Fatalf("source listing = %s", listed)
	}
	read := toolNamed(t, surface, "read_file")
	readResult := executeTool(t, read, `{"path":"source/notes.txt"}`)
	if !strings.Contains(readResult, "source evidence") || !strings.Contains(readResult, `"path":"source/notes.txt"`) {
		t.Fatalf("source read = %s", readResult)
	}

	write := toolNamed(t, surface, "write_artifact")
	executeTool(t, write, `{"path":"report.md","content":"# Finished\\n"}`)
	status := executeTool(t, toolNamed(t, surface, "artifact_status"), `{}`)
	if !strings.Contains(status, `"passed":true`) || !strings.Contains(status, `"path":"report.md"`) {
		t.Fatalf("artifact status = %s", status)
	}
	contents, err := os.ReadFile(filepath.Join(sourcePath, "notes.txt"))
	if err != nil || string(contents) != "source evidence\n" {
		t.Fatalf("source changed: %q, %v", contents, err)
	}
}

func TestWorkFilesInspectModeHasNoMutationTools(t *testing.T) {
	source, err := workspace.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	output, err := workspace.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source.Path(), "notes.txt"), []byte("source evidence"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(output.Path(), "notes.txt"), []byte("staged evidence"), 0600); err != nil {
		t.Fatal(err)
	}
	surface, err := WorkFiles(source, output, artifact.DefaultContract("report.md"), false)
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range surface {
		if name := tool.Definition().Name; strings.HasPrefix(name, "write_") || name == "artifact_status" {
			t.Fatalf("inspect mode exposed %q", name)
		}
	}
	read := toolNamed(t, surface, "read_file")
	for _, c := range []struct{ path, want string }{{"notes.txt", "source evidence"}, {"source/notes.txt", "source evidence"}, {"output/notes.txt", "staged evidence"}} {
		got := executeTool(t, read, `{"path":"`+c.path+`"}`)
		if !strings.Contains(got, c.want) {
			t.Fatalf("%s = %s, want %q", c.path, got, c.want)
		}
	}
}

func TestWriteArtifactRejectsEscapingPath(t *testing.T) {
	root, err := workspace.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	tool := WriteArtifact{Root: root, Contract: artifact.DefaultContract("report.md")}
	if _, err := tool.Execute(context.Background(), json.RawMessage(`{"path":"../report.md","content":"bad"}`)); err == nil {
		t.Fatal("escaping artifact path was accepted")
	}
}

func TestTypedArtifactToolsProduceValidStructuredFiles(t *testing.T) {
	root, err := workspace.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	jsonContract := artifact.DefaultContract("summary.json")
	executeTool(t, WriteJSONArtifact{Root: root, Contract: jsonContract}, `{"path":"summary.json","value":{"answer":42}}`)
	jsonStatus := executeTool(t, ArtifactStatus{Root: root, Contract: artifact.Contract{
		Version: artifact.ContractVersion, Artifacts: []artifact.Requirement{{Path: "summary.json", Validations: []artifact.Validation{{Kind: artifact.JSON}}}},
		MaxArtifactBytes: artifact.DefaultMaxArtifactBytes, MaxTotalBytes: artifact.DefaultMaxTotalBytes, ExternalActions: "forbid",
	}}, `{}`)
	if !strings.Contains(jsonStatus, `"passed":true`) {
		t.Fatalf("JSON status = %s", jsonStatus)
	}
	if err := os.Remove(filepath.Join(root.Path(), "summary.json")); err != nil {
		t.Fatal(err)
	}
	result := executeTool(t, WriteTableArtifact{Root: root, Contract: artifact.DefaultContract("table.csv")}, `{"path":"table.csv","headers":["name","value"],"rows":[["north","10"],["south, east","20"]]}`)
	if !strings.Contains(result, `"rows":2`) || !strings.Contains(result, `"columns":2`) {
		t.Fatalf("table result = %s", result)
	}
	contents, err := os.ReadFile(filepath.Join(root.Path(), "table.csv"))
	if err != nil || !strings.Contains(string(contents), `"south, east",20`) {
		t.Fatalf("table contents = %q, %v", contents, err)
	}
}

func TestWriterInspectionDoesNotAuthorizeLaterChanges(t *testing.T) {
	root := testWorkspace(t)
	contract := artifact.DefaultContract("draft.md")
	contract.Artifacts[0].Validations = append(contract.Artifacts[0].Validations, artifact.Validation{Kind: artifact.Contains, Value: "required"})
	write := WriteArtifact{Root: root, Contract: contract}
	status := ArtifactStatus{Root: root, Contract: contract}
	if help := status.Definition().Description; !strings.Contains(help, "latest write") || !strings.Contains(help, "changed") {
		t.Error("tool description does not distinguish inline checks from stale checks")
	}
	for i, content := range []string{"required", "incomplete", "required after repair"} {
		result := executeTool(t, write, `{"path":"draft.md","content":"`+content+`"}`)
		var written struct {
			Result struct {
				Status   artifact.Inspection `json:"artifact_status"`
				Guidance string              `json:"validation_guidance"`
			}
		}
		if err := json.Unmarshal([]byte(result), &written); err != nil {
			t.Fatal(err)
		}
		var checked struct{ Result artifact.Inspection }
		if err := json.Unmarshal([]byte(executeTool(t, status, `{}`)), &checked); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(written.Result.Status, checked.Result) || checked.Result.Passed != (i != 1) {
			t.Fatalf("inspection did not follow edit %d", i)
		}
		if (i == 1) != strings.Contains(written.Result.Guidance, "Repair") ||
			(i != 1) != strings.Contains(written.Result.Guidance, "unless output changes") {
			t.Fatalf("guidance does not match the current inspection on edit %d", i)
		}
	}
}

func TestSingleArtifactWritesReturnCurrentHostInspection(t *testing.T) {
	for _, check := range []struct {
		name, path, arguments string
	}{
		{"write_artifact", "overview.md", `{"path":"overview.md","content":"current"}`},
		{"write_json_artifact", "settings.json", `{"path":"settings.json","value":{"entry":"current"}}`},
		{"write_table_artifact", "log.csv", `{"path":"log.csv","headers":["event"],"rows":[["current"]]}`},
	} {
		t.Run(check.name, func(t *testing.T) {
			source, err := workspace.Open(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			output, err := workspace.Open(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range []string{"missing", "current", "multiple"} {
				contract := artifact.DefaultContract(check.path)
				contract.Artifacts[0].Validations = append(contract.Artifacts[0].Validations, artifact.Validation{Kind: artifact.Contains, Value: want})
				if want == "multiple" {
					contract = artifact.DefaultContract(check.path, "additional.md")
				}
				surface, err := WorkFiles(source, output, contract, true)
				if err != nil {
					t.Fatal(err)
				}
				written := executeTool(t, toolNamed(t, surface, check.name), check.arguments)
				var reply struct {
					Result struct {
						Inspection *artifact.Inspection `json:"artifact_status"`
					}
				}
				if err := json.Unmarshal([]byte(written), &reply); err != nil {
					t.Fatal(err)
				}
				if want == "multiple" {
					if reply.Result.Inspection != nil {
						t.Fatal("partial work reported full validation")
					}
					continue
				}
				expected, err := artifact.Inspect(output, contract)
				if err != nil {
					t.Fatal(err)
				}
				if got := reply.Result.Inspection; got == nil || got.Passed != (want == "current") || !reflect.DeepEqual(expected, *got) {
					t.Fatalf("host inspection mismatch: %s", written)
				}
			}
		})
	}
}
