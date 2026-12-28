package workrun

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"
	"strings"

	"github.com/gongahkia/bag-of-noids/internal/agent"
	"github.com/gongahkia/bag-of-noids/internal/fileaccess"
)

const minFilesystemHistorySaving = 256

type filesystemHistoryCall struct {
	message int
	index   int
}

type filesystemHistoryResult struct {
	OK     bool `json:"ok"`
	Result struct {
		fileaccess.Result
		SourceCall string                `json:"newer_file_version_call,omitempty"`
		Note       string                `json:"text_omitted,omitempty"`
		Change     *filesystemLineChange `json:"verified_change,omitempty"`
	} `json:"result"`
}

type filesystemLineChange struct {
	StartLine int    `json:"start_line"`
	Before    string `json:"before"`
	After     string `json:"after"`
}

type filesystemHistoryRead struct {
	callID string
	sha256 string
	text   string
	// A successful write associated with this version.
	writePath string
	expected  string
}

// projectFilesystemHistory operates on a prompt copy. A current snapshot, an
// write awaiting readback, and every failure or permission receipt stay intact.
func projectFilesystemHistory(messages []agent.Message) ([]agent.Message, int) {
	var calls map[string]filesystemHistoryCall
	// Associate results with their originating call even when a provider
	// reuses call IDs between turns or a batch returns several results.
	resultCalls := map[int]filesystemHistoryCall{}
	for i, message := range messages {
		for j, call := range message.ToolCalls {
			if call.Name == "filesystem" {
				if calls == nil {
					calls = map[string]filesystemHistoryCall{}
				}
				calls[call.ID] = filesystemHistoryCall{i, j}
			}
		}
		if message.Role == agent.RoleTool && message.ToolName == "filesystem" {
			if location, ok := calls[message.ToolCallID]; ok {
				resultCalls[i] = location
				delete(calls, message.ToolCallID)
			}
		}
	}
	if len(resultCalls) == 0 {
		return nil, 0
	}
	reads := map[string]filesystemHistoryRead{}
	var projected []agent.Message
	entries := 0
	for i, message := range slices.Backward(messages) {
		location, ok := resultCalls[i]
		if !ok {
			continue
		}
		var response filesystemHistoryResult
		if json.Unmarshal([]byte(message.Content), &response) != nil || !response.OK || response.Result.Path == "" {
			continue
		}
		file := &response.Result
		newer := reads[file.Path]
		owner := messages[location.message]
		call := owner.ToolCalls[location.index]
		switch file.Operation {
		case "read":
			if file.SHA256 == "" || file.Truncated {
				delete(reads, file.Path)
				continue
			}
			text := file.Text
			if newer.sha256 == file.SHA256 {
				file.Note = "The referenced call has the same file version and contains its full text."
			} else if newer.expected == file.SHA256 || readMatchesWritePath(newer, file.Path, call.Arguments) {
				file.Change = smallFilesystemChange(file.Text, newer.text)
				if file.Change != nil {
					file.Note = "This is the version before the committed write. The referenced call contains the newer full text."
				}
			}
			if file.Note != "" {
				file.Text, file.SourceCall = "", newer.callID
				if content, err := json.Marshal(response); err == nil && len(content)+minFilesystemHistorySaving < len(message.Content) {
					if projected == nil {
						projected = slices.Clone(messages)
					}
					projected[i].Content = string(content)
					entries++
					if file.Change != nil {
						delete(reads, file.Path)
					}
					continue
				}
			}
			reads[file.Path] = filesystemHistoryRead{callID: message.ToolCallID, sha256: file.SHA256, text: text}
			if len(text) > 16<<10 {
				file.Text, file.Note, file.SourceCall, file.Change = text, "", "", nil
				if fileaccess.BoundModelRead(&file.Result) {
					file.Note = "This is an opening excerpt of an earlier full read. Use find or read_lines for exact current evidence."
					if content, err := json.Marshal(response); err == nil {
						if projected == nil {
							projected = slices.Clone(messages)
						}
						projected[i].Content = string(content)
						entries++
					}
				}
			}
		case "write":
			if file.SHA256 == "" {
				delete(reads, file.Path)
				continue
			}
			var args map[string]json.RawMessage
			var expected, writePath string
			if json.Unmarshal(call.Arguments, &args) != nil || json.Unmarshal(args["expected_sha256"], &expected) != nil || json.Unmarshal(args["path"], &writePath) != nil {
				delete(reads, file.Path)
				continue
			}
			readBack := newer.sha256 == file.SHA256 && newer.writePath == ""
			if !readBack {
				var text string
				if json.Unmarshal(args["content"], &text) != nil {
					delete(reads, file.Path)
					continue
				}
				digest := sha256.Sum256([]byte(text))
				if hex.EncodeToString(digest[:]) != file.SHA256 {
					delete(reads, file.Path)
					continue
				}
				newer = filesystemHistoryRead{callID: message.ToolCallID, sha256: file.SHA256, text: text}
			}
			newer.expected, newer.writePath = expected, writePath
			reads[file.Path] = newer
			// Some providers require opaque state tied to the exact call.
			if !readBack || len(owner.ProviderData) != 0 || len(args["content"]) < 512 {
				continue
			}
			args["content"], _ = json.Marshal("[Noids retained the original write payload. The matching readback contains its full text.]")
			if shortened, err := json.Marshal(args); err == nil && len(shortened)+minFilesystemHistorySaving < len(call.Arguments) {
				if projected == nil {
					projected = slices.Clone(messages)
				}
				projected[location.message].ToolCalls = slices.Clone(projected[location.message].ToolCalls)
				projected[location.message].ToolCalls[location.index].Arguments = shortened
				entries++
			}
		case "delete", "mkdir", "move":
			delete(reads, file.Path)
		}
	}
	return projected, entries
}

func readMatchesWritePath(newer filesystemHistoryRead, canonical string, arguments json.RawMessage) bool {
	if newer.expected != "last_read" {
		return false
	}
	var read struct{ Path string }
	return json.Unmarshal(arguments, &read) == nil && (newer.writePath == canonical || newer.writePath == read.Path)
}

// Store one small exact changed span. Keep both full reads for broad changes.
func smallFilesystemChange(before, after string) *filesystemLineChange {
	oldLines, newLines := strings.SplitAfter(before, "\n"), strings.SplitAfter(after, "\n")
	start, endOld, endNew := 0, len(oldLines), len(newLines)
	for start < endOld && start < endNew && oldLines[start] == newLines[start] {
		start++
	}
	for endOld > start && endNew > start && oldLines[endOld-1] == newLines[endNew-1] {
		endOld--
		endNew--
	}
	removed, added := strings.Join(oldLines[start:endOld], ""), strings.Join(newLines[start:endNew], "")
	if len(removed)+len(added) > 1024 {
		return nil
	}
	return &filesystemLineChange{StartLine: start + 1, Before: removed, After: added}
}
