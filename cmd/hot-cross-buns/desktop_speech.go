package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/gongahkia/hot-cross-buns/internal/auth"
	"github.com/gongahkia/hot-cross-buns/internal/config"
	"github.com/gongahkia/hot-cross-buns/internal/model"
	"github.com/gongahkia/hot-cross-buns/internal/speech"
	"github.com/gongahkia/hot-cross-buns/internal/state"
	sharedusage "github.com/gongahkia/hot-cross-buns/internal/usage"
	"github.com/gongahkia/hot-cross-buns/internal/workrun"
)

type desktopSpeechRequest struct {
	Route       string            `json:"route,omitempty"`
	Model       string            `json:"model,omitempty"`
	Action      string            `json:"action"`
	Recording   *speech.Recording `json:"recording,omitempty"`
	Preferences json.RawMessage   `json:"preferences,omitempty"`
}
type desktopLocalVoice struct {
	Supported    bool                `json:"supported"`
	RuntimeReady bool                `json:"runtime_ready"`
	Models       []speech.LocalModel `json:"models"`
}
type desktopVoiceStatus struct {
	Local         *desktopLocalVoice     `json:"local,omitempty"`
	Apple         *speech.AppleStatus    `json:"apple,omitempty"`
	Parakeet      *speech.ParakeetStatus `json:"parakeet,omitempty"`
	Route         string                 `json:"route"`
	Ready         bool                   `json:"ready"`
	Issue         string                 `json:"issue,omitempty"`
	RealtimeIssue string                 `json:"realtime_issue,omitempty"`
	Provider      string                 `json:"provider"`
	Model         string                 `json:"model"`
	Preferences   config.VoiceSettings   `json:"preferences"`
	MaxSeconds    int                    `json:"max_seconds"`
	MaxAudioBytes int                    `json:"max_audio_bytes"`
}

func voiceConfiguration(settings config.Settings, stateDir string) (speech.Config, desktopVoiceStatus, error) {
	backend, status, err := resolveVoiceConfiguration(settings, stateDir)
	if !settings.Desktop.Voice.Enabled {
		status.Ready = false
		if status.Issue == "" {
			status.Issue = "Transcription is off. Enable it in Settings → Voice models."
		}
	}
	if settings.Desktop.Voice.Enabled && settings.Desktop.Voice.Realtime {
		switch {
		case settings.LocalOnly():
			status.RealtimeIssue = errLocalInference.Error()
		case err == nil:
			ledger, ledgerErr := sharedusage.Open(stateDir)
			if ledgerErr == nil {
				ledgerErr = ledger.Admission(time.Now())
			}
			if ledgerErr != nil {
				status.RealtimeIssue = ledgerErr.Error()
			}
		}
	}
	return backend, status, err
}

func resolveVoiceConfiguration(settings config.Settings, stateDir string) (speech.Config, desktopVoiceStatus, error) {
	voice := settings.Desktop.Voice
	provider := voice.Provider
	if provider == "" {
		provider = speech.LocalProvider
	}
	selected := voice.Model
	if selected == "" {
		if provider == "gemini" {
			if settings.Defaults.Provider == "gemini" {
				selected = settings.Defaults.Model
			}
			selected = model.EffectiveModel(model.Gemini, selected)
		} else if provider == speech.LocalProvider {
			selected = speech.DefaultLocalModel
		} else if provider == speech.AppleProvider {
			selected = speech.AppleModel
		} else if provider == speech.ParakeetProvider {
			selected = speech.DefaultParakeetModel
		} else {
			selected = speech.DefaultCloudModel(provider)
		}
	}
	status := desktopVoiceStatus{Provider: provider, Model: selected, Preferences: voice, MaxSeconds: 120, MaxAudioBytes: speech.MaxAudioBytes}
	preferences, _ := json.Marshal(voice)
	status.Route = fmt.Sprintf("%x", sha256.Sum256([]byte(provider+"\x00"+selected+"\x00"+settings.ProviderEndpoint(provider)+"\x00"+string(preferences))))
	if provider == speech.LocalProvider {
		local, err := speech.OpenLocalStore(stateDir)
		if err != nil {
			return speech.Config{}, status, err
		}
		executable, runtimeErr := speech.ResolveLocalRuntime()
		status.Local = &desktopLocalVoice{Supported: runtime.GOOS == "darwin" || runtime.GOOS == "linux", RuntimeReady: runtimeErr == nil, Models: local.Models()}
		present := false
		for _, model := range status.Local.Models {
			if model.ID == selected {
				present = model.Available
			}
		}
		if runtimeErr != nil {
			status.Issue = runtimeErr.Error()
		} else if !present {
			status.Issue = "Download the selected Whisper model below. No API key is needed."
		} else {
			status.Ready = true
		}
		status.Route = fmt.Sprintf("%x", sha256.Sum256([]byte(status.Route+"\x00"+local.Binding(selected, executable))))
		return speech.Config{Provider: provider, Model: selected, Local: &speech.LocalConfig{Store: local, Executable: executable}}, status, nil
	}
	if provider == speech.AppleProvider {
		backend := speech.Config{Provider: provider, Model: selected}
		executable, err := speech.ResolveAppleRuntime()
		if err != nil {
			status.Issue = err.Error()
			return backend, status, nil
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		apple, err := speech.AppleSpeechStatus(ctx, executable, voice.Language)
		if err != nil {
			status.Issue = "Apple on-device transcription needs macOS 26 or later."
			return backend, status, nil
		}
		status.Apple = &apple
		switch {
		case !apple.Available:
			status.Issue = "This Mac does not offer on-device transcription."
		case !apple.Supported:
			status.Issue = "macOS cannot transcribe this language on device. Choose another language or model."
		case !apple.Installed:
			status.Issue = "Download Apple's speech model for this language below. No API key is needed."
		default:
			status.Ready = true
		}
		status.Route = fmt.Sprintf("%x", sha256.Sum256([]byte(status.Route+"\x00"+executable+"\x00"+apple.Locale)))
		backend.Apple = &speech.AppleConfig{Executable: executable}
		return backend, status, nil
	}
	if provider == speech.ParakeetProvider {
		backend := speech.Config{Provider: provider, Model: selected}
		executable, err := speech.ResolveParakeetRuntime()
		if err != nil {
			status.Issue = err.Error()
			return backend, status, nil
		}
		models, err := speech.ParakeetModelsDirectory(stateDir)
		if err != nil {
			return speech.Config{}, status, err
		}
		backend.Parakeet = &speech.ParakeetConfig{Executable: executable, Models: models}
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		parakeet, err := speech.ParakeetSpeechStatus(ctx, *backend.Parakeet, selected)
		if err != nil {
			status.Issue = "Parakeet could not start on this Mac."
			return backend, status, nil
		}
		status.Parakeet = &parakeet
		switch {
		case !parakeet.Available:
			status.Issue = "Parakeet needs a Mac with Apple silicon."
		case !parakeet.Installed:
			status.Issue = "Download the selected Parakeet model below (about 470 MB). No API key is needed."
		default:
			status.Ready = true
		}
		status.Route = fmt.Sprintf("%x", sha256.Sum256([]byte(status.Route+"\x00"+executable+"\x00"+models)))
		return backend, status, nil
	}
	if !slices.Contains(speech.CloudProviders(), provider) {
		status.Issue = "Choose local Whisper or a listed cloud service for dictation. Local Whisper does not require an API key."
		return speech.Config{}, status, nil
	}
	if provider == "openai-compatible" && (settings.ProviderEndpoint(provider) == "" || selected == "") {
		status.Issue = "Set up your custom endpoint in Settings → Models, then enter its transcription model ID below."
		return speech.Config{Provider: provider, Model: selected}, status, nil
	}
	credentials, err := auth.New(stateDir)
	if err != nil {
		return speech.Config{}, status, err
	}
	credential, found, err := credentials.Read(provider)
	if err != nil {
		return speech.Config{}, status, err
	}
	key := ""
	if found && credential.IsAPIKey() && !credential.Expired(time.Now()) {
		key = credential.Key
	}
	if key == "" {
		if variable := speech.KeyEnvironment(provider); variable != "" {
			key = strings.TrimSpace(os.Getenv(variable))
		} else {
			key = os.Getenv(model.APIKeyEnvironment(model.Provider(provider)))
		}
	}
	status.Ready = key != ""
	if status.Ready {
		ledger, err := sharedusage.Open(stateDir)
		if err != nil {
			return speech.Config{}, status, err
		}
		if err := ledger.Admission(time.Now()); err != nil {
			status.Ready = false
			status.Issue = err.Error()
		}
	}
	if !status.Ready {
		if status.Issue == "" {
			status.Issue = "Configure the " + provider + " API key in Settings → Models to use dictation."
			if speech.KeyEnvironment(provider) != "" {
				status.Issue = "Paste this service's API key below to use it for dictation."
			}
		}
	}
	return speech.Config{Provider: provider, Model: selected, APIKey: key, BaseURL: settings.ProviderEndpoint(provider)}, status, nil
}

func runDesktopSpeech(in io.Reader, out io.Writer) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	data, err := io.ReadAll(io.LimitReader(in, 12*1024*1024+1))
	if err != nil {
		return err
	}
	if len(data) > 12*1024*1024 {
		return errors.New("voice request is too large")
	}
	var request desktopSpeechRequest
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&request); err != nil {
		return errors.New("invalid voice request")
	}
	if decoder.Decode(new(any)) != io.EOF {
		return errors.New("trailing voice request data")
	}
	timeout := 65 * time.Second
	if request.Action == "download" {
		timeout = 10 * time.Minute
	} else if request.Action == "transcribe" {
		timeout = speech.LocalTimeout + 5*time.Second
	} else if request.Action == "preview" {
		timeout = 12 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	if request.Action != "download" && request.Model != "" {
		return errors.New("model selection is only valid for an explicit voice download")
	}
	root, err := state.ResolveDir("")
	if err != nil {
		return err
	}
	release, err := state.Guard(root, false)
	if err != nil {
		return err
	}
	defer release()
	store, err := config.DefaultStore()
	if err != nil {
		return err
	}
	if request.Action == "configure" {
		if request.Recording != nil {
			return errors.New("configuration cannot contain a recording")
		}
		controller := hotCrossBunsAppController{stateDir: root, settings: store, request: &workrun.Request{}}
		mutation, err := controller.prepareDesktopPreferences(workrun.AppChange{Setting: "voice", Value: request.Preferences})
		if err != nil {
			return err
		}
		if _, err := mutation.Apply(ctx); err != nil {
			return err
		}
	} else if request.Preferences != nil {
		return errors.New("voice preferences require a configure request")
	}
	settings, err := store.Load()
	if err != nil {
		return err
	}
	backend, status, err := voiceConfiguration(settings, root)
	if err != nil {
		return err
	}
	if request.Action == "download" && status.Provider == speech.AppleProvider {
		if request.Recording != nil || status.Apple == nil || !status.Apple.Supported || backend.Apple == nil || request.Model != status.Model {
			return errors.New("select Apple on-device transcription before downloading its model")
		}
		if _, err := speech.InstallAppleSpeech(ctx, backend.Apple.Executable, settings.Desktop.Voice.Language); err != nil {
			return err
		}
		_, fresh, err := voiceConfiguration(settings, root)
		if err != nil {
			return err
		}
		return json.NewEncoder(out).Encode(fresh)
	}
	if request.Action == "download" && status.Provider == speech.ParakeetProvider {
		if request.Recording != nil || status.Parakeet == nil || !status.Parakeet.Available || backend.Parakeet == nil || request.Model != status.Model {
			return errors.New("select a Parakeet model before downloading it")
		}
		if _, err := speech.InstallParakeet(ctx, *backend.Parakeet, request.Model); err != nil {
			return err
		}
		_, fresh, err := voiceConfiguration(settings, root)
		if err != nil {
			return err
		}
		return json.NewEncoder(out).Encode(fresh)
	}
	if request.Action == "download" {
		if request.Recording != nil || status.Provider != speech.LocalProvider || status.Local == nil || !status.Local.Supported || request.Model != status.Model {
			return errors.New("select the local Whisper model before downloading it")
		}
		if err := backend.Local.Store.Download(ctx, request.Model); err != nil {
			return err
		}
		current, err := store.Load()
		if err != nil {
			return err
		}
		_, fresh, err := voiceConfiguration(current, root)
		if err != nil {
			return err
		}
		return json.NewEncoder(out).Encode(fresh)
	}
	if request.Action == "status" || request.Action == "configure" {
		if request.Recording != nil {
			return errors.New("voice status cannot contain audio")
		}
		return json.NewEncoder(out).Encode(status)
	}
	if (request.Action != "transcribe" && request.Action != "preview") || request.Recording == nil {
		return errors.New("unsupported voice action")
	}
	onDevice := slices.Contains([]string{speech.LocalProvider, speech.AppleProvider, speech.ParakeetProvider}, status.Provider)
	if request.Action == "preview" && !onDevice {
		return errors.New("dictation preview requires on-device transcription")
	}
	if !status.Ready {
		return errors.New(status.Issue)
	}
	if request.Route != status.Route {
		return errors.New("voice settings changed during recording; review the new provider and record again")
	}
	request.Recording.Language = settings.Desktop.Voice.Language
	if err := speech.ValidateRecording(*request.Recording); err != nil {
		return err
	}
	if onDevice {
		result, err := speech.Transcribe(ctx, backend, *request.Recording)
		if err != nil {
			return err
		}
		// Local inference has no provider token bill. Do not reserve fictional
		// API tokens based on audio size or silently retry through a cloud provider.
		return json.NewEncoder(out).Encode(result)
	}
	ledger, err := sharedusage.Open(root)
	if err != nil {
		return err
	}
	reserved := int64(len(request.Recording.Data)/32 + 4096)
	charge, err := ledger.Reserve(time.Now(), "voice", status.Provider+"/"+status.Model, reserved)
	if err != nil {
		return err
	}
	result, transcriptionErr := speech.Transcribe(ctx, backend, *request.Recording)
	tokens := result.Tokens
	if !result.Reported {
		tokens = reserved
	}
	if err := charge.Finish(tokens, result.Reported, transcriptionErr != nil, nil); err != nil {
		return err
	}
	if transcriptionErr != nil {
		return transcriptionErr
	}
	return json.NewEncoder(out).Encode(result)
}
