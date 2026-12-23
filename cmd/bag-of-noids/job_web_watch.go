package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"time"

	"github.com/gongahkia/bag-of-noids/internal/jobs"
	"github.com/gongahkia/bag-of-noids/internal/tools"
)

func prepareScheduledPage(ctx context.Context, store jobs.Store, definition *jobs.Definition, attempt *jobs.Attempt, options tools.HTTPFetchOptions) error {
	page, err := tools.CapturePublicPage(ctx, definition.WatchURL, options)
	if err != nil {
		return err
	}
	digest := sha256.Sum256([]byte(page.ContentType + "\x00" + page.Body))
	attempt.InputSHA256 = hex.EncodeToString(digest[:])
	history, err := store.History(definition.ID, 0)
	if err != nil {
		return err
	}
	policy := jobNotificationPolicyHash(*definition)
	if unchangedJobInput(history, *attempt, policy) {
		attempt.Status = "unchanged"
		attempt.NotificationPolicySHA256 = policy
		attempt.FinishedAt = time.Now().UTC()
		attempt.Summary = "Page unchanged since the last completed check."
		return nil
	}
	definition.RuntimeWatchPage = &page
	return nil
}
