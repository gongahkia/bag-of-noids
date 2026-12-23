package fileaccess

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gongahkia/bag-of-noids/internal/document"
	"github.com/xuri/excelize/v2"
)

func TestTargetedFileOperations(t *testing.T) {
	store, folder := fixture(t)
	task := task(t, store, "once")
	ctx := t.Context()
	path := filepath.Join(folder, "demo.md")
	text := "Draw\r\nDraw\r\n" + strings.Repeat("Unrelated line\r\n", 10000)
	if err := os.WriteFile(path, []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
	run := func(op, version string, opts FileOptions) (Result, error) {
		return task.ExecuteFile(ctx, op, path, "", version, "", "", opts, MutationObservation{})
	}
	read, err := run("find", "", FileOptions{Find: "Draw"})
	if err != nil || len(read.Lines) != 2 || read.SHA256 != hash([]byte(text)) {
		t.Fatalf("find = %+v, %v", read, err)
	}
	if result, err := run("read_lines", "", FileOptions{StartLine: 1, EndLine: 2}); err != nil || result.Text != "Draw\r\nDraw\r\n" || result.StartLine != 1 {
		t.Fatalf("read_lines = %+v, %v", result, err)
	}
	tie := "Tie"
	if _, err := run("edit", read.SHA256, FileOptions{Find: "Draw", Replacement: &tie}); err == nil {
		t.Fatal("ambiguous match succeeded")
	}
	edit, err := run("edit", read.SHA256, FileOptions{Find: "Draw", Replacement: &tie, StartLine: 2, EndLine: 2})
	if err != nil || !edit.Verified || edit.Previous != read.SHA256 || edit.Change.Line != 2 {
		t.Fatalf("edit = %+v, %v", edit, err)
	}
	onDisk, err := os.ReadFile(path)
	want := "Draw\r\nTie\r\n" + strings.Repeat("Unrelated line\r\n", 10000)
	if err != nil || string(onDisk) != want || hash(onDisk) != edit.SHA256 {
		t.Fatal("incorrect on-disk version")
	}
	if _, err := run("edit", read.SHA256, FileOptions{Find: "Tie", Replacement: &tie}); err == nil {
		t.Fatal("stale edit succeeded")
	}
}

func TestTargetedFormatOperations(t *testing.T) {
	store, folder := fixture(t)
	task := task(t, store, "once")
	write := func(path string, contents []byte) {
		t.Helper()
		if err := os.WriteFile(path, contents, 0600); err != nil {
			t.Fatal(err)
		}
	}
	apply := func(op, path, version string, opts FileOptions) Result {
		t.Helper()
		result, err := task.ExecuteFile(t.Context(), op, path, "", version, "", "", opts, MutationObservation{})
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	csv := filepath.Join(folder, "tasks.csv")
	write(csv, []byte("Name,Status,Notes\r\n\"Example, Inc\",\"needs\r\nreview\",\"Keep\"\r\n"))
	cell := FileOptions{Cell: "B2"}
	read := apply("read_cell", csv, "", cell)
	if read.Text != "needs\nreview" {
		t.Fatalf("read cell = %q", read.Text)
	}
	done := "Ready, checked"
	cell.Replacement = &done
	edit := apply("edit_cell", csv, read.SHA256, cell)
	if data, err := os.ReadFile(csv); err != nil || !edit.Verified || string(data) != "Name,Status,Notes\r\n\"Example, Inc\",\"Ready, checked\",\"Keep\"\r\n" {
		t.Fatal("CSV edits changed unrelated bytes or failed quoting")
	}

	book := excelize.NewFile()
	defer book.Close()
	_ = book.SetCellStr("Sheet1", "A1", "Draft")
	_ = book.SetCellFormula("Sheet1", "B1", "=1+1")
	stream, err := book.WriteToBuffer()
	if err != nil {
		t.Fatal(err)
	}
	xlsx := filepath.Join(folder, "status.xlsx")
	write(xlsx, stream.Bytes())
	cell = FileOptions{Cell: "A1", Sheet: "Sheet1"}
	read = apply("read_cell", xlsx, "", cell)
	cell.Replacement = &done
	apply("edit_cell", xlsx, read.SHA256, cell)
	cell.Replacement = nil
	if observed := apply("read_cell", xlsx, "", cell); observed.Text != done {
		t.Fatal(observed.Text)
	}
	raw, _ := os.ReadFile(xlsx)
	result, err := excelize.OpenReader(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	defer result.Close()
	if formula, err := result.GetCellFormula("Sheet1", "B1"); err != nil || formula != "=1+1" {
		t.Fatalf("unrelated formula = %q, %v", formula, err)
	}

	doc := filepath.Join(folder, "brief.docx")
	data, _, err := document.RenderDOCX(document.Spec{Title: "Meeting", Blocks: []document.Block{
		{Kind: "heading", Text: "Rehearsal notes", Level: 1}, {Kind: "paragraph", Text: "Keep this paragraph."},
	}})
	if err != nil {
		t.Fatal(err)
	}
	write(doc, data)
	read = apply("read_document", doc, "", FileOptions{})
	replacement := "Demo rehearsal"
	apply("edit_document", doc, read.SHA256, FileOptions{Find: "Rehearsal notes", Replacement: &replacement})
	read = apply("read_document", doc, "", FileOptions{})
	if !strings.Contains(read.Text, "Demo rehearsal") || !strings.Contains(read.Text, "Keep this paragraph.") {
		t.Fatal(read.Text)
	}
}

func TestTargetedFilePreparationStopsUnrecordedWrite(t *testing.T) {
	s, folder := fixture(t)
	task := task(t, s, "once")
	path := filepath.Join(folder, "receipt.txt")
	before := []byte("pending")
	if err := os.WriteFile(path, before, 0600); err != nil {
		t.Fatal(err)
	}
	value := "done"
	var called bool
	_, err := task.ExecuteFile(context.Background(), "edit", path, "", hash(before), "", "", FileOptions{Find: "pending", Replacement: &value}, MutationObservation{Prepared: func(path, previous, intended string) error {
		called = previous == hash(before) && intended == hash([]byte(value))
		return fmt.Errorf("journal temporarily unavailable")
	}})
	current, _ := os.ReadFile(path)
	if !called || err == nil || !bytes.Equal(current, before) {
		t.Fatalf("unrecorded mutation: %s, %v", current, err)
	}
}
