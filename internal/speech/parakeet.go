package speech

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/gongahkia/bag-of-noids/internal/names"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gongahkia/bag-of-noids/internal/privatefs"
)

// ParakeetProvider transcribes on this Mac with NVIDIA Parakeet TDT 0.6B,
// through the noids-parakeet helper built from native/parakeet. v3 covers 25
// European languages; v2 is English only. Each model is pinned to one
// Hugging Face commit inside the helper.
const ParakeetProvider = "parakeet"

// DefaultParakeetModel is the multilingual model.
const DefaultParakeetModel = "v3"

// ParakeetModels lists the models the helper can download.
func ParakeetModels() []string { return []string{"v3", "v2"} }

const (
	parakeetName           = "Parakeet"
	parakeetTimeout        = 90 * time.Second
	parakeetInstallTimeout = 30 * time.Minute
)

type ParakeetConfig struct{ Executable, Models string }

// ParakeetStatus is what the helper reports for one model.
type ParakeetStatus struct {
	Available bool `json:"available"`
	Installed bool `json:"installed"`
}

// ResolveParakeetRuntime finds noids-parakeet next to the runtime executable,
// or at BAG_OF_NOIDS_PARAKEET_BINARY. It runs nothing.
func ResolveParakeetRuntime() (string, error) {
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		return "", errors.New("Parakeet needs a Mac with Apple silicon")
	}
	return resolveNativeHelper("BAG_OF_NOIDS_PARAKEET_BINARY", "noids-parakeet", "build Noids with make on macOS to use Parakeet")
}

// ParakeetModelsDirectory is where downloaded Parakeet models live, beside
// the Whisper models.
func ParakeetModelsDirectory(stateDir string) (string, error) {
	directory := filepath.Join(stateDir, names.Data(stateDir), "speech", "parakeet")
	if err := privatefs.MkdirAll(directory); err != nil {
		return "", err
	}
	return directory, nil
}

func parakeetArgs(action string, config ParakeetConfig, model string) ([]string, error) {
	if !slices.Contains(ParakeetModels(), model) {
		return nil, errors.New("choose a listed Parakeet model")
	}
	if !filepath.IsAbs(config.Models) {
		return nil, errors.New("Parakeet's model folder is unavailable")
	}
	return []string{action, "--model", model, "--models", config.Models}, nil
}

func parakeetState(ctx context.Context, config ParakeetConfig, model, action string, timeout time.Duration) (ParakeetStatus, error) {
	var state ParakeetStatus
	args, err := parakeetArgs(action, config, model)
	if err != nil {
		return state, err
	}
	out, err := runNativeSpeech(ctx, parakeetName, config.Executable, timeout, nil, args...)
	if err != nil {
		return state, err
	}
	if err := json.Unmarshal(out, &state); err != nil {
		return ParakeetStatus{}, errors.New("Parakeet returned an unreadable status")
	}
	return state, nil
}

// ParakeetSpeechStatus reports whether model is downloaded.
func ParakeetSpeechStatus(ctx context.Context, config ParakeetConfig, model string) (ParakeetStatus, error) {
	return parakeetState(ctx, config, model, "status", 15*time.Second)
}

// InstallParakeet downloads model at its pinned commit. Only an explicit user
// action calls this.
func InstallParakeet(ctx context.Context, config ParakeetConfig, model string) (ParakeetStatus, error) {
	return parakeetState(ctx, config, model, "install", parakeetInstallTimeout)
}

func transcribeParakeet(ctx context.Context, config Config, recording Recording) (Result, error) {
	result := Result{Provider: ParakeetProvider, Model: config.Model}
	if config.Parakeet == nil || config.Parakeet.Executable == "" {
		return result, errors.New("Parakeet is unavailable")
	}
	if err := ValidateLocalWAV(recording.Data); err != nil {
		return result, err
	}
	args, err := parakeetArgs("transcribe", *config.Parakeet, config.Model)
	if err != nil {
		return result, err
	}
	out, err := runNativeSpeech(ctx, parakeetName, config.Parakeet.Executable, parakeetTimeout, recording.Data, args...)
	if err != nil {
		return result, err
	}
	result.Text = strings.TrimSpace(string(out))
	if !utf8.ValidString(result.Text) || strings.ContainsAny(result.Text, "\x00\x1b") {
		return result, errors.New("Parakeet returned invalid text")
	}
	if result.Text == "" {
		return result, errors.New("no speech was recognized; try a clearer recording")
	}
	return result, nil
}
