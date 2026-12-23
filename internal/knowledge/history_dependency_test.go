package knowledge

import (
	"encoding/json"
	"github.com/gongahkia/bag-of-noids/internal/memory"
	"github.com/gongahkia/bag-of-noids/internal/worksession"
	"testing"
	"time"
)

func TestHistoricalDependenciesInvalidateOnNewRepliesAndWithdrawal(t *testing.T) {
	for _, change := range []string{"reply", "forget"} {
		t.Run(change, func(t *testing.T) {
			state := t.TempDir()
			sessions, _ := worksession.Open(state)
			chat, e := sessions.CreateChat(t.TempDir(), time.Now())
			if e != nil {
				t.Fatal(e)
			}
			turn, e := sessions.AdmitDialogue(chat.ID, "history-fixture-message", "I prefer concise reports.", json.RawMessage(`{}`), time.Now())
			if e != nil {
				t.Fatal(e)
			}
			turn.State = "routing"
			turn, e = sessions.UpdateDialogue(turn, turn.Revision)
			if e != nil {
				t.Fatal(e)
			}
			turn.State = "answered"
			turn.Response = "I will keep reports concise."
			turn, e = sessions.UpdateDialogue(turn, turn.Revision)
			if e != nil {
				t.Fatal(e)
			}
			notes, _ := Open(state)
			dep, fragments, e := notes.CaptureHistory(chat.ID, "")
			if e != nil || len(fragments) != 1 {
				t.Fatal(dep, fragments, e)
			}
			mem, _ := memory.Open(state)
			record, e := mem.RememberChat(memory.ChatInput{Subject: "preference.report_length", Kind: "preference", Quote: "I prefer concise reports.", ConversationID: chat.ID, RunID: "run-fixture"})
			if e != nil {
				t.Fatal(e)
			}
			d, e := notes.AddDerivedNote("Historical fixture synthesis", "Use concise reports.", "", []Dependency{dep})
			if e != nil {
				t.Fatal(e)
			}
			if change == "reply" {
				if _, e = sessions.AdmitDialogue(chat.ID, "history-new-fixture-message", "A new context update.", json.RawMessage(`{}`), time.Now()); e != nil {
					t.Fatal(e)
				}
			} else {
				if e = mem.Forget(record.ID); e != nil {
					t.Fatal(e)
				}
			}
			d, e = notes.LoadNote(d.ID)
			if e != nil || d.SourceIssue == "" {
				t.Fatal("stale private history remained recallable", d, e)
			}
		})
	}
}
