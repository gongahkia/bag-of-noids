package main

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/gongahkia/hot-cross-buns/internal/config"
	"github.com/gongahkia/hot-cross-buns/internal/localmodel"
	"github.com/gongahkia/hot-cross-buns/internal/localruntime"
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
	provider := settings.Embeddings.Provider
	if provider == "" || settings.LocalOnly() {
		provider = "ollama"
	}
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
	status.HistoryEmbeddings = !settings.LocalOnly() && settings.Embeddings.ChatHistoryUploadApproved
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
	status.Retrieval = "Basic word matching works without a download. Enhanced recall uses " + provider + "; unavailable embeddings fall back to basic matching."
	status.Chat = "Selected saved context and task sources are supplied to the chat model chosen in /model."
	if settings.Defaults.Provider == localmodel.ProviderID {
		status.Chat += " Your selected Work chat model runs through local Ollama. Connected tools may still contact their configured services."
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
	if provider != "ollama" {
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
	status.Retrieval += " Ollama retrieval runs on this computer. It does not change the selected chat model."
	client, _, err := recallClient(stateDir)
	if err != nil {
		return status, err
	}
	models, err := client.Models(ctx)
	if err != nil {
		status.Detail = "Ollama is unavailable. Choose Local model in Models to install or start it, then return here. Basic recall continues."
		return status, nil
	}
	for _, model := range models {
		if model.Name == retrieval.LocalModel {
			status.Ready, status.State, status.Detail = true, "Enhanced local recall installed", "Embedding responses are checked on each run; failures use basic word matching."
			return status, nil
		}
	}
	status.Detail = "Enhanced local recall needs a separate 622 MB model. Review the download here or in Models under On this computer."
	return status, nil
}

func configureWorkRecall(provider string, allowUpload bool) error {
	if provider != "ollama" && provider != "openai" && provider != "gemini" {
		return errors.New("unsupported recall provider")
	}
	if provider != "ollama" && !allowUpload {
		return errors.New("review and accept the cloud text upload before enabling it")
	}
	store, err := config.DefaultStore()
	if err != nil {
		return err
	}
	return store.Update(func(settings *config.Settings) error {
		if provider != "ollama" && settings.LocalOnly() {
			return errLocalInference
		}
		settings.Embeddings = config.EmbeddingSettings{Provider: provider, CloudUploadApproved: provider != "ollama" && allowUpload}
		return nil
	})
}

func recallClient(stateDir string) (localmodel.Client, bool, error) {
	binding, err := localmodel.ReadRuntimeBinding(stateDir)
	if err != nil {
		return localmodel.Client{}, false, err
	}
	if binding != nil && binding.ChildPID != 0 {
		client, err := localmodel.NewClient(binding.Endpoint)
		return client, true, err
	}
	client, err := localmodel.NewClient("")
	return client, false, err
}

func installWorkRecall(ctx context.Context, stateDir string, progress func(string)) error {
	client, managed, err := recallClient(stateDir)
	if err != nil {
		return err
	}
	if managed {
		return installOwnedRecall(ctx, stateDir, progress)
	}
	model := localmodel.RecallModel()
	eligibility := localmodel.Assess(model, localmodel.DetectHost())
	if !eligibility.Allowed {
		return fmt.Errorf("local recall model unavailable on this host: %s", eligibility.Reason)
	}
	return client.Pull(ctx, model, func(p localmodel.Progress) {
		if p.Status != "" {
			progress(p.Status)
		}
	})
}

func installOwnedRecall(ctx context.Context, stateDir string, progress func(string)) error {
	runtime := localruntime.Config{StateDir: stateDir}
	request := func(ctx context.Context, a localruntime.Action) (localruntime.Result, error) {
		a.RequestID = providerNonce()
		result, err := localruntime.Call(ctx, runtime, a)
		if err == nil && result.Error != "" {
			err = errors.New(result.Error)
		}
		return result, err
	}
	result, err := request(ctx, localruntime.Action{Action: "runtime_review_download", ModelID: localmodel.RecallModelID})
	if err != nil {
		return err
	}
	review := result.Review
	if review == nil {
		return errors.New("could not review the managed recall download")
	}
	result, err = request(ctx, localruntime.Action{Action: review.Action, ReviewID: review.ID, Generation: review.Generation, ModelID: review.ModelID})
	if err != nil {
		return err
	}
	receipt := result.Status.Receipt
	if !result.Confirmed || receipt == nil {
		return errors.New("the managed recall download was not confirmed")
	}
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			cancelCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			_, cancelErr := request(cancelCtx, localruntime.Action{Action: "runtime_cancel_download", ReviewID: receipt.ID, Generation: review.Generation})
			if cancelErr != nil {
				return fmt.Errorf("recall download cancellation was unconfirmed: %w", cancelErr)
			}
			return ctx.Err()
		case <-ticker.C:
			status := localruntime.Existing(ctx, runtime)
			current := status.Status.Receipt
			if current == nil || current.ID != receipt.ID {
				return errors.New("recall download outcome unavailable; refresh Local models")
			}
			switch current.Phase {
			case "working", "prepared":
				if current.Progress != "" {
					progress(current.Progress)
				}
			case "completed":
				return nil
			default:
				return fmt.Errorf("recall download %s: %s", current.Phase, current.Issue)
			}
		}
	}
}

// Chat history is a separate data class from saved memories and notes. Selecting
// a cloud chat model or saved-knowledge embedder does not consent to this upload.
func configuredHistoryEmbedder(stateDir string, settings config.Settings) (retrieval.Embedder, error) {
	if !settings.LocalOnly() && settings.Embeddings.Provider != "" && settings.Embeddings.Provider != "ollama" && !settings.Embeddings.ChatHistoryUploadApproved {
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
		if enabled && (s.Embeddings.Provider == "" || s.Embeddings.Provider == "ollama" || !s.Embeddings.CloudUploadApproved) {
			return errors.New("choose and review a cloud retrieval provider first")
		}
		s.Embeddings.ChatHistoryUploadApproved = enabled
		return nil
	})
}
