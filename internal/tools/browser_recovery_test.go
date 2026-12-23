package tools

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/gongahkia/bag-of-noids/internal/agent"
)

func TestBrowserUncertainActionRequiresFreshSnapshotOfSameTab(t *testing.T) {
	var progress BrowserRecovery
	call := func(name, tab string) agent.ToolCall {
		data, _ := json.Marshal(map[string]string{"tab_id": tab})
		return agent.ToolCall{Name: name, Arguments: data}
	}
	click := call("browser_click", "primary")
	progress.After(click, BrowserDispatchError{Tab: "primary", Err: errors.New("transport timed out")})
	if err := progress.Before(click); err == nil {
		t.Fatal("action retried before reconciliation")
	}
	progress.After(call("browser_snapshot", "secondary"), nil)
	progress.After(call("browser_snapshot", "primary"), errors.New("tab unavailable"))
	if err := progress.Check(); err == nil {
		t.Fatal("unrelated or failed observation confirmed the action")
	}
	progress.After(call("browser_snapshot", "primary"), nil)
	if err := progress.Before(click); err != nil {
		t.Fatal(err)
	}
}
