package main

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/gongahkia/hot-cross-buns/internal/config"
	"github.com/gongahkia/hot-cross-buns/internal/memory"
	"github.com/gongahkia/hot-cross-buns/internal/memorysynthesis"
	"github.com/gongahkia/hot-cross-buns/internal/personalization"
	"github.com/gongahkia/hot-cross-buns/internal/retrieval"
	"github.com/gongahkia/hot-cross-buns/internal/workapp"
)

func workRecallStatus(ctx context.Context, stateDir string) (workapp.RecallStatus, error) {
	settings, err := loadSettings()
	if err != nil {
		return workapp.RecallStatus{}, err
	}
	// Basic word matching is the default. A saved "ollama" provider (the
	// retired local embedding model) reads as basic matching.
	provider := settings.Embeddings.RecallProvider()
	status := workapp.RecallStatus{Provider: provider, State: "Basic recall available", Storage: "Saved memories, notes, transcripts, and Work records stay in the private local Hot Cross Buns state directory on this computer. Forgetting removes an item from future recall; prior transcripts and retained Work evidence may still contain it."}
	if summary, summaryErr := personalization.Read(stateDir); summaryErr == nil {
		status.PersonalSummary = summary.Lines()
	} else {
		status.PersonalSummary = []string{"Personal summary unavailable: " + summaryErr.Error()}
	}
	memories, err := memory.Open(stateDir)
	if err != nil {
		return status, err
	}
	_, readErr := memories.List("", true)
	if warning := memory.ReadWarning(readErr); warning != "" {
		status.Storage += " " + warning
	} else if readErr != nil {
		return status, readErr
	}
	status.HistoryEmbeddings = provider != "basic" && settings.Embeddings.ChatHistoryUploadApproved
	status.MemorySynthesisMode = settings.Desktop.SynthesisMode()
	status.MemorySynthesisDetail = "Starts at 40 eligible saved items or 32 KiB of saved text; at most one pass per day. Up to four source batches, eight model requests and 200,000 estimated tokens share Usage & limits. Originals stay intact."
	if synthesis, err := memorysynthesis.Open(stateDir); err == nil {
		if report, err := synthesis.Status(); err == nil {
			status.MemorySynthesisDetail += fmt.Sprintf(" Last status: %s; %d eligible items; %d notes and %d suggestions in the last pass.", report.Status, report.EligibleItems, len(report.Notes), len(report.Suggestions))
			if !report.LastSuccess.IsZero() {
				status.MemorySynthesisDetail += " Last completed: " + report.LastSuccess.Format(time.RFC3339) + "."
			}
			if report.Error != "" {
				status.MemorySynthesisDetail += " " + report.Error
			}
		}
	}
	status.MemoryUpkeepDetail = memoryUpkeepDetail(stateDir)
	status.LearnFromChats = settings.Desktop.LearnsFromChats()
	status.ReferToChats = settings.Desktop.RefersToChats()
	status.Retrieval = "Basic word matching works without a download."
	status.Chat = "Selected saved context and task sources are supplied to the chat model chosen in /model."
	if settings.SelectsRetiredLocalModel() {
		status.Chat += " " + config.RetiredLocalModelNotice
	} else if settings.Defaults.Provider == "" {
		status.Chat += " No chat model is selected yet. Cloud models process supplied context remotely even if storage and retrieval are local."
	} else {
		status.Chat += fmt.Sprintf(" Selected: %s / %s. Cloud providers process supplied context remotely even if storage and retrieval are local; custom endpoints follow their configured destination.", settings.Defaults.Provider, settings.Defaults.Model)
	}
	if basicRecallOnly() {
		status.HistoryEmbeddings = false
		status.Retrieval = "Basic word matching is active. Enhanced recall is off for this process."
		status.Detail = "Saved recall preferences are unchanged."
		return status, nil
	}
	if provider == "basic" {
		status.Ready, status.State, status.Detail = true, "Basic recall active", "Basic word matching needs no download and uploads nothing. Cloud retrieval (OpenAI or Gemini) is an optional opt-in."
		return status, nil
	}
	status.Retrieval += " Enhanced recall uses " + provider + "; unavailable embeddings fall back to basic matching."
	if settings.Embeddings.ChatHistoryUploadApproved {
		status.Retrieval += " Chat-history embedding upload is separately enabled."
	} else {
		status.Retrieval += " Chat history uses lexical recall until its separate cloud upload is enabled."
	}
	status.Retrieval += " Your cloud retrieval opt-in uploads eligible saved text and search queries to " + provider + " for embedding."
	if _, err := configuredEmbedder(stateDir); err != nil {
		status.Detail = "Cloud retrieval unavailable; check the upload setting and API key. Use /model → Cloud to configure that provider's key without selecting it as the chat model. Basic matching remains available."
	} else {
		status.State, status.Detail, status.Ready = "Enhanced recall configured", "API key configured; network access and embedding responses are checked on each Work run.", true
	}
	return status, nil
}

func configureWorkRecall(provider string, allowUpload bool) error {
	if provider == "ollama" {
		// The retired local embedding model reads as basic matching.
		provider = "basic"
	}
	if provider != "basic" && provider != "openai" && provider != "gemini" {
		return errors.New("unsupported recall provider")
	}
	if provider != "basic" && !allowUpload {
		return errors.New("review and accept the cloud text upload before enabling it")
	}
	store, err := config.DefaultStore()
	if err != nil {
		return err
	}
	return store.Update(func(settings *config.Settings) error {
		settings.Embeddings = config.EmbeddingSettings{CloudUploadApproved: provider != "basic" && allowUpload}
		if provider != "basic" {
			settings.Embeddings.Provider = provider
		}
		return nil
	})
}

// Chat history is a separate data class from saved memories and notes. Selecting
// a cloud chat model or saved-knowledge embedder does not consent to this upload.
func configuredHistoryEmbedder(stateDir string, settings config.Settings) (retrieval.Embedder, error) {
	if !settings.Embeddings.BasicMatching() && !settings.Embeddings.ChatHistoryUploadApproved {
		return nil, errors.New("cloud chat-history embedding upload is not approved")
	}
	return configuredEmbedderWithSettings(stateDir, settings)
}

func configureHistoryEmbeddings(provider string, enabled bool) error {
	store, err := config.DefaultStore()
	if err != nil {
		return err
	}
	return store.Update(func(s *config.Settings) error {
		if enabled && provider != s.Embeddings.Provider {
			return errors.New("retrieval provider changed; reopen the history upload review")
		}
		if enabled && (s.Embeddings.BasicMatching() || !s.Embeddings.CloudUploadApproved) {
			return errors.New("choose and review a cloud retrieval provider first")
		}
		s.Embeddings.ChatHistoryUploadApproved = enabled
		return nil
	})
}
