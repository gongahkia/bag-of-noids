package main

import (
	"context"
	"strings"
	"time"

	"github.com/gongahkia/bag-of-noids/internal/config"
	"github.com/gongahkia/bag-of-noids/internal/workapp"
	"github.com/gongahkia/bag-of-noids/internal/workrun"
)

func requestedReminder(text string, options workapp.RunOptions, reference time.Time) (workrun.OneTimeReminder, error, bool) {
	start := strings.ToLower(strings.TrimSpace(text))
	if !(strings.HasPrefix(start, "remind me ") || strings.HasPrefix(start, "please remind me ")) ||
		options.ResumeCheckpoint || options.PlanFirst || options.ReplyToTaskID != "" || options.ReplyToUpdateID != "" ||
		options.BrowserSession != "" || options.DesktopSession != "" ||
		len(options.Uploads)+len(options.Attachments)+len(options.Artifacts) != 0 ||
		options.Mode != "" && options.Mode != "auto" && options.Mode != "inspect" {
		return workrun.OneTimeReminder{}, nil, false
	}
	settings, err := loadSettings()
	if err != nil {
		return workrun.OneTimeReminder{}, err, true
	}
	if reference.IsZero() {
		reference = time.Now()
	}
	return workrun.ParseOneTimeReminder(text, reference, settings.JobDefaults.Timezone)
}

func runRequestedReminder(ctx context.Context, stateDir, source, conversation string, options workapp.RunOptions, reminder workrun.OneTimeReminder) workapp.RunResult {
	result := workapp.RunResult{ApplicationOnly: true, ConversationID: conversation}
	if options.OnOperation == nil {
		result.Error = "Open the foreground app to review this reminder."
		return result
	}
	settings, err := config.DefaultStore()
	if err != nil {
		result.Error = err.Error()
		return result
	}
	request := workrun.Request{
		StateDir: stateDir, SourcePath: source, ConversationID: conversation, OriginConversationID: options.DialogueParent,
		RunID: options.RuntimeRequestID, ForegroundApp: true,
		OnAppChange: func(change workrun.AppChange) {
			result.AppChanges = append(result.AppChanges, change)
		},
	}
	controller := appController{stateDir: stateDir, settings: settings, request: &request}
	operation := workrun.StartReminder(ctx, request, controller, reminder)
	options.OnOperation(operation)
	completion := <-operation.Done
	if completion.Err != nil {
		result.Error = completion.Err.Error()
		return result
	}
	result.FinalText = completion.Outcome.Result.FinalText
	return result
}
