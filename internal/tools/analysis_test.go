package tools

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gongahkia/bag-of-noids/internal/artifact"
	"github.com/gongahkia/bag-of-noids/internal/attachment"
	"github.com/gongahkia/bag-of-noids/internal/document"
	"github.com/gongahkia/bag-of-noids/internal/workspace"
)

func TestExtractDocumentReturnsPDFPageEvidence(t *testing.T) {
	sourcePath := t.TempDir()
	payload, _, err := document.RenderPDF(document.Spec{
		Title:  "Evidence",
		Blocks: []document.Block{{Kind: "paragraph", Text: "page-addressable fact"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sourcePath, "evidence.pdf"), payload, 0600); err != nil {
		t.Fatal(err)
	}
	source, err := workspace.Open(sourcePath)
	if err != nil {
		t.Fatal(err)
	}
	result, err := (ExtractDocument{Root: source}).Execute(context.Background(), json.RawMessage(`{"path":"source/evidence.pdf"}`))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result.Content, `"locator_precision":"page"`) ||
		!strings.Contains(result.Content, `"page":1`) ||
		!strings.Contains(result.Content, "page-addressable fact") ||
		!strings.Contains(result.Content, `"source_sha256"`) {
		t.Fatalf("PDF extraction result = %s", result.Content)
	}
}

func TestReconcileExactDecimalTotalsAndSourceRows(t *testing.T) {
	sourcePath := t.TempDir()
	for name, data := range map[string]string{"left.csv": "id,amount\na,0.1\na,0.2\nb,\n", "right.csv": "id,amount\na,0.3\nb,2\n"} {
		if err := os.WriteFile(filepath.Join(sourcePath, name), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	source, _ := workspace.Open(sourcePath)
	output, _ := workspace.Open(t.TempDir())
	tool := ReconcileTables{Source: source, Output: output, Contract: artifact.DefaultContract("report.md", "checked.xlsx")}
	result, err := tool.Execute(context.Background(), json.RawMessage(`{"left":{"path":"left.csv"},"right":{"path":"right.csv"},"key":"id","amount":"amount","workbook":"checked.xlsx","memo":"report.md"}`))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result.Content, `"difference":"-2"`) {
		t.Fatal(result)
	}
	table, err := ReadTable(output, TableSource{Path: "checked.xlsx", Sheet: "Reconciliation"})
	if err != nil {
		t.Fatal(err)
	}
	if table.Rows[1][3] != "0" || !strings.Contains(table.Rows[1][4], "duplicate") || !strings.Contains(table.Rows[1][5], "row:3") {
		t.Fatalf("%+v", table.Rows)
	}
	tool.Output, _ = workspace.Open(t.TempDir())
	tool.Contract = artifact.DefaultContract("summary.md", "reconciled.xlsx")
	args := json.RawMessage(`{"left":{"path":"left.csv"},"right":{"path":"right.csv"},"key":"id","amount":"amount"}`)
	result, err = tool.Execute(context.Background(), args)
	if err != nil || !strings.Contains(result.Content, `"workbook":"reconciled.xlsx"`) || !strings.Contains(result.Content, `"memo":"summary.md"`) {
		t.Fatalf("contract outputs = %s, %v", result.Content, err)
	}
	tool.Contract = artifact.DefaultContract("summary.md", "second.md", "reconciled.xlsx")
	if _, err := tool.Execute(context.Background(), args); err == nil || !strings.Contains(err.Error(), "exact output filenames") {
		t.Fatalf("ambiguous output error = %v", err)
	}
}

func TestAttachedTableRangeAndReconciliationUseExactReferences(t *testing.T) {
	inputs, err := attachment.SelectOriginals([]attachment.Original{
		{Name: "ledger.csv", Data: []byte("id,amount\na,0.10\na,0.20\nmissing,5\n")},
		{Name: "ledger.csv", Data: []byte("id,amount\na,0.30\nonly-right,2\n")},
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	inspect := InspectTable{InputFiles: inputs}
	result, err := inspect.Execute(ctx, json.RawMessage(`{"path":"input/1/ledger.csv","start_row":3,"end_row":3}`))
	var table Table
	if err != nil || json.Unmarshal([]byte(result.Content), &table) != nil || table.StartRow != 3 || table.EndRow != 3 ||
		table.TotalRows != 4 || len(table.Header) != 2 || len(table.Rows) != 1 || table.Rows[0][1] != "0.20" || table.Source.Path != "input/1/ledger.csv" {
		t.Fatalf("input table range = %s, %v", result.Content, err)
	}
	for _, args := range []string{`{"path":"input/3/ledger.csv"}`, `{"path":"input/1/ledger.csv","start_row":5}`} {
		if _, err := inspect.Execute(ctx, json.RawMessage(args)); err == nil {
			t.Fatalf("accepted %s", args)
		}
	}
	output, err := workspace.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	reconcile := ReconcileTables{InputFiles: inputs, Output: output, Contract: artifact.DefaultContract("exceptions.md", "checked.xlsx")}
	args := json.RawMessage(`{"left":{"path":"input/1/ledger.csv"},"right":{"path":"input/2/ledger.csv"},"key":"id","amount":"amount"}`)
	result, err = reconcile.Execute(ctx, args)
	if err != nil || !strings.Contains(result.Content, `"difference":"3"`) {
		t.Fatalf("reconciliation = %s, %v", result.Content, err)
	}
	workbook, err := ReadTable(output, TableSource{Path: "checked.xlsx", Sheet: "Reconciliation"})
	if err != nil || len(workbook.Rows) != 4 || !strings.Contains(workbook.Rows[1][4], "duplicate key") ||
		!strings.Contains(workbook.Rows[1][5], "input/1/ledger.csv:row:3") || workbook.Rows[2][4] != "missing right" || workbook.Rows[3][4] != "missing left" {
		t.Fatalf("reopened workbook = %+v, %v", workbook.Rows, err)
	}
	if _, err := reconcile.Execute(ctx, json.RawMessage(strings.ReplaceAll(string(args), "input/2/", "input/1/"))); err == nil {
		t.Fatal("accepted the same table on both sides")
	}
}
