package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/gongahkia/hot-cross-buns/internal/config"
	"github.com/gongahkia/hot-cross-buns/internal/speech"
)

func appleVoiceStatus(t *testing.T, helper string) desktopVoiceStatus {
	t.Helper()
	t.Setenv("HOT_CROSS_BUNS_STATE_DIR", t.TempDir())
	t.Setenv("HOT_CROSS_BUNS_CONFIG_DIR", t.TempDir())
	t.Setenv("HOT_CROSS_BUNS_APPLE_SPEECH_BINARY", helper)
	store, _ := config.DefaultStore()
	settings := config.Default()
	settings.Desktop.Voice = config.VoiceSettings{Enabled: true, Provider: speech.AppleProvider, Language: "en-US"}
	if err := store.Save(settings); err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	if err := runDesktopSpeech(strings.NewReader(`{"action":"status"}`), &output); err != nil {
		t.Fatal(err)
	}
	var status desktopVoiceStatus
	if err := json.Unmarshal(output.Bytes(), &status); err != nil {
		t.Fatal(err)
	}
	return status
}

func TestAppleVoiceWithoutItsHelperSaysWhatIsMissing(t *testing.T) {
	status := appleVoiceStatus(t, "/no-such-hcb-apple-speech")
	if status.Ready || status.Issue == "" || status.Provider != speech.AppleProvider || status.Model != speech.AppleModel {
		t.Fatalf("status %#v", status)
	}
}

// With the helper built (make, on macOS 26), this transcribes a spoken
// sentence made by the system voice, entirely on this Mac.
func TestAppleVoiceTranscribesARealRecordingOnDevice(t *testing.T) {
	helper, _ := filepath.Abs("../../runtime/hcb-apple-speech")
	if runtime.GOOS != "darwin" {
		t.Skip("macOS only")
	}
	if _, err := os.Stat(helper); err != nil {
		t.Skip("hcb-apple-speech is not built")
	}
	if _, err := exec.LookPath("say"); err != nil {
		t.Skip("no system voice to make a recording")
	}
	wav := filepath.Join(t.TempDir(), "spoken.wav")
	if err := exec.Command("say", "-o", wav, "--data-format=LEI16@16000", "Book a table for two on Friday.").Run(); err != nil {
		t.Skip("could not make a recording")
	}
	status := appleVoiceStatus(t, helper)
	if status.Apple == nil || !status.Apple.Installed {
		t.Skip("Apple's English speech model is not installed")
	}
	if !status.Ready {
		t.Fatalf("status %#v", status)
	}
	data, err := os.ReadFile(wav)
	if err != nil {
		t.Fatal(err)
	}
	// say writes a WAV with extra chunks; keep only the 16 kHz PCM samples.
	at := bytes.Index(data, []byte("data"))
	if at < 0 {
		t.Fatal("no audio data")
	}
	payload, _ := json.Marshal(desktopSpeechRequest{Action: "transcribe", Route: status.Route, Recording: &speech.Recording{MediaType: "audio/wav", Data: canonicalWAV(data[at+8:])}})
	var output bytes.Buffer
	if err := runDesktopSpeech(bytes.NewReader(payload), &output); err != nil {
		t.Fatal(err)
	}
	var result speech.Result
	if err := json.Unmarshal(output.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	text := strings.ToLower(result.Text)
	if !strings.Contains(text, "table") || !strings.Contains(text, "friday") || result.Provider != speech.AppleProvider {
		t.Fatalf("transcript %#v", result)
	}
}

func canonicalWAV(pcm []byte) []byte {
	pcm = pcm[:len(pcm)&^1]
	header := make([]byte, 44)
	copy(header, "RIFF")
	put32 := func(at int, v uint32) {
		header[at], header[at+1], header[at+2], header[at+3] = byte(v), byte(v>>8), byte(v>>16), byte(v>>24)
	}
	put16 := func(at int, v uint16) { header[at], header[at+1] = byte(v), byte(v>>8) }
	put32(4, uint32(36+len(pcm)))
	copy(header[8:], "WAVEfmt ")
	put32(16, 16)
	put16(20, 1)
	put16(22, 1)
	put32(24, 16000)
	put32(28, 32000)
	put16(32, 2)
	put16(34, 16)
	copy(header[36:], "data")
	put32(40, uint32(len(pcm)))
	return append(header, pcm...)
}
