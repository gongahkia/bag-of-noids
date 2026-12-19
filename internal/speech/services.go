package speech

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"strings"
	"time"
)

// Cloud transcription services with their own APIs (not the OpenAI format).
// Each was checked against the vendor's API reference in December 2026.
// Deepgram, ElevenLabs, xAI and Cartesia answer in one request; AssemblyAI and
// Soniox take an upload, then a job to wait on.
type speechService struct {
	// Label names the service in errors.
	Label string
	// Base is the API origin. Tests reach a fake server through Config.Client.
	Base  string
	Model string
	// KeyEnv is set for speech-only services: their keys are saved in Voice
	// settings and arrive in this variable. Chat providers (xAI) keep their
	// key in Provider setup.
	KeyEnv string
	run    func(ctx context.Context, call serviceCall) (string, error)
}

var speechServices = map[string]speechService{
	"deepgram":   {Label: "Deepgram", Base: "https://api.deepgram.com", Model: "nova-3", KeyEnv: "DEEPGRAM_API_KEY", run: deepgram},
	"elevenlabs": {Label: "ElevenLabs", Base: "https://api.elevenlabs.io", Model: "scribe_v2", KeyEnv: "ELEVENLABS_API_KEY", run: elevenLabsScribe},
	"xai":        {Label: "xAI", Base: "https://api.grok.com", Model: "grok-voice-transcribe-2.0", run: xaiSpeech},
	"cartesia":   {Label: "Cartesia", Base: "https://api.cartesia.ai", Model: "ink-whisper", KeyEnv: "CARTESIA_API_KEY", run: cartesia},
	"assemblyai": {Label: "AssemblyAI", Base: "https://api.assemblyai.com", Model: "universal-2", KeyEnv: "ASSEMBLYAI_API_KEY", run: assemblyAI},
	"soniox":     {Label: "Soniox", Base: "https://api.soniox.com", Model: "stt-async-v6", KeyEnv: "SONIOX_API_KEY", run: soniox},
}

// KeyEnvironment names the environment variable that carries a speech-only
// service's key, or "" for providers whose key lives in Provider setup.
func KeyEnvironment(provider string) string { return speechServices[provider].KeyEnv }

// pollInterval is how often job-based services are checked.
var pollInterval = time.Second

type serviceCall struct {
	service   speechService
	client    *http.Client
	key       string
	model     string
	language  string // primary language subtag, "" to detect
	recording Recording
	mime      string
}

func transcribeService(ctx context.Context, config Config, recording Recording, service speechService) (Result, error) {
	result := Result{Provider: config.Provider, Model: config.Model}
	if result.Model == "" {
		result.Model = service.Model
	}
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	client := &http.Client{Timeout: 60 * time.Second}
	if config.Client != nil {
		copied := *config.Client
		client = &copied
	}
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return errors.New("speech redirects are not allowed") }
	mime, _, _ := strings.Cut(recording.MediaType, ";")
	language := strings.ToLower(strings.Split(recording.Language, "-")[0])
	text, err := service.run(ctx, serviceCall{service: service, client: client, key: config.APIKey, model: result.Model, language: language, recording: recording, mime: mime})
	if err != nil {
		return result, err
	}
	result.Text = strings.TrimSpace(text)
	if result.Text == "" {
		return result, errors.New("no speech was recognized; try a clearer recording")
	}
	return result, nil
}

// send makes one request to the service and decodes its JSON answer into out
// (or returns the raw body when out is nil).
func (c serviceCall) send(ctx context.Context, method, path string, body io.Reader, contentType string, out any, headers ...string) ([]byte, error) {
	request, err := http.NewRequestWithContext(ctx, method, c.service.Base+path, body)
	if err != nil {
		return nil, err
	}
	if request.URL.Scheme != "https" || request.URL.User != nil {
		return nil, errors.New("voice endpoint must use HTTPS without credentials")
	}
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}
	for i := 0; i+1 < len(headers); i += 2 {
		request.Header.Set(headers[i], headers[i+1])
	}
	response, err := c.client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("%s request: %w", c.service.Label, err)
	}
	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, 256*1024+1))
	if err != nil {
		return nil, err
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, fmt.Errorf("%s returned HTTP %d; check its API key, model and availability", c.service.Label, response.StatusCode)
	}
	if len(data) > 256*1024 {
		return nil, errors.New("transcription response is too large")
	}
	if out != nil && json.Unmarshal(data, out) != nil {
		return nil, fmt.Errorf("%s returned an unreadable answer", c.service.Label)
	}
	return data, nil
}

// form builds a multipart body with the recording under fileField, written
// last (xAI requires the file to be the final field).
func (c serviceCall) form(fileField string, fields ...string) (*bytes.Buffer, string, error) {
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	for i := 0; i+1 < len(fields); i += 2 {
		if fields[i+1] == "" {
			continue
		}
		if err := writer.WriteField(fields[i], fields[i+1]); err != nil {
			return nil, "", err
		}
	}
	ext := map[string]string{"audio/webm": "webm", "audio/ogg": "ogg", "audio/mp4": "mp4", "audio/wav": "wav"}[c.mime]
	part, err := writer.CreatePart(textproto.MIMEHeader{"Content-Disposition": {`form-data; name="` + fileField + `"; filename="dictation.` + ext + `"`}, "Content-Type": {c.mime}})
	if err != nil {
		return nil, "", err
	}
	if _, err := part.Write(c.recording.Data); err != nil {
		return nil, "", err
	}
	return &body, writer.FormDataContentType(), writer.Close()
}

type textAnswer struct {
	Text string `json:"text"`
}

func deepgram(ctx context.Context, c serviceCall) (string, error) {
	query := url.Values{"model": {c.model}, "smart_format": {"true"}}
	if c.language != "" {
		query.Set("language", c.language)
	} else {
		query.Set("detect_language", "true")
	}
	var answer struct {
		Results struct {
			Channels []struct {
				Alternatives []struct {
					Transcript string `json:"transcript"`
				} `json:"alternatives"`
			} `json:"channels"`
		} `json:"results"`
	}
	if _, err := c.send(ctx, http.MethodPost, "/v1/listen?"+query.Encode(), bytes.NewReader(c.recording.Data), c.mime, &answer, "Authorization", "Token "+c.key); err != nil {
		return "", err
	}
	if len(answer.Results.Channels) == 0 || len(answer.Results.Channels[0].Alternatives) == 0 {
		return "", nil
	}
	return answer.Results.Channels[0].Alternatives[0].Transcript, nil
}

func elevenLabsScribe(ctx context.Context, c serviceCall) (string, error) {
	body, contentType, err := c.form("file", "model_id", c.model, "language_code", c.language)
	if err != nil {
		return "", err
	}
	var answer textAnswer
	_, err = c.send(ctx, http.MethodPost, "/v1/speech-to-text", body, contentType, &answer, "xi-api-key", c.key)
	return answer.Text, err
}

func xaiSpeech(ctx context.Context, c serviceCall) (string, error) {
	body, contentType, err := c.form("file", "model", c.model, "language", c.language)
	if err != nil {
		return "", err
	}
	var answer textAnswer
	_, err = c.send(ctx, http.MethodPost, "/v1/stt", body, contentType, &answer, "Authorization", "Bearer "+c.key)
	return answer.Text, err
}

func cartesia(ctx context.Context, c serviceCall) (string, error) {
	// Cartesia defaults to English when no language is given.
	body, contentType, err := c.form("file", "model", c.model, "language", c.language)
	if err != nil {
		return "", err
	}
	var answer textAnswer
	_, err = c.send(ctx, http.MethodPost, "/stt", body, contentType, &answer, "Authorization", "Bearer "+c.key, "Cartesia-Version", "2026-08-14")
	return answer.Text, err
}

// wait polls check until it reports done, honouring ctx's deadline.
func wait(ctx context.Context, check func() (bool, error)) error {
	for {
		done, err := check()
		if err != nil || done {
			return err
		}
		select {
		case <-ctx.Done():
			return errors.New("the transcription service took too long; try again")
		case <-time.After(pollInterval):
		}
	}
}

func assemblyAI(ctx context.Context, c serviceCall) (string, error) {
	auth := []string{"Authorization", c.key}
	var upload struct {
		URL string `json:"upload_url"`
	}
	if _, err := c.send(ctx, http.MethodPost, "/v2/upload", bytes.NewReader(c.recording.Data), "application/octet-stream", &upload, auth...); err != nil {
		return "", err
	}
	if !strings.HasPrefix(upload.URL, "https://") {
		return "", errors.New("AssemblyAI returned an unreadable answer")
	}
	job := map[string]any{"audio_url": upload.URL, "speech_models": []string{c.model}}
	if c.language != "" {
		job["language_code"] = c.language
	} else {
		job["language_detection"] = true
	}
	payload, _ := json.Marshal(job)
	var created struct {
		ID string `json:"id"`
	}
	if _, err := c.send(ctx, http.MethodPost, "/v2/transcript", bytes.NewReader(payload), "application/json", &created, auth...); err != nil {
		return "", err
	}
	if created.ID == "" || url.PathEscape(created.ID) != created.ID {
		return "", errors.New("AssemblyAI returned an unreadable answer")
	}
	var text string
	err := wait(ctx, func() (bool, error) {
		var state struct {
			Status string `json:"status"`
			Text   string `json:"text"`
		}
		if _, err := c.send(ctx, http.MethodGet, "/v2/transcript/"+created.ID, nil, "", &state, auth...); err != nil {
			return false, err
		}
		switch state.Status {
		case "completed":
			text = state.Text
			return true, nil
		case "error":
			return false, errors.New("AssemblyAI could not transcribe this recording")
		}
		return false, nil
	})
	return text, err
}

func soniox(ctx context.Context, c serviceCall) (string, error) {
	auth := []string{"Authorization", "Bearer " + c.key}
	body, contentType, err := c.form("file")
	if err != nil {
		return "", err
	}
	var file struct {
		ID string `json:"id"`
	}
	if _, err := c.send(ctx, http.MethodPost, "/v1/files", body, contentType, &file, auth...); err != nil {
		return "", err
	}
	if file.ID == "" || url.PathEscape(file.ID) != file.ID {
		return "", errors.New("Soniox returned an unreadable answer")
	}
	// Soniox keeps uploads until they are deleted, so remove the recording
	// and its transcript whatever happens.
	cleanup := []string{"/v1/files/" + file.ID}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		for i := len(cleanup) - 1; i >= 0; i-- {
			_, _ = c.send(ctx, http.MethodDelete, cleanup[i], nil, "", nil, auth...)
		}
	}()
	job := map[string]any{"model": c.model, "file_id": file.ID}
	if c.language != "" {
		job["language_hints"] = []string{c.language}
	}
	payload, _ := json.Marshal(job)
	var created struct {
		ID string `json:"id"`
	}
	if _, err := c.send(ctx, http.MethodPost, "/v1/transcriptions", bytes.NewReader(payload), "application/json", &created, auth...); err != nil {
		return "", err
	}
	if created.ID == "" || url.PathEscape(created.ID) != created.ID {
		return "", errors.New("Soniox returned an unreadable answer")
	}
	cleanup = append(cleanup, "/v1/transcriptions/"+created.ID)
	err = wait(ctx, func() (bool, error) {
		var state struct {
			Status string `json:"status"`
		}
		if _, err := c.send(ctx, http.MethodGet, "/v1/transcriptions/"+created.ID, nil, "", &state, auth...); err != nil {
			return false, err
		}
		switch state.Status {
		case "completed":
			return true, nil
		case "error":
			return false, errors.New("Soniox could not transcribe this recording")
		}
		return false, nil
	})
	if err != nil {
		return "", err
	}
	var answer textAnswer
	_, err = c.send(ctx, http.MethodGet, "/v1/transcriptions/"+created.ID+"/transcript", nil, "", &answer, auth...)
	return answer.Text, err
}
