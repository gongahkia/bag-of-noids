package cliagent

// ACP (Agent Client Protocol) adapter. Noids is the ACP client: it starts an
// installed agent CLI, offers Noids' tools to it as an MCP server, and keeps
// its own loop in charge. When the agent calls a Noids tool the turn is
// suspended and returned to Noids' runner as a tool call; the next Complete
// delivers the result and resumes the same ACP turn. The agent's own tools
// are refused through ACP permission requests, and it runs in an empty
// scratch folder. Thought chunks, plans and the agent's tool activity are
// reported as visible reasoning.

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/gongahkia/bag-of-noids/internal/agent"
)

// ACPModelProvider is the Noids provider ID for ACP agents. Model names are
// "<agent id>" or "<agent id>/<agent model id>".
const ACPModelProvider = "acp"

const acpServerName = "bag-of-noids"

// acpToolPrefix marks Noids tools in the agent's tool list, so a permission
// request can be matched to them even when the agent omits the server name,
// and no built-in tool can share a name with one.
const acpToolPrefix = "noids_"

// ACPAgent describes how to start one ACP-speaking CLI.
type ACPAgent struct {
	ID, Name, Command string
	Args              []string
	// Reasoning records the live check (docs/ACP-AGENTS.md): "model" when
	// thoughts stream for reasoning models only, "hidden" when the agent
	// streamed none, "unverified" when no signed-in check has run.
	Reasoning string
}

// ACPAgents lists the agents Noids knows how to start. Commands and flags were
// checked against the installed CLIs; see docs/ACP-AGENTS.md.
var ACPAgents = []ACPAgent{
	{ID: "gemini", Name: "Gemini CLI", Command: "gemini", Args: []string{"--experimental-acp"}, Reasoning: "unverified"},
	{ID: "opencode", Name: "OpenCode", Command: "opencode", Args: []string{"acp"}, Reasoning: "model"},
	{ID: "qwen", Name: "Qwen Code", Command: "qwen", Args: []string{"--experimental-acp"}, Reasoning: "unverified"},
	{ID: "copilot", Name: "GitHub Copilot CLI", Command: "copilot", Args: []string{"--acp"}, Reasoning: "hidden"},
	{ID: "vibe", Name: "Mistral Vibe", Command: "vibe-acp", Reasoning: "unverified"},
	{ID: "goose", Name: "Goose", Command: "goose", Args: []string{"acp"}, Reasoning: "unverified"},
}

func FindACPAgent(id string) (ACPAgent, bool) {
	for _, a := range ACPAgents {
		if a.ID == id {
			return a, true
		}
	}
	return ACPAgent{}, false
}

// FindACPAgentByModel finds the agent for an "<agent>[/<model>]" name.
func FindACPAgentByModel(name string) (ACPAgent, string, bool) {
	id, model, _ := strings.Cut(name, "/")
	a, ok := FindACPAgent(id)
	return a, model, ok
}

// Installed reports whether the agent's command is on PATH.
func (a ACPAgent) Installed() bool { _, err := exec.LookPath(a.Command); return err == nil }

// ACPModel runs turns through one ACP agent.
type ACPModel struct {
	Agent ACPAgent
	// Model is the agent's own model ID; empty keeps the agent's default.
	Model string
	// Relay is the argv that bridges the agent's stdio MCP client to Noids.
	Relay []string
	// Env is the environment for the agent; nil inherits Noids'.
	Env []string
}

func (m ACPModel) SupportsVisualInput() bool { return false }

func (m ACPModel) Complete(ctx context.Context, request agent.TurnRequest) (agent.Turn, error) {
	return m.CompleteStream(ctx, request, nil)
}

func (m ACPModel) CompleteStream(ctx context.Context, request agent.TurnRequest, onText func(string)) (agent.Turn, error) {
	if len(m.Relay) == 0 {
		return agent.Turn{}, errors.New("the ACP tool relay is not configured")
	}
	session, prompt, err := acpSessions.take(ctx, m, request)
	if err != nil {
		return agent.Turn{}, err
	}
	turn, err := session.drain(ctx, request, prompt, onText)
	if err != nil {
		acpSessions.drop(session)
	}
	return turn, err
}

// ---- session registry ----

type acpRegistry struct {
	mu       sync.Mutex
	sessions []*acpSession
}

var acpSessions = &acpRegistry{}

// fingerprint covers the messages the agent already holds: everything except
// assistant messages, whose exact stored form belongs to Noids' runner.
func acpFingerprint(messages []agent.Message) (string, int) {
	h := sha256.New()
	n := 0
	for _, message := range messages {
		if message.Role == agent.RoleAgent {
			continue
		}
		n++
		fmt.Fprintf(h, "%s\x00%s\x00%s\x00", message.Role, message.ToolCallID, message.Content)
	}
	return hex.EncodeToString(h.Sum(nil)), n
}

func nonAssistant(messages []agent.Message) []agent.Message {
	var out []agent.Message
	for _, message := range messages {
		if message.Role != agent.RoleAgent {
			out = append(out, message)
		}
	}
	return out
}

func (r *acpRegistry) take(ctx context.Context, m ACPModel, request agent.TurnRequest) (*acpSession, string, error) {
	r.mu.Lock()
	r.reapLocked()
	visible := nonAssistant(request.Messages)
	for _, s := range r.sessions {
		if s.model.Agent.ID != m.Agent.ID || s.model.Model != m.Model || s.busy {
			continue
		}
		// A tool result for a suspended call resumes the same ACP turn.
		if len(s.waiting) > 0 && len(visible) > 0 {
			results := map[string]agent.Message{}
			for _, message := range visible {
				if message.Role == agent.RoleTool {
					results[message.ToolCallID] = message
				}
			}
			complete := true
			for id := range s.waiting {
				if _, ok := results[id]; !ok {
					complete = false
				}
			}
			if complete {
				s.busy = true
				r.mu.Unlock()
				s.setTools(request.Tools)
				for id, reply := range s.waiting {
					reply <- results[id]
				}
				s.waiting = map[string]chan agent.Message{}
				return s, "", nil
			}
			continue
		}
		// New user messages continue an idle session that already holds the
		// earlier conversation.
		if len(s.waiting) == 0 && s.seenCount > 0 && s.seenCount < len(visible) {
			if fp, _ := acpFingerprint(visible[:s.seenCount]); fp == s.seen {
				fresh := visible[s.seenCount:]
				var texts []string
				onlyUsers := true
				for _, message := range fresh {
					if message.Role != agent.RoleUser {
						onlyUsers = false
					}
					texts = append(texts, message.Content)
				}
				if onlyUsers {
					s.busy = true
					r.mu.Unlock()
					s.setTools(request.Tools)
					return s, strings.Join(texts, "\n\n"), nil
				}
			}
		}
	}
	r.mu.Unlock()
	s, err := startACPSession(ctx, m, request.Tools)
	if err != nil {
		return nil, "", err
	}
	r.mu.Lock()
	s.busy = true
	r.sessions = append(r.sessions, s)
	r.mu.Unlock()
	return s, acpTranscript(request), nil
}

func (r *acpRegistry) release(s *acpSession) {
	r.mu.Lock()
	s.busy = false
	s.lastUsed = time.Now()
	r.mu.Unlock()
}

func (r *acpRegistry) drop(s *acpSession) {
	r.mu.Lock()
	for i, candidate := range r.sessions {
		if candidate == s {
			r.sessions = append(r.sessions[:i], r.sessions[i+1:]...)
			break
		}
	}
	r.mu.Unlock()
	s.close()
}

const acpIdleLimit = 30 * time.Minute

func (r *acpRegistry) reapLocked() {
	kept := r.sessions[:0]
	for _, s := range r.sessions {
		if !s.busy && time.Since(s.lastUsed) > acpIdleLimit {
			go s.close()
			continue
		}
		kept = append(kept, s)
	}
	r.sessions = kept
}

// ---- one ACP session ----

type acpEvent struct {
	text, thought string
	call          *agent.ToolCall
	reply         chan agent.Message
	stop          string
	err           error
}

type acpSession struct {
	model    ACPModel
	cmd      *exec.Cmd
	wire     *jsonRPCWire
	id       string
	scratch  string
	listener net.Listener
	kill     func()
	token    string
	events   chan acpEvent

	toolsMu sync.Mutex
	tools   []agent.ToolDefinition
	mcp     *jsonRPCWire

	// Guarded by the registry lock.
	busy      bool
	waiting   map[string]chan agent.Message
	prompting bool
	seen      string
	seenCount int
	lastUsed  time.Time
	closeOnce sync.Once
}

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func startACPSession(ctx context.Context, m ACPModel, tools []agent.ToolDefinition) (*acpSession, error) {
	command, err := exec.LookPath(m.Agent.Command)
	if err != nil {
		return nil, fmt.Errorf("install %s and put %q on Bag of Noids' PATH", m.Agent.Name, m.Agent.Command)
	}
	scratch, err := os.MkdirTemp("", "noids-acp-")
	if err != nil {
		return nil, err
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		os.RemoveAll(scratch)
		return nil, err
	}
	s := &acpSession{model: m, scratch: scratch, listener: listener, token: randomHex(16), events: make(chan acpEvent, 256),
		waiting: map[string]chan agent.Message{}, lastUsed: time.Now()}
	s.setTools(tools)
	go s.serveMCP()
	cmd := exec.CommandContext(context.Background(), command, m.Agent.Args...)
	cmd.Dir = scratch
	if m.Env != nil {
		cmd.Env = m.Env
	}
	s.kill = ownProcess(cmd)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		s.close()
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		s.close()
		return nil, err
	}
	cmd.Stderr = io.Discard
	if os.Getenv("NOIDS_ACP_DEBUG") != "" {
		cmd.Stderr = os.Stderr
	}
	if err := cmd.Start(); err != nil {
		s.close()
		return nil, fmt.Errorf("start %s: %w", m.Agent.Name, err)
	}
	s.cmd = cmd
	s.wire = newJSONRPCWire(stdout, stdin, s.handleAgentRequest)
	setup, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	var initialized struct {
		ProtocolVersion int `json:"protocolVersion"`
	}
	if err := s.wire.call(setup, "initialize", map[string]any{"protocolVersion": 1,
		"clientCapabilities": map[string]any{"fs": map[string]any{"readTextFile": false, "writeTextFile": false}, "terminal": false},
		"clientInfo":         map[string]any{"name": "bag-of-noids", "version": "1"}}, &initialized); err != nil {
		s.close()
		return nil, fmt.Errorf("%s did not start an ACP session: %w", m.Agent.Name, err)
	}
	relay := map[string]any{"name": acpServerName, "command": m.Relay[0], "args": m.Relay[1:], "env": []map[string]string{
		{"name": "BAG_OF_NOIDS_INTERNAL_COMMANDS", "value": "1"},
		{"name": "BAG_OF_NOIDS_ACP_RELAY", "value": listener.Addr().String()},
		{"name": "BAG_OF_NOIDS_ACP_TOKEN", "value": s.token}}}
	var created struct {
		SessionID     string `json:"sessionId"`
		ConfigOptions []struct {
			ID string `json:"id"`
		} `json:"configOptions"`
	}
	if err := s.wire.call(setup, "session/new", map[string]any{"cwd": scratch, "mcpServers": []any{relay}}, &created); err != nil || created.SessionID == "" {
		s.close()
		if err == nil {
			err = errors.New("no session ID")
		}
		return nil, fmt.Errorf("%s could not open a session (is it signed in?): %w", m.Agent.Name, err)
	}
	s.id = created.SessionID
	if m.Model != "" {
		// Newer agents expose the model as a session config option; older
		// ones take session/set_model.
		method, params := "session/set_model", map[string]any{"sessionId": s.id, "modelId": m.Model}
		for _, option := range created.ConfigOptions {
			if option.ID == "model" {
				method, params = "session/set_config_option", map[string]any{"sessionId": s.id, "configId": "model", "value": m.Model}
			}
		}
		if err := s.wire.call(setup, method, params, nil); err != nil {
			s.close()
			return nil, fmt.Errorf("%s could not switch to model %q: %w", m.Agent.Name, m.Model, err)
		}
	}
	return s, nil
}

func (s *acpSession) setTools(tools []agent.ToolDefinition) {
	s.toolsMu.Lock()
	changed := len(tools) != len(s.tools)
	for i := 0; !changed && i < len(tools); i++ {
		changed = tools[i].Name != s.tools[i].Name
	}
	s.tools = append([]agent.ToolDefinition(nil), tools...)
	mcp := s.mcp
	s.toolsMu.Unlock()
	if changed && mcp != nil {
		_ = mcp.notify("notifications/tools/list_changed", map[string]any{})
	}
}

func (s *acpSession) close() {
	s.closeOnce.Do(func() {
		if s.wire != nil && s.id != "" {
			_ = s.wire.notify("session/cancel", map[string]any{"sessionId": s.id})
		}
		if s.listener != nil {
			s.listener.Close()
		}
		if s.cmd != nil && s.cmd.Process != nil {
			s.kill()
			go s.cmd.Wait()
		}
		if s.wire != nil {
			s.wire.close()
		}
		if s.scratch != "" {
			os.RemoveAll(s.scratch)
		}
	})
}

// drain sends prompt (when non-empty) and reads the turn until it finishes or
// suspends on a Noids tool call.
func (s *acpSession) drain(ctx context.Context, request agent.TurnRequest, prompt string, onText func(string)) (agent.Turn, error) {
	if prompt != "" {
		go func() {
			var result struct {
				StopReason string `json:"stopReason"`
			}
			err := s.wire.call(context.Background(), "session/prompt", map[string]any{"sessionId": s.id, "prompt": []map[string]any{{"type": "text", "text": prompt}}}, &result)
			s.events <- acpEvent{stop: result.StopReason, err: err}
		}()
	}
	var text strings.Builder
	for {
		select {
		case <-ctx.Done():
			return agent.Turn{}, ctx.Err()
		case event := <-s.events:
			switch {
			case event.thought != "":
				agent.ReportReasoning(ctx, event.thought)
			case event.text != "":
				text.WriteString(event.text)
				if onText != nil {
					onText(event.text)
				}
			case event.call != nil:
				calls := []agent.ToolCall{*event.call}
				replies := map[string]chan agent.Message{event.call.ID: event.reply}
				// Parallel calls the agent already made join this turn.
				for more := true; more; {
					select {
					case next := <-s.events:
						if next.call != nil {
							calls = append(calls, *next.call)
							replies[next.call.ID] = next.reply
						} else {
							go func() { s.events <- next }()
							more = false
						}
					case <-time.After(50 * time.Millisecond):
						more = false
					}
				}
				acpSessions.mu.Lock()
				s.waiting = replies
				s.busy = false
				s.lastUsed = time.Now()
				acpSessions.mu.Unlock()
				return agent.Turn{Text: text.String(), ToolCalls: calls}, nil
			case event.err != nil || event.stop != "":
				if event.err != nil {
					return agent.Turn{}, fmt.Errorf("%s: %w", s.model.Agent.Name, event.err)
				}
				if event.stop == "refusal" && text.Len() == 0 {
					return agent.Turn{}, agent.CompletionRejected{Reason: s.model.Agent.Name + " declined this request."}
				}
				answer := strings.TrimSpace(text.String())
				if answer == "" {
					return agent.Turn{}, agent.EmptyModelOutput{Reason: "stop"}
				}
				acpSessions.mu.Lock()
				s.seen, s.seenCount = acpFingerprint(request.Messages)
				acpSessions.mu.Unlock()
				acpSessions.release(s)
				return agent.Turn{Text: answer}, nil
			}
		}
	}
}

// handleAgentRequest answers requests and notifications the agent sends.
func (s *acpSession) handleAgentRequest(method string, params json.RawMessage) (any, error) {
	switch method {
	case "session/update":
		var value struct {
			Update struct {
				Kind    string          `json:"sessionUpdate"`
				Content json.RawMessage `json:"content"`
				Title   string          `json:"title"`
				Status  string          `json:"status"`
				Entries []struct {
					Content, Status string
				} `json:"entries"`
			} `json:"update"`
		}
		if json.Unmarshal(params, &value) != nil {
			return nil, nil
		}
		u := value.Update
		switch u.Kind {
		case "agent_message_chunk":
			s.events <- acpEvent{text: contentText(u.Content)}
		case "agent_thought_chunk":
			s.events <- acpEvent{thought: contentText(u.Content)}
		case "plan":
			var lines []string
			for _, entry := range u.Entries {
				lines = append(lines, fmt.Sprintf("[%s] %s", entry.Status, entry.Content))
			}
			if len(lines) > 0 {
				s.events <- acpEvent{thought: "\nPlan:\n" + strings.Join(lines, "\n") + "\n"}
			}
		case "tool_call":
			if u.Title != "" && !strings.Contains(u.Title, acpToolPrefix) {
				s.events <- acpEvent{thought: "\n" + s.model.Agent.Name + " tool: " + u.Title + "\n"}
			}
		}
		return nil, nil
	case "session/request_permission":
		if os.Getenv("NOIDS_ACP_DEBUG") != "" {
			fmt.Fprintf(os.Stderr, "ACP permission request: %s\n", params)
		}
		var value struct {
			ToolCall struct {
				Title    string          `json:"title"`
				RawInput json.RawMessage `json:"rawInput"`
			} `json:"toolCall"`
			Options []struct {
				OptionID string `json:"optionId"`
				Kind     string `json:"kind"`
			} `json:"options"`
		}
		if json.Unmarshal(params, &value) != nil {
			return map[string]any{"outcome": map[string]any{"outcome": "cancelled"}}, nil
		}
		// Noids' own tools are reviewed by Noids when they run; the agent's
		// built-in tools are refused.
		want := "reject_once"
		if s.ownsTool(value.ToolCall.Title + " " + string(value.ToolCall.RawInput)) {
			want = "allow_once"
		} else {
			s.events <- acpEvent{thought: "\nRefused " + s.model.Agent.Name + "'s built-in tool: " + value.ToolCall.Title + "\n"}
		}
		for _, option := range value.Options {
			if option.Kind == want {
				return map[string]any{"outcome": map[string]any{"outcome": "selected", "optionId": option.OptionID}}, nil
			}
		}
		return map[string]any{"outcome": map[string]any{"outcome": "cancelled"}}, nil
	}
	return nil, errMethodNotFound
}

// ownsTool reports whether a permission request is for a Noids MCP tool.
func (s *acpSession) ownsTool(description string) bool {
	s.toolsMu.Lock()
	defer s.toolsMu.Unlock()
	for _, tool := range s.tools {
		if strings.Contains(description, acpToolPrefix+tool.Name) {
			return true
		}
	}
	return false
}

func contentText(raw json.RawMessage) string {
	var value struct {
		Type, Text string
	}
	if json.Unmarshal(raw, &value) == nil && value.Type == "text" {
		return value.Text
	}
	return ""
}

// ---- MCP server for Noids tools, reached through the relay ----

func (s *acpSession) serveMCP() {
	for {
		conn, err := s.listener.Accept()
		if err != nil {
			return
		}
		go func() {
			reader := bufio.NewReader(conn)
			line, err := reader.ReadString('\n')
			if err != nil || strings.TrimSpace(line) != s.token {
				conn.Close()
				return
			}
			wire := newJSONRPCWire(reader, conn, s.handleMCP)
			s.toolsMu.Lock()
			s.mcp = wire
			s.toolsMu.Unlock()
		}()
	}
}

func (s *acpSession) handleMCP(method string, params json.RawMessage) (any, error) {
	switch method {
	case "initialize":
		var value struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(params, &value)
		if value.ProtocolVersion == "" {
			value.ProtocolVersion = "2025-06-18"
		}
		return map[string]any{"protocolVersion": value.ProtocolVersion, "capabilities": map[string]any{"tools": map[string]any{"listChanged": true}},
			"serverInfo": map[string]any{"name": acpServerName, "version": "1"}}, nil
	case "notifications/initialized", "notifications/cancelled":
		return nil, nil
	case "ping":
		return map[string]any{}, nil
	case "tools/list":
		s.toolsMu.Lock()
		defer s.toolsMu.Unlock()
		tools := []map[string]any{}
		for _, tool := range s.tools {
			schema := tool.Parameters
			if len(schema) == 0 {
				schema = json.RawMessage(`{"type":"object"}`)
			}
			tools = append(tools, map[string]any{"name": acpToolPrefix + tool.Name, "description": tool.Description, "inputSchema": schema})
		}
		return map[string]any{"tools": tools}, nil
	case "tools/call":
		var value struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(params, &value); err != nil || !strings.HasPrefix(value.Name, acpToolPrefix) {
			return nil, errors.New("invalid tool call")
		}
		value.Name = strings.TrimPrefix(value.Name, acpToolPrefix)
		if len(value.Arguments) == 0 || string(value.Arguments) == "null" {
			value.Arguments = json.RawMessage(`{}`)
		}
		reply := make(chan agent.Message, 1)
		call := agent.ToolCall{ID: "acp_" + randomHex(8), Name: value.Name, Arguments: value.Arguments}
		s.events <- acpEvent{call: &call, reply: reply}
		result, ok := <-reply
		if !ok {
			return nil, errors.New("the task stopped before this tool finished")
		}
		return map[string]any{"content": []map[string]any{{"type": "text", "text": result.Content}}}, nil
	}
	return nil, errMethodNotFound
}

// acpTranscript renders a new session's first prompt.
func acpTranscript(request agent.TurnRequest) string {
	var b strings.Builder
	b.WriteString("You are working inside Bag of Noids, the user's local assistant. Follow these instructions:\n<instructions>\n")
	b.WriteString(request.System)
	b.WriteString("\n</instructions>\n\nUse only the tools from the \"" + acpServerName + "\" MCP server (their names start with " + acpToolPrefix + ") for files, commands, accounts, memory and the web. Do not use your own built-in tools; they are refused. Bag of Noids asks the user before any tool takes effect.\n")
	if request.Output != nil && len(request.Output.Schema) > 0 {
		b.WriteString("\nReturn your final answer as one JSON object matching this schema, with no Markdown:\n" + string(request.Output.Schema) + "\n")
	}
	if len(request.Messages) > 1 {
		b.WriteString("\nConversation so far:\n")
	}
	for i, message := range request.Messages {
		last := i == len(request.Messages)-1
		switch message.Role {
		case agent.RoleUser:
			if last {
				b.WriteString("\nLatest message from the user:\n" + message.Content + "\n")
			} else {
				b.WriteString("\nUser: " + message.Content + "\n")
			}
		case agent.RoleAgent:
			b.WriteString("\nAssistant: " + message.Content + "\n")
		case agent.RoleTool:
			b.WriteString("\nResult of " + message.ToolName + ": " + message.Content + "\n")
		default:
			b.WriteString("\n" + string(message.Role) + ": " + message.Content + "\n")
		}
	}
	return b.String()
}

// ACPRelay connects the agent's stdio MCP client to the session listener.
// Noids runs it as an internal command.
func ACPRelay(stdin io.Reader, stdout io.Writer) error {
	address, token := os.Getenv("BAG_OF_NOIDS_ACP_RELAY"), os.Getenv("BAG_OF_NOIDS_ACP_TOKEN")
	if host, _, err := net.SplitHostPort(address); err != nil || host != "127.0.0.1" || token == "" {
		return errors.New("this relay is started by Bag of Noids")
	}
	conn, err := net.Dial("tcp", address)
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err := io.WriteString(conn, token+"\n"); err != nil {
		return err
	}
	done := make(chan struct{}, 2)
	go func() { io.Copy(conn, stdin); conn.(*net.TCPConn).CloseWrite(); done <- struct{}{} }()
	go func() { io.Copy(stdout, conn); done <- struct{}{} }()
	<-done
	return nil
}

// ACPModels lists the models an agent offers in a new session, without
// sending a prompt. It returns nil when the agent offers no model choice.
func ACPModels(ctx context.Context, a ACPAgent) ([]string, error) {
	command, err := exec.LookPath(a.Command)
	if err != nil {
		return nil, err
	}
	scratch, err := os.MkdirTemp("", "noids-acp-models-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(scratch)
	cmd := exec.CommandContext(context.Background(), command, a.Args...)
	cmd.Dir = scratch
	kill := ownProcess(cmd)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	defer func() { kill(); _ = cmd.Wait() }()
	wire := newJSONRPCWire(stdout, stdin, func(string, json.RawMessage) (any, error) { return nil, errMethodNotFound })
	defer wire.close()
	if err := wire.call(ctx, "initialize", map[string]any{"protocolVersion": 1, "clientCapabilities": map[string]any{"fs": map[string]any{"readTextFile": false, "writeTextFile": false}, "terminal": false}}, nil); err != nil {
		return nil, err
	}
	var created struct {
		ConfigOptions []struct {
			ID      string `json:"id"`
			Options []struct {
				Value string `json:"value"`
			} `json:"options"`
		} `json:"configOptions"`
		Models struct {
			Available []struct {
				ModelID string `json:"modelId"`
			} `json:"availableModels"`
		} `json:"models"`
	}
	if err := wire.call(ctx, "session/new", map[string]any{"cwd": scratch, "mcpServers": []any{}}, &created); err != nil {
		return nil, err
	}
	var models []string
	for _, option := range created.ConfigOptions {
		if option.ID == "model" {
			for _, value := range option.Options {
				models = append(models, value.Value)
			}
		}
	}
	if len(models) == 0 {
		for _, model := range created.Models.Available {
			models = append(models, model.ModelID)
		}
	}
	return models, nil
}
