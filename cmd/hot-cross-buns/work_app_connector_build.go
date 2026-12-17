package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/gongahkia/hot-cross-buns/internal/action"
	"github.com/gongahkia/hot-cross-buns/internal/auth"
	"github.com/gongahkia/hot-cross-buns/internal/connector"
	"github.com/gongahkia/hot-cross-buns/internal/workrun"
)

// Building a connector from the chat: look for what exists first (a saved
// connection, the subscription's own app, a remote MCP server in the
// official registry), add a remote MCP connection after review, keep its key
// in the Keychain (entered in Connections, never in the chat), sign in with
// OAuth where the server offers it, and prove it works with a real read.

// mcpRegistryURL is the official MCP server registry; tests replace it.
var mcpRegistryURL = "https://registry.modelcontextprotocol.io/v0/servers"

type registryServer struct {
	Name        string   `json:"name"`
	Description string   `json:"description,omitempty"`
	Remotes     []string `json:"remote_urls,omitempty"`
}

func searchMCPRegistry(ctx context.Context, query string) ([]registryServer, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, mcpRegistryURL+"?limit=10&search="+url.QueryEscape(query), nil)
	if err != nil {
		return nil, err
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("the MCP registry answered %d", response.StatusCode)
	}
	var page struct {
		Servers []json.RawMessage `json:"servers"`
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, 2<<20)).Decode(&page); err != nil {
		return nil, err
	}
	type entry struct {
		Name        string `json:"name"`
		Description string `json:"description"`
		Remotes     []struct {
			Type string `json:"type"`
			URL  string `json:"url"`
		} `json:"remotes"`
		Server *json.RawMessage `json:"server"`
	}
	var out []registryServer
	for _, raw := range page.Servers {
		var item entry
		if json.Unmarshal(raw, &item) != nil {
			continue
		}
		if item.Server != nil { // newer registry pages nest the server
			var nested entry
			if json.Unmarshal(*item.Server, &nested) == nil {
				item = nested
			}
		}
		server := registryServer{Name: item.Name, Description: truncateText(item.Description, 200)}
		for _, remote := range item.Remotes {
			if strings.HasPrefix(remote.URL, "https://") {
				server.Remotes = append(server.Remotes, remote.URL)
			}
		}
		if server.Name != "" {
			out = append(out, server)
		}
	}
	return out, nil
}

func truncateText(text string, limit int) string {
	text = strings.TrimSpace(text)
	if len(text) > limit {
		return text[:limit] + "…"
	}
	return text
}

// inspectConnectorSources is what exists for a service before anything is built.
func (c hotCrossBunsAppController) inspectConnectorSources(ctx context.Context, query string) (any, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, errors.New(`say which service to look for, for example query "linear"`)
	}
	needle := strings.ToLower(query)
	result := map[string]any{"query": query,
		"order": "Prefer a saved connection, then the subscription's own app, then a remote server from the registry. Build a new connection only if none fits, and say what you found."}
	_, settings, err := connectorSettings()
	if err != nil {
		return nil, err
	}
	var saved []map[string]string
	for _, d := range settings.Connectors {
		if strings.Contains(strings.ToLower(d.ID+" "+d.Name+" "+d.Resource), needle) {
			saved = append(saved, map[string]string{"id": d.ID, "name": d.Name, "kind": d.Kind})
		}
	}
	result["saved_connections"] = saved
	if tools, err := subscriptionBridge.SubscriptionTools(ctx, "codex", ""); err != nil {
		result["subscription_issue"] = boundedCheckError(err)
	} else {
		apps := map[string]int{}
		for _, tool := range tools {
			app, _, _ := strings.Cut(tool.Name, ".")
			if strings.Contains(strings.ToLower(app), needle) {
				apps[app]++
			}
		}
		var list []string
		for app := range apps {
			list = append(list, app)
		}
		sort.Strings(list)
		result["subscription_apps"] = list
	}
	if servers, err := searchMCPRegistry(ctx, query); err != nil {
		result["registry_issue"] = boundedCheckError(err)
	} else {
		result["registry_servers"] = servers
	}
	return result, nil
}

type connectorBuild struct {
	Action            string          `json:"action"`
	ID                string          `json:"id"`
	Name              string          `json:"name"`
	URL               string          `json:"url"`
	Auth              string          `json:"auth"`
	SearchTool        string          `json:"search_tool"`
	ReadTool          string          `json:"read_tool"`
	ActionTool        string          `json:"action_tool"`
	OAuthClientID     string          `json:"oauth_client_id"`
	OAuthAuthorizeURL string          `json:"oauth_authorize_url"`
	OAuthTokenURL     string          `json:"oauth_token_url"`
	OAuthScopes       string          `json:"oauth_scopes"`
	Operation         string          `json:"operation"`
	Arguments         json.RawMessage `json:"arguments"`
}

func (c hotCrossBunsAppController) prepareConnectorBuild(change workrun.AppChange) (workrun.AppMutation, error) {
	var input connectorBuild
	if err := workrun.DecodeAppArguments(change.Value, &input); err != nil {
		return workrun.AppMutation{}, err
	}
	switch input.Action {
	case "add":
		auth := strings.TrimSpace(input.Auth)
		if auth == "" {
			auth = connector.AuthNone
		}
		d := connector.Descriptor{Version: connector.DescriptorVersion, ID: strings.TrimSpace(input.ID), Name: strings.TrimSpace(input.Name), Kind: connector.KindRemoteMCP,
			Resource: strings.TrimSpace(input.URL), Authentication: auth, SearchTool: strings.TrimSpace(input.SearchTool), ReadTool: strings.TrimSpace(input.ReadTool), ActionTool: strings.TrimSpace(input.ActionTool),
			OAuthClientID: strings.TrimSpace(input.OAuthClientID), OAuthAuthorizeURL: strings.TrimSpace(input.OAuthAuthorizeURL), OAuthTokenURL: strings.TrimSpace(input.OAuthTokenURL), OAuthScopes: strings.TrimSpace(input.OAuthScopes)}
		if err := d.Validate(); err != nil {
			return workrun.AppMutation{}, err
		}
		next := map[string]string{
			connector.AuthNone:   "It needs no key: prove it with action prove.",
			connector.AuthBearer: "Ask the person to open Connections → " + d.Name + " and paste the key there, never in the chat; it is kept in the Keychain. Then prove it with action prove.",
			connector.AuthOAuth:  "Ask the person to open Connections → " + d.Name + " and press Sign in; the sign-in happens in their browser and the token is kept in the Keychain. Then prove it with action prove.",
		}[auth]
		return workrun.AppMutation{Review: true, Summary: "Connection added. " + next,
			Preview: map[string]any{"action": "Add a connection", "name": d.Name, "server": d.Resource, "sign_in": auth, "reads_with": strings.Trim(d.SearchTool+" "+d.ReadTool, " "), "acts_with": d.ActionTool,
				"effect": "Saves this connection. Nothing is read until it is proved; any action through it still waits for your exact approval."},
			Apply: func(context.Context) (any, error) {
				if err := addNativeConnection(d); err != nil {
					return nil, err
				}
				return map[string]any{"status": "added", "verified": false, "id": d.ID, "next_step": next}, nil
			}}, nil
	case "prove":
		id := strings.TrimSpace(input.ID)
		operation := input.Operation
		if operation == "" {
			operation = "status"
		}
		if operation != "status" && operation != "read" && operation != "search" {
			return workrun.AppMutation{}, errors.New(`prove with operation status, read or search`)
		}
		return workrun.AppMutation{Summary: "Checked the connection with a real call.", Preview: map[string]any{"prove": id, "operation": operation},
			Apply: func(ctx context.Context) (any, error) { return c.proveConnector(ctx, id, operation, input.Arguments) }}, nil
	}
	return workrun.AppMutation{}, errors.New(`use action "add" after looking at connector_sources, or "prove" to check a connection with a real read`)
}

// proveConnector makes a real call: the tool list (status) and, when asked,
// one read. It reports exactly what happened and never claims success
// without a successful call.
func (c hotCrossBunsAppController) proveConnector(ctx context.Context, id, operation string, arguments json.RawMessage) (any, error) {
	_, settings, err := connectorSettings()
	if err != nil {
		return nil, err
	}
	registry, err := connector.NewRegistry(settings.Connectors)
	if err != nil {
		return nil, err
	}
	credentials, err := auth.New(c.stateDir)
	if err != nil {
		return nil, err
	}
	runtime := connector.Runtime{Subscription: subscriptionBridge, Registry: registry, Credentials: credentials}
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	status, err := runtime.Invoke(ctx, action.Inspect, id, "status", json.RawMessage(`{}`))
	if err != nil {
		return map[string]any{"verified": false, "id": id, "step": "status", "issue": boundedCheckError(err), "next_step": "Diagnose this failure (sign-in, key or address); do not claim the connection works."}, nil
	}
	result := map[string]any{"verified": operation == "status", "id": id, "status": status}
	if operation != "status" {
		if len(arguments) == 0 {
			arguments = json.RawMessage(`{}`)
		}
		read, err := runtime.Invoke(ctx, action.Inspect, id, operation, arguments)
		if err != nil {
			result["verified"], result["step"], result["issue"] = false, operation, boundedCheckError(err)
			return result, nil
		}
		result["verified"], result["read"] = true, read
	}
	return result, nil
}
