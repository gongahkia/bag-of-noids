package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"reflect"
	"strings"
	"time"

	"github.com/gongahkia/bag-of-noids/internal/connector"
)

// claudeSubscription reaches the Gmail and Google Calendar connectors of the
// signed-in Claude Code CLI (claude.ai connectors). Noids holds no Google
// credential: Claude Code signs in. Claude Code has no direct "call this
// tool" command, so each call is one locked-down `claude -p` turn that may
// use exactly the requested tool and no built-in tools. Noids checks that the
// model called that tool with exactly the requested arguments, and returns
// the tool's own result from the event stream, never the model's text.
type claudeSubscription struct{}

// claudeConnectorServers maps Noids' service namespaces to Claude Code's
// connector names as they appear in tool names (mcp__<server>__<tool>).
var claudeConnectorServers = map[string]string{
	"gmail":           "claude_ai_Gmail",
	"google_calendar": "claude_ai_Google_Calendar",
}

// claudeReadOnlyPrefixes classify Claude connector tools, which arrive
// without read-only hints in the event stream. Anything else is treated as
// a write and needs exact approval.
var claudeReadOnlyPrefixes = []string{"get_", "list_", "search_", "read_", "find_", "query_", "fetch_"}

func claudeToolReadOnly(name string) bool {
	for _, prefix := range claudeReadOnlyPrefixes {
		if strings.HasPrefix(name, prefix) {
			return true
		}
	}
	return false
}

func claudeExecutable() (string, error) {
	path, err := exec.LookPath("claude")
	if err != nil {
		return "", errors.New("install Claude Code (claude) and put it on Bag of Noids' PATH")
	}
	return path, nil
}

// runClaudeTurn runs one `claude -p` turn and returns its stream-json lines.
// stopAtInit ends the process as soon as the session's init event arrives,
// before any model work.
func runClaudeTurn(ctx context.Context, prompt string, allowed []string, stopAtInit bool) ([]json.RawMessage, error) {
	path, err := claudeExecutable()
	if err != nil {
		return nil, err
	}
	args := []string{"-p", "--output-format", "stream-json", "--verbose", "--no-session-persistence",
		"--tools", "", "--disable-slash-commands", "--max-turns", "2", "--permission-mode", "dontAsk"}
	if len(allowed) > 0 {
		args = append(args, "--allowedTools", strings.Join(allowed, ","))
	}
	args = append(args, prompt)
	command := exec.CommandContext(ctx, path, args...)
	command.Dir = os.TempDir()
	command.Stdin = nil
	var stderr bytes.Buffer
	command.Stderr = &stderr
	stdout, err := command.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := command.Start(); err != nil {
		return nil, fmt.Errorf("start Claude Code: %w", err)
	}
	var events []json.RawMessage
	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 0, 64*1024), 8<<20)
	for scanner.Scan() {
		line := append(json.RawMessage(nil), bytes.TrimSpace(scanner.Bytes())...)
		if len(line) == 0 || !json.Valid(line) {
			continue
		}
		events = append(events, line)
		if stopAtInit && claudeEventIs(line, "system", "init") {
			_ = command.Process.Kill()
			break
		}
	}
	waitErr := command.Wait()
	if stopAtInit && len(events) > 0 {
		return events, nil
	}
	if waitErr != nil && len(events) == 0 {
		detail := strings.TrimSpace(stderr.String())
		if len(detail) > 200 {
			detail = detail[:200]
		}
		return nil, fmt.Errorf("Claude Code failed: %s", detail)
	}
	return events, nil
}

func claudeEventIs(raw json.RawMessage, kind, subtype string) bool {
	var event struct {
		Type    string `json:"type"`
		Subtype string `json:"subtype"`
	}
	return json.Unmarshal(raw, &event) == nil && event.Type == kind && (subtype == "" || event.Subtype == subtype)
}

// claudeToolsFromInit reads one service's tools from the init event.
func claudeToolsFromInit(events []json.RawMessage, namespace string) ([]connector.SubscriptionTool, error) {
	server, ok := claudeConnectorServers[namespace]
	if !ok {
		return nil, fmt.Errorf("Claude Code has no %s connector Noids knows", namespace)
	}
	for _, raw := range events {
		if !claudeEventIs(raw, "system", "init") {
			continue
		}
		var init struct {
			Tools      []string `json:"tools"`
			MCPServers []struct {
				Name   string `json:"name"`
				Status string `json:"status"`
			} `json:"mcp_servers"`
		}
		if err := json.Unmarshal(raw, &init); err != nil {
			return nil, err
		}
		label := strings.ReplaceAll(strings.TrimPrefix(server, "claude_ai_"), "_", " ")
		for _, status := range init.MCPServers {
			if status.Name == "claude.ai "+label && status.Status != "connected" {
				return nil, fmt.Errorf("Claude Code's %s connector is %s for background use; run claude, open /mcp and sign in to %s, then check again", label, status.Status, label)
			}
		}
		prefix := "mcp__" + server + "__"
		var out []connector.SubscriptionTool
		for _, full := range init.Tools {
			name, found := strings.CutPrefix(full, prefix)
			if !found {
				continue
			}
			tool := namespace + "." + name
			if !connector.ValidSubscriptionToolName(tool) {
				continue
			}
			out = append(out, connector.SubscriptionTool{Name: tool, ReadOnly: claudeToolReadOnly(name)})
		}
		return out, nil
	}
	return nil, errors.New("Claude Code did not report its tools")
}

// claudeToolResult finds the one call of want and returns its result as
// {"content": ...}. The call's input must equal arguments exactly.
func claudeToolResult(events []json.RawMessage, want string, arguments json.RawMessage) (json.RawMessage, error) {
	var expected any
	if err := json.Unmarshal(arguments, &expected); err != nil {
		return nil, err
	}
	callID := ""
	for _, raw := range events {
		var event struct {
			Type    string `json:"type"`
			Message struct {
				Content []struct {
					Type      string          `json:"type"`
					ID        string          `json:"id"`
					Name      string          `json:"name"`
					Input     json.RawMessage `json:"input"`
					ToolUseID string          `json:"tool_use_id"`
					Content   json.RawMessage `json:"content"`
					IsError   bool            `json:"is_error"`
				} `json:"content"`
			} `json:"message"`
		}
		if json.Unmarshal(raw, &event) != nil {
			continue
		}
		for _, part := range event.Message.Content {
			switch {
			case event.Type == "assistant" && part.Type == "tool_use":
				if callID != "" || part.Name != want {
					return nil, fmt.Errorf("Claude Code called %s instead of exactly one %s; nothing was used", part.Name, want)
				}
				var got any
				if json.Unmarshal(part.Input, &got) != nil || !reflect.DeepEqual(got, expected) {
					return nil, errors.New("Claude Code changed the call's arguments; nothing was used")
				}
				callID = part.ID
			case event.Type == "user" && part.Type == "tool_result" && callID != "" && part.ToolUseID == callID:
				if part.IsError {
					text := strings.TrimSpace(string(part.Content))
					if len(text) > 200 {
						text = text[:200]
					}
					return nil, fmt.Errorf("the connector refused the call: %s", text)
				}
				content := part.Content
				if len(bytes.TrimSpace(content)) > 0 && bytes.TrimSpace(content)[0] == '"' {
					var text string
					_ = json.Unmarshal(content, &text)
					content, _ = json.Marshal([]map[string]string{{"type": "text", "text": text}})
				}
				return json.Marshal(map[string]json.RawMessage{"content": content})
			}
		}
	}
	if callID == "" {
		return nil, fmt.Errorf("Claude Code did not call %s", want)
	}
	return nil, fmt.Errorf("Claude Code called %s but returned no result", want)
}

func (claudeSubscription) SubscriptionTools(ctx context.Context, brain, namespace string) ([]connector.SubscriptionTool, error) {
	if brain != "claude" {
		return nil, fmt.Errorf("subscription %q has no connector bridge", brain)
	}
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	events, err := runClaudeTurn(ctx, "Reply with the single word ok.", nil, true)
	if err != nil {
		return nil, err
	}
	return claudeToolsFromInit(events, namespace)
}

func (claudeSubscription) CallSubscriptionTool(ctx context.Context, brain, tool string, arguments json.RawMessage) (json.RawMessage, error) {
	if brain != "claude" {
		return nil, fmt.Errorf("subscription %q has no connector bridge", brain)
	}
	namespace, name, ok := strings.Cut(tool, ".")
	server, known := claudeConnectorServers[namespace]
	if !ok || !known {
		return nil, fmt.Errorf("Claude Code has no connector for %s", tool)
	}
	full := "mcp__" + server + "__" + name
	compact := new(bytes.Buffer)
	if err := json.Compact(compact, arguments); err != nil {
		return nil, err
	}
	prompt := "Call the tool " + full + " exactly once with exactly these arguments and nothing else: " + compact.String() + "\nDo not call any other tool. After the result arrives, reply with the single word done."
	events, err := runClaudeTurn(ctx, prompt, []string{full}, false)
	if err != nil {
		return nil, err
	}
	return claudeToolResult(events, full, compact.Bytes())
}

// routedSubscription sends each call to the subscription its connection
// names: Codex or Claude Code.
type routedSubscription struct{}

func (routedSubscription) bridge(brain string) (connector.SubscriptionBridge, error) {
	switch brain {
	case "codex":
		return codexSubscription{}, nil
	case "claude":
		return claudeSubscription{}, nil
	}
	return nil, fmt.Errorf("subscription %q has no connector bridge", brain)
}

func (r routedSubscription) SubscriptionTools(ctx context.Context, brain, namespace string) ([]connector.SubscriptionTool, error) {
	bridge, err := r.bridge(brain)
	if err != nil {
		return nil, err
	}
	return bridge.SubscriptionTools(ctx, brain, namespace)
}

func (r routedSubscription) CallSubscriptionTool(ctx context.Context, brain, tool string, arguments json.RawMessage) (json.RawMessage, error) {
	bridge, err := r.bridge(brain)
	if err != nil {
		return nil, err
	}
	return bridge.CallSubscriptionTool(ctx, brain, tool, arguments)
}
