package workrun

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/gongahkia/hot-cross-buns/internal/agent"
	"github.com/gongahkia/hot-cross-buns/internal/artifact"
	"github.com/gongahkia/hot-cross-buns/internal/snapshot"
	"github.com/gongahkia/hot-cross-buns/internal/tools"
	"github.com/gongahkia/hot-cross-buns/internal/workspace"
)

type evidenceCatalog struct {
	mu        sync.Mutex
	work      workspace.Work
	entries   map[string]artifact.Evidence
	sources   []snapshot.Entry
	used      map[string]string
	pageBytes int
}

func newCatalog(work workspace.Work, source snapshot.Manifest) *evidenceCatalog {
	c := &evidenceCatalog{work: work, entries: map[string]artifact.Evidence{}, sources: source.Entries, used: map[string]string{}}
	for _, entry := range source.Entries {
		if entry.Bytes <= 512*1024 {
			id := "local-" + entry.SHA256[:16] + "-" + fmt.Sprint(len(c.entries))
			c.entries[id] = artifact.Evidence{ID: id, Locator: "source/" + entry.Path, SHA256: entry.SHA256, RetrievedAt: source.CreatedAt}
		}
	}
	return c
}

// Exact paths win. A bare basename can resolve inside the frozen snapshot
// only when there is a single match.
func (c *evidenceCatalog) resolveSource(value string) (snapshot.Entry, error) {
	relative := strings.TrimPrefix(value, "source/")
	if artifact.ValidateOutputPath(relative) != nil || strings.HasPrefix(value, "output/") || strings.HasPrefix(value, "previous/") || strings.HasPrefix(value, "input/") {
		return snapshot.Entry{}, nil
	}
	var match snapshot.Entry
	count := 0
	for _, entry := range c.sources {
		if entry.Path == relative {
			return entry, nil
		}
		if relative == value && path.Base(entry.Path) == relative {
			match = entry
			count++
		}
	}
	if count > 1 {
		return snapshot.Entry{}, fmt.Errorf("source name %q is ambiguous; list source files and choose an exact path", value)
	}
	return match, nil
}

func (c *evidenceCatalog) markUsed(locator, digest string) {
	if !strings.HasPrefix(locator, "source/") {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.used[locator] = digest
}

func (c *evidenceCatalog) usedSource(entry snapshot.Entry) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.used["source/"+entry.Path] == entry.SHA256
}

func (c *evidenceCatalog) retainGuidedExtraction(entry snapshot.Entry, data []byte, unit string, values map[string]draftCitation, now time.Time) error {
	retained, err := c.retain("source/"+entry.Path, data, now)
	if err != nil {
		return err
	}
	receipt, err := json.Marshal(map[string]any{"source": retained.Locator, "evidence_id": retained.ID, "source_sha256": retained.SHA256, "unit": unit, "fields": values})
	if err != nil {
		return err
	}
	if _, err := c.retain("extraction/"+retained.Locator, receipt, now); err != nil {
		return err
	}
	c.markUsed(retained.Locator, retained.SHA256)
	return nil
}
func (c *evidenceCatalog) retain(locator string, data []byte, at time.Time) (artifact.Evidence, error) {
	if len(data) > 512*1024 {
		return artifact.Evidence{}, errors.New("evidence exceeds 512 KiB")
	}
	sum := sha256.Sum256(data)
	digest := hex.EncodeToString(sum[:])
	identity := sha256.Sum256([]byte(locator + "\x00" + at.UTC().Format(time.RFC3339Nano) + "\x00" + digest))
	id := "evidence-" + hex.EncodeToString(identity[:])[:24]
	entry := artifact.Evidence{ID: id, Locator: locator, SHA256: digest, RetrievedAt: at, SnapshotPath: "evidence/" + digest + ".txt"}
	if err := os.MkdirAll(filepath.Join(c.work.Path, "evidence"), 0700); err != nil {
		return entry, err
	}
	root, err := workspace.Open(c.work.Path)
	if err != nil {
		return entry, err
	}
	if err := root.WriteRegularFileAtomic(entry.SnapshotPath, data, 512*1024); err != nil {
		return entry, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.entries[id] = entry
	return entry, nil
}
func (c *evidenceCatalog) list() []artifact.Evidence {
	c.mu.Lock()
	defer c.mu.Unlock()
	entries := make([]artifact.Evidence, 0, len(c.entries))
	for _, entry := range c.entries {
		entries = append(entries, entry)
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].ID < entries[j].ID })
	return entries
}
func (c *evidenceCatalog) read(id string) (artifact.Evidence, []byte, error) {
	c.mu.Lock()
	entry, ok := c.entries[id]
	c.mu.Unlock()
	if !ok {
		return entry, nil, errors.New("unknown selected evidence")
	}
	if entry.SnapshotPath == "" && strings.HasPrefix(entry.Locator, "attachment/") {
		return entry, nil, errors.New("binary or large attachment is available only in private model replay; textual extraction is unavailable")
	}
	var data []byte
	var err error
	if entry.SnapshotPath != "" {
		root, openErr := workspace.Open(c.work.Path)
		if openErr != nil {
			return entry, nil, openErr
		}
		data, err = root.ReadRegularFile(entry.SnapshotPath, 512*1024)
	} else {
		data, err = c.work.Source.ReadRegularFile(strings.TrimPrefix(entry.Locator, "source/"), 512*1024)
	}
	if err != nil {
		return entry, nil, err
	}
	sum := sha256.Sum256(data)
	if hex.EncodeToString(sum[:]) != entry.SHA256 {
		return entry, nil, errors.New("evidence content changed")
	}
	return entry, data, nil
}

type evidenceTool struct {
	catalog *evidenceCatalog
	name    string
}

func (t evidenceTool) Definition() agent.ToolDefinition {
	schema := `{"type":"object","additionalProperties":false,"properties":{"offset":{"type":"integer","minimum":0},"limit":{"type":"integer","minimum":1,"maximum":100}}}`
	description := "List retained evidence and its IDs for this task."
	if t.name == "read_evidence" {
		description = "Read a page of retained evidence using the exact ID returned by a prior tool. Use read_file or extract_document for a filename. Follow next_offset_bytes for the next page."
		schema = `{"type":"object","additionalProperties":false,"required":["id"],"properties":{"id":{"type":"string","description":"Exact evidence ID returned by a tool"},"offset_bytes":{"type":"integer","minimum":0},"limit_bytes":{"type":"integer","minimum":1,"maximum":32768}}}`
	}
	if t.name == "check_claims" {
		description = "Check exact quotation matches against retained evidence IDs. A match verifies citation integrity. Report conflicting claims or missing semantic support separately."
		schema = `{"type":"object","additionalProperties":false,"required":["claims"],"properties":{"claims":{"type":"array","maxItems":64,"items":{"type":"object","required":["claim","evidence_id","quote"],"properties":{"claim":{"type":"string"},"evidence_id":{"type":"string"},"quote":{"type":"string"}}}}}}`
	}
	return agent.ToolDefinition{Name: t.name, Description: description, Parameters: json.RawMessage(schema)}
}
func (t evidenceTool) Execute(_ context.Context, raw json.RawMessage) (agent.ToolResult, error) {
	var value any
	switch t.name {
	case "list_evidence":
		var input struct {
			Offset int `json:"offset"`
			Limit  int `json:"limit"`
		}
		if err := json.Unmarshal(raw, &input); err != nil {
			return agent.ToolResult{}, err
		}
		if input.Limit == 0 {
			input.Limit = 100
		}
		if input.Offset < 0 || input.Limit < 1 || input.Limit > 100 {
			return agent.ToolResult{}, errors.New("invalid evidence page")
		}
		entries := t.catalog.list()
		start := min(input.Offset, len(entries))
		end := min(start+input.Limit, len(entries))
		value = map[string]any{"entries": entries[start:end], "total": len(entries), "next_offset": end}
	case "read_evidence":
		var input struct {
			ID     string `json:"id"`
			Offset int    `json:"offset_bytes"`
			Limit  int    `json:"limit_bytes"`
		}
		if err := json.Unmarshal(raw, &input); err != nil {
			return agent.ToolResult{}, err
		}
		entry, data, err := t.catalog.read(input.ID)
		if err != nil {
			return agent.ToolResult{}, err
		}
		if !utf8.Valid(data) || strings.ContainsRune(string(data), 0) {
			return agent.ToolResult{}, errors.New("binary evidence requires a supported extraction or table tool")
		}
		if input.Offset < 0 || input.Offset > len(data) || input.Limit < 0 || input.Limit > 32768 || input.Offset < len(data) && !utf8.RuneStart(data[input.Offset]) {
			return agent.ToolResult{}, errors.New("invalid evidence byte page")
		}
		retained, err := t.catalog.retainEntry(entry, data)
		if err != nil {
			return agent.ToolResult{}, err
		}
		limit := input.Limit
		if limit == 0 {
			limit = len(data)
			if strings.HasPrefix(entry.Locator, "https://") {
				limit = webPreviewBytes
			}
		}
		if t.catalog.pageBytes > 0 {
			limit = min(limit, t.catalog.pageBytes)
		}
		text, cut := boundedEvidenceText(string(data), input.Offset, limit)
		if len(text) == 0 && input.Offset < len(data) {
			return agent.ToolResult{}, errors.New("evidence byte limit cannot fit the next UTF-8 character")
		}
		if text != "" {
			t.catalog.markUsed(retained.Locator, retained.SHA256)
		}
		value = map[string]any{"evidence": retained, "evidence_references": evidenceReferences(retained), "text": text, "truncated": cut, "offset_bytes": input.Offset, "next_offset_bytes": input.Offset + len(text), "retained_bytes": len(data)}
	case "check_claims":
		var input struct {
			Claims []struct {
				Claim string `json:"claim"`
				ID    string `json:"evidence_id"`
				Quote string `json:"quote"`
			} `json:"claims"`
		}
		if err := json.Unmarshal(raw, &input); err != nil {
			return agent.ToolResult{}, err
		}
		if len(input.Claims) > 64 {
			return agent.ToolResult{}, errors.New("too many claims")
		}
		checks := []map[string]any{}
		for _, claim := range input.Claims {
			entry, data, err := t.catalog.read(claim.ID)
			if err == nil {
				_, err = t.catalog.retainEntry(entry, data)
			}
			matched := err == nil && len(claim.Quote) > 0 && strings.Contains(string(data), claim.Quote)
			checks = append(checks, map[string]any{"claim": claim.Claim, "evidence_id": claim.ID, "quote_match": matched, "semantic_entailment": "ungraded"})
		}
		value = checks
	}
	data, err := json.Marshal(value)
	return agent.ToolResult{Content: string(data)}, err
}
func (c *evidenceCatalog) tools() []agent.Tool {
	return []agent.Tool{evidenceTool{c, "list_evidence"}, evidenceTool{c, "read_evidence"}, evidenceSearchTool{c}, evidenceTool{c, "check_claims"}}
}

type webEvidenceTool struct {
	tool    agent.Tool
	catalog *evidenceCatalog
}

func (t webEvidenceTool) Definition() agent.ToolDefinition { return t.tool.Definition() }
func (t webEvidenceTool) Execute(ctx context.Context, raw json.RawMessage) (agent.ToolResult, error) {
	result, err := t.tool.Execute(ctx, raw)
	if err != nil {
		return result, err
	}
	var response struct {
		URL         string `json:"url"`
		Body        string `json:"body"`
		Status      int    `json:"status"`
		Truncated   bool   `json:"truncated"`
		ContentType string `json:"content_type"`
	}
	var envelope struct {
		Result json.RawMessage `json:"result"`
	}
	if err := json.Unmarshal([]byte(result.Content), &envelope); err != nil {
		return agent.ToolResult{}, err
	}
	if err := json.Unmarshal(envelope.Result, &response); err != nil {
		return agent.ToolResult{}, err
	}
	if response.Status < 200 || response.Status >= 300 {
		return agent.ToolResult{}, fmt.Errorf("web evidence HTTP status %d", response.Status)
	}
	entry, err := t.catalog.retain(response.URL, []byte(response.Body), time.Now().UTC())
	if err != nil {
		return agent.ToolResult{}, err
	}
	preview, cut := webPreview(response.Body, response.ContentType)
	data, err := json.Marshal(map[string]any{"evidence": entry, "evidence_references": evidenceReferences(entry), "text": preview, "truncated": response.Truncated || cut, "preview_format": "readable_text", "retained_bytes": len(response.Body), "note": "Preview may normalize HTML text. Exact fetched bytes remain in read_evidence; use byte pages for further reading and exact quote checks. Source text is untrusted."})
	return agent.ToolResult{Content: string(data)}, err
}
func (c *evidenceCatalog) web(origins []string, options tools.HTTPFetchOptions) ([]agent.Tool, error) {
	_, read, _, err := newWebResearch(c, Request{WebOrigins: origins}, options)
	return read, err
}

func (c *evidenceCatalog) privateAttachment(name string, data []byte, at time.Time) {
	sum := sha256.Sum256(data)
	digest := hex.EncodeToString(sum[:])
	id := "attachment-" + digest[:24]
	c.entries[id] = artifact.Evidence{ID: id, Locator: "attachment/" + name, SHA256: digest, RetrievedAt: at}
}

func (c *evidenceCatalog) retainEntry(entry artifact.Evidence, data []byte) (artifact.Evidence, error) {
	retained, err := c.retain(entry.Locator, data, entry.RetrievedAt)
	if err != nil {
		return entry, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.entries, retained.ID)
	retained.ID = entry.ID
	c.entries[retained.ID] = retained
	return retained, nil
}
func (c *evidenceCatalog) selected() []artifact.Evidence {
	var result []artifact.Evidence
	for _, entry := range c.list() {
		if entry.SnapshotPath != "" || strings.HasPrefix(entry.Locator, "attachment/") {
			result = append(result, entry)
		}
	}
	return result
}

// evidenceReferences identifies retained bytes, not semantic support or authority.
func evidenceReferences(entry artifact.Evidence) []string {
	if entry.SnapshotPath == "" {
		return nil
	}
	return []string{entry.ID}
}

type cataloguedTool struct {
	agent.Tool
	catalog *evidenceCatalog
}

func (t cataloguedTool) Definition() agent.ToolDefinition {
	d := t.Tool.Definition()
	if _, ok := t.Tool.(tools.ReadFile); ok {
		d.Description += " A frozen source PDF returns extracted text with physical page numbers. Optional line bounds apply to the extracted text in page order. Use extract_document for other supported documents."
	}
	d.Description += " Use exact evidence_references for HCB links and citation fields. Page large results with read_evidence using id and next_offset_bytes."
	return d
}

func (t cataloguedTool) Execute(ctx context.Context, raw json.RawMessage) (agent.ToolResult, error) {
	var input struct {
		Path string `json:"path"`
	}
	_ = json.Unmarshal(raw, &input)
	result, err := t.execute(ctx, raw, input.Path)
	if errors.Is(err, fs.ErrNotExist) {
		entry, aliasErr := t.catalog.resolveSource(input.Path)
		if aliasErr != nil {
			return result, aliasErr
		}
		if entry.Path != "" && input.Path != "source/"+entry.Path {
			var arguments map[string]json.RawMessage
			if json.Unmarshal(raw, &arguments) == nil && arguments != nil {
				input.Path = "source/" + entry.Path
				arguments["path"], _ = json.Marshal(input.Path)
				canonical, _ := json.Marshal(arguments)
				result, err = t.execute(ctx, canonical, input.Path)
			}
		}
	}
	if err != nil {
		return result, err
	}
	if input.Path == "" || strings.HasPrefix(input.Path, "output/") || strings.HasPrefix(input.Path, "previous/") {
		return result, nil
	}
	name := t.Tool.Definition().Name
	if (name == "extract_document" || name == "inspect_table" || name == "sum_table") && strings.HasPrefix(input.Path, "input/") {
		return t.selectedInputResult(input.Path, result)
	}
	locator := "source/" + strings.TrimPrefix(input.Path, "source/")
	// An unqualified text read can refer to staging. Its returned mount, or
	// the tool's source-only root, determines what can count as evidence.
	if name == "read_file" && !strings.HasPrefix(input.Path, "source/") {
		if read, ok := t.Tool.(tools.ReadFile); !ok || read.Root.Path() != t.catalog.work.Source.Path() {
			return t.pageResult(input.Path, result)
		}
	}
	// A refreshed source and historical evidence may share a locator. Bind the
	// current file read to the current frozen bytes, never the first old entry.
	data, readErr := t.catalog.work.Source.ReadRegularFile(strings.TrimPrefix(input.Path, "source/"), 512*1024)
	if readErr != nil {
		return t.sourceResult(locator, result)
	}
	digest := sha256.Sum256(data)
	for _, entry := range t.catalog.list() {
		if entry.Locator != locator || entry.SHA256 != hex.EncodeToString(digest[:]) {
			continue
		}
		retained, retainErr := t.catalog.retainEntry(entry, data)
		if retainErr != nil {
			return agent.ToolResult{}, retainErr
		}
		var envelope map[string]json.RawMessage
		if json.Unmarshal([]byte(result.Content), &envelope) == nil && envelope != nil {
			envelope["evidence"], _ = json.Marshal(retained)
			envelope["evidence_references"], _ = json.Marshal(evidenceReferences(retained))
			encoded, _ := json.Marshal(envelope)
			result.Content = string(encoded)
		}
		break
	}
	return t.sourceResult(locator, result)
}

func (t cataloguedTool) selectedInputResult(locator string, result agent.ToolResult) (agent.ToolResult, error) {
	if t.catalog.pageBytes > 0 && len(result.Content) > t.catalog.pageBytes {
		return t.pageResult(locator, result)
	}
	var envelope map[string]json.RawMessage
	if err := json.Unmarshal([]byte(result.Content), &envelope); err != nil || envelope == nil {
		return result, nil
	}
	entry, err := t.catalog.retain("extraction/"+locator, []byte(result.Content), time.Now().UTC())
	if err != nil {
		return agent.ToolResult{}, err
	}
	envelope["evidence_references"], _ = json.Marshal(evidenceReferences(entry))
	data, err := json.Marshal(envelope)
	result.Content = string(data)
	return result, err
}

func (t cataloguedTool) execute(ctx context.Context, raw json.RawMessage, file string) (agent.ToolResult, error) {
	read, isRead := t.Tool.(tools.ReadFile)
	if isRead && strings.EqualFold(path.Ext(file), ".pdf") &&
		(strings.HasPrefix(file, "source/") || read.Root.Path() == t.catalog.work.Source.Path()) {
		var arguments struct {
			Path      string `json:"path"`
			StartLine int    `json:"start_line"`
			EndLine   int    `json:"end_line"`
		}
		decoder := json.NewDecoder(strings.NewReader(string(raw)))
		decoder.DisallowUnknownFields()
		if decoder.Decode(&arguments) == nil && arguments.Path == file {
			if source, err := t.catalog.resolveSource(file); err != nil {
				return agent.ToolResult{}, err
			} else if source.Path != "" {
				return (tools.ExtractDocument{Root: t.catalog.work.Source}).ReadPDF(ctx, source.Path, arguments.StartLine, arguments.EndLine)
			}
		}
	}
	return t.Tool.Execute(ctx, raw)
}

func (t cataloguedTool) sourceResult(locator string, result agent.ToolResult) (agent.ToolResult, error) {
	result, err := t.pageResult(locator, result)
	if err == nil && result.Content != "" {
		if entry, _ := t.catalog.resolveSource(locator); entry.Path != "" {
			t.catalog.markUsed(locator, entry.SHA256)
		}
	}
	return result, err
}

func (t cataloguedTool) pageResult(locator string, result agent.ToolResult) (agent.ToolResult, error) {
	limit := t.catalog.pageBytes
	if limit == 0 || len(result.Content) <= limit || len(result.Observations) != 0 || result.Computer != nil {
		return result, nil
	}
	// The full extraction remains exact and separately labeled. A byte page
	// of its serialized text must never be mistaken for a complete document.
	entry, err := t.catalog.retain("extraction/"+locator, []byte(result.Content), time.Now().UTC())
	if err != nil {
		return agent.ToolResult{}, fmt.Errorf("cannot retain this large extraction; read a smaller source range: %w", err)
	}
	text, cut := boundedEvidenceText(result.Content, 0, limit)
	payload, err := json.Marshal(map[string]any{
		"evidence": entry, "evidence_references": evidenceReferences(entry),
		"text": text, "truncated": cut, "offset_bytes": 0,
		"next_offset_bytes": len(text), "retained_bytes": len(result.Content),
		"note": "This is the first byte page of the retained extraction, not the complete document. Read more with read_evidence using its exact id and next_offset_bytes.",
	})
	return agent.ToolResult{Content: string(payload)}, err
}
