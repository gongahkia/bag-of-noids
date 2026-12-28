package fileaccess

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"math"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/gongahkia/bag-of-noids/internal/attachment"
	"github.com/gongahkia/bag-of-noids/internal/document"
	"github.com/xuri/excelize/v2"
)

const maxExcerpt = 4096
const maxEditText = 8192

// BoundModelRead limits whole-file reads at the model boundary. The retained
// version still hashes the complete file and can guard a targeted edit.
func BoundModelRead(result *Result) bool {
	if result.Operation != "read" || len(result.Text) <= maxExcerpt {
		return false
	}
	result.Text, result.Truncated = excerpt(result.Text, maxExcerpt/2)
	result.StartLine = 1
	return true
}

type FileOptions struct {
	StartLine   int     `json:"start_line,omitempty"`
	EndLine     int     `json:"end_line,omitempty"`
	Find        string  `json:"find,omitempty"`
	Replacement *string `json:"replacement,omitempty"`
	Count       int     `json:"expected_count,omitempty"`
	Sheet       string  `json:"sheet,omitempty"`
	Cell        string  `json:"cell,omitempty"`
	CellType    string  `json:"cell_type,omitempty"`
	Destination string  `json:"destination,omitempty"`
}

type Match struct {
	Line int    `json:"line"`
	Text string `json:"text"`
}

type Change struct {
	Line      int    `json:"line,omitempty"`
	Count     int    `json:"count,omitempty"`
	Sheet     string `json:"sheet,omitempty"`
	Cell      string `json:"cell,omitempty"`
	Before    string `json:"before"`
	After     string `json:"after"`
	Truncated bool   `json:"truncated,omitempty"`
}

func IsRead(operation string) bool {
	switch operation {
	case "read", "list", "read_lines", "find", "read_cell", "read_document", "file_version":
		return true
	}
	return false
}

func IsReplacement(operation string) bool {
	switch operation {
	case "write", "edit", "edit_cell", "edit_document":
		return true
	}
	return false
}

func IsMutation(operation string) bool {
	return IsReplacement(operation) || operation == "mkdir" || operation == "delete" || operation == "move"
}

func (o FileOptions) validate(operation string) error {
	var allowed FileOptions
	switch operation {
	case "move":
		if o.Destination == "" || len(o.Destination) > 4096 || !validText(o.Destination) {
			return errors.New("move needs destination: the full new path, including the file name")
		}
		allowed.Destination = o.Destination
	case "read_lines", "read_document":
		if o.StartLine < 0 || o.StartLine > MaxBytes+1 || o.EndLine < 0 || o.EndLine > MaxBytes+1 || o.EndLine != 0 && o.EndLine < max(1, o.StartLine) {
			return errors.New("choose an ascending 1-based line range")
		}
		allowed.StartLine, allowed.EndLine = o.StartLine, o.EndLine
	case "find":
		if o.Find == "" || len(o.Find) > 1024 || strings.ContainsAny(o.Find, "\r\n") {
			return errors.New("find needs a nonempty single-line literal up to 1024 bytes")
		}
		allowed.Find = o.Find
	case "edit", "edit_document":
		if o.Find == "" || len(o.Find) > maxEditText || o.Count < 0 || o.Count > 1000 {
			return errors.New("edit needs exact text and an expected match count from 1 to 1000 (default 1)")
		}
		allowed.Find, allowed.Replacement, allowed.Count = o.Find, o.Replacement, o.Count
		if operation == "edit" && (o.StartLine != 0 || o.EndLine != 0) {
			if o.StartLine < 1 || o.EndLine < o.StartLine || o.EndLine > MaxBytes+1 {
				return errors.New("choose an inclusive ascending line range for the edit")
			}
			allowed.StartLine, allowed.EndLine = o.StartLine, o.EndLine
		}
	case "read_cell", "edit_cell":
		if len(o.Sheet) > 128 || len(o.Cell) > 12 {
			return errors.New("choose a bounded spreadsheet sheet and A1 cell reference")
		}
		if _, _, err := excelize.CellNameToCoordinates(o.Cell); err != nil {
			return errors.New("choose a valid A1 cell reference")
		}
		allowed.Sheet, allowed.Cell = o.Sheet, o.Cell
		if operation == "edit_cell" {
			switch o.CellType {
			case "", "text", "number", "boolean":
			default:
				return errors.New("cell_type must be text, number or boolean")
			}
			allowed.CellType, allowed.Replacement = o.CellType, o.Replacement
		}
	}
	if o != allowed {
		return errors.New("file options do not apply to this operation")
	}
	if IsReplacement(operation) && operation != "write" && o.Replacement == nil {
		return errors.New("supply replacement text, including an explicit empty string to clear it")
	}
	if o.Replacement != nil && (len(*o.Replacement) > maxEditText || !validText(*o.Replacement)) || !validText(o.Find) {
		return errors.New("search and replacement text must be bounded UTF-8 without NUL")
	}
	return nil
}

func validText(s string) bool {
	return utf8.ValidString(s) && !strings.ContainsRune(s, 0)
}

func excerpt(text string, limit int) (string, bool) {
	if len(text) <= limit {
		return text, false
	}
	for !utf8.RuneStart(text[limit]) {
		limit--
	}
	return text[:limit], true
}

func inspectFile(out *Result, data []byte, o FileOptions) error {
	if out.Operation == "file_version" {
		return nil
	}
	text := string(data)
	switch out.Operation {
	case "read_cell":
		value, _, err := spreadsheetCell(out.Path, data, o)
		if err == nil {
			out.Text, out.Truncated = excerpt(value, maxExcerpt)
		}
		return err
	case "read_document":
		if !strings.EqualFold(filepath.Ext(out.Path), ".docx") {
			return errors.New("read_document expects a DOCX file; use read_lines for text and Markdown")
		}
		var err error
		text, err = attachment.ExtractDOCXText(data, MaxBytes)
		if err != nil {
			return err
		}
	default:
		if !validText(text) {
			return errors.New("file is not UTF-8 text")
		}
	}
	switch out.Operation {
	case "read":
		out.Text = text
	case "read_lines", "read_document":
		start := max(1, o.StartLine)
		end := o.EndLine
		if end == 0 || end-start > 99 {
			end = start + 99
		}
		for i, line := range strings.SplitAfter(text, "\n") {
			if i+1 < start {
				continue
			}
			if i+1 > end {
				out.Truncated = line != "" || i < strings.Count(text, "\n")
				break
			}
			if out.StartLine == 0 {
				out.StartLine = i + 1
			}
			part, clipped := excerpt(line, maxExcerpt-len(out.Text))
			out.Text += part
			if clipped {
				out.Truncated = true
				break
			}
		}
	case "find":
		for i, line := range strings.Split(text, "\n") {
			at := strings.Index(line, o.Find)
			if at < 0 {
				continue
			}
			if len(out.Lines) == 12 {
				out.Truncated = true
				break
			}
			start := max(0, at-64)
			for start < at && !utf8.RuneStart(line[start]) {
				start++
			}
			part, clipped := excerpt(line[start:], 384)
			out.Truncated = out.Truncated || clipped || start > 0
			out.Lines = append(out.Lines, Match{Line: i + 1, Text: part})
		}
	}
	return nil
}

func replaceFile(path, operation string, data []byte, o FileOptions) ([]byte, *Change, error) {
	var next []byte
	var err error
	change := &Change{}
	if operation == "edit_cell" {
		var before string
		before, next, err = spreadsheetCell(path, data, o)
		if err == nil {
			change.Sheet, change.Cell = o.Sheet, o.Cell
			change.Before, change.After = before, *o.Replacement
		}
	} else {
		change.Count = max(1, o.Count)
		change.Before, change.After = o.Find, *o.Replacement
		if operation == "edit_document" {
			if !strings.EqualFold(filepath.Ext(path), ".docx") {
				return nil, nil, errors.New("edit_document expects DOCX; use edit for text and Markdown")
			}
			next, _, err = document.EditDOCX(data, []document.TextEdit{{Find: o.Find, Replace: *o.Replacement, Expected: change.Count}})
		} else {
			text := string(data)
			if !validText(text) {
				return nil, nil, errors.New("edit expects UTF-8 text")
			}
			start, end := 0, len(text)
			if o.StartLine > 0 {
				lines := strings.SplitAfter(text, "\n")
				if o.EndLine > len(lines) {
					return nil, nil, errors.New("edit range is outside the file")
				}
				end = 0
				for i, line := range lines[:o.EndLine] {
					if i < o.StartLine-1 {
						start += len(line)
					}
					end += len(line)
				}
			}
			selected := text[start:end]
			if found := strings.Count(selected, o.Find); found != change.Count {
				return nil, nil, fmt.Errorf("found %d exact matches, expected %d; file was not changed", found, change.Count)
			}
			change.Line = strings.Count(text[:start+strings.Index(selected, o.Find)], "\n") + 1
			size := len(text) + change.Count*(len(*o.Replacement)-len(o.Find))
			if size > MaxBytes {
				return nil, nil, errors.New("edited file exceeds 1 MiB")
			}
			next = []byte(text[:start] + strings.ReplaceAll(selected, o.Find, *o.Replacement) + text[end:])
		}
	}
	if err != nil {
		return nil, nil, err
	}
	if len(next) > MaxBytes {
		return nil, nil, errors.New("edited file exceeds 1 MiB")
	}
	var beforeClipped, afterClipped bool
	change.Before, beforeClipped = excerpt(change.Before, 1024)
	change.After, afterClipped = excerpt(change.After, 1024)
	change.Truncated = beforeClipped || afterClipped
	return next, change, nil
}

func spreadsheetCell(path string, data []byte, o FileOptions) (string, []byte, error) {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".csv":
		return csvCell(data, o)
	case ".xlsx":
		return xlsxCell(data, o)
	default:
		return "", nil, errors.New("cell operations require CSV or XLSX")
	}
}

func xlsxCell(data []byte, o FileOptions) (string, []byte, error) {
	book, err := excelize.OpenReader(bytes.NewReader(data), excelize.Options{UnzipSizeLimit: 16 << 20, UnzipXMLSizeLimit: 4 << 20})
	if err != nil {
		return "", nil, err
	}
	defer book.Close()
	if o.Sheet == "" {
		sheets := book.GetSheetList()
		if len(sheets) != 1 {
			return "", nil, errors.New("name the sheet when the workbook contains multiple sheets")
		}
		o.Sheet = sheets[0]
	}
	formula, err := book.GetCellFormula(o.Sheet, o.Cell)
	if err != nil {
		return "", nil, err
	}
	value, err := book.GetCellValue(o.Sheet, o.Cell, excelize.Options{RawCellValue: true})
	if err != nil {
		return "", nil, err
	}
	if formula != "" {
		if o.Replacement != nil {
			return "", nil, errors.New("this cell contains a formula; targeted value edits preserve formulas")
		}
		value = "=" + formula
	}
	if o.Replacement == nil {
		return value, nil, nil
	}
	switch o.CellType {
	case "number":
		number, err := strconv.ParseFloat(*o.Replacement, 64)
		if err != nil || math.IsInf(number, 0) || math.IsNaN(number) {
			return "", nil, errors.New("replacement is not a finite number")
		}
		err = book.SetCellFloat(o.Sheet, o.Cell, number, -1, 64)
		if err != nil {
			return "", nil, err
		}
	case "boolean":
		boolean, err := strconv.ParseBool(*o.Replacement)
		if err != nil {
			return "", nil, errors.New("replacement is not a boolean")
		}
		if err = book.SetCellBool(o.Sheet, o.Cell, boolean); err != nil {
			return "", nil, err
		}
	default:
		if err = book.SetCellStr(o.Sheet, o.Cell, *o.Replacement); err != nil {
			return "", nil, err
		}
	}
	out, err := book.WriteToBuffer()
	if err != nil {
		return "", nil, err
	}
	return value, out.Bytes(), nil
}

func csvCell(data []byte, o FileOptions) (string, []byte, error) {
	if o.Sheet != "" || o.CellType != "" || !validText(string(data)) {
		return "", nil, errors.New("CSV cells are UTF-8 text and do not have sheet names or cell types")
	}
	column, row, _ := excelize.CellNameToCoordinates(o.Cell)
	reader := csv.NewReader(bytes.NewReader(data))
	for i := 1; i <= row; i++ {
		fields, err := reader.Read()
		if err == io.EOF {
			return "", nil, errors.New("CSV row does not exist")
		}
		if err != nil {
			return "", nil, err
		}
		if i != row {
			continue
		}
		if column > len(fields) {
			return "", nil, errors.New("CSV column does not exist")
		}
		value := fields[column-1]
		if o.Replacement == nil {
			return value, nil, nil
		}
		line, pos := reader.FieldPos(column - 1)
		start := byteOffset(data, line, pos)
		end := int(reader.InputOffset())
		if column < len(fields) {
			nextLine, nextPos := reader.FieldPos(column)
			end = byteOffset(data, nextLine, nextPos) - 1
		} else if end > 0 && data[end-1] == '\n' {
			end--
			if end > 0 && data[end-1] == '\r' {
				end--
			}
		}
		if *o.Replacement == "" && len(fields) == 1 {
			result := append(bytes.Clone(data[:start]), '"', '"')
			return value, append(result, data[end:]...), nil
		}
		var encoded bytes.Buffer
		writer := csv.NewWriter(&encoded)
		if err := writer.Write([]string{*o.Replacement}); err != nil {
			return "", nil, err
		}
		writer.Flush()
		if err := writer.Error(); err != nil {
			return "", nil, err
		}
		result := append(bytes.Clone(data[:start]), encoded.Bytes()[:encoded.Len()-1]...)
		return value, append(result, data[end:]...), nil
	}
	return "", nil, errors.New("CSV cell does not exist")
}

func byteOffset(data []byte, line, column int) int {
	offset := 0
	for i := 1; i < line; i++ {
		offset += bytes.IndexByte(data[offset:], '\n') + 1
	}
	return offset + column - 1
}
