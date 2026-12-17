package main

import (
	"context"

	"github.com/gongahkia/hot-cross-buns/internal/workrun"
)

// lookingAfterHowTo says how each kind of responsibility is paused or
// stopped, so one answer can offer a way out of every item.
var lookingAfterHowTo = map[string]string{
	"schedules": `Pause, resume or cancel one with hot_cross_buns_app_update {"setting":"schedule"} using its exact id and expected_digest; the person confirms in review.`,
	"followups": `Pause or resume one with hot_cross_buns_app_update {"setting":"followup"} using its exact id and expected_digest.`,
	"attention": `Pending reviews are answered where they appear; a due or blocked item can be put off with hot_cross_buns_app_update {"setting":"snooze_update"}.`,
}

// inspectLookingAfter answers "what are you looking after for me?" in one
// read: every schedule, this chat's watches and follow-up checks, and what
// is waiting on the person or running late, gathered from the existing
// inspections. It changes nothing.
func (c hotCrossBunsAppController) inspectLookingAfter(ctx context.Context, query workrun.AppQuery) (any, error) {
	schedules, err := c.inspectSchedules(workrun.AppQuery{Topic: "schedules", ConversationID: query.ConversationID, Page: 1})
	if err != nil {
		return nil, err
	}
	followups, err := c.inspectFollowups(workrun.AppQuery{Topic: "followups", ConversationID: query.ConversationID})
	if err != nil {
		return nil, err
	}
	attention, err := c.inspectAttention(ctx, "")
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"schedules": schedules, "followups": followups, "attention": attention,
		"how_to_stop": lookingAfterHowTo,
		"note":        "List every item in one answer, in plain words: what it is, when it next runs or what it waits for, and how to pause or stop it. Offer changes; make them only when asked. Running Work tasks appear in the chat's task list.",
	}, nil
}
