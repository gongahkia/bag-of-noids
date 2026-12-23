package speech

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gongahkia/bag-of-noids/internal/hostproc"
)

// AppleProvider transcribes on this Mac with macOS 26's own speech model,
// through the noids-apple-speech helper built from native/apple-speech. It
// needs no API key, and no download for languages macOS already has.
const AppleProvider = "apple-speech"

// AppleModel names the single model the provider offers.
const AppleModel = "on-device"

const (
	appleName           = "Apple on-device transcription"
	appleTimeout        = 60 * time.Second
	appleInstallTimeout = 15 * time.Minute
)

type AppleConfig struct{ Executable string }

// AppleStatus is what the helper reports for the chosen language.
type AppleStatus struct {
	Available bool   `json:"available"`
	Supported bool   `json:"supported"`
	Installed bool   `json:"installed"`
	Locale    string `json:"locale"`
}

var appleLocale = regexp.MustCompile(`^[A-Za-z]{2,3}(?:[-_][A-Za-z0-9]{2,8})*$`)

// ResolveAppleRuntime finds the helper next to the runtime executable, or at
// BAG_OF_NOIDS_APPLE_SPEECH_BINARY. It runs nothing.
func ResolveAppleRuntime() (string, error) {
	if runtime.GOOS != "darwin" {
		return "", errors.New("Apple on-device transcription is only on macOS")
	}
	return resolveNativeHelper("BAG_OF_NOIDS_APPLE_SPEECH_BINARY", "noids-apple-speech", "build Noids with make on macOS 26 to use Apple on-device transcription")
}

// resolveNativeHelper finds a helper at the environment override or next to
// the runtime executable. It runs nothing.
func resolveNativeHelper(variable, name, missing string) (string, error) {
	path := strings.TrimSpace(os.Getenv(variable))
	if path == "" {
		executable, err := os.Executable()
		if err != nil {
			return "", errors.New(missing)
		}
		path = filepath.Join(filepath.Dir(executable), name)
	}
	path, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", errors.New(missing)
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0o111 == 0 {
		return "", errors.New("the " + name + " helper must be an ordinary executable")
	}
	return path, nil
}

func appleArgs(action, language string) ([]string, error) {
	args := []string{action}
	if language != "" {
		if !appleLocale.MatchString(language) {
			return nil, errors.New("unsupported dictation language")
		}
		args = append(args, "--locale", language)
	}
	return args, nil
}

// runNativeSpeech runs an on-device speech helper (noids-apple-speech or
// noids-parakeet) with no credentials in its environment. name prefixes errors.
func runNativeSpeech(ctx context.Context, name, executable string, timeout time.Duration, input []byte, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	working, err := os.MkdirTemp("", "noids-speech-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(working)
	command := hostproc.CommandContext(ctx, executable, args...)
	command.Dir = working
	// No provider credentials or other secrets reach the helper.
	command.Env = []string{"HOME=" + os.Getenv("HOME"), "TMPDIR=" + working, "LANG=C.UTF-8"}
	command.Stdin = bytes.NewReader(input)
	command.WaitDelay = 2 * time.Second
	stdout := &localOutput{limit: MaxTranscriptBytes, cancel: cancel}
	stderr := &localOutput{limit: 4096, cancel: cancel}
	command.Stdout, command.Stderr = stdout, stderr
	err = command.Run()
	if stdout.exceeded || stderr.exceeded {
		return nil, errors.New(name + " exceeded its output limit")
	}
	if ctx.Err() != nil {
		return nil, fmt.Errorf("%s stopped: %w", name, ctx.Err())
	}
	if err != nil {
		// The helper's stderr is one fixed line of its own; it never holds audio
		// or transcript text, so it is safe to pass on.
		reason := strings.TrimSpace(stderr.buffer.String())
		if reason == "" || len(reason) > 120 || strings.ContainsAny(reason, "\r\n\x1b") {
			reason = "it could not transcribe this recording"
		}
		return nil, errors.New(name + " failed: " + reason)
	}
	return stdout.buffer.Bytes(), nil
}

func appleState(ctx context.Context, executable, language, action string, timeout time.Duration) (AppleStatus, error) {
	var state AppleStatus
	args, err := appleArgs(action, language)
	if err != nil {
		return state, err
	}
	out, err := runNativeSpeech(ctx, appleName, executable, timeout, nil, args...)
	if err != nil {
		return state, err
	}
	if err := json.Unmarshal(out, &state); err != nil || len(state.Locale) > 40 {
		return AppleStatus{}, errors.New("Apple on-device transcription returned an unreadable status")
	}
	return state, nil
}

// AppleSpeechStatus reports whether macOS can transcribe language ("" means
// the Mac's own language) and whether its model is installed.
func AppleSpeechStatus(ctx context.Context, executable, language string) (AppleStatus, error) {
	return appleState(ctx, executable, language, "status", 10*time.Second)
}

// InstallAppleSpeech asks macOS to download and install its model for
// language. Only an explicit user action calls this.
func InstallAppleSpeech(ctx context.Context, executable, language string) (AppleStatus, error) {
	return appleState(ctx, executable, language, "install", appleInstallTimeout)
}

func transcribeApple(ctx context.Context, config Config, recording Recording) (Result, error) {
	result := Result{Provider: AppleProvider, Model: AppleModel}
	if config.Apple == nil || config.Apple.Executable == "" {
		return result, errors.New("Apple on-device transcription is unavailable")
	}
	if err := ValidateLocalWAV(recording.Data); err != nil {
		return result, err
	}
	args, err := appleArgs("transcribe", recording.Language)
	if err != nil {
		return result, err
	}
	out, err := runNativeSpeech(ctx, appleName, config.Apple.Executable, appleTimeout, recording.Data, args...)
	if err != nil {
		return result, err
	}
	result.Text = strings.TrimSpace(string(out))
	if !utf8.ValidString(result.Text) || strings.ContainsAny(result.Text, "\x00\x1b") {
		return result, errors.New("Apple on-device transcription returned invalid text")
	}
	if result.Text == "" {
		return result, errors.New("no speech was recognized; try a clearer recording")
	}
	return result, nil
}
