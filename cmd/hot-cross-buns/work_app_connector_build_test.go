package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gongahkia/hot-cross-buns/internal/connector"
	"github.com/gongahkia/hot-cross-buns/internal/workrun"
)

type listingBridge struct{ tools []connector.SubscriptionTool }

func (b listingBridge) SubscriptionTools(context.Context, string, string) ([]connector.SubscriptionTool, error) {
	return b.tools, nil
}
func (listingBridge) CallSubscriptionTool(context.Context, string, string, json.RawMessage) (json.RawMessage, error) {
	return json.RawMessage(`{}`), nil
}

func TestConnectorSourcesLookBeforeBuilding(t *testing.T) {
	c := followupControllerForTest(t)
	registry := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("search") != "linear" {
			t.Errorf("registry query = %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"servers":[{"server":{"name":"app.linear/linear","description":"Linear issues","remotes":[{"type":"streamable-http","url":"https://mcp.linear.example/mcp"}]}}]}`))
	}))
	defer registry.Close()
	priorURL, priorBridge := mcpRegistryURL, subscriptionBridge
	mcpRegistryURL, subscriptionBridge = registry.URL, listingBridge{tools: []connector.SubscriptionTool{{Name: "linear.search_issues", ReadOnly: true}, {Name: "gmail.get_profile", ReadOnly: true}}}
	t.Cleanup(func() { mcpRegistryURL, subscriptionBridge = priorURL, priorBridge })

	found, err := c.Inspect(context.Background(), workrun.AppQuery{Topic: "connector_sources", Query: "linear", ConversationID: c.request.ConversationID})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(found)
	for _, want := range []string{`"subscription_apps":["linear"]`, "https://mcp.linear.example/mcp", "Prefer a saved connection"} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("sources miss %s: %s", want, raw)
		}
	}

	add := func(value map[string]any) (workrun.AppMutation, error) {
		data, _ := json.Marshal(value)
		return c.Prepare(context.Background(), workrun.AppChange{Setting: "connector", ConversationID: c.request.ConversationID, Value: data})
	}
	mutation, err := add(map[string]any{"action": "add", "id": "linear", "name": "Linear", "url": "https://mcp.linear.example/mcp", "auth": "bearer", "search_tool": "search_issues"})
	if err != nil || !mutation.Review {
		t.Fatalf("adding must be reviewed: %+v %v", mutation, err)
	}
	if !strings.Contains(mutation.Summary, "never in the chat") {
		t.Fatalf("key guidance missing: %s", mutation.Summary)
	}
	if _, err := add(map[string]any{"action": "add", "id": "bad", "name": "Bad", "url": "http://plain.example", "search_tool": "x"}); err == nil {
		t.Fatal("a plain-http server was accepted")
	}
	prove, err := add(map[string]any{"action": "prove", "id": "missing", "operation": "read"})
	if err != nil {
		t.Fatal(err)
	}
	result, err := prove.Apply(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if result.(map[string]any)["verified"] != false {
		t.Fatalf("an unknown connection was reported working: %+v", result)
	}
}
