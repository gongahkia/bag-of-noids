package speech

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

// redirectTo sends every request to server, keeping its path and query, so a
// service's real origin can be tested against a fake one.
type redirectTo struct {
	server *httptest.Server
	hosts  *[]string
}

func (r redirectTo) RoundTrip(request *http.Request) (*http.Response, error) {
	*r.hosts = append(*r.hosts, request.URL.Host)
	target, _ := url.Parse(r.server.URL)
	request = request.Clone(request.Context())
	request.URL.Scheme, request.URL.Host = target.Scheme, target.Host
	return r.server.Client().Transport.RoundTrip(request)
}

type fakeCall struct {
	Method, Path, Query, Auth, Model, Language, File, JSON string
}

func fakeService(t *testing.T, answer func(call fakeCall) string) (*http.Client, func() []fakeCall, func() []string) {
	t.Helper()
	var mu sync.Mutex
	var calls []fakeCall
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		call := fakeCall{Method: r.Method, Path: r.URL.Path, Query: r.URL.RawQuery}
		for _, header := range []string{"Authorization", "xi-api-key"} {
			if value := r.Header.Get(header); value != "" {
				call.Auth = header + ": " + value
			}
		}
		content := r.Header.Get("Content-Type")
		switch {
		case strings.HasPrefix(content, "multipart/"):
			if err := r.ParseMultipartForm(1 << 20); err != nil {
				t.Error(err)
			}
			for _, field := range []string{"model", "model_id"} {
				if v := r.FormValue(field); v != "" {
					call.Model = field + "=" + v
				}
			}
			for _, field := range []string{"language", "language_code"} {
				if v := r.FormValue(field); v != "" {
					call.Language = field + "=" + v
				}
			}
			for _, field := range []string{"file", "data_file"} {
				if file, _, err := r.FormFile(field); err == nil {
					data, _ := io.ReadAll(file)
					call.File = field + "=" + string(data)
				}
			}
			if r.Header.Get("Cartesia-Version") != "" {
				call.Query = "Cartesia-Version=" + r.Header.Get("Cartesia-Version")
			}
		case content == "application/json":
			data, _ := io.ReadAll(r.Body)
			call.JSON = string(data)
		default:
			data, _ := io.ReadAll(r.Body)
			call.File = string(data)
		}
		mu.Lock()
		calls = append(calls, call)
		mu.Unlock()
		io.WriteString(w, answer(call))
	}))
	t.Cleanup(server.Close)
	var hosts []string
	return &http.Client{Transport: redirectTo{server: server, hosts: &hosts}}, func() []fakeCall {
			mu.Lock()
			defer mu.Unlock()
			return append([]fakeCall{}, calls...)
		}, func() []string {
			return hosts
		}
}

func recordingFor(language string) Recording {
	return Recording{MediaType: "audio/wav", Data: []byte("audio-fixture"), Language: language}
}

func TestSingleRequestSpeechServicesSendTheirOwnFormat(t *testing.T) {
	cases := []struct {
		provider, language, host string
		want                     fakeCall
		answer                   string
	}{
		{"deepgram", "en-SG", "api.deepgram.com", fakeCall{Method: "POST", Path: "/v1/listen", Query: "language=en&model=nova-3&smart_format=true", Auth: "Authorization: Token key-1", File: "audio-fixture"},
			`{"results":{"channels":[{"alternatives":[{"transcript":"Hello from Deepgram."}]}]}}`},
		{"deepgram", "", "api.deepgram.com", fakeCall{Method: "POST", Path: "/v1/listen", Query: "detect_language=true&model=nova-3&smart_format=true", Auth: "Authorization: Token key-1", File: "audio-fixture"},
			`{"results":{"channels":[{"alternatives":[{"transcript":"Hello from Deepgram."}]}]}}`},
		{"elevenlabs", "fr-FR", "api.elevenlabs.io", fakeCall{Method: "POST", Path: "/v1/speech-to-text", Auth: "xi-api-key: key-1", Model: "model_id=scribe_v2", Language: "language_code=fr", File: "file=audio-fixture"},
			`{"text":"Hello from ElevenLabs."}`},
		{"xai", "", "api.grok.com", fakeCall{Method: "POST", Path: "/v1/stt", Auth: "Authorization: Bearer key-1", Model: "model=grok-voice-transcribe-2.0", File: "file=audio-fixture"},
			`{"text":"Hello from xAI."}`},
		{"cartesia", "de", "api.cartesia.ai", fakeCall{Method: "POST", Path: "/stt", Query: "Cartesia-Version=2026-08-14", Auth: "Authorization: Bearer key-1", Model: "model=ink-whisper", Language: "language=de", File: "file=audio-fixture"},
			`{"text":"Hello from Cartesia."}`},
		{"together", "", "api.together.ai", fakeCall{Method: "POST", Path: "/v1/audio/transcriptions", Auth: "Authorization: Bearer key-1", Model: "model=openai/whisper-large-v3", Language: "language=auto", File: "file=audio-fixture"},
			`{"text":"Hello from Together."}`},
	}
	for _, test := range cases {
		client, calls, hosts := fakeService(t, func(fakeCall) string { return test.answer })
		result, err := Transcribe(context.Background(), Config{Provider: test.provider, APIKey: "key-1", Client: client}, recordingFor(test.language))
		if err != nil || !strings.HasPrefix(result.Text, "Hello from") || result.Model == "" {
			t.Fatalf("%s: %#v %v", test.provider, result, err)
		}
		got := calls()
		if len(got) != 1 || got[0] != test.want {
			t.Fatalf("%s sent\n %#v\nwant\n %#v", test.provider, got, test.want)
		}
		if h := hosts(); len(h) != 1 || h[0] != test.host {
			t.Fatalf("%s went to %v", test.provider, h)
		}
	}
}

func TestAssemblyAIUploadsThenWaitsForTheJob(t *testing.T) {
	pollInterval = time.Millisecond
	polls := 0
	client, calls, _ := fakeService(t, func(call fakeCall) string {
		switch call.Path {
		case "/v2/upload":
			return `{"upload_url":"https://cdn.assemblyai.com/upload/abc"}`
		case "/v2/transcript":
			return `{"id":"job-1","status":"queued"}`
		default:
			if polls++; polls < 3 {
				return `{"status":"processing"}`
			}
			return `{"status":"completed","text":"Hello from AssemblyAI."}`
		}
	})
	result, err := Transcribe(context.Background(), Config{Provider: "assemblyai", APIKey: "key-2", Client: client}, recordingFor(""))
	if err != nil || result.Text != "Hello from AssemblyAI." {
		t.Fatalf("%#v %v", result, err)
	}
	got := calls()
	if got[0].Auth != "Authorization: key-2" || got[0].File != "audio-fixture" {
		t.Fatalf("upload %#v", got[0])
	}
	var job map[string]any
	_ = json.Unmarshal([]byte(got[1].JSON), &job)
	if job["audio_url"] != "https://cdn.assemblyai.com/upload/abc" || job["language_detection"] != true || job["speech_models"].([]any)[0] != "universal-2" {
		t.Fatalf("job %s", got[1].JSON)
	}
	if got[len(got)-1].Path != "/v2/transcript/job-1" || len(got) != 5 {
		t.Fatalf("polls %#v", got)
	}

	failed, _, _ := fakeService(t, func(call fakeCall) string {
		if call.Path == "/v2/upload" {
			return `{"upload_url":"https://cdn.assemblyai.com/upload/abc"}`
		}
		if call.Path == "/v2/transcript" {
			return `{"id":"job-2"}`
		}
		return `{"status":"error","error":"private detail"}`
	})
	if _, err := Transcribe(context.Background(), Config{Provider: "assemblyai", APIKey: "key-2", Client: failed}, recordingFor("")); err == nil || strings.Contains(err.Error(), "private") {
		t.Fatal("a failed job was not reported plainly", err)
	}
}

func TestSonioxDeletesTheUploadAndTranscriptAfterwards(t *testing.T) {
	pollInterval = time.Millisecond
	client, calls, _ := fakeService(t, func(call fakeCall) string {
		switch {
		case call.Method == "DELETE":
			return `{}`
		case call.Path == "/v1/files":
			return `{"id":"file-1"}`
		case call.Path == "/v1/transcriptions":
			return `{"id":"tr-1","status":"queued"}`
		case call.Path == "/v1/transcriptions/tr-1":
			return `{"status":"completed"}`
		default:
			return `{"text":"Hello from Soniox."}`
		}
	})
	result, err := Transcribe(context.Background(), Config{Provider: "soniox", APIKey: "key-3", Client: client}, recordingFor("ja-JP"))
	if err != nil || result.Text != "Hello from Soniox." {
		t.Fatalf("%#v %v", result, err)
	}
	got := calls()
	var job map[string]any
	_ = json.Unmarshal([]byte(got[1].JSON), &job)
	if got[0].File != "file=audio-fixture" || got[0].Auth != "Authorization: Bearer key-3" || job["model"] != "stt-async-v6" || job["file_id"] != "file-1" || job["language_hints"].([]any)[0] != "ja" {
		t.Fatalf("upload %#v job %s", got[0], got[1].JSON)
	}
	deleted := map[string]bool{}
	for _, call := range got {
		if call.Method == "DELETE" {
			deleted[call.Path] = true
		}
	}
	if !deleted["/v1/files/file-1"] || !deleted["/v1/transcriptions/tr-1"] {
		t.Fatalf("not cleaned up: %#v", got)
	}
}

func TestSpeechServicesRejectBadAnswersAndNeedAKey(t *testing.T) {
	client, _, _ := fakeService(t, func(call fakeCall) string { return `{"id":"../../admin"}` })
	if _, err := Transcribe(context.Background(), Config{Provider: "soniox", APIKey: "k", Client: client}, recordingFor("")); err == nil {
		t.Fatal("an unsafe job id was followed")
	}
	if _, err := Transcribe(context.Background(), Config{Provider: "deepgram"}, recordingFor("")); err == nil {
		t.Fatal("transcribed without a key")
	}
	for _, provider := range []string{"deepgram", "cartesia", "assemblyai", "soniox", "elevenlabs"} {
		if KeyEnvironment(provider) == "" {
			t.Fatal("no key variable for", provider)
		}
	}
	if KeyEnvironment("xai") != "" || KeyEnvironment("together") != "" {
		t.Fatal("chat providers keep their keys in Provider setup")
	}
}
