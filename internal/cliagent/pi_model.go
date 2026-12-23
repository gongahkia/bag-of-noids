package cliagent

import (
	"bufio"
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gongahkia/bag-of-noids/internal/agent"
)

// PiModelProvider is the Noids provider ID for models served through the
// user's installed Pi. Its model names are "<pi provider>/<pi model>".
const PiModelProvider = "pi"

//go:embed pi_bridge.mjs
var piBridgeScript []byte

const piPackageName = "@earendil-works/pi-coding-agent"

// piMinimumVersion is the oldest Pi whose model runtime the bridge was
// checked against (getAvailableSnapshot and complete).
var piMinimumVersion = [3]int{0, 85, 0}

var piModelNamePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:@+-]{0,95}/[A-Za-z0-9][A-Za-z0-9._:@+/-]{0,191}$`)

// PiInstall locates the user's installed Pi package and the Node runtime.
type PiInstall struct {
	Node    string
	Index   string
	Version string
}

// FindPi locates the installed `pi` command's package. It reads only the
// package manifest; it does not start Pi.
func FindPi() (PiInstall, error) {
	command, err := exec.LookPath("pi")
	if err != nil {
		return PiInstall{}, errors.New("install Pi and put it on Bag of Noids' PATH")
	}
	command, err = filepath.EvalSymlinks(command)
	if err != nil {
		return PiInstall{}, errors.New("the installed Pi could not be located")
	}
	node, err := exec.LookPath("node")
	if err != nil {
		return PiInstall{}, errors.New("Pi needs Node.js on Bag of Noids' PATH")
	}
	dir := filepath.Dir(command)
	for range 6 {
		data, readErr := os.ReadFile(filepath.Join(dir, "package.json"))
		if readErr == nil {
			var manifest struct {
				Name    string `json:"name"`
				Version string `json:"version"`
			}
			if json.Unmarshal(data, &manifest) == nil && manifest.Name == piPackageName {
				if !piVersionSupported(manifest.Version) {
					return PiInstall{}, fmt.Errorf("Pi %s is older than this bridge supports; run pi update", manifest.Version)
				}
				index := filepath.Join(dir, "dist", "index.js")
				if info, err := os.Stat(index); err != nil || !info.Mode().IsRegular() {
					return PiInstall{}, errors.New("the installed Pi package has no model runtime")
				}
				return PiInstall{Node: node, Index: index, Version: manifest.Version}, nil
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return PiInstall{}, errors.New("the pi command is not the Pi coding agent package")
}

func piVersionSupported(version string) bool {
	parts := strings.SplitN(strings.SplitN(version, "-", 2)[0], ".", 3)
	if len(parts) != 3 {
		return false
	}
	for i, part := range parts {
		value, err := strconv.Atoi(part)
		if err != nil {
			return false
		}
		if value != piMinimumVersion[i] {
			return value > piMinimumVersion[i]
		}
	}
	return true
}

// PiCatalogModel is one model Pi can use with the user's current logins.
type PiCatalogModel struct {
	Provider      string   `json:"provider"`
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	ContextWindow int      `json:"context_window"`
	MaxTokens     int      `json:"max_tokens"`
	Input         []string `json:"input"`
	Local         bool     `json:"local"`
}

// NoidsName is the model name Noids stores for this Pi model.
func (m PiCatalogModel) NoidsName() string { return m.Provider + "/" + m.ID }

// PiBridge owns one long-lived Node process that serves model requests
// through Pi's runtime. Requests run concurrently and are matched by ID.
type PiBridge struct {
	Install PiInstall
	// Command, when set, replaces the Node process (tests).
	Command func() *exec.Cmd

	mu      sync.Mutex
	process *piProcess
}

type piProcess struct {
	stdin   io.WriteCloser
	cmd     *exec.Cmd
	writeMu sync.Mutex
	mu      sync.Mutex
	pending map[string]chan piReply
	done    chan struct{}
	failure string
}

type piReply struct {
	Error   string          `json:"error"`
	Models  json.RawMessage `json:"models"`
	Message json.RawMessage `json:"message"`
}

func (b *PiBridge) start(ctx context.Context) (*piProcess, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.process != nil {
		select {
		case <-b.process.done:
		default:
			return b.process, nil
		}
	}
	var cmd *exec.Cmd
	cleanup := func() {}
	if b.Command != nil {
		cmd = b.Command()
	} else {
		dir, err := os.MkdirTemp("", "noids-pi-bridge-")
		if err != nil {
			return nil, err
		}
		cleanup = func() { os.RemoveAll(dir) }
		script := filepath.Join(dir, "bridge.mjs")
		if err := os.WriteFile(script, piBridgeScript, 0600); err != nil {
			cleanup()
			return nil, err
		}
		cmd = exec.Command(b.Install.Node, script, b.Install.Index)
	}
	cmd.Stderr = io.Discard
	stdin, err := cmd.StdinPipe()
	if err != nil {
		cleanup()
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		cleanup()
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		cleanup()
		return nil, errors.New("could not start the Pi bridge")
	}
	process := &piProcess{stdin: stdin, cmd: cmd, pending: map[string]chan piReply{}, done: make(chan struct{})}
	ready := make(chan struct{})
	go func() {
		defer cleanup()
		reader := bufio.NewReaderSize(stdout, 64*1024)
		signalled := false
		for {
			line, err := reader.ReadBytes('\n')
			if len(line) > 0 {
				var envelope struct {
					ID    string `json:"id"`
					Ready bool   `json:"ready"`
					piReply
				}
				if json.Unmarshal(line, &envelope) == nil {
					if envelope.Ready && !signalled {
						signalled = true
						close(ready)
						cleanup()
					} else if envelope.ID != "" {
						process.mu.Lock()
						reply := process.pending[envelope.ID]
						delete(process.pending, envelope.ID)
						process.mu.Unlock()
						if reply != nil {
							reply <- envelope.piReply
						}
					}
				}
			}
			if err != nil {
				break
			}
		}
		cmd.Wait()
		process.mu.Lock()
		process.failure = "the Pi bridge stopped"
		for id, reply := range process.pending {
			delete(process.pending, id)
			close(reply)
		}
		process.mu.Unlock()
		close(process.done)
	}()
	timer := time.NewTimer(45 * time.Second)
	defer timer.Stop()
	select {
	case <-ready:
	case <-process.done:
		return nil, errors.New("the Pi bridge could not load Pi's model runtime")
	case <-timer.C:
		cmd.Process.Kill()
		return nil, errors.New("the Pi bridge did not start in time")
	case <-ctx.Done():
		cmd.Process.Kill()
		return nil, ctx.Err()
	}
	b.process = process
	return process, nil
}

func (b *PiBridge) call(ctx context.Context, op map[string]any) (piReply, error) {
	process, err := b.start(ctx)
	if err != nil {
		return piReply{}, err
	}
	token := make([]byte, 8)
	rand.Read(token)
	id := hex.EncodeToString(token)
	op["id"] = id
	data, err := json.Marshal(op)
	if err != nil {
		return piReply{}, err
	}
	reply := make(chan piReply, 1)
	process.mu.Lock()
	if process.failure != "" {
		process.mu.Unlock()
		return piReply{}, errors.New(process.failure)
	}
	process.pending[id] = reply
	process.mu.Unlock()
	process.writeMu.Lock()
	_, err = process.stdin.Write(append(data, '\n'))
	process.writeMu.Unlock()
	if err != nil {
		return piReply{}, errors.New("the Pi bridge is not accepting requests")
	}
	select {
	case value, ok := <-reply:
		if !ok {
			return piReply{}, errors.New("the Pi bridge stopped during the request")
		}
		if value.Error != "" {
			return piReply{}, errors.New("Pi: " + strings.Join(strings.Fields(value.Error), " "))
		}
		return value, nil
	case <-ctx.Done():
		abort, _ := json.Marshal(map[string]any{"op": "abort", "target": id})
		process.writeMu.Lock()
		process.stdin.Write(append(abort, '\n'))
		process.writeMu.Unlock()
		process.mu.Lock()
		delete(process.pending, id)
		process.mu.Unlock()
		return piReply{}, ctx.Err()
	}
}

// Close stops the bridge process.
func (b *PiBridge) Close() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.process != nil {
		b.process.stdin.Close()
		b.process.cmd.Process.Kill()
		b.process = nil
	}
}

// Models lists the models Pi offers with the user's current logins. It reads
// Pi's local catalogue and credential state and makes no model request.
func (b *PiBridge) Models(ctx context.Context) ([]PiCatalogModel, error) {
	reply, err := b.call(ctx, map[string]any{"op": "models"})
	if err != nil {
		return nil, err
	}
	var models []PiCatalogModel
	if json.Unmarshal(reply.Models, &models) != nil {
		return nil, errors.New("Pi returned an unreadable model list")
	}
	valid := models[:0]
	for _, model := range models {
		if piModelNamePattern.MatchString(model.NoidsName()) && len(valid) < 512 {
			if model.Name == "" || len(model.Name) > 128 || strings.ContainsAny(model.Name, "\r\n") {
				model.Name = model.ID
			}
			valid = append(valid, model)
		}
	}
	return valid, nil
}

// PiModel sends one Noids model turn through Pi's runtime. Noids keeps the
// history, tools, permissions and results; Pi never executes a tool.
type PiModel struct {
	Bridge *PiBridge
	// Name is "<pi provider>/<pi model>".
	Name string
}

// ValidPiModelName reports whether name has the "<provider>/<model>" form.
func ValidPiModelName(name string) bool { return piModelNamePattern.MatchString(name) }

func (m PiModel) Complete(ctx context.Context, request agent.TurnRequest) (agent.Turn, error) {
	if err := ctx.Err(); err != nil {
		return agent.Turn{}, err
	}
	if m.Bridge == nil || !ValidPiModelName(m.Name) {
		return agent.Turn{}, errors.New("choose a Pi model as provider/model")
	}
	if request.Computer != nil || request.Output != nil && len(request.Tools) != 0 {
		return agent.Turn{}, errors.New("unsupported Pi request")
	}
	provider, name, _ := strings.Cut(m.Name, "/")
	tools := request.Tools
	system := request.System
	if request.RequiredTool != "" {
		tools = nil
		for _, tool := range request.Tools {
			if tool.Name == request.RequiredTool {
				tools = []agent.ToolDefinition{tool}
				break
			}
		}
		if len(tools) == 0 {
			return agent.Turn{}, errors.New("the required Noids tool is unavailable")
		}
		system += "\nThis turn requires a call to " + request.RequiredTool + "."
	}
	allowed := make(map[string]bool, len(tools))
	definitions := make([]map[string]any, 0, len(tools))
	for _, tool := range tools {
		allowed[tool.Name] = true
		parameters := tool.Parameters
		if len(parameters) == 0 || !json.Valid(parameters) {
			parameters = json.RawMessage(`{"type":"object","properties":{}}`)
		}
		definitions = append(definitions, map[string]any{"name": tool.Name, "description": tool.Description, "parameters": parameters})
	}
	messages, err := piMessages(request.Messages)
	if err != nil {
		return agent.Turn{}, err
	}
	piContext := map[string]any{"systemPrompt": system, "messages": messages}
	if len(definitions) > 0 {
		piContext["tools"] = definitions
	}
	reply, err := m.Bridge.call(ctx, map[string]any{"op": "complete", "provider": provider, "model": name, "context": piContext, "required": request.RequiredTool != ""})
	if err != nil {
		return agent.Turn{}, err
	}
	turn, err := piTurn(reply.Message, allowed)
	if err != nil {
		return agent.Turn{}, err
	}
	return turn, nil
}

type piAssistant struct {
	Role    string `json:"role"`
	API     string `json:"api"`
	Content []struct {
		Type      string          `json:"type"`
		Text      string          `json:"text"`
		ID        string          `json:"id"`
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	} `json:"content"`
	Usage struct {
		Input      int64 `json:"input"`
		Output     int64 `json:"output"`
		CacheRead  int64 `json:"cacheRead"`
		CacheWrite int64 `json:"cacheWrite"`
	} `json:"usage"`
	StopReason string `json:"stopReason"`
}

func piTurn(raw json.RawMessage, allowed map[string]bool) (agent.Turn, error) {
	var message piAssistant
	if json.Unmarshal(raw, &message) != nil || message.Role != "assistant" {
		return agent.Turn{}, errors.New("Pi returned an unreadable response")
	}
	var turn agent.Turn
	var text strings.Builder
	for _, block := range message.Content {
		switch block.Type {
		case "text":
			text.WriteString(block.Text)
		case "toolCall":
			if !allowed[block.Name] {
				return agent.Turn{}, fmt.Errorf("Pi requested a tool Noids did not offer: %q", block.Name)
			}
			arguments := block.Arguments
			if len(arguments) == 0 || string(arguments) == "null" {
				arguments = json.RawMessage(`{}`)
			}
			var object map[string]any
			if json.Unmarshal(arguments, &object) != nil {
				return agent.Turn{}, errors.New("Pi returned tool arguments that are not an object")
			}
			if block.ID == "" || len(block.ID) > 256 || len(turn.ToolCalls) >= 16 {
				return agent.Turn{}, errors.New("Pi returned an invalid tool call")
			}
			turn.ToolCalls = append(turn.ToolCalls, agent.ToolCall{ID: block.ID, Name: block.Name, Arguments: arguments})
		}
	}
	turn.Text = text.String()
	turn.Usage = agent.Usage{
		ModelRequests: 1, Reported: true,
		InputTokens:  message.Usage.Input + message.Usage.CacheRead + message.Usage.CacheWrite,
		OutputTokens: message.Usage.Output,
	}
	// The exact assistant message lets Pi replay provider state (such as
	// reasoning items) on the next turn.
	if len(raw) <= 512*1024 {
		turn.ProviderData = append(json.RawMessage(nil), raw...)
	}
	return turn, nil
}

func piMessages(messages []agent.Message) ([]any, error) {
	now := time.Now().UnixMilli()
	result := make([]any, 0, len(messages))
	for _, message := range messages {
		switch message.Role {
		case agent.RoleAgent:
			var replay struct {
				Role string `json:"role"`
				API  string `json:"api"`
			}
			if len(message.ProviderData) > 0 && json.Unmarshal(message.ProviderData, &replay) == nil && replay.Role == "assistant" && replay.API != "" {
				result = append(result, message.ProviderData)
				continue
			}
			content := []any{}
			if message.Content != "" {
				content = append(content, map[string]any{"type": "text", "text": message.Content})
			}
			for _, call := range message.ToolCalls {
				var arguments any = map[string]any{}
				if len(call.Arguments) > 0 && json.Unmarshal(call.Arguments, &arguments) != nil {
					return nil, errors.New("history contains invalid tool arguments")
				}
				content = append(content, map[string]any{"type": "toolCall", "id": call.ID, "name": call.Name, "arguments": arguments})
			}
			stop := "stop"
			if len(message.ToolCalls) > 0 {
				stop = "toolUse"
			}
			result = append(result, map[string]any{
				"role": "assistant", "content": content, "api": "noids-history", "provider": "noids", "model": "history",
				"usage":      map[string]any{"input": 0, "output": 0, "cacheRead": 0, "cacheWrite": 0, "totalTokens": 0, "cost": map[string]any{"input": 0, "output": 0, "cacheRead": 0, "cacheWrite": 0, "total": 0}},
				"stopReason": stop, "timestamp": now,
			})
		case agent.RoleTool:
			content := []any{map[string]any{"type": "text", "text": message.Content}}
			content = append(content, piImages(message.Images)...)
			result = append(result, map[string]any{"role": "toolResult", "toolCallId": message.ToolCallID, "toolName": message.ToolName, "content": content, "isError": false, "timestamp": now})
		default:
			text := message.Content
			if message.Role == agent.RoleSystem {
				text = "Host note: " + text
			}
			for _, attachment := range message.Attachments {
				text += "\n\n" + agent.AttachmentText(attachment)
			}
			if len(message.Images) == 0 {
				result = append(result, map[string]any{"role": "user", "content": text, "timestamp": now})
				continue
			}
			content := []any{map[string]any{"type": "text", "text": text}}
			content = append(content, piImages(message.Images)...)
			result = append(result, map[string]any{"role": "user", "content": content, "timestamp": now})
		}
	}
	return result, nil
}

func piImages(images []agent.Image) []any {
	result := make([]any, 0, len(images))
	for _, image := range images {
		result = append(result, map[string]any{"type": "image", "data": base64.StdEncoding.EncodeToString(image.Data), "mimeType": image.MediaType})
	}
	return result
}
