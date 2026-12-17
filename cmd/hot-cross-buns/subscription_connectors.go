package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/gongahkia/hot-cross-buns/internal/cliagent"
	"github.com/gongahkia/hot-cross-buns/internal/connector"
)

// codexSubscription reaches the signed-in Codex CLI's own connected apps.
// HCB never holds a Google credential for them; Codex signs in.
type codexSubscription struct{}

func (codexSubscription) SubscriptionTools(ctx context.Context, brain, namespace string) ([]connector.SubscriptionTool, error) {
	if brain != "codex" {
		return nil, fmt.Errorf("subscription %q has no connector bridge", brain)
	}
	engine, err := codexEngine("")
	if err != nil {
		return nil, err
	}
	tools, err := engine.ConnectorTools(ctx, namespace)
	if err != nil {
		return nil, err
	}
	out := make([]connector.SubscriptionTool, 0, len(tools))
	for _, tool := range tools {
		out = append(out, connector.SubscriptionTool{Name: tool.Name, Title: tool.Title, Description: tool.Description, InputSchema: tool.InputSchema, ReadOnly: tool.ReadOnly, Destructive: tool.Destructive})
	}
	return out, nil
}

func (codexSubscription) CallSubscriptionTool(ctx context.Context, brain, tool string, arguments json.RawMessage) (json.RawMessage, error) {
	if brain != "codex" {
		return nil, fmt.Errorf("subscription %q has no connector bridge", brain)
	}
	engine, err := codexEngine("")
	if err != nil {
		return nil, err
	}
	return engine.CallConnectorTool(ctx, tool, arguments)
}

// heldCodexSubscription reuses one Codex App Server for every call it
// makes until Close, for checks that read several pages in a row. Tool
// lists still come from the shared short-lived cache.
type heldCodexSubscription struct {
	codexSubscription
	mu      sync.Mutex
	session *cliagent.ConnectorSession
}

func (h *heldCodexSubscription) SubscriptionTools(ctx context.Context, brain, namespace string) ([]connector.SubscriptionTool, error) {
	return routedSubscription{}.SubscriptionTools(ctx, brain, namespace)
}

func (h *heldCodexSubscription) CallSubscriptionTool(ctx context.Context, brain, tool string, arguments json.RawMessage) (json.RawMessage, error) {
	if brain != "codex" {
		return routedSubscription{}.CallSubscriptionTool(ctx, brain, tool, arguments)
	}
	h.mu.Lock()
	if h.session == nil {
		engine, err := codexEngine("")
		if err != nil {
			h.mu.Unlock()
			return nil, err
		}
		if h.session, err = engine.OpenConnectorSession(ctx); err != nil {
			h.mu.Unlock()
			return nil, err
		}
	}
	session := h.session
	h.mu.Unlock()
	return session.Call(ctx, tool, arguments)
}

func (h *heldCodexSubscription) Close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.session != nil {
		h.session.Close()
		h.session = nil
	}
}

// heldSubscriptionBridge returns a bridge that reuses one session until the
// returned stop is called. A test's synthetic bridge is used as it is.
func heldSubscriptionBridge() (connector.SubscriptionBridge, func()) {
	if _, live := subscriptionBridge.(routedSubscription); !live {
		return subscriptionBridge, func() {}
	}
	held := &heldCodexSubscription{}
	return held, held.Close
}

// subscriptionBridge is replaced in tests with a synthetic bridge.
var subscriptionBridge connector.SubscriptionBridge = routedSubscription{}

// subscriptionService is a Google service HCB reaches through the
// subscription, with the read-only calls that prove it is connected.
type subscriptionService struct {
	ID, Name, Namespace, Label string
	// Probes are tried in order; the first the subscription lists is called.
	Probes []string
}

var subscriptionServices = []subscriptionService{
	{ID: "gmail", Name: "Gmail (subscription)", Namespace: "gmail", Label: "Gmail", Probes: []string{"gmail.get_profile", "gmail.list_labels"}},
	{ID: "google-calendar", Name: "Google Calendar (subscription)", Namespace: "google_calendar", Label: "Google Calendar", Probes: []string{"google_calendar.get_profile", "google_calendar.list_calendars"}},
}

// ConnectorCheck is one service's self-test result. Detail never contains
// account data: only whether a real read worked, and how to fix it.
type ConnectorCheck struct {
	Service string `json:"service"`
	OK      bool   `json:"ok"`
	Tool    string `json:"tool,omitempty"`
	Detail  string `json:"detail"`
	// Inconclusive means Codex lists the service but none of the reads HCB
	// knows, so no real call was made. It may still work.
	Inconclusive bool `json:"-"`
}

// checkSubscriptionConnectors makes one real read-only call per service
// through the subscription. A listed tool is not proof: an app can be listed
// but not connected, which only a real call shows.
func checkSubscriptionConnectors(ctx context.Context, bridge connector.SubscriptionBridge, brain string) []ConnectorCheck {
	checks := make([]ConnectorCheck, 0, len(subscriptionServices))
	for _, service := range subscriptionServices {
		checks = append(checks, checkSubscriptionService(ctx, bridge, brain, service))
	}
	return checks
}

// subscriptionBrains names each subscription and how to connect a service in it.
var subscriptionBrains = map[string]struct{ Label, Fix, SignIn string }{
	"codex":  {"Codex", "In Codex, open /plugins (or ChatGPT's connected apps) and connect %s with the same account Codex is signed in with, then check again.", "Sign in with codex login and try again."},
	"claude": {"Claude Code", "Connect %s at claude.ai (Settings → Connectors), then run claude, open /mcp and make sure it shows connected, and check again.", "Sign in with claude and try again."},
}

func checkSubscriptionService(ctx context.Context, bridge connector.SubscriptionBridge, brain string, service subscriptionService) ConnectorCheck {
	check := ConnectorCheck{Service: service.Label}
	via, known := subscriptionBrains[brain]
	if !known {
		check.Detail = "Unknown subscription " + brain + "."
		return check
	}
	subscriptionFix := via.Fix
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	tools, err := bridge.SubscriptionTools(ctx, brain, service.Namespace)
	if err != nil {
		check.Detail = "Could not reach " + via.Label + ": " + boundedCheckError(err) + ". " + via.SignIn
		return check
	}
	listed := map[string]bool{}
	for _, tool := range tools {
		if tool.ReadOnly {
			listed[tool.Name] = true
		}
	}
	for _, probe := range service.Probes {
		if !listed[probe] {
			continue
		}
		check.Tool = probe
		if _, err := bridge.CallSubscriptionTool(ctx, brain, probe, json.RawMessage(`{}`)); err != nil {
			check.Detail = service.Label + " is listed but a real read failed (" + boundedCheckError(err) + "). " + fmt.Sprintf(subscriptionFix, service.Label)
			return check
		}
		check.OK, check.Detail = true, service.Label+" works through "+via.Label+": a real read-only call succeeded."
		return check
	}
	if len(tools) == 0 {
		check.Detail = via.Label + " shows no " + service.Label + " tools. " + fmt.Sprintf(subscriptionFix, service.Label)
	} else {
		check.Detail = via.Label + " lists " + service.Label + " but none of the read-only checks HCB knows. It may still work; try asking in the chat."
		check.Inconclusive = true
	}
	return check
}

func boundedCheckError(err error) string {
	if err == nil {
		return ""
	}
	text := strings.TrimSpace(strings.ReplaceAll(err.Error(), "\n", " "))
	if len(text) > 200 {
		text = text[:200]
	}
	return text
}

// subscriptionDescriptors are the connections "Use your subscription's Gmail
// and Calendar" adds. They hold no credential.
func subscriptionDescriptors(brain string) []connector.Descriptor {
	out := make([]connector.Descriptor, 0, len(subscriptionServices))
	for _, service := range subscriptionServices {
		name := service.Name
		if brain == "claude" {
			name = service.Label + " (Claude Code)"
		}
		out = append(out, connector.Descriptor{Version: connector.DescriptorVersion, ID: service.ID, Name: name, Kind: connector.KindSubscription, Resource: connector.SubscriptionResource(brain, service.Namespace), Authentication: connector.AuthNone})
	}
	return out
}

var errNoSubscriptionConnectors = errors.New("Gmail and Google Calendar come through your coding subscription's own connectors. Sign in to Codex (codex login), connect Gmail and Google Calendar there (/plugins), then choose Use your subscription's Gmail and Calendar in Connections")

// errGoogleRouteRemoved answers any attempt to set up or sign in to a Google
// connection made with your own Google Cloud project.
var errGoogleRouteRemoved = errors.New(connector.GoogleRouteRemovedNotice)

func init() { connector.RetiredKinds[connector.KindGoogle] = connector.GoogleRouteRemovedNotice }

// preflightSubscriptionConnectors proves each subscription service a
// scheduled check reads still answers, before any model work starts. A brief
// built on a disconnected Gmail would read as "nothing new"; this makes the
// run fail instead, naming the service and the fix.
func preflightSubscriptionConnectors(ctx context.Context, connectorIDs []string) error {
	if len(connectorIDs) == 0 {
		return nil
	}
	settings, err := loadSettings()
	if err != nil {
		return err
	}
	registry, err := connector.NewRegistry(settings.Connectors)
	if err != nil {
		return err
	}
	bridge, closeBridge := heldSubscriptionBridge()
	defer closeBridge()
	return preflightServices(ctx, registry, bridge, connectorIDs)
}

func preflightServices(ctx context.Context, registry connector.Registry, bridge connector.SubscriptionBridge, connectorIDs []string) error {
	var problems []string
	checked := map[string]bool{}
	for _, id := range connectorIDs {
		descriptor, found := registry.Get(id)
		if !found || descriptor.Kind != connector.KindSubscription {
			continue
		}
		brain, namespace, err := connector.ParseSubscriptionResource(descriptor.Resource)
		if err != nil || checked[brain+"/"+namespace] {
			continue
		}
		checked[brain+"/"+namespace] = true
		for _, service := range subscriptionServices {
			if service.Namespace != namespace {
				continue
			}
			if check := checkSubscriptionService(ctx, bridge, brain, service); !check.OK && !check.Inconclusive {
				problems = append(problems, check.Detail)
			}
		}
	}
	if len(problems) > 0 {
		return errors.New("Not run, so nothing was built on a missing source. " + strings.Join(problems, " "))
	}
	return nil
}
