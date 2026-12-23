package tools

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"path/filepath"
	"sort"
	"strings"

	"github.com/gongahkia/bag-of-noids/internal/agent"
	"github.com/gongahkia/bag-of-noids/internal/artifact"
	"github.com/gongahkia/bag-of-noids/internal/attachment"
	"github.com/gongahkia/bag-of-noids/internal/workbook"
	"github.com/gongahkia/bag-of-noids/internal/workspace"
	"github.com/xuri/excelize/v2"
)

type TableSource struct {
	Path  string `json:"path"`
	Sheet string `json:"sheet,omitempty"`
}
type Table struct {
	Source    TableSource `json:"source"`
	SHA256    string      `json:"sha256"`
	Rows      [][]string  `json:"rows"`
	Header    []string    `json:"header,omitempty"`
	StartRow  int         `json:"start_row,omitempty"`
	EndRow    int         `json:"end_row,omitempty"`
	TotalRows int         `json:"total_rows,omitempty"`
}

func ReadTable(root workspace.Root, source TableSource) (Table, error) {
	source.Path = strings.TrimPrefix(source.Path, "source/")
	data, err := root.ReadRegularFile(source.Path, 4*1024*1024)
	if err != nil {
		return Table{}, err
	}
	return decodeTable(source, data)
}

func decodeTable(source TableSource, data []byte) (Table, error) {
	sum := sha256.Sum256(data)
	table := Table{Source: source, SHA256: hex.EncodeToString(sum[:])}
	switch strings.ToLower(filepath.Ext(source.Path)) {
	case ".csv":
		reader := csv.NewReader(bytes.NewReader(data))
		for {
			row, err := reader.Read()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				return table, err
			}
			table.Rows = append(table.Rows, row)
			if len(table.Rows) > 10001 {
				return table, errors.New("table row limit exceeded")
			}
		}
	case ".xlsx":
		file, err := excelize.OpenReader(bytes.NewReader(data), excelize.Options{UnzipSizeLimit: 16 * 1024 * 1024, UnzipXMLSizeLimit: 4 * 1024 * 1024})
		if err != nil {
			return table, err
		}
		defer file.Close()
		sheet := source.Sheet
		if sheet == "" {
			sheets := file.GetSheetList()
			if len(sheets) != 1 {
				return table, fmt.Errorf("select a sheet explicitly for multi-sheet input; available sheets: %q", sheets[:min(20, len(sheets))])
			}
			sheet = sheets[0]
		}
		table.Source.Sheet = sheet
		rows, err := file.Rows(sheet)
		if err != nil {
			return table, err
		}
		defer rows.Close()
		for rows.Next() {
			row, err := rows.Columns()
			if err != nil {
				return table, err
			}
			table.Rows = append(table.Rows, row)
			if len(table.Rows) > 10001 {
				return table, errors.New("table row limit exceeded")
			}
		}
		if err := rows.Error(); err != nil {
			return table, err
		}
	default:
		return table, errors.New("table input must be CSV or XLSX")
	}
	if len(table.Rows) == 0 || len(table.Rows[0]) == 0 || len(table.Rows[0]) > 256 {
		return table, errors.New("table header missing or too wide")
	}
	seen := map[string]bool{}
	for _, name := range table.Rows[0] {
		if strings.TrimSpace(name) == "" || seen[name] {
			return table, errors.New("table headers must be nonempty and unique")
		}
		seen[name] = true
	}
	for i, row := range table.Rows {
		if len(row) > len(table.Rows[0]) {
			return table, fmt.Errorf("row %d is wider than its header", i+1)
		}
		for len(row) < len(table.Rows[0]) {
			row = append(row, "")
		}
		table.Rows[i] = row
	}
	return table, nil
}

type InspectTable struct {
	Root       workspace.Root
	NamedRoots []workspace.NamedRoot
	InputFiles attachment.Selection
}

func (t InspectTable) Definition() agent.ToolDefinition {
	return agent.ToolDefinition{Name: "inspect_table", Description: "Read CSV or XLSX. Use exact selected input/... references for attachments. Optional start_row and end_row are inclusive spreadsheet rows, including header row 1.", Parameters: schema(`{"type":"object","additionalProperties":false,"required":["path"],"properties":{"path":{"type":"string"},"sheet":{"type":"string"},"start_row":{"type":"integer","minimum":1},"end_row":{"type":"integer","minimum":1}}}`)}
}
func (t InspectTable) Execute(_ context.Context, raw json.RawMessage) (agent.ToolResult, error) {
	var input struct {
		TableSource
		StartRow int `json:"start_row"`
		EndRow   int `json:"end_row"`
	}
	if err := decodeArguments(raw, &input); err != nil {
		return agent.ToolResult{}, err
	}
	if input.StartRow < 0 || input.EndRow < 0 || input.EndRow > 0 && input.EndRow < input.StartRow {
		return agent.ToolResult{}, errors.New("invalid table row range")
	}
	table, err := t.read(input.TableSource)
	if err != nil {
		return agent.ToolResult{}, err
	}
	if input.StartRow > 0 || input.EndRow > 0 {
		table.TotalRows = len(table.Rows)
		table.StartRow, table.EndRow = max(1, input.StartRow), table.TotalRows
		if input.EndRow > 0 {
			table.EndRow = min(input.EndRow, table.TotalRows)
		}
		if table.StartRow > table.EndRow {
			return agent.ToolResult{}, errors.New("start row exceeds the table's total rows")
		}
		table.Header = table.Rows[0]
		table.Rows = table.Rows[table.StartRow-1 : table.EndRow]
	}
	data, err := json.Marshal(table)
	if len(data) > 512*1024 {
		return agent.ToolResult{}, errors.New("table result too large; choose a narrower start_row and end_row range")
	}
	return agent.ToolResult{Content: string(data)}, err
}

func (t InspectTable) read(source TableSource) (Table, error) {
	if strings.HasPrefix(source.Path, "input/") {
		return readSelectedTable(t.InputFiles, source)
	}
	roots, err := workspace.NewNamedRootSet(t.Root, nil, t.NamedRoots)
	if err != nil {
		return Table{}, err
	}
	if len(t.NamedRoots) == 0 {
		source.Path = strings.TrimPrefix(source.Path, "source/")
	}
	payload, display, err := roots.ReadRegularFile(source.Path, 4*1024*1024)
	if err != nil {
		return Table{}, err
	}
	source.Path = display
	return decodeTable(source, payload)
}

func readSelectedTable(inputs attachment.Selection, source TableSource) (Table, error) {
	payload, err := inputs.Read(source.Path, 4*1024*1024)
	if err != nil {
		return Table{}, err
	}
	return decodeTable(source, payload)
}

type ExtractDocument struct {
	Root       workspace.Root
	InputFiles attachment.Selection
}

func (t ExtractDocument) Definition() agent.ToolDefinition {
	return agent.ToolDefinition{Name: "extract_document", Description: "Extract frozen source documents or exact selected input/... references. PDF text preserves page numbers and flags pages needing OCR or review.", Parameters: schema(`{"type":"object","additionalProperties":false,"required":["path"],"properties":{"path":{"type":"string"}}}`)}
}
func (t ExtractDocument) Execute(ctx context.Context, raw json.RawMessage) (agent.ToolResult, error) {
	var input struct {
		Path string `json:"path"`
	}
	if err := decodeArguments(raw, &input); err != nil {
		return agent.ToolResult{}, err
	}
	path := strings.TrimPrefix(input.Path, "source/")
	selected := strings.HasPrefix(input.Path, "input/")
	if !selected && strings.EqualFold(filepath.Ext(path), ".pdf") {
		return t.ReadPDF(ctx, path, 0, 0)
	}
	var document agent.Attachment
	var supported bool
	var err error
	if selected {
		document, supported, err = attachment.LoadSelected(t.InputFiles, path, attachment.MaxDocumentBytes)
	} else {
		document, supported, err = attachment.Load(t.Root, path, attachment.MaxDocumentBytes)
	}
	if err != nil {
		return agent.ToolResult{}, err
	}
	if !supported {
		return agent.ToolResult{}, errors.New("unsupported document extraction format")
	}
	if document.MediaType == attachment.PDFMediaType {
		return readPDF(ctx, path, document.Data, 0, 0)
	}
	sum := sha256.Sum256(document.Data)
	data, err := json.Marshal(map[string]any{"path": path, "locator_precision": "path", "extraction_sha256": hex.EncodeToString(sum[:]), "text": string(document.Data)})
	return agent.ToolResult{Content: string(data)}, err
}

// ReadPDF shares extraction with read_file. A line range addresses the
// extracted text in page order and leaves original page numbers intact.
func (t ExtractDocument) ReadPDF(ctx context.Context, path string, start, end int) (agent.ToolResult, error) {
	payload, err := t.Root.ReadRegularFile(path, attachment.MaxDocumentBytes)
	if err != nil {
		return agent.ToolResult{}, err
	}
	return readPDF(ctx, path, payload, start, end)
}

func readPDF(ctx context.Context, path string, payload []byte, start, end int) (agent.ToolResult, error) {
	if start < 0 || end < 0 || end > 0 && end < start {
		return agent.ToolResult{}, errors.New("invalid extracted PDF line range")
	}
	extraction, err := attachment.ExtractPDFText(ctx, payload, attachment.MaxPDFExtractedBytes)
	if err != nil {
		return agent.ToolResult{}, err
	}
	sourceSum := sha256.Sum256(payload)
	result := map[string]any{"path": path, "locator_precision": "page", "source_sha256": hex.EncodeToString(sourceSum[:])}
	if start > 0 || end > 0 {
		start = max(start, 1)
		total := 0
		pages := make([]attachment.PDFPage, 0, len(extraction.Pages))
		for _, page := range extraction.Pages {
			if page.Text == "" {
				continue
			}
			lines := strings.Split(strings.TrimSuffix(page.Text, "\n"), "\n")
			first, last := max(0, start-total-1), len(lines)
			if end > 0 {
				last = min(last, end-total)
			}
			if first < last {
				page.Text = strings.Join(lines[first:last], "\n")
				pages = append(pages, page)
			}
			total += len(lines)
		}
		if total > 0 && start > total {
			return agent.ToolResult{}, errors.New("start line exceeds the extracted PDF text")
		}
		extraction.Pages = pages
		if end == 0 {
			end = total
		}
		result["extracted_line_range"] = map[string]int{"start": start, "end": min(end, total), "total": total}
	}
	extracted, err := json.Marshal(extraction)
	if err != nil {
		return agent.ToolResult{}, err
	}
	extractionSum := sha256.Sum256(extracted)
	result["extraction_sha256"], result["document"] = hex.EncodeToString(extractionSum[:]), json.RawMessage(extracted)
	data, err := json.Marshal(result)
	return agent.ToolResult{Content: string(data)}, err
}

type ReconcileTables struct {
	Source, Output workspace.Root
	Contract       artifact.Contract
	InputFiles     attachment.Selection
}

func (t ReconcileTables) read(source TableSource) (Table, error) {
	if strings.HasPrefix(source.Path, "input/") {
		return readSelectedTable(t.InputFiles, source)
	}
	table, err := ReadTable(t.Source, source)
	table.Source.Path = "source/" + table.Source.Path
	return table, err
}

func (t ReconcileTables) uniqueOutput(extension string) string {
	var output string
	for _, item := range t.Contract.Artifacts {
		if strings.EqualFold(filepath.Ext(item.Path), extension) {
			if output != "" {
				return ""
			}
			output = item.Path
		}
	}
	return output
}

func (t ReconcileTables) Definition() agent.ToolDefinition {
	const table = `{"type":"object","additionalProperties":false,"required":["path"],"properties":{"path":{"type":"string","description":"Frozen source path or exact selected input/... reference"},"sheet":{"type":"string","description":"Worksheet name for a multi-sheet XLSX"}}}`
	required := `"left","right","key","amount"`
	if t.uniqueOutput(".xlsx") == "" {
		required += `,"workbook"`
	}
	if t.uniqueOutput(".md") == "" {
		required += `,"memo"`
	}
	return agent.ToolDefinition{
		Name:        "reconcile_tables",
		Description: "Reconcile two CSV/XLSX files by exact column names. Use file paths for left.path and right.path, and column headers for key and amount. A uniquely required workbook or memo filename can be inferred from the task contract. Retains exact decimal totals, duplicate keys, missing rows and source row references.",
		Parameters: schema(`{"type":"object","additionalProperties":false,"required":[` + required + `],"properties":{` +
			`"left":` + table + `,"right":` + table + `,"key":{"type":"string","description":"Identifier column header shared by both files"},"amount":{"type":"string","description":"Decimal amount column header shared by both files"},"workbook":{"type":"string","description":"Relative output filename ending in .xlsx"},"memo":{"type":"string","description":"Relative output filename ending in .md"}}}`),
	}
}
func (t ReconcileTables) Execute(_ context.Context, raw json.RawMessage) (agent.ToolResult, error) {
	var input struct {
		Left, Right                 TableSource
		Key, Amount, Workbook, Memo string
	}
	if err := decodeArguments(raw, &input); err != nil {
		return agent.ToolResult{}, err
	}
	if input.Workbook == "" {
		input.Workbook = t.uniqueOutput(".xlsx")
	}
	if input.Memo == "" {
		input.Memo = t.uniqueOutput(".md")
	}
	if input.Workbook == "" || input.Memo == "" {
		return agent.ToolResult{}, errors.New("provide the exact output filenames for the workbook and memo")
	}
	left, err := t.read(input.Left)
	if err != nil {
		return agent.ToolResult{}, err
	}
	right, err := t.read(input.Right)
	if err != nil {
		return agent.ToolResult{}, err
	}
	if left.Source == right.Source {
		return agent.ToolResult{}, errors.New("select two distinct tables")
	}
	type item struct {
		total   *big.Rat
		refs    []string
		invalid bool
	}
	sides := []map[string]*item{{}, {}}
	totals := []*big.Rat{new(big.Rat), new(big.Rat)}
	var issues []string
	for side, table := range []Table{left, right} {
		keyCol, amountCol := -1, -1
		for i, name := range table.Rows[0] {
			if name == input.Key {
				keyCol = i
			}
			if name == input.Amount {
				amountCol = i
			}
		}
		if keyCol < 0 || amountCol < 0 {
			return agent.ToolResult{}, errors.New("required key or amount column missing")
		}
		for i, row := range table.Rows[1:] {
			locator := table.Source.Path
			if table.Source.Sheet != "" {
				locator += "#" + table.Source.Sheet
			}
			locator += fmt.Sprintf(":row:%d", i+2)
			key := row[keyCol]
			if key == "" {
				issues = append(issues, locator+" missing key")
				continue
			}
			record := sides[side][key]
			if record == nil {
				record = &item{total: new(big.Rat)}
				sides[side][key] = record
			}
			record.refs = append(record.refs, locator)
			value, ok := new(big.Rat).SetString(row[amountCol])
			if !ok || strings.ContainsAny(row[amountCol], "/eE") {
				record.invalid = true
				issues = append(issues, locator+" missing or invalid decimal amount")
				continue
			}
			record.total.Add(record.total, value)
			totals[side].Add(totals[side], value)
		}
	}
	keys := map[string]bool{}
	for _, side := range sides {
		for key := range side {
			keys[key] = true
		}
	}
	ordered := make([]string, 0, len(keys))
	for key := range keys {
		ordered = append(ordered, key)
	}
	sort.Strings(ordered)
	sheet := workbook.Sheet{Name: "Reconciliation", Columns: []workbook.Column{{Header: input.Key}, {Header: "Left"}, {Header: "Right"}, {Header: "Difference"}, {Header: "Status"}, {Header: "Source rows"}}, FreezeRows: 1, Filter: true}
	check := new(big.Rat)
	for _, key := range ordered {
		a, b := sides[0][key], sides[1][key]
		status := "matched"
		if a == nil {
			a = &item{total: new(big.Rat)}
			status = "missing left"
		}
		if b == nil {
			b = &item{total: new(big.Rat)}
			status = "missing right"
		}
		delta := new(big.Rat).Sub(a.total, b.total)
		check.Add(check, delta)
		if delta.Sign() != 0 && status == "matched" {
			status = "discrepancy"
		}
		if len(a.refs) > 1 || len(b.refs) > 1 {
			status += "; duplicate key"
		}
		if a.invalid || b.invalid {
			status += "; invalid amount"
		}
		sheet.Rows = append(sheet.Rows, []workbook.Cell{{Value: key}, {Value: a.total.RatString()}, {Value: b.total.RatString()}, {Value: delta.RatString()}, {Value: status}, {Value: strings.Join(append(a.refs, b.refs...), ", ")}})
	}
	expected := new(big.Rat).Sub(totals[0], totals[1])
	if check.Cmp(expected) != 0 {
		return agent.ToolResult{}, errors.New("independent reconciliation total check failed")
	}
	spec := workbook.Spec{Title: "Source reconciliation", Sheets: []workbook.Sheet{sheet, {Name: "Checks", Columns: []workbook.Column{{Header: "Check"}, {Header: "Value"}}, Rows: [][]workbook.Cell{{{Value: "Left total"}, {Value: totals[0].RatString()}}, {{Value: "Right total"}, {Value: totals[1].RatString()}}, {{Value: "Difference"}, {Value: expected.RatString()}}, {{Value: "Row differences equal source total difference"}, {Value: true}}}}}}
	data, _, err := workbook.RenderXLSX(spec, nil)
	if err != nil {
		return agent.ToolResult{}, err
	}
	// reopen the actual deliverable and independently read its checked total.
	file, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		return agent.ToolResult{}, err
	}
	actual, err := file.GetCellValue("Checks", "B4")
	file.Close()
	if err != nil || actual != expected.RatString() {
		return agent.ToolResult{}, errors.New("rendered workbook total does not match source calculation")
	}
	if err := artifact.WriteBinary(t.Output, t.Contract, input.Workbook, data); err != nil {
		return agent.ToolResult{}, err
	}
	memo := fmt.Sprintf("# Reconciliation\n\nLeft: %s (SHA-256 %s).\nRight: %s (SHA-256 %s).\n\nExact totals: left %s; right %s; difference %s.\nEach row difference was checked against independently accumulated source totals. Values use exact rational notation to avoid rounding.\n\nMissing and invalid amounts are excluded from totals and flagged; duplicate keys are aggregated and flagged. Source rows appear in the workbook.\n\n%s\n", left.Source.Path, left.SHA256, right.Source.Path, right.SHA256, totals[0].RatString(), totals[1].RatString(), expected.RatString(), strings.Join(issues, "\n"))
	if err := artifact.WriteText(t.Output, t.Contract, input.Memo, memo); err != nil {
		return agent.ToolResult{}, err
	}
	result, _ := json.Marshal(map[string]any{"workbook": input.Workbook, "memo": input.Memo, "checked": true, "issues": issues, "difference": expected.RatString()})
	return agent.ToolResult{Content: string(result)}, nil
}
