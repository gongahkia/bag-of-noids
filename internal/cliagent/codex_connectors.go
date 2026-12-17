package cliagent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
)

// codexAppsServer is the MCP server through which a Codex sign-in exposes
// its connected apps (Gmail, Google Calendar, Google Drive and others).
const codexAppsServer = "codex_apps"

// ConnectorTool is one tool a Codex sign-in's connected app exposes, with
// the app's own read-only and destructive hints.
type ConnectorTool struct {
	Name        string          `json:"name"`
	Title       string          `json:"title,omitempty"`
	Description string          `json:"description,omitempty"`
	InputSchema json.RawMessage `json:"input_schema,omitempty"`
	ReadOnly    bool            `json:"read_only"`
	Destructive bool            `json:"destructive,omitempty"`
}

// codexConnectorArgs keeps the App Server free of shell, images, agents,
// plugins and hooks. Only apps stay on, so the sign-in's connectors are
// reachable. No model turn ever runs in this process.
func codexConnectorArgs() []string {
	args := []string{"app-server", "--stdio"}
	for _, feature := range []string{"shell_tool", "image_generation", "view_image", "multi_agent", "multi_agent_v2", "plugins", "hooks", "skill_search", "code_mode_host"} {
		args = append(args, "--disable", feature)
	}
	return append(args, "-c", "project_doc_max_bytes=0", "-c", `web_search="disabled"`, "-c", `cli_auth_credentials_store="file"`)
}

type connectorCacheEntry struct {
	at    time.Time
	tools []ConnectorTool
}

var connectorCache = struct {
	sync.Mutex
	entries map[string]connectorCacheEntry
}{entries: map[string]connectorCacheEntry{}}

const connectorCacheTTL = 5 * time.Minute

func (m CodexModel) connectorSession(ctx context.Context) (*rpcWire, func(), error) {
	if !m.Config.UsesCodexLogin() {
		return nil, nil, errors.New("Codex connectors need the Codex ChatGPT sign-in")
	}
	wire, closeProcess, err := m.openArgs(ctx, false, codexConnectorArgs(), 8*1024*1024)
	if err != nil {
		return nil, nil, err
	}
	if err := initializeCodexModel(ctx, wire); err != nil {
		closeProcess()
		return nil, nil, err
	}
	return wire, closeProcess, nil
}

// ConnectorTools lists the tools of one connected app ("gmail",
// "google_calendar"). Results are cached briefly per Codex home.
func (m CodexModel) ConnectorTools(ctx context.Context, namespace string) ([]ConnectorTool, error) {
	all, err := m.allConnectorTools(ctx)
	if err != nil {
		return nil, err
	}
	var tools []ConnectorTool
	for _, tool := range all {
		if namespace == "" || strings.HasPrefix(tool.Name, namespace+".") { // "" lists every app
			tools = append(tools, tool)
		}
	}
	return tools, nil
}

func (m CodexModel) allConnectorTools(ctx context.Context) ([]ConnectorTool, error) {
	key := m.Config.Executable + "\x00" + m.Config.CodexHome
	connectorCache.Lock()
	entry, ok := connectorCache.entries[key]
	connectorCache.Unlock()
	if ok && time.Since(entry.at) < connectorCacheTTL {
		return entry.tools, nil
	}
	wire, closeSession, err := m.connectorSession(ctx)
	if err != nil {
		return nil, err
	}
	defer closeSession()
	var tools []ConnectorTool
	cursor := ""
	for page := 0; page < 20; page++ {
		params := map[string]any{"serverName": codexAppsServer, "detail": "toolsAndAuthOnly"}
		if cursor != "" {
			params["cursor"] = cursor
		}
		raw, err := wire.Call(ctx, "mcpServerStatus/list", params)
		if err != nil {
			return nil, err
		}
		found, next, err := parseConnectorStatus(raw)
		if err != nil {
			return nil, err
		}
		tools = append(tools, found...)
		if next == "" {
			break
		}
		cursor = next
	}
	connectorCache.Lock()
	connectorCache.entries[key] = connectorCacheEntry{at: time.Now(), tools: tools}
	connectorCache.Unlock()
	return tools, nil
}

func parseConnectorStatus(raw json.RawMessage) ([]ConnectorTool, string, error) {
	var page struct {
		Data []struct {
			Name  string `json:"name"`
			Tools map[string]struct {
				Name        string          `json:"name"`
				Title       string          `json:"title"`
				Description string          `json:"description"`
				InputSchema json.RawMessage `json:"inputSchema"`
				Annotations struct {
					ReadOnly    *bool `json:"readOnlyHint"`
					Destructive *bool `json:"destructiveHint"`
				} `json:"annotations"`
			} `json:"tools"`
		} `json:"data"`
		NextCursor string `json:"nextCursor"`
	}
	if err := json.Unmarshal(raw, &page); err != nil {
		return nil, "", errors.New("Codex returned an unreadable connector list")
	}
	var tools []ConnectorTool
	for _, server := range page.Data {
		if server.Name != codexAppsServer {
			continue
		}
		for key, tool := range server.Tools {
			name := tool.Name
			if name == "" || !strings.Contains(name, ".") {
				name = key
			}
			description := tool.Description
			if len(description) > 600 {
				description = description[:600]
			}
			tools = append(tools, ConnectorTool{
				Name: name, Title: tool.Title, Description: description, InputSchema: tool.InputSchema,
				ReadOnly:    tool.Annotations.ReadOnly != nil && *tool.Annotations.ReadOnly,
				Destructive: tool.Annotations.Destructive == nil || *tool.Annotations.Destructive,
			})
		}
	}
	return tools, page.NextCursor, nil
}

// CallConnectorTool runs one connected-app tool through Codex. The caller
// decides beforehand whether the call needs review.
func (m CodexModel) CallConnectorTool(ctx context.Context, tool string, arguments json.RawMessage) (json.RawMessage, error) {
	session, err := m.OpenConnectorSession(ctx)
	if err != nil {
		return nil, err
	}
	defer session.Close()
	return session.Call(ctx, tool, arguments)
}

// ConnectorSession keeps one App Server open for several connector calls,
// so a check that reads a few pages starts Codex once.
type ConnectorSession struct {
	mu     sync.Mutex
	wire   *rpcWire
	close  func()
	thread string
}

// OpenConnectorSession starts the App Server and an ephemeral read-only
// thread. The process stops when ctx ends or Close is called.
func (m CodexModel) OpenConnectorSession(ctx context.Context) (*ConnectorSession, error) {
	wire, closeSession, err := m.connectorSession(ctx)
	if err != nil {
		return nil, err
	}
	raw, err := wire.Call(ctx, "thread/start", map[string]any{"ephemeral": true, "approvalPolicy": "never", "sandbox": "read-only"})
	if err != nil {
		closeSession()
		return nil, err
	}
	var thread struct{ Thread struct{ ID string } }
	if json.Unmarshal(raw, &thread) != nil || thread.Thread.ID == "" {
		closeSession()
		return nil, errors.New("Codex App Server returned no thread")
	}
	return &ConnectorSession{wire: wire, close: closeSession, thread: thread.Thread.ID}, nil
}

// Call runs one tool in the session. Calls are serialized.
func (s *ConnectorSession) Call(ctx context.Context, tool string, arguments json.RawMessage) (json.RawMessage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.wire == nil {
		return nil, errors.New("the Codex connector session is closed")
	}
	raw, err := s.wire.Call(ctx, "mcpServer/tool/call", map[string]any{"server": codexAppsServer, "threadId": s.thread, "tool": tool, "arguments": arguments})
	if err != nil {
		return nil, err
	}
	return connectorCallResult(raw)
}

// Close stops the App Server. It is safe to call more than once.
func (s *ConnectorSession) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.wire != nil {
		s.close()
		s.wire, s.close = nil, nil
	}
}

func connectorCallResult(raw json.RawMessage) (json.RawMessage, error) {
	var result struct {
		Content           []json.RawMessage `json:"content"`
		IsError           *bool             `json:"isError"`
		StructuredContent json.RawMessage   `json:"structuredContent"`
	}
	if err := json.Unmarshal(raw, &result); err != nil {
		return nil, errors.New("Codex returned an unreadable tool result")
	}
	if result.IsError != nil && *result.IsError {
		text := ""
		for _, item := range result.Content {
			var part struct{ Text string }
			if json.Unmarshal(item, &part) == nil && part.Text != "" {
				text = part.Text
				break
			}
		}
		if len(text) > 300 {
			text = text[:300]
		}
		return nil, fmt.Errorf("the connector reported an error: %s", strings.TrimSpace(text))
	}
	out := map[string]any{"content": result.Content}
	if len(result.StructuredContent) > 0 && string(result.StructuredContent) != "null" {
		out["structured"] = result.StructuredContent
	}
	return json.Marshal(out)
}
