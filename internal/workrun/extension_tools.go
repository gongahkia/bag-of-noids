package workrun

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/gongahkia/hot-cross-buns/internal/agent"
	"github.com/gongahkia/hot-cross-buns/internal/extension"
	"github.com/gongahkia/hot-cross-buns/internal/extensionaccess"
	"github.com/gongahkia/hot-cross-buns/internal/workspace"
)

// ExtensionReview is the host-built preview for one extension tool call.
type ExtensionReview struct {
	Kind      string          `json:"kind"`
	Extension string          `json:"extension"`
	Hash      string          `json:"bundle_sha256,omitempty"`
	Tool      string          `json:"tool"`
	Arguments json.RawMessage `json:"arguments"`
	Access    string          `json:"access,omitempty"`
	Effect    string          `json:"effect"`
	Step      int             `json:"step,omitempty"`
	Steps     int             `json:"steps,omitempty"`
}

// reviewedExtensionTool runs a user-installed extension tool only when the
// user allowed this exact tool of this exact bundle: once, in a foreground
// review, or always, through a saved grant. The sidecar itself runs sandboxed.
type reviewedExtensionTool struct {
	inner       agent.Tool
	scope       extensionaccess.Scope
	access      string
	request     Request
	step, steps int
}

func (t reviewedExtensionTool) Definition() agent.ToolDefinition { return t.inner.Definition() }

func (t reviewedExtensionTool) Execute(ctx context.Context, arguments json.RawMessage) (agent.ToolResult, error) {
	if !json.Valid(arguments) {
		return agent.ToolResult{}, errors.New("extension tool arguments must be valid JSON")
	}
	if validator, ok := t.inner.(interface{ ValidateArguments(json.RawMessage) error }); ok {
		if err := validator.ValidateArguments(arguments); err != nil {
			return agent.ToolResult{}, err
		}
	}
	store, err := extensionaccess.Open(t.request.StateDir)
	if err != nil {
		return agent.ToolResult{}, err
	}
	policy, err := store.Get()
	if err != nil {
		return agent.ToolResult{}, err
	}
	if policy.Allows(t.scope) {
		return t.run(ctx, store, arguments)
	}
	if t.request.ApproveExtensionCall == nil || !t.request.ForegroundApp {
		return agent.ToolResult{}, errors.New("this extension tool needs review in the foreground Hot Cross Buns app; the user can always allow it there")
	}
	effect := "Run this installed extension tool, sandboxed without network access and without write access to your files."
	if t.access != "" {
		effect = "Run this installed extension tool. " + t.access
	}
	choice, err := t.request.ApproveExtensionCall(ctx, ExtensionReview{
		Kind: "extension_call", Extension: t.scope.Extension, Hash: t.scope.Hash, Tool: t.scope.Tool, Arguments: arguments, Access: t.access,
		Effect: effect,
		Step:   t.step, Steps: t.steps,
	})
	if err != nil {
		return agent.ToolResult{}, err
	}
	if err := ctx.Err(); err != nil {
		return agent.ToolResult{}, err
	}
	switch choice {
	case "deny":
		if t.steps > 0 {
			return agent.ToolResult{}, errors.New("the user declined this step. Wait for a new request")
		}
		return agent.ToolResult{Content: "The user declined this extension tool call. Do not retry it without a fresh request."}, nil
	case "always":
		if err := store.Grant(t.scope); err != nil {
			return agent.ToolResult{}, err
		}
	case "once":
	default:
		return agent.ToolResult{}, errors.New("invalid extension permission choice")
	}
	return t.run(ctx, store, arguments)
}

// run executes the sidecar and keeps a record of failures for the user's
// Extensions settings page. Cancellation is not a failure of the tool.
func (t reviewedExtensionTool) run(ctx context.Context, store extensionaccess.Store, arguments json.RawMessage) (agent.ToolResult, error) {
	result, err := t.inner.Execute(ctx, arguments)
	if err != nil && ctx.Err() == nil {
		_ = store.RecordFailure(extensionaccess.Failure{At: time.Now().UTC(), Extension: t.scope.Extension, Hash: t.scope.Hash, Tool: t.scope.Tool, Arguments: extension.DiagnosticArguments(arguments), Error: err.Error()})
	}
	return result, err
}

// extensionTools exposes enabled extension tools. Foreground chat offers
// every tool behind a review; other runs, such as scheduled Work, offer only
// tools the user always allowed for the installed bundle.
func extensionTools(request Request, root workspace.Root) []agent.Tool {
	if request.ExtensionTools == nil || request.StateDir == "" {
		return nil
	}
	foreground := request.ForegroundApp && request.ApproveExtensionCall != nil
	var policy extensionaccess.Policy
	if !foreground {
		store, err := extensionaccess.Open(request.StateDir)
		if err != nil {
			return nil
		}
		if policy, err = store.Get(); err != nil {
			return nil
		}
	}
	var result []agent.Tool
	members := make(extensionComposition)
	for _, tool := range request.ExtensionTools(root) {
		scope := extensionaccess.Scope{Extension: tool.Extension, Hash: tool.Hash, Tool: tool.Tool.Definition().Name}
		if !foreground && !policy.Allows(scope) {
			continue
		}
		reviewed := reviewedExtensionTool{inner: tool.Tool, scope: scope, access: tool.Access, request: request}
		result = append(result, reviewed)
		members[scope.Tool] = reviewed
	}
	if len(members) >= 2 {
		result = append(result, members)
	}
	return result
}

// ExtensionTool is one sidecar tool with the exact extension bundle that
// declares it.
type ExtensionTool struct {
	Extension string
	Hash      string
	// Access describes the extension's declared network and storage.
	Access string
	Tool   agent.Tool
}
