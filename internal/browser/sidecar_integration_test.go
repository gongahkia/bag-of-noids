package browser

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

// TestSidecarManagedBrowserIntegration is intentionally opt-in because it
// launches Chromium. Set HOT_CROSS_BUNS_BROWSER_INTEGRATION=1 to install the pinned
// test runtime in a temporary private state directory, or provide
// HOT_CROSS_BUNS_BROWSER_INTEGRATION_STATE_DIR for a preinstalled runtime.
func TestSidecarManagedBrowserIntegration(t *testing.T) {
	stateDir := os.Getenv("HOT_CROSS_BUNS_BROWSER_INTEGRATION_STATE_DIR")
	if stateDir == "" && os.Getenv("HOT_CROSS_BUNS_BROWSER_INTEGRATION") != "1" {
		t.Skip("set HOT_CROSS_BUNS_BROWSER_INTEGRATION=1 to run Chromium integration")
	}
	if stateDir == "" {
		stateDir = t.TempDir()
	}
	replace := make(chan struct{})
	replaced := make(chan struct{}, 1)
	updateShift := make(chan struct{})
	shiftChanged := make(chan struct{}, 1)
	fixture := http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/":
			_, _ = writer.Write([]byte(`<!doctype html><title>Hot Cross Buns browser fixture</title><button id="change" onclick="document.body.dataset.clicked='yes';this.textContent='clicked'">change</button><script>fetch('/data')</script>`))
		case "/changing":
			_, _ = writer.Write([]byte(`<!doctype html><button id="target">Reserve</button><script>
			fetch('/release').then(() => {
				target.replaceWith(target.cloneNode(true))
				fetch('/replaced')
			})
			</script>`))
		case "/shift":
			_, _ = writer.Write([]byte(`<!doctype html><form><input name="shift" value="Morning"><button type="button">Save shift</button></form><script>
			fetch('/update-shift').then(() => {
				document.forms[0].elements.shift.value = 'Afternoon'
				fetch('/shift-changed')
			})
			</script>`))
		case "/update-shift":
			select {
			case <-updateShift:
			case <-request.Context().Done():
			}
		case "/shift-changed":
			shiftChanged <- struct{}{}
		case "/release":
			select {
			case <-replace:
			case <-request.Context().Done():
			}
		case "/replaced":
			replaced <- struct{}{}
		case "/data":
			_, _ = writer.Write([]byte("ok"))
		case "/access":
			_, _ = writer.Write([]byte(`<!doctype html><title>Access</title><dl><dt>Access token</dt><dd>private-fixture-856</dd></dl>`))
		case "/delivery":
			_, _ = writer.Write([]byte(`<!doctype html><label>Collection<select onchange="
				document.querySelector('output').textContent += this.value + '|'
				if (this.value === 'retired') this.selectedIndex = 0
			"><option value=first>None</option><option value=Port>Quay</option><option value=pier>Port</option>
			<optgroup label=Closed disabled><option value=off>Park</option></optgroup>
			<option value=branch>Library</option><option value=retired>Market</option></select></label><output>Events|</output>`))
		case "/sign-in":
			_, _ = writer.Write([]byte(`<!doctype html><title>Private page</title><p>Private zone SHIELD-637</p><span id="pin">One-time code</span><input aria-labelledby="pin" value="secret-721"><button>Sign in</button>`))
		case "/form":
			_, _ = writer.Write([]byte(`<!doctype html><title>RSVP</title><form action="/submit" method="post"><label>Attendee name <input name="attendee" aria-label="Attendee name"></label><output></output><button>Submit RSVP</button></form><script>document.querySelector('input').addEventListener('input', event => { document.querySelector('output').textContent = 'Attendee: ' + event.target.value })</script>`))
		default:
			http.NotFound(writer, request)
		}
	})
	server := httptest.NewServer(fixture)
	defer server.Close()
	store, err := Open(stateDir)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if status := Runtime(store); !status.Installed {
		installContext, installCancel := context.WithTimeout(context.Background(), 20*time.Minute)
		_, installErr := InstallRuntime(installContext, store)
		installCancel()
		if installErr != nil {
			t.Fatalf("InstallRuntime: %v", installErr)
		}
	}
	session, err := store.Start(StartOptions{VisualCapture: true})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	_, token, err := CreateToken(store, session.ID)
	if err != nil {
		t.Fatalf("CreateToken: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	driver, err := StartSidecar(ctx, SidecarConfig{Store: store, Mode: ModeManaged})
	if err != nil {
		t.Fatalf("StartSidecar: %v", err)
	}
	service, err := NewService(ServiceConfig{Store: store, SessionID: session.ID, Token: token, Driver: driver, Socket: socketPath(store, session.ID)})
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	done := make(chan error, 1)
	go func() { done <- service.Run(ctx) }()
	waitForBrowserSocket(t, socketPath(store, session.ID))
	client, err := NewClient(store, session.ID)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	stopped := false
	t.Cleanup(func() {
		if stopped {
			return
		}
		_, _ = client.Stop(context.Background())
		cancel()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Error("browser service did not stop during cleanup")
		}
	})
	tabs, err := client.CandidateTabs(context.Background())
	if err != nil || len(tabs) != 1 {
		t.Fatalf("CandidateTabs = %#v, %v", tabs, err)
	}
	if _, err := client.SelectTabs(context.Background(), tabs); err != nil {
		t.Fatalf("SelectTabs: %v", err)
	}
	if _, err := client.AddOrigin(context.Background(), server.URL); err != nil {
		t.Fatalf("AddOrigin: %v", err)
	}
	snapshot, err := client.Navigate(context.Background(), session.ID, tabs[0].ID, server.URL)
	if err != nil || snapshot.Title != "Hot Cross Buns browser fixture" || len(snapshot.Elements) == 0 {
		t.Fatalf("Navigate = %#v, %v", snapshot, err)
	}
	var button string
	for _, element := range snapshot.Elements {
		if element.Role == "button" && strings.Contains(element.Name, "change") {
			button = element.Ref
		}
	}
	if button == "" {
		t.Fatalf("snapshot elements = %#v", snapshot.Elements)
	}
	snapshot, err = client.Click(context.Background(), session.ID, tabs[0].ID, button)
	if err != nil || !strings.Contains(snapshot.Text, "clicked") {
		t.Fatalf("Click = %#v, %v", snapshot, err)
	}
	priorRef := snapshot.Elements[0].Ref
	if paused, err := client.SetPaused(context.Background(), true); err != nil || !paused.Paused {
		t.Fatalf("pause = %#v, %v", paused, err)
	}
	if _, err := client.Snapshot(context.Background(), session.ID, tabs[0].ID); err == nil || err.Error() != ErrPaused.Error() {
		t.Fatalf("private snapshot: %v", err)
	}
	if _, err := client.Screenshot(context.Background(), session.ID, tabs[0].ID); err == nil || err.Error() != ErrPaused.Error() {
		t.Fatalf("private screenshot: %v", err)
	}
	if resumed, err := client.SetPaused(context.Background(), false); err != nil || resumed.Paused {
		t.Fatalf("resume = %#v, %v", resumed, err)
	}
	if _, err := client.Click(context.Background(), session.ID, tabs[0].ID, priorRef); err == nil || !strings.Contains(err.Error(), "stale") {
		t.Fatalf("pre-takeover ref was accepted: %v", err)
	}
	fresh, err := client.Snapshot(context.Background(), session.ID, tabs[0].ID)
	if err != nil || len(fresh.Elements) == 0 || fresh.Elements[0].Ref == priorRef || fresh.Elements[0].Ref == button {
		t.Fatalf("snapshot reused a prior ref: %#v, %v", fresh, err)
	}
	if _, err := client.Click(context.Background(), session.ID, tabs[0].ID, button); err == nil || !strings.Contains(err.Error(), "stale") {
		t.Fatalf("old ref revived after fresh snapshot: %v", err)
	}
	capture, err := client.Screenshot(context.Background(), session.ID, tabs[0].ID)
	if err != nil || len(capture.PNG) == 0 || capture.Artifact.Kind != "screenshot" {
		t.Fatalf("Screenshot = %#v, %v", capture, err)
	}
	if _, err := client.Navigate(context.Background(), session.ID, tabs[0].ID, server.URL+"/sign-in"); err == nil || !strings.Contains(err.Error(), "private") {
		t.Fatalf("managed sign-in surfaced as a public page: %v", err)
	}
	if _, err := client.Screenshot(context.Background(), session.ID, tabs[0].ID); err == nil || !strings.Contains(err.Error(), "private") {
		t.Fatalf("managed sign-in allowed capture: %v", err)
	}
	if _, err := client.Navigate(context.Background(), session.ID, tabs[0].ID, server.URL+"/access"); err == nil || !strings.Contains(err.Error(), "private") {
		t.Errorf("managed credential text was not blocked: %v", err)
	}
	if _, err := client.Screenshot(context.Background(), session.ID, tabs[0].ID); err == nil || !strings.Contains(err.Error(), "private") {
		t.Errorf("managed credential text allowed capture: %v", err)
	}
	form, err := client.Navigate(context.Background(), session.ID, tabs[0].ID, server.URL+"/form")
	if err != nil || form.Title != "RSVP" {
		t.Fatalf("Navigate to RSVP form = %#v, %v", form, err)
	}
	var attendee string
	for _, element := range form.Elements {
		if element.Name == "Attendee name" {
			attendee = element.Ref
		}
	}
	if attendee == "" {
		t.Fatalf("RSVP field missing from snapshot: %#v", form.Elements)
	}
	filled, err := client.Fill(context.Background(), session.ID, tabs[0].ID, attendee, "HCB Test")
	if err != nil || !strings.Contains(filled.Text, "Attendee: HCB Test") || !strings.Contains(filled.Text, "Submit RSVP") {
		t.Fatalf("reviewable form after filling = %#v, %v", filled, err)
	}
	changing, err := client.Navigate(context.Background(), session.ID, tabs[0].ID, server.URL+"/changing")
	close(replace)
	if err != nil || len(changing.Elements) != 1 {
		t.Fatalf("changing form: %#v, %v", changing, err)
	}
	select {
	case <-replaced:
	case <-time.After(10 * time.Second):
		t.Fatal("fixture did not replace the button")
	}
	if _, err := client.Click(context.Background(), session.ID, tabs[0].ID, changing.Elements[0].Ref); err == nil || !strings.Contains(err.Error(), "stale") {
		t.Fatalf("replaced button accepted a reviewed reference: %v", err)
	}
	shift, err := client.Navigate(context.Background(), session.ID, tabs[0].ID, server.URL+"/shift")
	close(updateShift)
	if err != nil || len(shift.Elements) != 2 || shift.Elements[1].Name != "Save shift" {
		t.Fatalf("shift form: %#v, %v", shift, err)
	}
	select {
	case <-shiftChanged:
	case <-time.After(10 * time.Second):
		t.Fatal("fixture did not change the field")
	}
	if _, err = client.Click(context.Background(), session.ID, tabs[0].ID, shift.Elements[1].Ref); err == nil || !strings.Contains(err.Error(), "stale") {
		t.Fatalf("approved a form after its field value changed: %v", err)
	}
	current, err := client.Snapshot(context.Background(), session.ID, tabs[0].ID)
	if err != nil || len(current.Elements) != 2 || strings.Contains(current.Text, "Afternoon") {
		t.Fatalf("expected fresh observation without field contents: %v", err)
	}
	if _, err = client.Click(context.Background(), session.ID, tabs[0].ID, current.Elements[1].Ref); err != nil {
		t.Fatalf("unchanged form rejected a fresh reference: %v", err)
	}
	delivery, err := client.Navigate(t.Context(), session.ID, tabs[0].ID, server.URL+"/delivery")
	if err != nil || len(delivery.Elements) != 1 {
		t.Fatalf("delivery choices: %#v, %v", delivery, err)
	}
	for _, bad := range []string{"Port", "off"} {
		if _, err := client.Select(t.Context(), session.ID, tabs[0].ID, delivery.Elements[0].Ref, bad); err == nil {
			t.Errorf("accepted ambiguous or disabled choice %q", bad)
		}
		delivery, err = client.Snapshot(t.Context(), session.ID, tabs[0].ID)
		if err != nil || len(delivery.Elements) != 1 {
			t.Fatalf("delivery state: %#v, %v", delivery, err)
		}
	}
	for _, good := range []string{"Library", "pier"} {
		delivery, err = client.Select(t.Context(), session.ID, tabs[0].ID, delivery.Elements[0].Ref, good)
		if err != nil || len(delivery.Elements) != 1 {
			t.Fatalf("valid choice %q rejected: %#v, %v", good, delivery, err)
		}
	}
	if !strings.HasSuffix(delivery.Text, "Events|branch|pier|") {
		t.Errorf("unexpected selection events: %q", delivery.Text)
	}
	if _, err := client.Select(t.Context(), session.ID, tabs[0].ID, delivery.Elements[0].Ref, "Market"); err == nil || !strings.Contains(err.Error(), "uncertain") {
		t.Errorf("reverted selection reported success: %v", err)
	}
	t.Run("form review", func(t *testing.T) {
		checkManagedFormReview(t, client, session.ID, tabs[0].ID)
	})
	listener, listenErr := net.Listen("tcp6", "[::1]:0")
	if listenErr == nil {
		ipv6Server := httptest.NewUnstartedServer(fixture)
		ipv6Server.Listener = listener
		ipv6Server.Start()
		if _, err := client.AddOrigin(context.Background(), ipv6Server.URL); err != nil {
			ipv6Server.Close()
			t.Fatalf("AddOrigin IPv6: %v", err)
		}
		snapshot, err = client.Navigate(context.Background(), session.ID, tabs[0].ID, ipv6Server.URL)
		ipv6Server.Close()
		if err != nil || snapshot.Title != "Hot Cross Buns browser fixture" {
			t.Fatalf("Navigate IPv6 = %#v, %v", snapshot, err)
		}
	}
	if _, err := client.Stop(context.Background()); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("service: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("browser service did not stop")
	}
	stopped = true
}
