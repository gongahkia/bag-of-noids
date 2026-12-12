package browser

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const linkTab = "tab-abcde4321"
const linkSite = "http://127.0.0.1:51012"

type linkMessage struct {
	Event   string          `json:"event"`
	Session Session         `json:"session"`
	Policy  string          `json:"policy"`
	ID      uint64          `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

type linkFixture struct {
	*Client
	host    net.Conn
	state   *Store
	receive *json.Decoder
	send    *json.Encoder
	stopped chan error
	id      string
}

func (f *linkFixture) read(t *testing.T, method string) linkMessage {
	t.Helper()
	var msg linkMessage
	if err := f.receive.Decode(&msg); err != nil || (msg.Method != method && msg.Event != method) {
		t.Fatalf("expected %s, received %+v %v", method, msg, err)
	}
	return msg
}

func (f *linkFixture) respond(t *testing.T, id uint64, value any) {
	t.Helper()
	if err := f.send.Encode(map[string]any{"id": id, "result": value}); err != nil {
		t.Fatal(err)
	}
}

func linkedFixture(t *testing.T, extra ...Tab) *linkFixture {
	t.Helper()
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	host, peer := net.Pipe()
	ctx, cancel := context.WithCancel(t.Context())
	f := &linkFixture{state: store, host: host, receive: json.NewDecoder(host), send: json.NewEncoder(host), stopped: make(chan error, 1)}
	go func() { f.stopped <- ServeExtension(ctx, store, peer, peer) }()
	t.Cleanup(func() {
		_ = host.Close()
		cancel()
		select {
		case err := <-f.stopped:
			if err != nil {
				t.Error(err)
			}
		case <-time.After(4 * time.Second):
			t.Error("linked controller did not exit")
		}
		if f.id != "" {
			if s, err := store.Get(f.id); err != nil || s.State != StateStopped {
				t.Errorf("session survived disconnect: %v %v", s, err)
			}
			if _, err := ReadToken(store, f.id); err == nil {
				t.Error("token survived disconnect")
			}
		}
	})
	if err := host.SetDeadline(time.Now().Add(8 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if err := f.send.Encode(linkScope{Tabs: append([]Tab{{ID: linkTab, URL: linkSite}}, extra...)}); err != nil {
		t.Fatal(err)
	}
	ready := f.read(t, "ready")
	s := ready.Session
	if s.Mode != ModeExtension || !s.Paused || s.VisualCapture || len(s.SelectedTabs) != 1+len(extra) || ready.Policy != PolicyDigest(s) {
		t.Fatalf("unsafe initial scope: %+v", s)
	}
	f.id = s.ID
	f.Client, err = NewClient(store, s.ID)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *linkFixture) pause(t *testing.T, paused bool) Session {
	t.Helper()
	done := make(chan error, 1)
	go func() { _, err := f.SetPaused(t.Context(), paused); done <- err }()
	action := f.read(t, "access")
	f.respond(t, action.ID, map[string]bool{"paused": paused})
	state := f.read(t, "state")
	if err := <-done; err != nil || state.Session.Paused != paused || state.Policy != PolicyDigest(state.Session) {
		t.Fatalf("pause transition: %+v %v", state, err)
	}
	return state.Session
}

func TestLinkedBrowserRejectsInvalidScope(t *testing.T) {
	for _, tabs := range [][]Tab{
		nil, {{ID: linkTab, URL: linkSite + "/private?secret=x"}}, {{ID: linkTab, URL: "file:///private"}},
		{{ID: linkTab, Title: "not shared", URL: linkSite}}, {{ID: "real-tab:12", URL: linkSite}}, {{ID: linkTab, URL: linkSite}, {ID: linkTab, URL: linkSite}},
		make([]Tab, 9),
	} {
		store, err := Open(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(linkScope{Tabs: tabs})
		if err := ServeExtension(t.Context(), store, io.NopCloser(bytes.NewReader(append(raw, '\n'))), io.Discard); err == nil {
			t.Errorf("accepted scope %+v", tabs)
		}
		if sessions, err := store.List(); err != nil || len(sessions) != 0 {
			t.Fatal("bad scope created controller")
		}
	}
}

func TestLinkedBrowserRequiresReviewedAccessAndRejectsStalePolicy(t *testing.T) {
	f := linkedFixture(t)
	ctx := t.Context()
	if _, err := f.Snapshot(ctx, f.id, linkTab); err == nil {
		t.Fatal("read during private access")
	}
	s := f.pause(t, false)
	reviewed := f.Reviewed(PolicyDigest(s))
	if _, err := reviewed.Snapshot(ctx, f.id, "tab-999999999"); err == nil {
		t.Fatal("read unshared tab")
	}
	if _, err := reviewed.Navigate(ctx, f.id, linkTab, "https://example.invalid"); err == nil {
		t.Fatal("navigated outside shared origins")
	}
	if _, err := f.AddOrigin(ctx, "http://127.0.0.1:51013"); err == nil {
		t.Fatal("scope widened")
	}
	if _, err := f.SetVisualCapture(ctx, true); err == nil {
		t.Fatal("capture enabled in place")
	}
	if _, err := reviewed.Screenshot(ctx, f.id, linkTab); err == nil {
		t.Fatal("screenshot without capture consent")
	}
	done := make(chan error, 1)
	go func() { _, err := reviewed.Snapshot(ctx, f.id, linkTab); done <- err }()
	call := f.read(t, "snapshot")
	f.respond(t, call.ID, Snapshot{TabID: linkTab, URL: linkSite, Elements: []Element{{Ref: "x-321", Role: "button", Name: "Next"}}})
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "upload.txt")
	if err := os.WriteFile(path, []byte("abc"), 0600); err != nil {
		t.Fatal(err)
	}
	go func() { _, _, err := f.AllowUpload(ctx, path); done <- err }()
	changed := f.read(t, "state")
	if err := <-done; err != nil || len(changed.Session.AllowedUploads) != 1 {
		t.Fatalf("upload registration failed: %v", err)
	}
	if _, err := reviewed.Snapshot(ctx, f.id, linkTab); err == nil {
		t.Fatal("old policy survived changed uploads")
	}
	go func() {
		_, err := f.Reviewed(changed.Policy).Upload(ctx, f.id, linkTab, "x-321", changed.Session.AllowedUploads[0].ID)
		done <- err
	}()
	upload := f.read(t, "upload")
	if bytes.Contains(upload.Params, []byte(dir)) || !bytes.Contains(upload.Params, []byte(`"data":"YWJj"`)) {
		t.Fatalf("upload path or missing data: %s", upload.Params)
	}
	f.respond(t, upload.ID, Snapshot{TabID: linkTab, URL: linkSite})
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	f.pause(t, true)
	if _, err := f.Click(ctx, f.id, linkTab, "x-321"); err == nil {
		t.Fatal("acted while paused")
	}
}

func TestLinkedBrowserNeverReissuesUncertainAction(t *testing.T) {
	for _, reason := range []string{"disconnect", "mismatch", "unshared", "sensitive", "wrong-tab", "ambiguous-focus"} {
		t.Run(reason, func(t *testing.T) {
			f := linkedFixture(t)
			f.pause(t, false)
			done := make(chan error, 1)
			go func() { _, err := f.Click(t.Context(), f.id, linkTab, "x-123"); done <- err }()
			call := f.read(t, "click")
			result := Snapshot{TabID: linkTab, URL: linkSite}
			switch reason {
			case "disconnect":
				_ = f.host.Close()
			case "unshared":
				result.URL = "https://unshared.invalid"
			case "wrong-tab":
				result.TabID = "tab-other1234"
			case "sensitive":
				result.Elements = []Element{{Ref: "secret", Sensitive: true}}
			case "ambiguous-focus":
				result.Elements = []Element{{Ref: "x-321", Focused: true}, {Ref: "x-654", Focused: true}}
			case "mismatch":
				call.ID++
			}
			if reason != "disconnect" {
				f.respond(t, call.ID, result)
			}
			if err := <-done; err == nil || strings.Contains(err.Error(), "secret") {
				t.Fatalf("uncertain action returned %v", err)
			}
			if _, err := f.Click(t.Context(), f.id, linkTab, "x-123"); err == nil {
				t.Fatal("link survived uncertain result")
			}
		})
	}
}

func TestLinkedSitesStayBoundToTheirOwnTabs(t *testing.T) {
	second := Tab{ID: "tab-abcd9999", URL: "http://127.0.0.1:58481"}
	f := linkedFixture(t, second)
	s := f.pause(t, false)
	if !s.allowsTabURL(second.ID, second.URL+"/room") || s.allowsTabURL(linkTab, second.URL) || s.allowsTabURL("unselected", linkSite) {
		t.Fatal("tab and site selection did not match")
	}
	client := f.Reviewed(PolicyDigest(s))
	if _, err := client.Navigate(t.Context(), s.ID, linkTab, second.URL); err == nil || !strings.Contains(err.Error(), "origin") {
		t.Fatalf("first tab could navigate to second origin: %v", err)
	}
	done := make(chan error, 1)
	go func() { _, err := client.Snapshot(t.Context(), s.ID, linkTab); done <- err }()
	call := f.read(t, "snapshot")
	f.respond(t, call.ID, Snapshot{TabID: linkTab, URL: second.URL})
	if err := <-done; err == nil {
		t.Fatal("accepted a different site's observation")
	}
}
