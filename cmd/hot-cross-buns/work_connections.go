package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/gongahkia/hot-cross-buns/internal/action"
	"github.com/gongahkia/hot-cross-buns/internal/auth"
	"github.com/gongahkia/hot-cross-buns/internal/branding"
	"github.com/gongahkia/hot-cross-buns/internal/config"
	"github.com/gongahkia/hot-cross-buns/internal/connector"
	"github.com/gongahkia/hot-cross-buns/internal/state"
	"github.com/gongahkia/hot-cross-buns/internal/uisnapshot"
	"github.com/gongahkia/hot-cross-buns/internal/workapp"
)

type connectionControls struct {
	stateDir string
	checkMu  sync.Mutex
	checks   map[string]sourceReadCheck
	signIn   connectionSignIn
}

func credentialReview(c *auth.Credential) string {
	data, _ := json.Marshal(c)
	return fmt.Sprintf("%x", sha256.Sum256(data))
}
func connectionCredential(s auth.Store, d connector.Descriptor) (*auth.Credential, error) {
	c, found, err := s.Read(d.CredentialRef())
	if err != nil || !found {
		return nil, err
	}
	return &c, nil
}

func (c *connectionControls) call(ctx context.Context, operation string, args []string) (workapp.ControlScreen, error) {
	// Browser sign-in keeps its own shared profile lease until it finishes.
	release, err := state.Guard(c.stateDir, false)
	if err != nil {
		return workapp.ControlScreen{}, err
	}
	defer release()
	id, notice := "", ""
	if len(args) > 0 {
		id = args[0]
	}
	switch operation {
	case "status", "select":
	case "add-google", "add-google-bundled":
		return workapp.ControlScreen{}, errGoogleRouteRemoved
	case "use-subscription-google", "use-claude-google":
		brain := "codex"
		if operation == "use-claude-google" {
			brain = "claude"
		}
		if err := addSubscriptionGoogle(brain); err != nil {
			return workapp.ControlScreen{}, err
		}
		notice = "Gmail and Google Calendar now come through " + subscriptionBrains[brain].Label + ". The setup checklist makes a real read and tells you if either isn't answering."
	case "add-token":
		if len(args) != 4 {
			return workapp.ControlScreen{}, errors.New("provide a connection ID, display name, service and resource URL")
		}
		d := connector.Descriptor{Version: connector.DescriptorVersion, ID: strings.TrimSpace(args[0]), Name: strings.TrimSpace(args[1]), Kind: strings.TrimSpace(args[2]), Resource: strings.TrimSpace(args[3]), Authentication: connector.AuthBearer}
		if !slices.Contains([]string{connector.KindHTTPJSON, connector.KindSlack, connector.KindNotion, connector.KindAtlassian, connector.KindGitHub, connector.KindGitLab, connector.KindMicrosoft365, connector.KindLinear, connector.KindTodoist, connector.KindDropbox}, d.Kind) {
			return workapp.ControlScreen{}, errors.New("choose http_json, slack, notion, atlassian, github, gitlab, microsoft365, linear, todoist or dropbox")
		}
		if err := addNativeConnection(d); err != nil {
			return workapp.ControlScreen{}, err
		}
		id, notice = d.ID, "Connection added. Add its access token to continue."
	case "signin":
		if len(args) != 3 {
			return workapp.ControlScreen{}, errors.New("review the connection before signing in")
		}
		if _, err := c.signIn.Begin(c.stateDir, id, args[1], args[2]); err != nil {
			return workapp.ControlScreen{}, err
		}
	case "enable-email-sending":
		if len(args) != 4 {
			return workapp.ControlScreen{}, errors.New("review the connection and requested sending permission again")
		}
		if _, err := c.signIn.EnableGmailSending(c.stateDir, id, args[1], args[2], args[3]); err != nil {
			return workapp.ControlScreen{}, err
		}
	case "enable-calendar-reading", "enable-calendar-changes":
		if len(args) != 4 {
			return workapp.ControlScreen{}, errors.New("review the account and calendar permissions again")
		}
		mode := "read"
		if operation == "enable-calendar-changes" {
			mode = "write"
		}
		if _, err := c.signIn.EnableCalendar(c.stateDir, id, args[1], args[2], args[3], mode); err != nil {
			return workapp.ControlScreen{}, err
		}
	case "disable-calendar-changes", "disable-calendar-access":
		if len(args) != 3 {
			return workapp.ControlScreen{}, errors.New("review the account before changing calendar access")
		}
		d, credentials, err := configuredConnector(id)
		if err != nil {
			return workapp.ControlScreen{}, err
		}
		if connectorLoginReview(d) != args[1] {
			return workapp.ControlScreen{}, errors.New("connection changed; review its permissions again")
		}
		prior, err := connectionCredential(credentials, d)
		if err != nil {
			return workapp.ControlScreen{}, err
		}
		if credentialReview(prior) != args[2] {
			return workapp.ControlScreen{}, auth.ErrCredentialChanged
		}
		mode := "off"
		if operation == "disable-calendar-changes" {
			mode = "read"
		}
		next, err := calendarDescriptor(d, mode)
		if err != nil {
			return workapp.ControlScreen{}, err
		}
		c.signIn.Cancel(id)
		store, err := config.DefaultStore()
		if err != nil {
			return workapp.ControlScreen{}, err
		}
		if err := replaceReviewedConnection(store, d, next); err != nil {
			return workapp.ControlScreen{}, err
		}
		notice = "Calendar permissions narrowed for new tasks. Already submitted tasks keep their captured grant. Revoke Google's grant in account settings for service-side revocation."
	case "disable-email-sending":
		if len(args) != 3 {
			return workapp.ControlScreen{}, errors.New("review the connection before changing sending permission")
		}
		d, credentials, err := configuredConnector(id)
		if err != nil {
			return workapp.ControlScreen{}, err
		}
		if connectorLoginReview(d) != args[1] {
			return workapp.ControlScreen{}, errors.New("connection changed; review its permissions again")
		}
		prior, err := connectionCredential(credentials, d)
		if err != nil {
			return workapp.ControlScreen{}, err
		}
		if credentialReview(prior) != args[2] {
			return workapp.ControlScreen{}, auth.ErrCredentialChanged
		}
		next, err := gmailSendingDescriptor(d, false)
		if err != nil {
			return workapp.ControlScreen{}, err
		}
		c.signIn.Cancel(id)
		store, err := config.DefaultStore()
		if err != nil {
			return workapp.ControlScreen{}, err
		}
		if err := replaceReviewedConnection(store, d, next); err != nil {
			return workapp.ControlScreen{}, err
		}
		notice = "Email sending turned off for new tasks. Active tasks keep their reviewed connection until they finish. To revoke Google's grant, use Google account settings."
	case "cancel-signin":
		c.signIn.Cancel(id)
		notice = "Sign-in closed. No further authorization will be accepted."
	case "token", "disconnect", "remove":
		if len(args) < 3 || operation == "token" && len(args) != 4 {
			return workapp.ControlScreen{}, errors.New("review this connection again")
		}
		d, credentials, err := configuredConnector(id)
		if err != nil {
			return workapp.ControlScreen{}, err
		}
		if connectorLoginReview(d) != args[1] {
			return workapp.ControlScreen{}, errors.New("connection changed; review it again")
		}
		prior, err := connectionCredential(credentials, d)
		if err != nil {
			return workapp.ControlScreen{}, err
		}
		if credentialReview(prior) != args[2] {
			return workapp.ControlScreen{}, auth.ErrCredentialChanged
		}
		var next *auth.Credential
		if operation == "token" {
			if d.Authentication != connector.AuthBearer {
				return workapp.ControlScreen{}, errors.New("this connection needs browser sign-in")
			}
			if err := connector.ValidateWorkspaceToken(d, strings.TrimSpace(args[3])); err != nil {
				return workapp.ControlScreen{}, err
			}
			token, err := auth.NewBearerToken(args[3], time.Time{})
			if err != nil {
				return workapp.ControlScreen{}, err
			}
			next = &token
		}
		if err := credentials.ReplaceReviewed(d.CredentialRef(), prior, next); err != nil {
			return workapp.ControlScreen{}, err
		}
		if operation == "token" {
			notice = "Token saved. Check access to verify it."
		} else {
			c.signIn.Cancel(id)
			notice = "Disconnected on this device. To revoke access at the service, use its account settings."
		}
		if operation == "remove" {
			store, err := config.DefaultStore()
			if err != nil {
				return workapp.ControlScreen{}, err
			}
			err = store.Update(func(settings *config.Settings) error {
				for i, current := range settings.Connectors {
					if current.ID != id {
						continue
					}
					if connectorLoginReview(current) != args[1] {
						return errors.New("connection changed; credentials disconnected, but configuration kept")
					}
					settings.Connectors = append(settings.Connectors[:i], settings.Connectors[i+1:]...)
					settings.ConnectorPermissions = slices.DeleteFunc(settings.ConnectorPermissions, func(rule connector.PermissionRule) bool { return rule.ConnectorID == id })
					return nil
				}
				return nil
			})
			if err != nil {
				return workapp.ControlScreen{}, err
			}
			id, notice = "", "Connection removed. Follow-ups using it need their sources reviewed."
		}
	case "verify":
		if len(args) != 2 {
			return workapp.ControlScreen{}, errors.New("choose a connection to check")
		}
		d, credentials, err := configuredConnector(id)
		if err != nil {
			return workapp.ControlScreen{}, err
		}
		if connectorLoginReview(d) != args[1] {
			return workapp.ControlScreen{}, errors.New("connection changed; refresh before checking access")
		}
		credential, credentialErr := connectionCredential(credentials, d)
		if credentialErr != nil {
			return workapp.ControlScreen{}, credentialErr
		}
		checkedSuccessfully := false
		defer func() {
			c.recordSourceCheck(id, connectorLoginReview(d)+credentialReview(credential), checkedSuccessfully)
		}()
		registry, err := connector.NewRegistry([]connector.Descriptor{d})
		if err != nil {
			return workapp.ControlScreen{}, err
		}
		ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
		defer cancel()
		runtime := connector.Runtime{Subscription: subscriptionBridge, Registry: registry, Credentials: credentials}
		account := ""
		if d.Kind == connector.KindGoogle && d.Authentication == connector.AuthOAuth {
			identity, err := runtime.GoogleAccount(ctx, id)
			if err != nil {
				return workapp.ControlScreen{}, fmt.Errorf("could not verify account: %w", err)
			}
			account = identity.Email
			runtime.OAuthAccountPins = map[string]string{id: identity.Pin}
		}
		if d.Kind == connector.KindHTTPWebhook {
			return workapp.ControlScreen{}, errors.New("this connection only sends actions; check it by reviewing a draft in chat")
		}
		probes := connectionReadProbes(d, time.Now())
		var checked []string
		for _, probe := range probes {
			if _, err := runtime.Invoke(ctx, action.Inspect, id, probe.operation, probe.input); err != nil {
				return workapp.ControlScreen{}, fmt.Errorf("%s read check failed: %w", probe.label, err)
			}
			checked = append(checked, probe.label)
		}
		checkedSuccessfully = len(probes) > 0
		notice = "Read access verified just now."
		if len(checked) > 0 {
			notice += " Checked: " + strings.Join(checked, ", ") + "."
		} else {
			notice = "Account identity verified. No supported read permissions are configured."
		}
		if account != "" {
			notice = "Account " + account + " · " + notice
		}

	default:
		d, err := serviceConnectionDescriptor(operation, args)
		if err != nil {
			return workapp.ControlScreen{}, err
		}
		if err := addNativeConnection(d); err != nil {
			return workapp.ControlScreen{}, err
		}
		id, notice = d.ID, "Connection added. Complete authentication, check access and select it for your chat."
	}
	screen, err := c.screen(id)
	if notice != "" {
		screen.Panel.Notice = notice
	}
	return screen, err
}

func addNativeConnection(d connector.Descriptor) error {
	if err := d.Validate(); err != nil {
		return err
	}
	store, err := config.DefaultStore()
	if err != nil {
		return err
	}
	return store.Update(func(s *config.Settings) error {
		for _, existing := range s.Connectors {
			if existing.ID == d.ID {
				return errors.New("that connection ID already exists; choose another")
			}
		}
		s.Connectors = append(s.Connectors, d)
		return nil
	})
}

func (c *connectionControls) screen(id string) (workapp.ControlScreen, error) {
	screen := workapp.ControlScreen{Location: id, Panel: uisnapshot.Panel{Kind: "connections", Title: "Connections", NoticeTone: "info", Subtitle: "Bring your accounts into the work you choose."}}
	status := c.signIn.Status()
	if id == "" || id == "@advanced" {
		_, settings, err := connectorSettings()
		if err != nil {
			return screen, err
		}
		credentials, err := hotCrossBunsCredentials()
		if err != nil {
			return screen, err
		}
		for _, d := range settings.Connectors {
			detail, err := nativeCredentialStatus(d, credentials)
			if err != nil {
				detail = "Credential status unavailable"
			}
			screen.Actions = append(screen.Actions, workapp.ControlAction{Label: d.Name, Icon: d.Kind, Detail: connectionServiceLabel(d.Kind) + " · " + detail, Action: "select", Args: []string{d.ID}, Group: "Connected"})
		}
		if status.ID != "" && !status.Done {
			screen.Panel.Notice = "A browser sign-in is waiting. Open its connection to continue or cancel."
		}
		screen.Actions = append(screen.Actions,
			workapp.ControlAction{Key: "G", Label: "Use your subscription's Gmail and Calendar", Icon: "google", Detail: "Through Codex's own connectors. No Google Cloud project, client ID or key.", Action: "use-subscription-google", Description: "Gmail and Google Calendar are reached through the coding subscription you are signed in to (connect them once in Codex with /plugins). Reads work at once; sending an email or changing an event still waits for your exact approval."},
			workapp.ControlAction{Label: "Use Claude Code's Gmail and Calendar instead", Icon: "google", Detail: "Through the claude.ai connectors your Claude Code sign-in has. Each read is one short Claude Code turn.", Action: "use-claude-google", Description: "Gmail and Google Calendar are reached through Claude Code's claude.ai connectors (connect them once at claude.ai, Settings → Connectors). Each read runs one locked-down Claude Code turn that may call only that tool; HCB uses the tool's own result. Sending or changing anything still waits for your exact approval."},
			workapp.ControlAction{Key: "R", Label: "Refresh", Action: "status"})
		screen.Panel.Blocks = []uisnapshot.Block{{Title: "Access stays scoped", Lines: []string{"Connecting an account makes it available. Choose it in chat settings or a follow-up agreement before Hot Cross Buns uses it.", "You can start with a message or attached file without connecting any accounts."}}}
		screen.Actions = append(screen.Actions, serviceConnectionActions()...)
		// Connected accounts first, then everything that can be added; Refresh
		// stays a plain action outside both lists.
		for i := range screen.Actions {
			if screen.Actions[i].Group == "" && screen.Actions[i].Action != "status" {
				screen.Actions[i].Group = "Available"
			}
		}
		return screen, nil
	}
	d, credentials, err := configuredConnector(id)
	if err != nil {
		return screen, err
	}
	prior, err := connectionCredential(credentials, d)
	if err != nil {
		return screen, err
	}
	localStatus, err := nativeCredentialStatus(d, credentials)
	if err != nil {
		return screen, err
	}
	screen.Panel.Title, screen.Panel.BackLabel = d.Name, "Back to connections"
	screen.Panel.Brand = branding.Connector(d.Kind)
	screen.Panel.Subtitle = localStatus
	screen.Panel.Summary = []uisnapshot.Field{{Label: "Service", Value: connectionServiceLabel(d.Kind)}, {Label: "Requested access", Value: connectionAccessLabel(d)}}
	details := []uisnapshot.Field{{Label: "Resource", Value: d.Resource}, {Label: "Authentication", Value: d.Authentication}, {Label: "Connection ID", Value: d.ID}}
	if d.OAuthScopes != "" {
		details = append(details, uisnapshot.Field{Label: "Requested permissions", Value: d.OAuthScopes})
	}
	screen.Panel.Blocks = []uisnapshot.Block{{Title: "Connection details", Fields: details, Collapsible: true}, {Title: "Using this account", Lines: []string{"Choose this connection in a chat or follow-up agreement. Reconnecting as a different account does not change an existing follow-up's reviewed account.", "Saved credentials describe local state. Check access for a live read test."}, Collapsible: true}}
	digest := connectorLoginReview(d)
	review := []string{id, digest, credentialReview(prior)}
	if status.ID == id && !status.Done {
		screen.Panel.Notice = "Finish sign-in in your browser. This window will update when it completes."
		screen.Panel.Links = []uisnapshot.Link{{Label: "Continue in browser", URL: status.URL}}
		if status.UserCode != "" {
			screen.Panel.Blocks = append(screen.Panel.Blocks, uisnapshot.Block{Title: "Device sign-in", Lines: []string{"Open the link on your own device and enter this code: " + status.UserCode, "Confirm the Microsoft account and requested permissions. This code expires shortly."}})
		}
		screen.Actions = append(screen.Actions, workapp.ControlAction{Key: "C", Label: "Cancel sign-in", Action: "cancel-signin", Args: []string{id}})
	} else {
		if status.ID == id && status.Done {
			screen.Panel.Notice = status.Issue
			if status.Issue != "" {
				screen.Panel.NoticeTone = "error"
			}
			if screen.Panel.Notice == "" {
				screen.Panel.Notice = status.Notice
				if screen.Panel.Notice == "" {
					screen.Panel.Notice = "Sign-in completed. Check access to verify this account."
				}
			}
		}
		if d.Kind == connector.KindGoogle {
			screen.Panel.Notice = connector.GoogleRouteRemovedNotice
		} else if d.Authentication == connector.AuthOAuth {
			label := "Sign in"
			if prior != nil {
				label = "Reconnect account"
			}
			screen.Actions = append(screen.Actions, workapp.ControlAction{Key: "S", Label: label, Action: "signin", Args: []string{id, digest}, Review: true, Description: "Sign in using your browser for " + d.Name + ". This replaces only this connection's credentials. Requested permissions: " + d.OAuthScopes, Fields: []workapp.ControlField{{Label: "OAuth client secret (optional)", Secret: true, Help: "Only if your own desktop OAuth client requires it. Leave blank to keep a stored secret."}}})
			if d.Kind == connector.KindMicrosoft365 {
				a := &screen.Actions[len(screen.Actions)-1]
				a.Fields = nil
				a.Args = append(a.Args, "")
			}
		} else if d.Authentication == connector.AuthBearer {
			screen.Actions = append(screen.Actions, workapp.ControlAction{Key: "S", Label: "Set access token", Action: "token", Args: review, Review: true, Description: "Replace the private token for " + d.Name + " at " + d.Resource + ". No chat or follow-up permissions change.", Fields: []workapp.ControlField{{Label: "Access token", Secret: true, Help: "Enter a new access token. It is stored privately on this device."}}})
		}
		if prior != nil || d.Authentication == connector.AuthNone {
			screen.Actions = append(screen.Actions, workapp.ControlAction{Key: "V", Label: "Check account & read access", Action: "verify", Args: []string{id, digest}})
		}
		if (d.Authentication == connector.AuthNone || prior != nil && (!prior.Expired(time.Now()) || prior.Refresh != "")) &&
			slices.ContainsFunc(d.Operations(), func(op connector.Operation) bool { return op.Capability == action.ConnectedRead }) {
			screen.Actions = append(screen.Actions, workapp.ControlAction{Key: "U", Label: "Use in this chat", Action: "use-in-chat", Args: []string{id, digest + credentialReview(prior)}, Review: true, Description: "Make " + d.Name + " available for future requests in this chat. Approvals still apply to external changes."})
		}
		if prior != nil {
			screen.Actions = append(screen.Actions, workapp.ControlAction{Key: "D", Label: "Disconnect account", Action: "disconnect", Args: review, Review: true, Description: "Remove this connection's credentials from this device. New reads and follow-ups using it will need sign-in. Requests already sent may finish. Service-side authorization remains until you revoke it at the service."})
		}
		screen.Actions = append(screen.Actions, workapp.ControlAction{Key: "X", Label: "Remove connection", Action: "remove", Args: review, Review: true, Description: "Remove this connection and its local credentials. Chats and follow-ups keep their references and will need their sources reviewed. Service-side authorization is unchanged."})
	}
	screen.Actions = append(screen.Actions, workapp.ControlAction{Key: "R", Label: "Refresh", Action: "status", Args: []string{id}})
	return screen, nil
}

func nativeCredentialStatus(d connector.Descriptor, s auth.Store) (string, error) {
	if d.Authentication == connector.AuthNone {
		return "No sign-in required · access not checked", nil
	}
	c, err := connectionCredential(s, d)
	if err != nil {
		return "", err
	}
	if c == nil {
		return "Not connected", nil
	}
	if c.Expired(time.Now()) {
		if c.Refresh != "" {
			return "Saved sign-in · refresh needed", nil
		}
		return "Sign-in expired", nil
	}
	return "Credentials saved · access not checked", nil
}

// Probe only the granted read surfaces, never write permissions. One successful
// service read does not establish access to every service on the account.
type connectionReadProbe struct {
	operation, label string
	input            json.RawMessage
}

func connectionReadProbes(d connector.Descriptor, now time.Time) []connectionReadProbe {
	if d.Kind != connector.KindGoogle || d.Authentication != connector.AuthOAuth {
		op, input := connectorTestInvocation(d)
		return []connectionReadProbe{{op, "service", input}}
	}
	scopes := strings.Fields(d.OAuthScopes)
	var probes []connectionReadProbe
	if slices.Contains(scopes, "https://www.googleapis.com/auth/gmail.readonly") {
		probes = append(probes, connectionReadProbe{"gmail_list", "email", json.RawMessage(`{"limit":1}`)})
	}
	if slices.Contains(scopes, "https://www.googleapis.com/auth/drive.metadata.readonly") {
		probes = append(probes, connectionReadProbe{"drive_search", "Drive metadata", json.RawMessage(`{"limit":1}`)})
	}
	for _, op := range d.Operations() {
		if op.ID == "calendar_events" {
			input, _ := json.Marshal(map[string]any{"calendar_id": "primary", "time_min": now.UTC().Format(time.RFC3339), "time_max": now.UTC().Add(24 * time.Hour).Format(time.RFC3339), "limit": 1})
			probes = append(probes, connectionReadProbe{"calendar_events", "Calendar events", input})
			break
		}
	}
	return probes
}

func connectionServiceLabel(kind string) string {
	for _, preset := range connectionPresets {
		if kind == preset.kind {
			return preset.name
		}
	}
	if label := map[string]string{connector.KindMicrosoft365: "Microsoft 365", connector.KindLinear: "Linear", connector.KindTodoist: "Todoist", connector.KindDropbox: "Dropbox", connector.KindGitHub: "GitHub", connector.KindGitLab: "GitLab", connector.KindGoogle: "Google", connector.KindSlack: "Slack", connector.KindNotion: "Notion", connector.KindAtlassian: "Atlassian", connector.KindHTTPJSON: "JSON API", connector.KindHTTPWebhook: "Webhook", connector.KindRemoteMCP: "MCP service"}[kind]; label != "" {
		return label
	}
	return kind
}
func connectionAccessLabel(d connector.Descriptor) string {
	if d.Kind != connector.KindGoogle {
		return "As allowed by the service token"
	}
	var access []string
	scopes := strings.Fields(d.OAuthScopes)
	for _, item := range []struct{ scope, label string }{{"gmail.readonly", "Read email"}, {"calendar.readonly", "Read calendars"}, {"calendar.events.readonly", "Read calendar events"}, {"calendar.events", "Review calendar event changes"}, {"calendar", "Read and change calendars (existing grant)"}, {"drive.metadata.readonly", "Read Drive metadata"}, {"documents", "Read and edit documents"}, {"spreadsheets", "Read and edit spreadsheets"}, {"gmail.send", "Send email"}} {
		if slices.Contains(scopes, "https://www.googleapis.com/auth/"+item.scope) {
			access = append(access, item.label)
		}
	}
	if len(access) == 0 {
		return "Account identity"
	}
	return strings.Join(access, " · ")
}
