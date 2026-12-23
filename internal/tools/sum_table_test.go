package tools

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/gongahkia/bag-of-noids/internal/agent"
	"github.com/gongahkia/bag-of-noids/internal/workspace"
	"github.com/xuri/excelize/v2"
)

func TestSumTableFiltersTheFullSourceAndReturnsRowNumbers(t *testing.T) {
	directory := t.TempDir()
	rows := [][]string{{"region", "state", "cost"}, {"north", "closed", "0.10"}, {"north", "open", "91"}, {"south", "closed", "40"}, {"north", "closed", "0.20"}, {"north", "closed", "-0.05"}}
	const csv = "region,state,cost\nnorth,closed,0.10\nnorth,open,91\nsouth,closed,40\nnorth,closed,0.20\nnorth,closed,-0.05\n"
	if err := os.WriteFile(filepath.Join(directory, "costs.csv"), []byte(csv), 0o600); err != nil {
		t.Fatal(err)
	}
	book := excelize.NewFile()
	defer book.Close()
	for i, row := range rows {
		cell, err := excelize.CoordinatesToCellName(1, i+1)
		if err != nil {
			t.Fatal(err)
		}
		if err := book.SetSheetRow("Sheet1", cell, &row); err != nil {
			t.Fatal(err)
		}
	}
	if err := book.SaveAs(filepath.Join(directory, "costs.xlsx")); err != nil {
		t.Fatal(err)
	}
	root, err := workspace.Open(directory)
	if err != nil {
		t.Fatal(err)
	}
	tool := SumTable{InspectTable{Root: root}}
	for _, path := range []string{"costs.csv", "costs.xlsx"} {
		args, _ := json.Marshal(map[string]any{"path": path, "column": "cost", "where": map[string]string{"region": "north", "state": "closed"}})
		output, err := tool.Execute(context.Background(), args)
		var actual struct {
			Result struct {
				Total string
				Count int                 `json:"rows_checked"`
				Rows  []struct{ Row int } `json:"matches"`
			}
		}
		if err != nil || json.Unmarshal([]byte(output.Content), &actual) != nil || actual.Result.Total != "0.25" || actual.Result.Count != 5 {
			t.Fatalf("%s: total or source scope wrong: %s, %v", path, output.Content, err)
		}
		matched := actual.Result.Rows
		if len(matched) != 3 || matched[0].Row != 2 || matched[1].Row != 5 || matched[2].Row != 6 {
			t.Fatalf("%s: wrong matching rows: %s", path, output.Content)
		}
	}
	if _, err := tool.Execute(context.Background(), json.RawMessage(`{"path":"costs.csv","column":"price"}`)); !errors.Is(err, agent.ErrInvalidToolArguments) {
		t.Fatalf("missing column did not fail explicitly: %v", err)
	}
	if data, err := os.ReadFile(filepath.Join(directory, "costs.csv")); err != nil || string(data) != csv {
		t.Fatalf("original table changed: %v", err)
	}
}
