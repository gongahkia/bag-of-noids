package tools

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sort"

	"github.com/gongahkia/hot-cross-buns/internal/agent"
)

type BrowserDispatchError struct {
	Tab string
	Err error
}

func (e BrowserDispatchError) Error() string {
	return fmt.Sprintf("browser action outcome is uncertain; inspect the current tab with browser_snapshot before retrying: %v", e.Err)
}

func (e BrowserDispatchError) Unwrap() error { return e.Err }

// BrowserRecovery keeps unverified browser effects separate from the worker's
// prompt. A new observation of the same tab is required before another action.
type BrowserRecovery struct {
	pending map[string]bool
}

func (r *BrowserRecovery) After(call agent.ToolCall, err error) {
	var dispatch BrowserDispatchError
	if errors.As(err, &dispatch) {
		if r.pending == nil {
			r.pending = make(map[string]bool)
		}
		r.pending[dispatch.Tab] = true
	} else if err == nil && call.Name == "browser_snapshot" {
		delete(r.pending, browserRecoveryTab(call))
	}
}

// Require makes the next step in a tab a fresh look at it.
func (r *BrowserRecovery) Require(tab string) {
	if tab == "" {
		return
	}
	if r.pending == nil {
		r.pending = make(map[string]bool)
	}
	r.pending[tab] = true
}

// Pending lists the tabs that still need a fresh look.
func (r *BrowserRecovery) Pending() []string {
	return slices.Sorted(maps.Keys(r.pending))
}

// RequireAfter is Require for the tab a cut-off call was working in.
func (r *BrowserRecovery) RequireAfter(call agent.ToolCall) { r.Require(browserRecoveryTab(call)) }

func (r *BrowserRecovery) Before(call agent.ToolCall) error {
	switch call.Name {
	case "browser_navigate", "browser_click", "browser_fill", "browser_select", "browser_press", "browser_download", "browser_upload", "browser_sign_in":
		if r.pending[browserRecoveryTab(call)] {
			return r.Check()
		}
	}
	return nil
}

func (r *BrowserRecovery) Check() error {
	if len(r.pending) == 0 {
		return nil
	}
	tabs := make([]string, 0, len(r.pending))
	for tab := range r.pending {
		tabs = append(tabs, tab)
	}
	sort.Strings(tabs)
	return agent.ToolResultRequired{Name: "browser_snapshot", Reason: fmt.Sprintf("inspect these tabs before reporting an outcome or retrying the prior browser action: %q", tabs)}
}

func browserRecoveryTab(call agent.ToolCall) string {
	var args struct {
		Tab string `json:"tab_id"`
	}
	_ = json.Unmarshal(call.Arguments, &args)
	return args.Tab
}
