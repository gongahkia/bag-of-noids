package main

import (
	"strings"
	"testing"
	"time"

	"github.com/gongahkia/bag-of-noids/internal/action"
	"github.com/gongahkia/bag-of-noids/internal/artifact"
	"github.com/gongahkia/bag-of-noids/internal/inbox"
	"github.com/gongahkia/bag-of-noids/internal/jobs"
	"github.com/gongahkia/bag-of-noids/internal/workrun"
	"github.com/gongahkia/bag-of-noids/internal/worksession"
)

func TestScheduledUpdateRecoversDeliveryAndBindsExactExecutionRevision(t *testing.T) {
	state, source := t.TempDir(), t.TempDir()
	store, err := jobs.Open(state)
	if err != nil {
		t.Fatal(err)
	}
	sessions, _ := worksession.Open(state)
	now := time.Now().UTC()
	execution, err := sessions.Create("Scheduled rehearsal", source, "snap-rehearsal", now)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range []struct{ ID, Text string }{{"rev-first", "Room A is ready."}, {"rev-latest", "Room B is private to the later run."}} {
		if _, err := sessions.AddRevision(execution.ID, worksession.Revision{ID: item.ID, SnapshotID: "snap-rehearsal", Objective: "Check venue", Status: "completed", FinalText: item.Text, BundlePath: source, CreatedAt: now}); err != nil {
			t.Fatal(err)
		}
	}
	def, err := store.Save(jobs.Definition{Name: "Rehearsal update", Enabled: true, RunAt: now.Truncate(time.Minute).Add(-time.Minute), Timezone: "UTC",
		SourcePath: source, Objective: "Check the rehearsal venue", OriginConversationID: "origin", Mode: action.Inspect, Contract: artifact.InspectionContract()})
	if err != nil {
		t.Fatal(err)
	}
	attempt, err := store.Begin(def, def.RunAt)
	if err != nil {
		t.Fatal(err)
	}
	attempt.FinishedAt, attempt.Status, attempt.Summary = time.Now().UTC(), "completed", "New venue result"
	attempt.Conversation, attempt.Revision = execution.ID, "rev-first"
	pending, err := store.QueueUpdate(attempt)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Record(attempt); err != nil {
		t.Fatal(err)
	}
	// Emulate restarting after the attempt was sealed but before publication.
	reopened, _ := jobs.Open(state)
	if err := projectPendingJobUpdates(state, reopened); err != nil {
		t.Fatal(err)
	}
	if err := projectPendingJobUpdates(state, reopened); err != nil {
		t.Fatal(err)
	}
	box, _ := inbox.Open(state)
	updates, err := box.ForConversation("origin", 5)
	if err != nil || len(updates) != 1 || updates[0].ID != inbox.JobUpdateID(def.ID, pending.Attempt) {
		t.Fatalf("scheduled update = %+v, %v", updates, err)
	}
	request := workrun.Request{ForegroundApp: true, ConversationID: "origin", ReplyToUpdateID: updates[0].ID}
	if err := applyUpdateContext(state, &request); err != nil ||
		!strings.Contains(request.UpdateContext, "Room A is ready.") || strings.Contains(request.UpdateContext, "Room B") {
		t.Fatalf("selected update referenced the wrong execution: %s, %v", request.UpdateContext, err)
	}
}
