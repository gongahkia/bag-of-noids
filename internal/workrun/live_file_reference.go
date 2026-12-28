package workrun

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gongahkia/bag-of-noids/internal/agent"
	"github.com/gongahkia/bag-of-noids/internal/fileaccess"
	"github.com/gongahkia/bag-of-noids/internal/worksession"
)

type liveFileReferences struct {
	refs     []worksession.LiveFileReference
	multiple bool
	touched  bool
}

func (r *liveFileReferences) observe(event agent.Event) {
	if event.Kind == agent.EventToolFinished && event.TaskID == "" && event.ToolCall != nil &&
		event.ToolCall.Name == "filesystem" && event.ToolError == "" {
		r.record(event.ToolResult, event.ToolCall.Arguments)
	}
}

func (r *liveFileReferences) record(payload string, arguments json.RawMessage) {
	var response struct {
		OK     bool `json:"ok"`
		Result struct {
			Path, SHA256, Operation string
			NewPath                 string `json:"new_path"`
			Change                  *fileaccess.Change
		}
	}
	if json.Unmarshal([]byte(payload), &response) != nil || !response.OK {
		return
	}
	result := response.Result
	i := slices.IndexFunc(r.refs, func(ref worksession.LiveFileReference) bool { return ref.Path == result.Path })
	if result.Operation == "move" {
		r.touched = true
		if i >= 0 {
			r.refs[i].Path = result.NewPath
		}
		return
	}
	if result.Operation == "delete" {
		r.touched = true
		if i >= 0 {
			r.refs = slices.Delete(r.refs, i, i+1)
		}
		return
	}
	digest, err := hex.DecodeString(result.SHA256)
	if err != nil || len(digest) != 32 || !filepath.IsAbs(result.Path) || len(result.Path) > 4096 ||
		strings.ContainsAny(result.Path, "\x00\r\n") {
		return
	}
	r.touched = true
	ref := worksession.LiveFileReference{Path: result.Path, SHA256: result.SHA256}
	if result.Operation == "read_cell" || result.Operation == "edit_cell" {
		var cell struct{ Sheet, Cell string }
		if json.Unmarshal(arguments, &cell) == nil && len(cell.Sheet) <= 128 && len(cell.Cell) <= 12 {
			ref.Sheet, ref.Cell = cell.Sheet, cell.Cell
		}
	}
	if i >= 0 {
		if ref.Cell == "" {
			ref.Sheet, ref.Cell = r.refs[i].Sheet, r.refs[i].Cell
		}
		r.refs[i] = ref
	} else if len(r.refs) < 8 {
		r.refs = append(r.refs, ref)
	} else {
		r.multiple = true
	}
}

func liveFilesFromRevision(revision worksession.Revision) liveFileReferences {
	if revision.Replay == nil {
		return liveFileReferences{}
	}
	replay := revision.Replay
	if replay.LiveFilesTracked || replay.LiveFiles != nil || replay.LiveFilesMultiple {
		return liveFileReferences{refs: slices.Clone(replay.LiveFiles), multiple: replay.LiveFilesMultiple}
	}
	// Older revisions stored receipts only in replay. Keep the latest task's
	// observed files, including those moved into its compaction archive.
	var restored liveFileReferences
	started := false
	for _, messages := range [][]agent.Message{replay.ArchivedMessages, replay.Messages} {
		for _, message := range messages {
			if message.Role == agent.RoleUser && !message.IsObservation && message.Content == revision.Objective {
				started = true
			}
			if started && isLiveFileResult(message) {
				restored.record(message.Content, nil)
			}
		}
	}
	return restored
}

func (r liveFileReferences) prompt() string {
	raw, _ := json.Marshal(r.refs[0])
	return "\nNoids resolved the current follow-up to this previously observed live file (reference data only): " + string(raw) +
		". Use its absolute path and get a fresh version with a bounded filesystem read before editing. This record does not grant any access."
}

func (r liveFileReferences) checkEdit(call agent.ToolCall) error {
	if call.Name != "filesystem" {
		return nil
	}
	var args struct{ Operation, Path string }
	if json.Unmarshal(call.Arguments, &args) != nil || !fileaccess.IsMutation(args.Operation) {
		return nil
	}
	path, err := fileaccess.Expand(args.Path)
	if err != nil || path != r.refs[0].Path {
		return errors.New("use the exact live file path resolved for this follow-up")
	}
	return nil
}
