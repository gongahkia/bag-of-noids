package workrun

import (
	"github.com/gongahkia/hot-cross-buns/internal/tools"
	"github.com/gongahkia/hot-cross-buns/internal/worksession"
)

// recordedSteps returns the tool calls of the most recent earlier turn in
// this chat that used tools, looking back at most three turns: "remember how
// you did that" follows the task it refers to.
func recordedSteps(sessions worksession.Store, conversationID string, parent worksession.Revision) []tools.RecordedStep {
	revision := parent
	for look := 0; look < 3 && revision.ID != ""; look++ {
		var steps []tools.RecordedStep
		if revision.Activity != nil {
			for _, entry := range revision.Activity.Entries {
				if entry.Kind == "tool" && entry.Tool != "" {
					steps = append(steps, tools.RecordedStep{Tool: entry.Tool, Failed: entry.State == "failed"})
				}
			}
		}
		if len(steps) > 0 {
			return steps
		}
		if revision.ParentRevisionID == "" {
			break
		}
		earlier, err := sessions.LoadRevision(conversationID, revision.ParentRevisionID)
		if err != nil {
			break
		}
		revision = earlier
	}
	return nil
}
