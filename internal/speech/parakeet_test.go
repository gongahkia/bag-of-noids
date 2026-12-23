package speech

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestParakeetHelperProcess stands in for noids-parakeet. It is a process
// fixture, not a claim that Parakeet recognized speech.
func TestParakeetHelperProcess(t *testing.T) {
	args := os.Args
	for len(args) > 0 && args[0] != "--" {
		args = args[1:]
	}
	if len(args) < 2 {
		return
	}
	args = args[1:]
	if os.Getenv("OPENAI_API_KEY") != "" || len(args) != 5 || args[1] != "--model" || args[3] != "--models" {
		os.Exit(9)
	}
	marker := filepath.Join(args[4], args[2]+".installed")
	switch args[0] {
	case "status":
		_, err := os.Stat(marker)
		os.Stdout.WriteString(`{"available":true,"installed":` + map[bool]string{true: "true", false: "false"}[err == nil] + `}`)
	case "install":
		_ = os.WriteFile(marker, nil, 0600)
		os.Stdout.WriteString(`{"available":true,"installed":true}`)
	case "transcribe":
		if _, err := os.Stat(marker); err != nil {
			os.Stderr.WriteString("download this model first\n")
			os.Exit(5)
		}
		os.Stdout.WriteString("Parakeet " + args[2] + " fixture transcript.\n")
	}
	os.Exit(0)
}

func TestParakeetDownloadsOnRequestAndTranscribesWithoutCredentials(t *testing.T) {
	if filepath.Separator == '\\' {
		t.Skip("Unix fixture launcher")
	}
	executable, _ := os.Executable()
	helper := filepath.Join(t.TempDir(), "noids-parakeet")
	if err := os.WriteFile(helper, []byte("#!/bin/sh\nexec "+shellTestQuote(executable)+" -test.run=TestParakeetHelperProcess -- \"$@\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("OPENAI_API_KEY", "must-not-reach-the-helper")
	ctx := context.Background()
	config := ParakeetConfig{Executable: helper, Models: t.TempDir()}
	if state, err := ParakeetSpeechStatus(ctx, config, "v3"); err != nil || state.Installed {
		t.Fatalf("status before download %#v %v", state, err)
	}
	run := Config{Provider: ParakeetProvider, Model: "v3", Parakeet: &config}
	if _, err := Transcribe(ctx, run, Recording{MediaType: "audio/wav", Data: localWAV()}); err == nil || !strings.Contains(err.Error(), "download this model first") {
		t.Fatal("transcribed before the model was downloaded", err)
	}
	if state, err := InstallParakeet(ctx, config, "v3"); err != nil || !state.Installed {
		t.Fatalf("install %#v %v", state, err)
	}
	if result, err := Transcribe(ctx, run, Recording{MediaType: "audio/wav", Data: localWAV()}); err != nil || result.Text != "Parakeet v3 fixture transcript." || result.Tokens != 0 {
		t.Fatalf("transcribe %#v %v", result, err)
	}
	if _, err := ParakeetSpeechStatus(ctx, config, "v9"); err == nil {
		t.Fatal("an unlisted model reached the helper")
	}
	if _, err := ParakeetSpeechStatus(ctx, ParakeetConfig{Executable: helper, Models: "relative"}, "v3"); err == nil {
		t.Fatal("a relative model folder reached the helper")
	}
}

// With NOIDS_TEST_PARAKEET_MODELS naming a folder where v3 was downloaded, this
// transcribes a sentence spoken by the system voice with the real model.
func TestParakeetTranscribesARealRecordingOnDevice(t *testing.T) {
	models := os.Getenv("NOIDS_TEST_PARAKEET_MODELS")
	helper, _ := filepath.Abs("../../runtime/noids-parakeet")
	if models == "" {
		t.Skip("set NOIDS_TEST_PARAKEET_MODELS to a folder with Parakeet v3 downloaded")
	}
	if _, err := os.Stat(helper); err != nil {
		t.Skip("noids-parakeet is not built")
	}
	wav := filepath.Join(t.TempDir(), "spoken.wav")
	if err := exec.Command("say", "-o", wav, "--data-format=LEI16@16000", "Book a table for two on Friday.").Run(); err != nil {
		t.Skip("no system voice to make a recording")
	}
	data, _ := os.ReadFile(wav)
	at := strings.Index(string(data), "data")
	recording := append(append([]byte{}, localWAV()[:44]...), data[at+8:]...)
	recording = recording[:len(recording)&^1]
	putLE32(recording[4:], uint32(len(recording)-8))
	putLE32(recording[40:], uint32(len(recording)-44))
	config := Config{Provider: ParakeetProvider, Model: "v3", Parakeet: &ParakeetConfig{Executable: helper, Models: models}}
	result, err := Transcribe(context.Background(), config, Recording{MediaType: "audio/wav", Data: recording})
	text := strings.ToLower(result.Text)
	if err != nil || !strings.Contains(text, "table") || !strings.Contains(text, "friday") {
		t.Fatalf("transcript %#v %v", result, err)
	}
}

func putLE32(b []byte, v uint32) {
	b[0], b[1], b[2], b[3] = byte(v), byte(v>>8), byte(v>>16), byte(v>>24)
}
