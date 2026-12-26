package tools

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/gongahkia/bag-of-noids/internal/agent"
	noidsbrowser "github.com/gongahkia/bag-of-noids/internal/browser"
)

func TestBrowserSessionToolsExposeOnlyExplicitSession(t *testing.T) {
	if surface := BrowserSessionTools(BrowserSessionOptions{}); len(surface) != 0 {
		t.Fatalf("zero browser session surface = %#v", surface)
	}
	controller := &fakeBrowserController{session: selectedBrowserSession()}
	surface := BrowserSessionTools(BrowserSessionOptions{SessionID: controller.session.ID, Controller: controller})
	if len(surface) != 11 || surface[0].Definition().Name != "browser_tabs" || surface[2].Definition().Name != "browser_screenshot" {
		t.Fatalf("browser session surface = %#v", surface)
	}
}

func TestBrowserSessionToolsRequireFreshApprovalForMutations(t *testing.T) {
	controller := &fakeBrowserController{session: selectedBrowserSession(), snapshot: noidsbrowser.Snapshot{TabID: "tab-1", URL: "https://example.test/start", Title: "start"}}
	var approvals [][]string
	surface := BrowserSessionTools(BrowserSessionOptions{
		SessionID:  controller.session.ID,
		Controller: controller,
		Policy: CommandPolicy{Approve: func(_ context.Context, argv []string) (CommandDecision, error) {
			approvals = append(approvals, append([]string(nil), argv...))
			return CommandAllowAlways, nil
		}},
	})
	navigate := toolNamed(t, surface, "browser_navigate")
	click := toolNamed(t, surface, "browser_click")
	if _, err := navigate.Execute(context.Background(), json.RawMessage(`{"tab_id":"tab-1","url":"https://example.test/next"}`)); err != nil {
		t.Fatalf("navigate: %v", err)
	}
	if _, err := click.Execute(context.Background(), json.RawMessage(`{"tab_id":"tab-1","ref":"e1"}`)); err != nil {
		t.Fatalf("click: %v", err)
	}
	if controller.navigateURL != "https://example.test/next" || controller.clickRef != "e1" {
		t.Fatalf("controller calls = %#v", controller)
	}
	if len(approvals) != 2 || strings.Join(approvals[0], " ") != "browser navigate browser-1234567890 tab-1 https://example.test/next" || strings.Join(approvals[1], " ") != "browser click browser-1234567890 tab-1 e1" {
		t.Fatalf("approvals = %#v", approvals)
	}
}

func TestBrowserSessionToolsFailClosedForOriginAndVisualConsent(t *testing.T) {
	controller := &fakeBrowserController{session: selectedBrowserSession()}
	controller.session.Origins = nil
	controller.session.VisualCapture = false
	surface := BrowserSessionTools(BrowserSessionOptions{SessionID: controller.session.ID, Controller: controller, Policy: CommandPolicy{Approve: allowOnce}})
	if _, err := toolNamed(t, surface, "browser_navigate").Execute(context.Background(), json.RawMessage(`{"tab_id":"tab-1","url":"https://example.test/"}`)); err == nil || !strings.Contains(err.Error(), "not approved") {
		t.Fatalf("unapproved navigation error = %v", err)
	}
	if _, err := toolNamed(t, surface, "browser_screenshot").Execute(context.Background(), json.RawMessage(`{"tab_id":"tab-1"}`)); err == nil || !strings.Contains(err.Error(), "not enabled") {
		t.Fatalf("screenshot without visual consent error = %v", err)
	}
}

func TestBrowserScreenshotCreatesBoundedUntrustedObservation(t *testing.T) {
	controller := &fakeBrowserController{session: selectedBrowserSession(), capture: noidsbrowser.Capture{Artifact: noidsbrowser.Artifact{ID: "artifact-1", SessionID: "browser-1234567890", Kind: "screenshot", Name: "screen.png", Bytes: 3}, PNG: []byte("png")}}
	tool := toolNamed(t, BrowserSessionTools(BrowserSessionOptions{SessionID: controller.session.ID, Controller: controller}), "browser_screenshot")
	result, err := tool.Execute(context.Background(), json.RawMessage(`{"tab_id":"tab-1"}`))
	if err != nil {
		t.Fatalf("screenshot: %v", err)
	}
	if !strings.Contains(result.Content, `"kind":"screenshot"`) || len(result.Observations) != 1 || len(result.Observations[0].Images) != 1 || string(result.Observations[0].Images[0].Data) != "png" {
		t.Fatalf("screenshot result = %#v", result)
	}
	saved := map[string]string{}
	tool = toolNamed(t, BrowserSessionTools(BrowserSessionOptions{SessionID: controller.session.ID, Controller: controller, Save: func(path string, png []byte) error { saved[path] = string(png); return nil }}), "browser_screenshot")
	if result, err = tool.Execute(context.Background(), json.RawMessage(`{"tab_id":"tab-1","save_as":"order.png"}`)); err != nil || saved["order.png"] != "png" || !strings.Contains(result.Content, `"saved_file":"order.png"`) {
		t.Fatalf("saved %v, result %s, error %v", saved, result.Content, err)
	}
	if _, err = tool.Execute(context.Background(), json.RawMessage(`{"tab_id":"tab-1","save_as":"order.sh"}`)); err == nil {
		t.Fatal("saved a picture under another file type")
	}
}

func TestBrowserUploadAndSensitiveFillRemainControllerBounded(t *testing.T) {
	controller := &fakeBrowserController{session: selectedBrowserSession(), fillErr: errors.New("browser refuses password and autocomplete-sensitive fields")}
	surface := BrowserSessionTools(BrowserSessionOptions{SessionID: controller.session.ID, Controller: controller, Policy: CommandPolicy{Approve: allowOnce}})
	if _, err := toolNamed(t, surface, "browser_fill").Execute(context.Background(), json.RawMessage(`{"tab_id":"tab-1","ref":"password","value":"secret"}`)); err == nil || !strings.Contains(err.Error(), "refuses password") {
		t.Fatalf("sensitive fill error = %v", err)
	}
	if _, err := toolNamed(t, surface, "browser_upload").Execute(context.Background(), json.RawMessage(`{"tab_id":"tab-1","ref":"file","upload_id":"../../secret"}`)); err == nil || !strings.Contains(err.Error(), "upload id") {
		t.Fatalf("invalid upload id error = %v", err)
	}
}

func selectedBrowserSession() noidsbrowser.Session {
	return noidsbrowser.Session{ID: "browser-1234567890", State: noidsbrowser.StateRunning, Mode: noidsbrowser.ModeManaged, VisualCapture: true, SelectedTabs: []noidsbrowser.Tab{{ID: "tab-1", URL: "https://example.test/start"}}, Origins: []noidsbrowser.Origin{{URL: "https://example.test:443"}}}
}

func toolNamed(t *testing.T, surface []agent.Tool, name string) agent.Tool {
	t.Helper()
	for _, tool := range surface {
		if tool.Definition().Name == name {
			return tool
		}
	}
	t.Fatalf("tool %q not found", name)
	return nil
}

type fakeBrowserController struct {
	session     noidsbrowser.Session
	snapshot    noidsbrowser.Snapshot
	capture     noidsbrowser.Capture
	navigateURL string
	clickRef    string
	fillErr     error
}

func (f *fakeBrowserController) Session(context.Context, string) (noidsbrowser.Session, error) {
	return f.session, nil
}
func (f *fakeBrowserController) Tabs(context.Context, string) ([]noidsbrowser.Tab, error) {
	return append([]noidsbrowser.Tab(nil), f.session.SelectedTabs...), nil
}
func (f *fakeBrowserController) Snapshot(context.Context, string, string) (noidsbrowser.Snapshot, error) {
	return f.snapshot, nil
}
func (f *fakeBrowserController) Screenshot(context.Context, string, string) (noidsbrowser.Capture, error) {
	return f.capture, nil
}
func (f *fakeBrowserController) Navigate(_ context.Context, _ string, _ string, value string) (noidsbrowser.Snapshot, error) {
	f.navigateURL = value
	return f.snapshot, nil
}
func (f *fakeBrowserController) Click(_ context.Context, _ string, _ string, ref string) (noidsbrowser.Snapshot, error) {
	f.clickRef = ref
	return f.snapshot, nil
}
func (f *fakeBrowserController) Fill(context.Context, string, string, string, string) (noidsbrowser.Snapshot, error) {
	return f.snapshot, f.fillErr
}
func (f *fakeBrowserController) Select(context.Context, string, string, string, string) (noidsbrowser.Snapshot, error) {
	return f.snapshot, nil
}
func (f *fakeBrowserController) Press(context.Context, string, string, string) (noidsbrowser.Snapshot, error) {
	return f.snapshot, nil
}
func (f *fakeBrowserController) Download(context.Context, string, string, string) (noidsbrowser.Artifact, error) {
	return noidsbrowser.Artifact{}, nil
}
func (f *fakeBrowserController) Upload(context.Context, string, string, string, string) (noidsbrowser.Snapshot, error) {
	return f.snapshot, nil
}

func TestTextOnlyBrowserSurfaceRetainsReferencesAndReviewsWithoutImages(t *testing.T) {
	controller := &fakeBrowserController{session: selectedBrowserSession()}
	surface := BrowserSessionTools(BrowserSessionOptions{SessionID: controller.session.ID, Controller: controller, TextOnly: true})
	if len(surface) != 10 {
		t.Fatalf("text browser tool count: %d", len(surface))
	}
	names := map[string]bool{}
	for _, tool := range surface {
		names[tool.Definition().Name] = true
	}
	if names["browser_screenshot"] || !names["browser_snapshot"] || !names["browser_click"] {
		t.Fatal("incorrect text-only browser surface", names)
	}
	if _, err := toolNamed(t, surface, "browser_click").Execute(context.Background(), json.RawMessage(`{"tab_id":"tab-1","ref":"e1"}`)); err == nil {
		t.Fatal("text-only model bypassed mutation approval")
	}
	if controller.clickRef != "" {
		t.Fatal("denied click reached browser")
	}
}

type changingBrowser struct {
	*fakeBrowserController
	reads int
}

func (b *changingBrowser) Snapshot(context.Context, string, string) (noidsbrowser.Snapshot, error) {
	b.reads++
	snapshot := noidsbrowser.Snapshot{TabID: "tab-1", Text: "Fetching details"}
	if b.reads == 2 {
		snapshot.Elements = []noidsbrowser.Element{{Name: "Pickup ready", Ref: "fresh-2"}}
	}
	return snapshot, nil
}

func TestBrowserWaitReadsFreshEvidenceAndCancels(t *testing.T) {
	controller := &changingBrowser{fakeBrowserController: &fakeBrowserController{session: selectedBrowserSession()}}
	read := toolNamed(t, BrowserSessionTools(BrowserSessionOptions{SessionID: controller.session.ID, Controller: controller}), "browser_snapshot")
	args := json.RawMessage(`{"tab_id":"tab-1","wait_for":"pickup ready"}`)
	value, err := read.Execute(context.Background(), args)
	if err != nil || controller.reads != 2 || !strings.Contains(value.Content, "fresh-2") {
		t.Fatalf("read %d times, result=%s err=%v", controller.reads, value.Content, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err = read.Execute(ctx, args); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled wait: %v", err)
	}
	if _, err = read.Execute(context.Background(), json.RawMessage(`{"tab_id":"tab-1","wait_for":" "}`)); err == nil {
		t.Fatal("empty wait accepted")
	}
}

func TestReadingAnUnchangedPageAgainSaysSo(t *testing.T) {
	controller := &fakeBrowserController{session: selectedBrowserSession()}
	read := toolNamed(t, BrowserSessionTools(BrowserSessionOptions{SessionID: controller.session.ID, Controller: controller}), "browser_snapshot")
	for i, again := range []bool{false, true} {
		value, err := read.Execute(context.Background(), json.RawMessage(`{"tab_id":"tab-1"}`))
		if err != nil || strings.Contains(value.Content, "Nothing has changed") != again {
			t.Fatalf("look %d: %s %v", i+1, value.Content, err)
		}
	}
}

func TestBrowserExtensionCaptureAndKeysRequireSpecificConsent(t *testing.T) {
	controller := &fakeBrowserController{session: selectedBrowserSession()}
	controller.session.Mode = noidsbrowser.ModeExtension
	reviews := 0
	surface := BrowserSessionTools(BrowserSessionOptions{SessionID: controller.session.ID, Controller: controller, Policy: CommandPolicy{
		Approve: func(_ context.Context, argv []string) (CommandDecision, error) {
			reviews++
			if argv[1] != "screenshot" && argv[1] != "press" {
				t.Errorf("unexpected %v", argv)
			}
			return CommandDeny, nil
		},
	}})
	for _, args := range []string{`{"tab_id":"tab-1","key":"Control+T"}`, `{"tab_id":"tab-1","key":"a"}`} {
		if _, err := toolNamed(t, surface, "browser_press").Execute(context.Background(), json.RawMessage(args)); err == nil {
			t.Fatal("unsafe key allowed")
		}
	}
	if reviews != 0 {
		t.Fatalf("reviewed unsafe keys: %d", reviews)
	}
	if _, err := toolNamed(t, surface, "browser_screenshot").Execute(context.Background(), json.RawMessage(`{"tab_id":"tab-1"}`)); err == nil {
		t.Fatal("unapproved screenshot")
	}
	if _, err := toolNamed(t, surface, "browser_press").Execute(context.Background(), json.RawMessage(`{"tab_id":"tab-1","key":"PageDown"}`)); err == nil {
		t.Fatal("unapproved scroll")
	}
	if reviews != 2 {
		t.Fatalf("reviews=%d", reviews)
	}
}

func TestBrowserTabsShowRegisteredUploadsOnly(t *testing.T) {
	controller := &fakeBrowserController{session: selectedBrowserSession()}
	tool := toolNamed(t, BrowserSessionTools(BrowserSessionOptions{SessionID: controller.session.ID, Controller: controller}), "browser_tabs")
	result, err := tool.Execute(context.Background(), json.RawMessage("{}"))
	if err != nil || strings.Contains(result.Content, "uploads") {
		t.Fatalf("unregistered upload: %v %v", result, err)
	}
	controller.session.AllowedUploads = []noidsbrowser.Upload{{ID: "transfer-75425", Name: "itinerary.csv"}}
	result, err = tool.Execute(context.Background(), json.RawMessage("{}"))
	if err != nil || !strings.Contains(result.Content, `"uploads":[{"id":"transfer-75425","name":"itinerary.csv"}]`) {
		t.Fatalf("missing upload reference: %v %v", result, err)
	}
}

func TestBrowserReviewShowsCompleteValueAndOmitsItFromActivity(t *testing.T) {
	controller := &fakeBrowserController{session: selectedBrowserSession()}
	var approvals [][]string
	var history []agent.Event
	surface := BrowserSessionTools(BrowserSessionOptions{
		SessionID: controller.session.ID, Controller: controller, Policy: CommandPolicy{
			Approve: func(_ context.Context, argv []string) (CommandDecision, error) {
				approvals = append(approvals, argv)
				return CommandDeny, nil
			},
			OnEvent: func(event agent.Event) { history = append(history, event) },
		},
	})
	fill := toolNamed(t, surface, "browser_fill")
	text := strings.Repeat("Café ", 150) + "hand to Juniper-413\nSecond line."
	data, _ := json.Marshal(map[string]string{"tab_id": "tab-1", "ref": "e1", "value": text})
	if _, err := fill.Execute(t.Context(), data); err == nil || len(approvals) != 1 {
		t.Fatal("expected a single decline")
	}
	if !strings.Contains(approvals[0][4], "Juniper-413") || !strings.Contains(approvals[0][4], "Second line.") {
		t.Fatal("the intended effect was truncated before review")
	}
	if len(history) != 2 {
		t.Fatal("missing activity")
	}
	for _, event := range history {
		if strings.Contains(event.Text+strings.Join(event.Argv, " "), "Café") {
			t.Fatal("approval activity contains form contents")
		}
	}
	for _, secret := range []string{"Authorization: Bearer fixture-123", "password=fixture-only", "https://example.test/redirect?access_token=fixture-18", "https://user:private@example.test/"} {
		data, _ := json.Marshal(map[string]string{"tab_id": "tab-1", "ref": "e1", "value": secret})
		if _, err := fill.Execute(t.Context(), data); err == nil || len(approvals) != 1 || len(history) != 2 {
			t.Fatal("a credential-like value entered the approval channel")
		}
	}
	if _, err := toolNamed(t, surface, "browser_navigate").Execute(t.Context(), json.RawMessage(`{"tab_id":"tab-1","url":"https://example.test/callback?code=fixture-1"}`)); err == nil || len(approvals) != 1 {
		t.Fatal("an authorization code entered the approval channel")
	}
}

// signingBrowser stands in for the paired extension's controller. Its
// sign-in gets only the session and tab: the password is added later by the
// local web host, so nothing here can carry it.
type signingBrowser struct {
	fakeBrowserController
	signedTab string
}

func (f *signingBrowser) SignIn(_ context.Context, _ string, tabID string) (noidsbrowser.Snapshot, error) {
	f.signedTab = tabID
	return f.snapshot, nil
}

func TestBrowserSignInAsksFirstAndNeverCarriesThePassword(t *testing.T) {
	controller := &signingBrowser{fakeBrowserController: fakeBrowserController{session: selectedBrowserSession(), snapshot: noidsbrowser.Snapshot{TabID: "tab-1", URL: "https://example.test:443", Text: "Your orders"}}}
	controller.session.Mode = noidsbrowser.ModeExtension
	var approvals [][]string
	decision := CommandDeny
	surface := BrowserSessionTools(BrowserSessionOptions{SessionID: controller.session.ID, Controller: controller, Policy: CommandPolicy{
		Approve: func(_ context.Context, argv []string) (CommandDecision, error) {
			approvals = append(approvals, append([]string(nil), argv...))
			return decision, nil
		},
	}})
	signIn := toolNamed(t, surface, "browser_sign_in")
	if strings.Contains(string(signIn.Definition().Parameters), "password\"") || strings.Contains(string(signIn.Definition().Parameters), "username") {
		t.Fatalf("sign-in accepts credentials from the model: %s", signIn.Definition().Parameters)
	}
	if _, err := signIn.Execute(context.Background(), json.RawMessage(`{"tab_id":"tab-1","password":"x"}`)); err == nil {
		t.Fatal("sign-in accepted a model-supplied password")
	}
	if _, err := signIn.Execute(context.Background(), json.RawMessage(`{"tab_id":"tab-1"}`)); err == nil || controller.signedTab != "" {
		t.Fatalf("declined sign-in ran: %v", err)
	}
	decision = CommandAllowOnce
	result, err := signIn.Execute(context.Background(), json.RawMessage(`{"tab_id":"tab-1"}`))
	if err != nil || controller.signedTab != "tab-1" || !strings.Contains(result.Content, "Your orders") {
		t.Fatalf("sign-in = %#v, %v", result, err)
	}
	if len(approvals) != 2 || strings.Join(approvals[1], " ") != "browser sign_in browser-1234567890 tab-1 saved" {
		t.Fatalf("approvals = %#v", approvals)
	}

	// A browser Noids launched itself, or a controller without sign-in, refuses before asking.
	controller.session.Mode = noidsbrowser.ModeManaged
	if _, err := signIn.Execute(context.Background(), json.RawMessage(`{"tab_id":"tab-1"}`)); !errors.Is(err, noidsbrowser.ErrSignInUnavailable) {
		t.Fatalf("managed sign-in error = %v", err)
	}
	plain := &fakeBrowserController{session: controller.session}
	plain.session.Mode = noidsbrowser.ModeExtension
	other := toolNamed(t, BrowserSessionTools(BrowserSessionOptions{SessionID: plain.session.ID, Controller: plain, Policy: CommandPolicy{Approve: allowOnce}}), "browser_sign_in")
	if _, err := other.Execute(context.Background(), json.RawMessage(`{"tab_id":"tab-1"}`)); !errors.Is(err, noidsbrowser.ErrSignInUnavailable) {
		t.Fatalf("plain controller sign-in error = %v", err)
	}
	if len(approvals) != 2 {
		t.Fatalf("asked before refusing: %#v", approvals)
	}
}
