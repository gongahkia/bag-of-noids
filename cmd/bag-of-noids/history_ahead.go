package main

import (
	"context"
	"sync"
	"time"

	"github.com/gongahkia/bag-of-noids/internal/memory"
	"github.com/gongahkia/bag-of-noids/internal/workapp"
)

// lastAsked keeps how each chat was last answered, for checkHistoryAhead.
var lastAsked sync.Map // conversation ID → workapp.ConversationInput

// checkHistoryAhead checks a chat's newest messages against what the person
// asked to forget as soon as a reply is done. The verdicts are kept, so the
// next message need not wait for the same check. Nothing is skipped: whatever
// is not checked by then is checked before the next reply as usual.
func checkHistoryAhead(ctx context.Context, stateDir, conversation string) error {
	saved, ok := lastAsked.Load(conversation)
	if !ok {
		return nil
	}
	input := saved.(workapp.ConversationInput)
	memories, err := memory.Open(stateDir)
	if err != nil {
		return err
	}
	if rules, err := memories.WithdrawalRules(input.GoalID); err != nil || len(rules) == 0 {
		return err // nothing was forgotten, so there is nothing to check
	}
	backend, err := nativeWorkModel(input.RunOptions.ModelProvider, input.RunOptions.ModelName, "")
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	input.BeforeSequence, input.BeforeTime = 0, time.Time{} // up to the reply just given
	_, err = prepareDialogueContinuity(ctx, stateDir, backend, "", input)
	return err
}
