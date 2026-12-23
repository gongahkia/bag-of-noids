package speech

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestAppleSpeechHelperProcess stands in for noids-apple-speech. It is a
// process fixture, not a claim that macOS recognized speech.
func TestAppleSpeechHelperProcess(t *testing.T) {
	args := os.Args
	for len(args) > 0 && args[0] != "--" {
		args = args[1:]
	}
	if len(args) < 2 {
		return
	}
	args = args[1:]
	if os.Getenv("OPENAI_API_KEY") != "" {
		os.Exit(9)
	}
	locale := "en_US"
	if len(args) == 3 {
		locale = strings.ReplaceAll(args[2], "-", "_")
	}
	switch args[0] {
	case "status":
		installed := locale != "fr_FR"
		os.Stdout.WriteString(`{"available":true,"supported":true,"installed":` + map[bool]string{true: "true", false: "false"}[installed] + `,"locale":"` + locale + `"}`)
	case "install":
		os.Stdout.WriteString(`{"available":true,"supported":true,"installed":true,"locale":"` + locale + `"}`)
	case "transcribe":
		data := new(bytes.Buffer)
		_, _ = data.ReadFrom(os.Stdin)
		switch {
		case ValidateLocalWAV(data.Bytes()) != nil:
			os.Exit(4)
		case locale == "de_DE":
			os.Stderr.WriteString("install this language first\n")
			os.Exit(5)
		case locale == "es_ES":
			os.Stderr.WriteString("line one\nprivate words\n")
			os.Exit(1)
		}
		os.Stdout.WriteString("  Apple fixture transcript in " + locale + ".\n")
	}
	os.Exit(0)
}

func appleFixture(t *testing.T) string {
	t.Helper()
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	wrapper := filepath.Join(t.TempDir(), "noids-apple-speech")
	script := "#!/bin/sh\nexec " + shellTestQuote(executable) + " -test.run=TestAppleSpeechHelperProcess -- \"$@\"\n"
	if err := os.WriteFile(wrapper, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	return wrapper
}

func TestAppleSpeechReportsStatusInstallsAndTranscribesWithoutCredentials(t *testing.T) {
	if filepath.Separator == '\\' {
		t.Skip("Unix fixture launcher")
	}
	helper := appleFixture(t)
	t.Setenv("OPENAI_API_KEY", "must-not-reach-the-helper")
	ctx := context.Background()
	if state, err := AppleSpeechStatus(ctx, helper, ""); err != nil || !state.Installed || state.Locale != "en_US" {
		t.Fatalf("status %#v %v", state, err)
	}
	if state, err := AppleSpeechStatus(ctx, helper, "fr-FR"); err != nil || state.Installed {
		t.Fatalf("missing language %#v %v", state, err)
	}
	if state, err := InstallAppleSpeech(ctx, helper, "fr-FR"); err != nil || !state.Installed {
		t.Fatalf("install %#v %v", state, err)
	}
	config := Config{Provider: AppleProvider, Model: AppleModel, Apple: &AppleConfig{Executable: helper}}
	result, err := Transcribe(ctx, config, Recording{MediaType: "audio/wav", Language: "en-SG", Data: localWAV()})
	if err != nil || result.Text != "Apple fixture transcript in en_SG." || result.Provider != AppleProvider || result.Tokens != 0 {
		t.Fatalf("transcribe %#v %v", result, err)
	}
	if _, err := Transcribe(ctx, config, Recording{MediaType: "audio/wav", Language: "de-DE", Data: localWAV()}); err == nil || !strings.Contains(err.Error(), "install this language first") {
		t.Fatal("the helper's reason was lost", err)
	}
	if _, err := Transcribe(ctx, config, Recording{MediaType: "audio/wav", Language: "es-ES", Data: localWAV()}); err == nil || strings.Contains(err.Error(), "private") {
		t.Fatal("multi-line helper output was passed on", err)
	}
	if _, err := Transcribe(ctx, config, Recording{MediaType: "audio/wav", Language: "en;rm -rf", Data: localWAV()}); err == nil {
		t.Fatal("an unsafe language tag reached the helper")
	}
	if _, err := Transcribe(ctx, config, Recording{MediaType: "audio/webm", Data: []byte("not wav")}); err == nil {
		t.Fatal("non-WAV audio reached the helper")
	}
}
