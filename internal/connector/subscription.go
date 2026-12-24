package connector

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/gongahkia/bag-of-noids/internal/action"
)

// KindSubscription reaches a service through the plugged-in coding
// subscription's own connectors (for example the Gmail and Google Calendar
// apps a Codex sign-in already has). Bag of Noids holds no credential for
// it: the subscription signs in. Reads run directly; every tool the service
// does not mark read-only is an external action that needs exact approval,
// so Noids' review still stands before anything is sent or changed.
const KindSubscription = "subscription"

// SubscriptionTool is one tool a subscription exposes, with the service's
// own read-only hint. A missing hint counts as a write.
type SubscriptionTool struct {
	Name        string          `json:"name"`
	Title       string          `json:"title,omitempty"`
	Description string          `json:"description,omitempty"`
	InputSchema json.RawMessage `json:"input_schema,omitempty"`
	ReadOnly    bool            `json:"read_only"`
	Destructive bool            `json:"destructive,omitempty"`
}

// SubscriptionBridge lists and calls one brain's connector tools. Namespace
// is the service prefix ("gmail", "google_calendar"); tool names are full
// ("gmail.search_emails").
type SubscriptionBridge interface {
	SubscriptionTools(ctx context.Context, brain, namespace string) ([]SubscriptionTool, error)
	CallSubscriptionTool(ctx context.Context, brain, tool string, arguments json.RawMessage) (json.RawMessage, error)
}

var subscriptionResourcePattern = regexp.MustCompile(`\Asubscription://(codex|claude)/([a-z][a-z0-9_]{0,63})\z`)
var subscriptionToolPattern = regexp.MustCompile(`\A[a-z][a-z0-9_]{0,63}\.[a-z][a-z0-9_]{0,127}\z`)

// ValidSubscriptionToolName reports whether a full tool name has Noids' form.
func ValidSubscriptionToolName(name string) bool { return subscriptionToolPattern.MatchString(name) }

// SubscriptionResource names a brain's service as a connector resource.
func SubscriptionResource(brain, namespace string) string {
	return "subscription://" + brain + "/" + namespace
}

// Service names what a connection reaches: its kind, or for one that goes
// through a subscription the service behind it, such as gmail.
func (d Descriptor) Service() string {
	if d.Kind == KindSubscription {
		if _, namespace, err := ParseSubscriptionResource(d.Resource); err == nil {
			return namespace
		}
	}
	return d.Kind
}

// ParseSubscriptionResource returns the brain and service namespace.
func ParseSubscriptionResource(resource string) (string, string, error) {
	match := subscriptionResourcePattern.FindStringSubmatch(resource)
	if match == nil {
		return "", "", errors.New("subscription connector resource must be subscription://codex/<service> or subscription://claude/<service>")
	}
	return match[1], match[2], nil
}

func validateSubscriptionDescriptor(d Descriptor) error {
	if _, _, err := ParseSubscriptionResource(d.Resource); err != nil {
		return err
	}
	if d.Authentication != AuthNone {
		return errors.New("subscription connectors sign in through the subscription; use --auth none")
	}
	if d.OAuthClientID != "" || d.OAuthAuthorizeURL != "" || d.OAuthTokenURL != "" || d.OAuthRedirectURL != "" || d.OAuthScopes != "" || d.SearchTool != "" || d.ReadTool != "" || d.ActionTool != "" {
		return errors.New("subscription connectors take no OAuth settings or tool mappings")
	}
	return nil
}

func subscriptionOperations() []Operation {
	call := json.RawMessage(`{"type":"object","required":["tool","arguments"],"properties":{"tool":{"type":"string","description":"Full tool name from status, for example gmail.search_emails."},"arguments":{"type":"object"}},"additionalProperties":false}`)
	return []Operation{
		{ID: "status", Description: "List this service's tools from the subscription, with which are read-only, without calling any of them.", Capability: action.ConnectedRead, InputSchema: json.RawMessage(`{"type":"object","properties":{},"additionalProperties":false}`), OutputSchema: json.RawMessage(`{"type":"object"}`)},
		{ID: "read", Description: "Call one read-only tool of this service through the subscription. Tools not marked read-only are refused here; use action.", Capability: action.ConnectedRead, InputSchema: call, OutputSchema: json.RawMessage(`{"type":"object"}`)},
		{ID: "action", Description: "Prepare one tool call that sends, creates, changes or deletes something, for exact approval before the subscription runs it. Never retried automatically.", Capability: action.Publish, InputSchema: json.RawMessage(`{"type":"object","required":["payload"],"properties":{"payload":` + string(call) + `},"additionalProperties":false}`), OutputSchema: json.RawMessage(`{"type":"object"}`)},
	}
}

type subscriptionCall struct {
	Tool      string          `json:"tool"`
	Arguments json.RawMessage `json:"arguments"`
}

func decodeSubscriptionCall(raw []byte, namespace string) (subscriptionCall, error) {
	var call subscriptionCall
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&call); err != nil || decoder.More() {
		return call, errors.New("subscription call requires exactly tool and arguments")
	}
	if !subscriptionToolPattern.MatchString(call.Tool) || !strings.HasPrefix(call.Tool, namespace+".") {
		return call, fmt.Errorf("tool %q is not a %s tool", call.Tool, namespace)
	}
	trimmed := bytes.TrimSpace(call.Arguments)
	if len(trimmed) == 0 || trimmed[0] != '{' || !json.Valid(trimmed) {
		return call, errors.New("subscription call arguments must be one JSON object")
	}
	call.Arguments = trimmed
	return call, nil
}

func (r Runtime) subscriptionTool(ctx context.Context, brain, namespace, name string) (SubscriptionTool, error) {
	tools, err := r.Subscription.SubscriptionTools(ctx, brain, namespace)
	if err != nil {
		return SubscriptionTool{}, err
	}
	for _, tool := range tools {
		if tool.Name == name {
			return tool, nil
		}
	}
	return SubscriptionTool{}, fmt.Errorf("the subscription has no tool %q; it may need connecting in that app", name)
}

func (r Runtime) invokeSubscription(ctx context.Context, descriptor Descriptor, operation Operation, raw json.RawMessage) (Result, error) {
	if r.Subscription == nil {
		return Result{}, errors.New("no subscription is plugged in to reach this connector")
	}
	brain, namespace, err := ParseSubscriptionResource(descriptor.Resource)
	if err != nil {
		return Result{}, err
	}
	var data []byte
	switch operation.ID {
	case "status":
		if err := decodeEmptyInput(raw); err != nil {
			return Result{}, err
		}
		tools, err := r.Subscription.SubscriptionTools(ctx, brain, namespace)
		if err != nil {
			return Result{}, err
		}
		if len(tools) == 0 {
			return Result{}, fmt.Errorf("the %s subscription shows no %s tools; connect that app in the subscription first", brain, namespace)
		}
		data = nativeJSON(map[string]any{"brain": brain, "service": namespace, "tools": tools})
	case "read":
		call, err := decodeSubscriptionCall(raw, namespace)
		if err != nil {
			return Result{}, err
		}
		tool, err := r.subscriptionTool(ctx, brain, namespace, call.Tool)
		if err != nil {
			return Result{}, err
		}
		if !tool.ReadOnly {
			return Result{}, fmt.Errorf("%s can send or change something; prepare it with action for review", call.Tool)
		}
		data, err = r.Subscription.CallSubscriptionTool(ctx, brain, call.Tool, call.Arguments)
		if err != nil {
			return Result{}, err
		}
	default:
		return Result{}, fmt.Errorf("subscription operation %q runs only after review", operation.ID)
	}
	if len(data) > maxHTTPJSONBytes {
		return Result{}, errors.New("subscription connector response exceeds 256 KiB")
	}
	digest := sha256.Sum256(data)
	return Result{Data: data, Provenance: Provenance{ConnectorID: descriptor.ID, Operation: operation.ID, Resource: descriptor.Resource, RetrievedAt: r.now(), Bytes: int64(len(data)), SHA256: hex.EncodeToString(digest[:])}}, nil
}

// prepareSubscriptionAction checks the reviewed call names a real write tool
// of this service, and binds the review to that tool.
func prepareSubscriptionAction(descriptor Descriptor, payload []byte) (string, error) {
	_, namespace, err := ParseSubscriptionResource(descriptor.Resource)
	if err != nil {
		return "", err
	}
	call, err := decodeSubscriptionCall(payload, namespace)
	if err != nil {
		return "", err
	}
	return descriptor.Resource + "#tool=" + call.Tool, nil
}

func (r Runtime) executeSubscriptionAction(ctx context.Context, descriptor Descriptor, payload []byte) (ExecutionEvidence, error) {
	if r.Subscription == nil {
		return ExecutionEvidence{}, errors.New("no subscription is plugged in to reach this connector")
	}
	brain, namespace, err := ParseSubscriptionResource(descriptor.Resource)
	if err != nil {
		return ExecutionEvidence{}, err
	}
	call, err := decodeSubscriptionCall(payload, namespace)
	if err != nil {
		return ExecutionEvidence{}, err
	}
	tool, err := r.subscriptionTool(ctx, brain, namespace, call.Tool)
	if err != nil {
		return ExecutionEvidence{}, err
	}
	if tool.ReadOnly {
		return ExecutionEvidence{}, fmt.Errorf("%s is read-only; call it with read", call.Tool)
	}
	response, err := r.Subscription.CallSubscriptionTool(ctx, brain, call.Tool, call.Arguments)
	if err != nil {
		return ExecutionEvidence{}, action.MarkUncertain(err)
	}
	digest := sha256.Sum256(response)
	return ExecutionEvidence{ResponseSHA256: hex.EncodeToString(digest[:])}, nil
}

// GoogleRouteRemovedNotice is shown for a Google connection saved before
// 17 December 2026, when connecting your own Google Cloud project was
// removed. Saved connections stay in the settings file untouched.
const GoogleRouteRemovedNotice = "Google connections through your own Google Cloud project were removed on 17 December 2026. In Connections choose Use your subscription's Gmail and Calendar, which needs no project or key. You can remove this old connection."

// RetiredKinds maps a connector kind the app no longer runs to the notice it
// shows instead. The app sets it at start; the package itself retires none.
var RetiredKinds = map[string]string{}
