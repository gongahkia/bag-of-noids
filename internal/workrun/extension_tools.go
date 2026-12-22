package workrun

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"sync"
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
	attempts    *sync.Map
	completed   *[]extensionAttempt
}

// Scoped to one tool of one bundle in this Work request. Standalone calls
// and composition steps share decisions without retaining argument values.
type extensionAttempt struct {
	attempts *sync.Map
	key      [sha256.Size]byte
}

var (
	extensionCallPending   = errors.New("an identical extension call is already in progress")
	extensionCallDeclined  = errors.New("the user declined this call. Wait for a new request")
	extensionCallUncertain = errors.New("the previous extension call may have had an effect. Verify the result before asking for a new request")
	extensionStepCompleted = errors.New("this step already completed. Check its effects before continuing")
)

func (t reviewedExtensionTool) Definition() agent.ToolDefinition { return t.inner.Definition() }

func (t reviewedExtensionTool) Execute(ctx context.Context, arguments json.RawMessage) (agent.ToolResult, error) {
	value, err := extension.DecodeValue(arguments)
	if err != nil {
		return agent.ToolResult{}, err
	}
	if validator, ok := t.inner.(interface{ ValidateArguments(json.RawMessage) error }); ok {
		if err := validator.ValidateArguments(arguments); err != nil {
			return agent.ToolResult{}, err
		}
	}
	canonical, err := json.Marshal(value)
	if err != nil {
		return agent.ToolResult{}, err
	}
	attempt := extensionAttempt{t.attempts, sha256.Sum256(canonical)}
	if reason, exists := t.attempts.LoadOrStore(attempt.key, extensionCallPending); exists {
		return agent.ToolResult{}, reason.(error)
	}
	defer t.attempts.CompareAndDelete(attempt.key, extensionCallPending)
	store, err := extensionaccess.Open(t.request.StateDir)
	if err != nil {
		return agent.ToolResult{}, err
	}
	policy, err := store.Get()
	if err != nil {
		return agent.ToolResult{}, err
	}
	if policy.Allows(t.scope) {
		return t.run(ctx, store, arguments, attempt)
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
		t.attempts.Store(attempt.key, extensionCallDeclined)
		if t.steps > 0 {
			return agent.ToolResult{}, extensionCallDeclined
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
	return t.run(ctx, store, arguments, attempt)
}

// run executes the sidecar and keeps a record of failures for the user's
// Extensions settings page. Cancellation is not a failure of the tool.
func (t reviewedExtensionTool) run(ctx context.Context, store extensionaccess.Store, arguments json.RawMessage, attempt extensionAttempt) (agent.ToolResult, error) {
	result, err := t.inner.Execute(ctx, arguments)
	if effect, ok := t.inner.(interface{ MayHaveSideEffects() bool }); ok && effect.MayHaveSideEffects() {
		if err != nil {
			t.attempts.Store(attempt.key, extensionCallUncertain)
		} else if t.completed != nil {
			t.attempts.Store(attempt.key, extensionStepCompleted)
			*t.completed = append(*t.completed, attempt)
		}
	}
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
		if tool.ShowsOnly {
			result = append(result, shownCardTool{tool.Tool})
			continue
		}
		scope := extensionaccess.Scope{Extension: tool.Extension, Hash: tool.Hash, Tool: tool.Tool.Definition().Name}
		if !foreground && !policy.Allows(scope) {
			continue
		}
		reviewed := reviewedExtensionTool{inner: tool.Tool, scope: scope, access: tool.Access, request: request, attempts: &sync.Map{}}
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
	// ShowsOnly marks a tool that runs no program and only shows a card made
	// of its own arguments, so it needs no review and works in every run.
	ShowsOnly bool
}

// shownCardTool marks a ShowsOnly tool so it stays listed from the start.
type shownCardTool struct{ agent.Tool }
