package workrun

import (
	"github.com/gongahkia/bag-of-noids/internal/noids"
	"github.com/gongahkia/bag-of-noids/internal/orchestrator"
	"github.com/gongahkia/bag-of-noids/internal/worksession"
)

// taskNoid is the noid doing this work: the one the message was given to, or
// the one that owns the task's conversation. Its words are read afresh, so
// they are recalled context to a task that resumes, not part of its scope.
func taskNoid(request Request) *noids.Noid {
	store, err := noids.Open(request.StateDir)
	if err != nil || request.StateDir == "" {
		return nil
	}
	id := request.NoidID
	if id == "" && request.ConversationID != "" {
		if sessions, err := worksession.Open(request.StateDir); err == nil {
			id = sessions.TaskNoid(request.ConversationID)
		}
	}
	return store.Find(id)
}

func noidPrompt(request Request) string {
	if noid := taskNoid(request); noid != nil {
		return noid.Prompt()
	}
	return ""
}

// noidHelpers lets a task bring in the person's other noids as helpers. Each
// works like the evidence researcher: it reads what the task was given and
// reports back, with the same limits and no way to change or send anything.
func noidHelpers(request Request, taken []orchestrator.AgentDefinition) []orchestrator.AgentDefinition {
	store, err := noids.Open(request.StateDir)
	if err != nil {
		return nil
	}
	used := map[string]bool{}
	for _, definition := range taken {
		used[definition.Name] = true
	}
	if own := taskNoid(request); own != nil {
		used[own.ID] = true
	}
	base := "source_researcher"
	if len(request.researchTools) > 0 {
		base = "connected_researcher"
	}
	list, _ := store.List()
	var result []orchestrator.AgentDefinition
	for _, noid := range list {
		if used[noid.ID] || len(taken)+len(result) >= orchestrator.MaxAgentProfiles {
			continue
		}
		instructions := noid.Instructions
		if instructions == "" {
			instructions = noid.Purpose
		}
		definition := orchestrator.AgentDefinition{Version: 1, Name: noid.ID, Base: base, Description: noid.Name + ", one of the user's noids: " + noid.Purpose, Instructions: instructions}.Normalize()
		if definition.Validate() == nil {
			result = append(result, definition)
		}
	}
	return result
}
