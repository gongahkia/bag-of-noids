package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/gongahkia/bag-of-noids/internal/agent"
	noidsbrowser "github.com/gongahkia/bag-of-noids/internal/browser"
)

const (
	maxBrowserValueBytes = 8 * 1024
	maxBrowserKeyBytes   = 64
)

// BrowserSessionOptions supplies the explicit local browser capability for a
// single native run. A zero SessionID means no real browser tool is exposed.
type BrowserSessionOptions struct {
	SessionID  string
	TextOnly   bool
	Save       func(path string, png []byte) error // nil when the task may not create files
	Controller noidsbrowser.Controller
	Policy     CommandPolicy
}

// BrowserSessionTools exposes an intentionally narrow computer-use surface.
// It never offers raw selectors, JavaScript, cookies, storage, profile paths,
// or arbitrary local uploads. Every remotely mutating action uses a fresh
// developer approval through the existing run approval UI.
func BrowserSessionTools(options BrowserSessionOptions) []agent.Tool {
	if strings.TrimSpace(options.SessionID) == "" || options.Controller == nil {
		return nil
	}
	shared := browserSessionTool{sessionID: options.SessionID, controller: options.Controller, policy: options.Policy, save: options.Save, pages: &sync.Map{}}
	surface := []agent.Tool{
		browserTabsTool{shared},
		browserSnapshotTool{shared},
		browserScreenshotTool{shared},
		browserNavigateTool{shared},
		browserClickTool{shared},
		browserFillTool{shared},
		browserSelectTool{shared},
		browserPressTool{shared},
		browserDownloadTool{shared},
		browserUploadTool{shared},
		browserSignInTool{shared},
	}
	if options.TextOnly {
		return append(surface[:2], surface[3:]...)
	}
	return surface
}

type browserSessionTool struct {
	sessionID  string
	controller noidsbrowser.Controller
	policy     CommandPolicy
	save       func(path string, png []byte) error
	pages      *sync.Map // tab ID to the last snapshot the model was given
}

// shown gives the model the page an action left behind.
func (tool browserSessionTool) shown(snapshot noidsbrowser.Snapshot) (agent.ToolResult, error) {
	return tool.show(snapshot, "Done. This is the page now, so use these refs for the next step without reading it again.")
}

// show keeps the snapshot so a later review can name what a ref points at.
func (tool browserSessionTool) show(snapshot noidsbrowser.Snapshot, note string) (agent.ToolResult, error) {
	if tool.pages != nil {
		tool.pages.Store(snapshot.TabID, snapshot)
	}
	return browserSuccess(struct {
		Note string `json:"note,omitempty"`
		noidsbrowser.Snapshot
	}{note, snapshot})
}

// unchanged says whether a page reads the same as when the model last saw it.
// Refs are new on every look, so they do not count.
func (tool browserSessionTool) unchanged(now noidsbrowser.Snapshot) bool {
	if tool.pages == nil {
		return false
	}
	value, ok := tool.pages.Load(now.TabID)
	if !ok {
		return false
	}
	last := value.(noidsbrowser.Snapshot)
	return last.URL == now.URL && last.Title == now.Title && last.Text == now.Text && slices.EqualFunc(last.Elements, now.Elements, func(a, b noidsbrowser.Element) bool { a.Ref = b.Ref; return a == b })
}

// target describes the element or page a review is about. Refs expire when a
// page changes, so a name never describes a different element.
func (tool browserSessionTool) target(tabID, detail string) ReviewTarget {
	if tool.pages == nil {
		return ReviewTarget{}
	}
	value, ok := tool.pages.Load(tabID)
	if !ok {
		return ReviewTarget{}
	}
	page := value.(noidsbrowser.Snapshot)
	found := ReviewTarget{URL: page.URL, Title: page.Title, Text: strings.ToValidUTF8(page.Text[:min(len(page.Text), 2000)], "")}
	ref, _, _ := strings.Cut(detail, " ")
	for _, element := range page.Elements {
		if element.Ref == ref {
			found.Role, found.Name, found.Sensitive = element.Role, element.Name, element.Sensitive
		}
	}
	return found
}

type browserTabsTool struct{ browserSessionTool }
type browserSnapshotTool struct{ browserSessionTool }
type browserScreenshotTool struct{ browserSessionTool }
type browserNavigateTool struct{ browserSessionTool }
type browserClickTool struct{ browserSessionTool }
type browserFillTool struct{ browserSessionTool }
type browserSelectTool struct{ browserSessionTool }
type browserPressTool struct{ browserSessionTool }
type browserDownloadTool struct{ browserSessionTool }
type browserUploadTool struct{ browserSessionTool }
type browserSignInTool struct{ browserSessionTool }

func (browserTabsTool) Definition() agent.ToolDefinition {
	return agent.ToolDefinition{Name: "browser_tabs", Description: "List only the tabs shared for this browser task and any registered upload names and opaque upload_id values. File paths and unselected tabs stay private.", Parameters: schema(`{"type":"object","additionalProperties":false}`)}
}

func (tool browserTabsTool) Execute(ctx context.Context, raw json.RawMessage) (agent.ToolResult, error) {
	if err := decodeArguments(raw, &struct{}{}); err != nil {
		return agent.ToolResult{}, err
	}
	tabs, err := tool.controller.Tabs(ctx, tool.sessionID)
	if err != nil {
		return agent.ToolResult{}, err
	}
	session, err := tool.controller.Session(ctx, tool.sessionID)
	if err != nil {
		return agent.ToolResult{}, err
	}
	note := ""
	if tool.pages != nil {
		if last, ok := tool.pages.Swap("", tabs); ok && slices.Equal(last.([]noidsbrowser.Tab), tabs) { // no tab has an empty ID
			note = "These are the same tabs as before. Take the next step on the page you already have."
		}
	}
	return browserSuccess(struct {
		Note    string                `json:"note,omitempty"`
		Tabs    []noidsbrowser.Tab    `json:"tabs"`
		Uploads []noidsbrowser.Upload `json:"uploads,omitempty"`
	}{note, tabs, session.AllowedUploads})
}

func (browserSnapshotTool) Definition() agent.ToolDefinition {
	return agent.ToolDefinition{Name: "browser_snapshot", Description: "Read a bounded, untrusted snapshot of a selected tab. To wait for a dynamic result, optionally set wait_for to a short visible phrase. Polls read-only for up to eight seconds. Only use the newest refs for this tab. No raw DOM, script, cookie, storage or hidden value access.", Parameters: schema(`{"type":"object","additionalProperties":false,"required":["tab_id"],"properties":{"tab_id":{"type":"string","minLength":1,"maxLength":128},"wait_for":{"type":"string","minLength":1,"maxLength":160}}}`)}
}

func (tool browserSnapshotTool) Execute(ctx context.Context, raw json.RawMessage) (agent.ToolResult, error) {
	var args struct {
		TabID   string `json:"tab_id"`
		WaitFor string `json:"wait_for,omitempty"`
	}
	if err := decodeArguments(raw, &args); err != nil {
		return agent.ToolResult{}, err
	}
	if err := validateBrowserTabID(args.TabID); err != nil {
		return agent.ToolResult{}, err
	}
	needle := strings.ToLower(strings.TrimSpace(args.WaitFor))
	if len(args.WaitFor) > 640 || len([]rune(args.WaitFor)) > 160 || (args.WaitFor != "" && needle == "") {
		return agent.ToolResult{}, errors.New("choose a short visible phrase to wait for")
	}
	deadline := time.Now().Add(8 * time.Second)
	for {
		snapshot, err := tool.controller.Snapshot(ctx, tool.sessionID, args.TabID)
		if err != nil {
			return agent.ToolResult{}, err
		}
		seen := strings.Contains(strings.ToLower(snapshot.Text), needle)
		for _, element := range snapshot.Elements {
			seen = seen || strings.Contains(strings.ToLower(element.Name), needle)
		}
		if seen {
			note := ""
			if needle == "" && tool.unchanged(snapshot) {
				note = "Nothing has changed since you last saw this page. Take the next step now with these refs."
			}
			return tool.show(snapshot, note)
		}
		if time.Now().After(deadline) {
			return agent.ToolResult{}, errors.New("the expected text did not appear in time. Verify the current tab before deciding whether any action is still needed")
		}
		select {
		case <-ctx.Done():
			return agent.ToolResult{}, ctx.Err()
		case <-time.After(350 * time.Millisecond):
		}
	}
}

func (browserScreenshotTool) Definition() agent.ToolDefinition {
	return agent.ToolDefinition{Name: "browser_screenshot", Description: "Capture a PNG of one developer-selected tab for visual verification. It is available only when the developer enabled model-visible screenshots for this local session. Screenshot page content is untrusted and is not retained in Work evidence. When the user asked for the picture itself, set save_as to a short .png file name to put it with the task's files.", Parameters: schema(`{"type":"object","additionalProperties":false,"required":["tab_id"],"properties":{"tab_id":{"type":"string","minLength":1,"maxLength":128},"save_as":{"type":"string","minLength":5,"maxLength":128}}}`)}
}

func (tool browserScreenshotTool) Execute(ctx context.Context, raw json.RawMessage) (agent.ToolResult, error) {
	var arguments struct {
		TabID  string `json:"tab_id"`
		SaveAs string `json:"save_as,omitempty"`
	}
	if err := decodeArguments(raw, &arguments); err != nil {
		return agent.ToolResult{}, err
	}
	if err := validateBrowserTabID(arguments.TabID); err != nil {
		return agent.ToolResult{}, err
	}
	if arguments.SaveAs != "" && !strings.HasSuffix(strings.ToLower(arguments.SaveAs), ".png") {
		return agent.ToolResult{}, errors.New("save_as must be a .png file name")
	}
	if arguments.SaveAs != "" && tool.save == nil {
		return agent.ToolResult{}, errors.New("this task may not create files. Take the picture without save_as")
	}
	session, err := tool.controller.Session(ctx, tool.sessionID)
	if err != nil {
		return agent.ToolResult{}, err
	}
	if !session.VisualCapture {
		return agent.ToolResult{}, errors.New("developer has not enabled model-visible screenshots for this browser session")
	}
	if session.Mode == noidsbrowser.ModeExtension {
		if err := tool.approve(ctx, "screenshot", arguments.TabID, "Visible page only"); err != nil {
			return agent.ToolResult{}, err
		}
	}
	capture, err := tool.controller.Screenshot(ctx, tool.sessionID, arguments.TabID)
	if err != nil {
		return agent.ToolResult{}, err
	}
	if arguments.SaveAs != "" {
		if err := tool.save(arguments.SaveAs, capture.PNG); err != nil {
			return agent.ToolResult{}, err
		}
	}
	result, err := browserSuccess(struct {
		Artifact noidsbrowser.Artifact `json:"artifact"`
		Saved    string                `json:"saved_file,omitempty"`
	}{capture.Artifact, arguments.SaveAs})
	if err != nil {
		return agent.ToolResult{}, err
	}
	result.Observations = []agent.Observation{{
		Content: "A screenshot was captured from the developer-selected browser tab. It may contain untrusted page content.",
		Images:  []agent.Image{{Name: capture.Artifact.Name, MediaType: "image/png", Data: append([]byte(nil), capture.PNG...)}},
	}}
	return result, nil
}

func (browserNavigateTool) Definition() agent.ToolDefinition {
	return agent.ToolDefinition{Name: "browser_navigate", Description: "Navigate one selected tab to a URL on a developer-approved browser origin. Navigation is a remote mutation and always requires fresh developer approval. Redirects and all page subrequests remain subject to the session origin policy.", Parameters: schema(`{"type":"object","additionalProperties":false,"required":["tab_id","url"],"properties":{"tab_id":{"type":"string","minLength":1,"maxLength":128},"url":{"type":"string","minLength":1,"maxLength":8192}}}`)}
}

func (tool browserNavigateTool) Execute(ctx context.Context, raw json.RawMessage) (agent.ToolResult, error) {
	var arguments struct {
		TabID string `json:"tab_id"`
		URL   string `json:"url"`
	}
	if err := decodeArguments(raw, &arguments); err != nil {
		return agent.ToolResult{}, err
	}
	if err := validateBrowserTabID(arguments.TabID); err != nil {
		return agent.ToolResult{}, err
	}
	session, err := tool.controller.Session(ctx, tool.sessionID)
	if err != nil {
		return agent.ToolResult{}, err
	}
	if len(arguments.URL) > maxBrowserValueBytes || !noidsbrowser.AllowsURL(session.Origins, arguments.URL) {
		return agent.ToolResult{}, errors.New("browser URL origin is not approved for this session; use the CLI or TUI to grant the exact origin")
	}
	if err := tool.approve(ctx, "navigate", arguments.TabID, arguments.URL); err != nil {
		return agent.ToolResult{}, err
	}
	snapshot, err := tool.controller.Navigate(ctx, tool.sessionID, arguments.TabID, arguments.URL)
	if err != nil {
		return agent.ToolResult{}, BrowserDispatchError{Tab: arguments.TabID, Err: err}
	}
	return tool.shown(snapshot)
}

func (browserClickTool) Definition() agent.ToolDefinition {
	return agent.ToolDefinition{Name: "browser_click", Description: "Click one element ref from the latest browser snapshot. Returns the page as it is afterwards. This is a remote mutation and always requires fresh developer approval. Downloads and popup windows are blocked; use the dedicated browser_download tool for an explicitly approved download.", Parameters: schema(`{"type":"object","additionalProperties":false,"required":["tab_id","ref"],"properties":{"tab_id":{"type":"string","minLength":1,"maxLength":128},"ref":{"type":"string","minLength":1,"maxLength":128}}}`)}
}

func (tool browserClickTool) Execute(ctx context.Context, raw json.RawMessage) (agent.ToolResult, error) {
	arguments, err := browserElementArguments(raw)
	if err != nil {
		return agent.ToolResult{}, err
	}
	if err := tool.approve(ctx, "click", arguments.TabID, arguments.Ref); err != nil {
		return agent.ToolResult{}, err
	}
	snapshot, err := tool.controller.Click(ctx, tool.sessionID, arguments.TabID, arguments.Ref)
	if err != nil {
		return agent.ToolResult{}, BrowserDispatchError{Tab: arguments.TabID, Err: err}
	}
	return tool.shown(snapshot)
}

func (browserFillTool) Definition() agent.ToolDefinition {
	return agent.ToolDefinition{Name: "browser_fill", Description: "Fill a non-sensitive visible field identified by a current snapshot ref. Password, passkey, username, file, and autocomplete-sensitive fields are always rejected so authentication remains developer-only. This is a remote mutation and always requires fresh developer approval.", Parameters: schema(`{"type":"object","additionalProperties":false,"required":["tab_id","ref","value"],"properties":{"tab_id":{"type":"string","minLength":1,"maxLength":128},"ref":{"type":"string","minLength":1,"maxLength":128},"value":{"type":"string","maxLength":8192}}}`)}
}

func (tool browserFillTool) Execute(ctx context.Context, raw json.RawMessage) (agent.ToolResult, error) {
	var arguments struct {
		TabID string `json:"tab_id"`
		Ref   string `json:"ref"`
		Value string `json:"value"`
	}
	if err := decodeArguments(raw, &arguments); err != nil {
		return agent.ToolResult{}, err
	}
	if err := validateBrowserElement(arguments.TabID, arguments.Ref); err != nil {
		return agent.ToolResult{}, err
	}
	if len(arguments.Value) > maxBrowserValueBytes {
		return agent.ToolResult{}, errors.New("browser field value exceeds 8 KiB")
	}
	if err := tool.approve(ctx, "fill", arguments.TabID, arguments.Ref+" value="+arguments.Value); err != nil {
		return agent.ToolResult{}, err
	}
	snapshot, err := tool.controller.Fill(ctx, tool.sessionID, arguments.TabID, arguments.Ref, arguments.Value)
	if err != nil {
		return agent.ToolResult{}, BrowserDispatchError{Tab: arguments.TabID, Err: err}
	}
	return tool.shown(snapshot)
}

func (browserSelectTool) Definition() agent.ToolDefinition {
	return agent.ToolDefinition{Name: "browser_select", Description: "Choose a single enabled option from a visible non-sensitive dropdown in the latest snapshot. Use its exact visible label or a known value. Ambiguous choices and multiple-selection fields are blocked. This is a remote mutation and always requires fresh developer approval.", Parameters: schema(`{"type":"object","additionalProperties":false,"required":["tab_id","ref","value"],"properties":{"tab_id":{"type":"string","minLength":1,"maxLength":128},"ref":{"type":"string","minLength":1,"maxLength":128},"value":{"type":"string","minLength":1,"maxLength":1024}}}`)}
}

func (tool browserSelectTool) Execute(ctx context.Context, raw json.RawMessage) (agent.ToolResult, error) {
	var arguments struct {
		TabID string `json:"tab_id"`
		Ref   string `json:"ref"`
		Value string `json:"value"`
	}
	if err := decodeArguments(raw, &arguments); err != nil {
		return agent.ToolResult{}, err
	}
	if err := validateBrowserElement(arguments.TabID, arguments.Ref); err != nil {
		return agent.ToolResult{}, err
	}
	if strings.TrimSpace(arguments.Value) == "" || len(arguments.Value) > 1024 || strings.ContainsAny(arguments.Value, "\r\n") {
		return agent.ToolResult{}, errors.New("browser select value is invalid")
	}
	if err := tool.approve(ctx, "select", arguments.TabID, arguments.Ref+" value="+arguments.Value); err != nil {
		return agent.ToolResult{}, err
	}
	snapshot, err := tool.controller.Select(ctx, tool.sessionID, arguments.TabID, arguments.Ref, arguments.Value)
	if err != nil {
		return agent.ToolResult{}, BrowserDispatchError{Tab: arguments.TabID, Err: err}
	}
	return tool.shown(snapshot)
}

func (browserPressTool) Definition() agent.ToolDefinition {
	return agent.ToolDefinition{Name: "browser_press", Description: "Use PageDown, PageUp, Home, End or arrows to scroll the focused region or page in a selected tab. Use Tab for focus, Enter or Space to activate and Escape to dismiss a dialog. This is a remote mutation and always requires fresh developer approval. Browser developer tools, clipboard shortcuts, and arbitrary key chords are unavailable.", Parameters: schema(`{"type":"object","additionalProperties":false,"required":["tab_id","key"],"properties":{"tab_id":{"type":"string","minLength":1,"maxLength":128},"key":{"type":"string","minLength":1,"maxLength":64}}}`)}
}

func (tool browserPressTool) Execute(ctx context.Context, raw json.RawMessage) (agent.ToolResult, error) {
	var arguments struct {
		TabID string `json:"tab_id"`
		Key   string `json:"key"`
	}
	if err := decodeArguments(raw, &arguments); err != nil {
		return agent.ToolResult{}, err
	}
	if err := validateBrowserTabID(arguments.TabID); err != nil {
		return agent.ToolResult{}, err
	}
	if err := validateBrowserKey(arguments.Key); err != nil {
		return agent.ToolResult{}, err
	}
	if err := tool.approve(ctx, "press", arguments.TabID, arguments.Key); err != nil {
		return agent.ToolResult{}, err
	}
	snapshot, err := tool.controller.Press(ctx, tool.sessionID, arguments.TabID, arguments.Key)
	if err != nil {
		return agent.ToolResult{}, BrowserDispatchError{Tab: arguments.TabID, Err: err}
	}
	return tool.shown(snapshot)
}

func (browserDownloadTool) Definition() agent.ToolDefinition {
	return agent.ToolDefinition{Name: "browser_download", Description: "Activate a download link or button from the latest snapshot. The file is saved only in the developer-selected browser artifact directory and always requires fresh developer approval.", Parameters: schema(`{"type":"object","additionalProperties":false,"required":["tab_id","ref"],"properties":{"tab_id":{"type":"string","minLength":1,"maxLength":128},"ref":{"type":"string","minLength":1,"maxLength":128}}}`)}
}

func (tool browserDownloadTool) Execute(ctx context.Context, raw json.RawMessage) (agent.ToolResult, error) {
	arguments, err := browserElementArguments(raw)
	if err != nil {
		return agent.ToolResult{}, err
	}
	if err := tool.approve(ctx, "download", arguments.TabID, arguments.Ref); err != nil {
		return agent.ToolResult{}, err
	}
	artifact, err := tool.controller.Download(ctx, tool.sessionID, arguments.TabID, arguments.Ref)
	if err != nil {
		return agent.ToolResult{}, BrowserDispatchError{Tab: arguments.TabID, Err: err}
	}
	return browserSuccess(struct {
		Artifact noidsbrowser.Artifact `json:"artifact"`
	}{Artifact: artifact})
}

func (browserUploadTool) Definition() agent.ToolDefinition {
	return agent.ToolDefinition{Name: "browser_upload", Description: "Upload exactly one developer-registered local file to a visible file input from the latest snapshot. The model can use only an opaque upload_id shown by the session; it cannot name arbitrary paths. This is a remote mutation and always requires fresh developer approval.", Parameters: schema(`{"type":"object","additionalProperties":false,"required":["tab_id","ref","upload_id"],"properties":{"tab_id":{"type":"string","minLength":1,"maxLength":128},"ref":{"type":"string","minLength":1,"maxLength":128},"upload_id":{"type":"string","minLength":1,"maxLength":128}}}`)}
}

func (tool browserUploadTool) Execute(ctx context.Context, raw json.RawMessage) (agent.ToolResult, error) {
	var arguments struct {
		TabID    string `json:"tab_id"`
		Ref      string `json:"ref"`
		UploadID string `json:"upload_id"`
	}
	if err := decodeArguments(raw, &arguments); err != nil {
		return agent.ToolResult{}, err
	}
	if err := validateBrowserElement(arguments.TabID, arguments.Ref); err != nil {
		return agent.ToolResult{}, err
	}
	if !validBrowserOpaqueID(arguments.UploadID) {
		return agent.ToolResult{}, errors.New("browser upload id is invalid")
	}
	if err := tool.approve(ctx, "upload", arguments.TabID, arguments.Ref+" upload="+arguments.UploadID); err != nil {
		return agent.ToolResult{}, err
	}
	snapshot, err := tool.controller.Upload(ctx, tool.sessionID, arguments.TabID, arguments.Ref, arguments.UploadID)
	if err != nil {
		return agent.ToolResult{}, BrowserDispatchError{Tab: arguments.TabID, Err: err}
	}
	return tool.shown(snapshot)
}

func (browserSignInTool) Definition() agent.ToolDefinition {
	return agent.ToolDefinition{Name: "browser_sign_in", Description: "Sign in on a shared tab's sign-in page with the username and password the user saved for that exact site in Bag of Noids (Settings > Secure Store). Use it when a page asks for a username or password: you never see or type the password. Bag of Noids fills the visible sign-in fields and submits that form, only over HTTPS on the saved site. It always requires fresh user approval. If no password is saved for the site, pause for the user to sign in.", Parameters: schema(`{"type":"object","additionalProperties":false,"required":["tab_id"],"properties":{"tab_id":{"type":"string","minLength":1,"maxLength":128}}}`)}
}

func (tool browserSignInTool) Execute(ctx context.Context, raw json.RawMessage) (agent.ToolResult, error) {
	arguments, err := browserTabArguments(raw)
	if err != nil {
		return agent.ToolResult{}, err
	}
	signer, ok := tool.controller.(noidsbrowser.SignInController)
	if !ok {
		return agent.ToolResult{}, noidsbrowser.ErrSignInUnavailable
	}
	session, err := tool.controller.Session(ctx, tool.sessionID)
	if err != nil {
		return agent.ToolResult{}, err
	}
	if session.Mode != noidsbrowser.ModeExtension {
		return agent.ToolResult{}, noidsbrowser.ErrSignInUnavailable
	}
	// The review names the site and the saved account; the password is
	// added by the local web host when the extension receives the command.
	if err := tool.approve(ctx, "sign_in", arguments.TabID, "saved"); err != nil {
		return agent.ToolResult{}, err
	}
	snapshot, err := signer.SignIn(ctx, tool.sessionID, arguments.TabID)
	if err != nil {
		return agent.ToolResult{}, BrowserDispatchError{Tab: arguments.TabID, Err: err}
	}
	return tool.shown(snapshot)
}

func (tool browserSessionTool) approve(ctx context.Context, action, tabID, detail string) error {
	if tool.policy.Approve == nil {
		return errors.New("browser action requires developer approval")
	}
	if privateBrowserDetail(detail) {
		return errors.New("browser action contains credentials or hidden characters. Pause for private entry")
	}
	// Keep reviewed content out of activity events. Only the approval
	// channel needs the complete field or destination.
	argv := []string{"browser", action, tool.sessionID, tabID, detail}
	eventArgs := []string{"browser", action, tool.sessionID, tabID}
	if tool.policy.OnEvent != nil {
		tool.policy.OnEvent(agent.Event{Kind: agent.EventCommandApprovalRequested, ToolCall: &agent.ToolCall{Name: "browser_" + action}, Text: strings.Join(eventArgs, " "), Argv: append([]string(nil), eventArgs...)})
	}
	decision, err := tool.policy.Approve(withReviewTarget(ctx, tool.target(tabID, detail)), argv)
	if tool.policy.OnEvent != nil {
		decisionText := CommandDeny.String()
		if err == nil {
			decisionText = decision.String()
		}
		tool.policy.OnEvent(agent.Event{Kind: agent.EventCommandApprovalResolved, ToolCall: &agent.ToolCall{Name: "browser_" + action}, Text: decisionText, Argv: append([]string(nil), eventArgs...)})
	}
	if err != nil {
		return err
	}
	if decision != CommandAllowOnce && decision != CommandAllowAlways {
		return fmt.Errorf("browser %s denied by developer", action)
	}
	return nil
}

func browserSuccess(value any) (agent.ToolResult, error) {
	content, err := success(value)
	if err != nil {
		return agent.ToolResult{}, err
	}
	return agent.ToolResult{Content: content}, nil
}

func browserTabArguments(raw json.RawMessage) (struct {
	TabID string `json:"tab_id"`
}, error) {
	var arguments struct {
		TabID string `json:"tab_id"`
	}
	if err := decodeArguments(raw, &arguments); err != nil {
		return arguments, err
	}
	return arguments, validateBrowserTabID(arguments.TabID)
}

func browserElementArguments(raw json.RawMessage) (struct {
	TabID string `json:"tab_id"`
	Ref   string `json:"ref"`
}, error) {
	var arguments struct {
		TabID string `json:"tab_id"`
		Ref   string `json:"ref"`
	}
	if err := decodeArguments(raw, &arguments); err != nil {
		return arguments, err
	}
	return arguments, validateBrowserElement(arguments.TabID, arguments.Ref)
}

func validateBrowserTabID(value string) error {
	if strings.TrimSpace(value) == "" || len(value) > 128 || strings.ContainsAny(value, "\r\n") {
		return errors.New("browser tab id is invalid")
	}
	return nil
}

func validateBrowserElement(tabID, ref string) error {
	if err := validateBrowserTabID(tabID); err != nil {
		return err
	}
	if strings.TrimSpace(ref) == "" || len(ref) > 128 || strings.ContainsAny(ref, "\r\n") {
		return errors.New("browser element ref is invalid")
	}
	return nil
}

func validateBrowserKey(value string) error {
	if strings.TrimSpace(value) == "" || len(value) > maxBrowserKeyBytes || strings.ContainsAny(value, "\r\n") {
		return errors.New("browser key is invalid")
	}
	switch value {
	case "Enter", "Tab", "Escape", "Space", "PageDown", "PageUp", "Home", "End", "ArrowDown", "ArrowUp", "ArrowLeft", "ArrowRight":
		return nil
	}
	return errors.New("browser key is not permitted")
}

func validBrowserOpaqueID(value string) bool {
	if len(value) < 3 || len(value) > 128 {
		return false
	}
	for _, character := range value {
		if !(character >= 'a' && character <= 'z' || character >= 'A' && character <= 'Z' || character >= '0' && character <= '9' || character == '-') {
			return false
		}
	}
	return true
}

var credentialInBrowserDetail = regexp.MustCompile(`(?i)(?:\b(?:authorization|password|passcode|passwd|api[-_ ]?key|access[-_ ]?token|refresh[-_ ]?token|id[-_ ]?token|token|cookie|secret|client_secret|otp|one[- ]time code)\s*[:=]|\bbearer\s+\S+|[?&#](?:code|auth|session|signature|sig)=|https?://[^/\s?#]*@|\b(?:sk-|github_pat_|ghp_|eyJ)[\w.-]{10,})`)

func privateBrowserDetail(detail string) bool {
	if strings.IndexFunc(detail, func(r rune) bool {
		return (unicode.IsControl(r) && r != '\n' && r != '\t') || unicode.Is(unicode.Bidi_Control, r)
	}) >= 0 || credentialInBrowserDetail.MatchString(detail) {
		return true
	}
	if strings.Contains(detail, "%") {
		decoded, err := url.QueryUnescape(detail)
		return err == nil && credentialInBrowserDetail.MatchString(decoded)
	}
	return false
}

func boundedBrowserApprovalValue(value string) string {
	value = strings.ReplaceAll(strings.ReplaceAll(value, "\r", " "), "\n", " ")
	if len(value) > 160 {
		return value[:160] + "…"
	}
	return value
}
