package main

import (
	"errors"
	"os"

	"github.com/gongahkia/bag-of-noids/internal/inbox"
	"github.com/gongahkia/bag-of-noids/internal/jobs"
)

func recordAndProjectJobUpdate(stateDir string, store jobs.Store, definition jobs.Definition, attempt jobs.Attempt) (inbox.Entry, error) {
	pending, queueErr := store.QueueUpdate(attempt)
	if err := store.Record(attempt); err != nil {
		return inbox.Entry{}, errors.Join(queueErr, err)
	}
	entry, err := recordJobInbox(stateDir, definition, attempt)
	if err == nil && queueErr == nil {
		err = store.AckUpdate(pending)
	}
	return entry, errors.Join(queueErr, err)
}

// Replay only publication already authorized by a finished attempt. The
// normal inbox identity also deduplicates a crash after adding the entry.
func projectPendingJobUpdates(stateDir string, store jobs.Store) error {
	pending, err := store.PendingUpdates(64)
	if err != nil {
		return err
	}
	var problems error
	for _, p := range pending {
		definition, attempt, err := store.UpdateResult(p)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err == nil {
			current, currentErr := store.Load(p.Job)
			switch {
			case errors.Is(currentErr, os.ErrNotExist):
				// The user removed the schedule while this update was pending.
			case currentErr != nil:
				err = currentErr
			case current.OriginConversationID == definition.OriginConversationID && current.GoalID == definition.GoalID:
				_, err = recordJobInbox(stateDir, definition, attempt)
			}
		}
		if err == nil {
			err = store.AckUpdate(p)
		}
		problems = errors.Join(problems, err)
	}
	return problems
}
