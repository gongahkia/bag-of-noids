package connector

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gongahkia/bag-of-noids/internal/action"
	"github.com/gongahkia/bag-of-noids/internal/auth"
)

func TestWorkspaceServicesReadAndPrepare(t *testing.T) {
	ctx := context.Background()
	for _, service := range workspaceServices {
		t.Run(service.Kind, func(t *testing.T) {
			type request struct{ method, path, auth, figma, body string }
			requests := make(chan request, 4)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				body, _ := io.ReadAll(r.Body)
				requests <- request{r.Method, r.URL.RequestURI(), r.Header.Get("Authorization"), r.Header.Get("X-Figma-Token"), string(body)}
				fmt.Fprint(w, `{"id":"fixture"}`)
			}))
			defer server.Close()
			d := Descriptor{Version: 1, ID: service.Kind, Name: service.Name, Kind: service.Kind, Authentication: AuthBearer, Resource: server.URL}
			registry, err := NewRegistry([]Descriptor{d})
			if err != nil {
				t.Fatal(err)
			}
			credentials, err := auth.New(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			secret := "test_access"
			expectedAuth := "Bearer " + secret
			switch service.Kind {
			case "trello":
				secret, expectedAuth = "test_key:test_access", `OAuth oauth_consumer_key="test_key", oauth_token="test_access"`
			case "clickup":
				expectedAuth = secret
			case "figma":
				expectedAuth = ""
			}
			token, err := auth.NewBearerToken(secret, time.Time{})
			if err != nil {
				t.Fatal(err)
			}
			if err := credentials.Put(d.CredentialRef(), token); err != nil {
				t.Fatal(err)
			}
			runtime := Runtime{Registry: registry, Credentials: credentials}
			result, err := runtime.Invoke(ctx, action.Inspect, d.ID, "whoami", []byte(`{}`))
			if err != nil || result.Provenance.ConnectorID != d.ID {
				t.Fatalf("read: %v", err)
			}
			got := <-requests
			if got.method != http.MethodGet || !strings.HasPrefix(got.path, service.reads[0].path) || got.auth != expectedAuth ||
				service.Kind == "figma" && got.figma != secret || strings.Contains(got.path, secret) {
				t.Fatalf("unexpected account request %+v", got)
			}
			for _, spec := range service.writes {
				resource := strings.TrimSuffix(strings.Repeat("123/", strings.Count(spec.path, "{")), "/")
				payload := map[string]any{"resource_id": resource}
				if service.Kind == "airtable" {
					payload["fields"] = map[string]any{"Status": "Ready"}
				} else {
					payload[strings.Fields(spec.strings)[0]] = "Changed"
				}
				raw := nativeJSON(map[string]any{"payload": payload})
				prepared, err := runtime.PrepareAction(d.ID, spec.id, raw)
				if err != nil || len(requests) != 0 {
					t.Fatalf("preparing %s: %v", spec.id, err)
				}
				if _, err := runtime.ExecutePreparedWithEvidence(ctx, action.Inspect, prepared); err == nil || len(requests) != 0 {
					t.Fatalf("%s executed in inspect mode", spec.id)
				}
				if _, err := runtime.ExecutePreparedWithEvidence(ctx, action.Act, prepared); err != nil {
					t.Fatalf("%s: %v", spec.id, err)
				}
				got := <-requests
				if !json.Valid([]byte(got.body)) || got.method != spec.method || strings.Contains(got.body, "resource_id") {
					t.Fatalf("unexpected write request %+v", got)
				}
			}
		})
	}
}

func TestWorkspaceServicesValidateRoutesAndScope(t *testing.T) {
	for _, service := range WorkspaceServices() {
		base := service.Resource
		if base == "" {
			base = "https://example.zendesk.com/api/v2"
		}
		d := Descriptor{Version: 1, ID: service.Kind, Name: service.Name, Kind: service.Kind, Authentication: AuthBearer, Resource: base}
		if err := d.Validate(); err != nil {
			t.Fatalf("%s: %v", service.Name, err)
		}
		d.Resource = "https://example.com/api"
		if err := d.Validate(); err == nil {
			t.Fatalf("%s accepted an unrelated API base", service.Name)
		}
	}
	for _, id := range []string{"..", "%2e%2e", "x?y", "x/y", "x#y"} {
		if _, err := workspacePath("/resources/{id}", id); err == nil {
			t.Fatalf("accepted resource ID %q", id)
		}
	}

	d := Descriptor{Kind: "calendly", Resource: "https://api.calendly.com"}
	endpoint, _, _, err := productivityRead(d, "events_list", serviceInput{ResourceID: "user-uuid", TimeMin: "2026-12-05T00:00:00Z", Cursor: "next-page", Limit: 3})
	if err != nil || !strings.Contains(endpoint, "user=https%3A%2F%2Fapi.calendly.com%2Fusers%2Fuser-uuid") || !strings.Contains(endpoint, "count=3") {
		t.Fatalf("Calendly request %q: %v", endpoint, err)
	}
	d = Descriptor{Kind: "zoom", Resource: "https://api.zoom.us/v2"}
	endpoint, _, _, err = productivityRead(d, "meeting_transcript", serviceInput{ResourceID: "sample//uuid="})
	if err != nil || !strings.Contains(endpoint, "sample%252F%252Fuuid=") {
		t.Fatalf("Zoom meeting UUID %q: %v", endpoint, err)
	}
	if _, err := zoomTranscriptURL(d, "https://zoom.us.example.org/rec/meeting/transcript/download/id"); err == nil {
		t.Fatal("accepted a transcript URL outside Zoom")
	}
}

func TestWorkspaceZoomFetchesTextFromVerifiedDownload(t *testing.T) {
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer zoom_token" {
			t.Error("unexpected authorization")
		}
		switch r.URL.Path {
		case "/meetings/123/transcript":
			json.NewEncoder(w).Encode(map[string]any{"download_url": server.URL + "/rec/meeting/transcript/download/123?signature=internal", "can_download": true})
		case "/rec/meeting/transcript/download/123":
			fmt.Fprint(w, "WEBVTT\n\n00:00:00.000 --> 00:00:01.000\nPrepare the demo.\n")
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	d := Descriptor{Version: 1, ID: "zoom", Name: "Zoom", Kind: "zoom", Resource: server.URL, Authentication: AuthBearer}
	registry, err := NewRegistry([]Descriptor{d})
	if err != nil {
		t.Fatal(err)
	}
	credentials, err := auth.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	token, _ := auth.NewBearerToken("zoom_token", time.Time{})
	if err := credentials.Put(d.CredentialRef(), token); err != nil {
		t.Fatal(err)
	}
	runtime := Runtime{Registry: registry, Credentials: credentials}
	result, err := runtime.Invoke(context.Background(), action.Inspect, "zoom", "meeting_transcript", []byte(`{"resource_id":"123"}`))
	if err != nil || !strings.Contains(string(result.Data), "Prepare the demo.") || strings.Contains(string(result.Data), "signature") || strings.Contains(result.Provenance.Resource, "signature") {
		t.Fatalf("unexpected transcript result %s: %v", result.Data, err)
	}
}
