package workrun

import (
	"encoding/json"

	"github.com/gongahkia/bag-of-noids/internal/agent"
)

// withoutSwitchedOff leaves out the tools of features the person switched
// off. What the request itself cannot do without stays.
func withoutSwitchedOff(request Request, team bool, surface []agent.Tool) []agent.Tool {
	kept := make([]agent.Tool, 0, len(surface))
	for _, tool := range surface {
		owner, hidden := request.Features.Hides(tool.Definition().Name)
		if hidden && !(owner == "helpers" && (team || request.RequireCode)) && !(owner == "coding" && request.RequireCode) {
			continue
		}
		kept = append(kept, tool)
	}
	return kept
}

// withoutMemory leaves saved memories out of routing when memory is off.
func (r ConversationRequest) withoutMemory() ConversationRequest {
	if r.Features.On("memory") {
		return r
	}
	r.LearnFromChats = false
	var fields map[string]json.RawMessage
	if json.Unmarshal([]byte(r.Continuity), &fields) == nil && fields["current_memories"] != nil {
		delete(fields, "current_memories")
		data, _ := json.Marshal(fields)
		r.Continuity = string(data)
	}
	return r
}

// WordsReview shows the exact words a change would give the assistant.
type WordsReview struct {
	Title   string        `json:"title"`
	Effect  string        `json:"effect"`
	Changes []WordsChange `json:"changes"`
}

type WordsChange struct {
	Title  string `json:"title"`
	Before string `json:"before,omitempty"`
	After  string `json:"after"`
}
