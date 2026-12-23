package cliagent

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"sync"
)

var errMethodNotFound = errors.New("method not found")

// jsonRPCWire is a newline-delimited JSON-RPC 2.0 peer: it can call the other
// side and answers the other side's requests with handle. Used for ACP and
// for Noids' MCP tool server.
type jsonRPCWire struct {
	writer  io.Writer
	writeMu sync.Mutex
	mu      sync.Mutex
	next    int
	pending map[string]chan rpcAnswer
	failure error
	handle  func(method string, params json.RawMessage) (any, error)
	closer  io.Closer
}

type rpcAnswer struct {
	result json.RawMessage
	err    error
}

func newJSONRPCWire(reader io.Reader, writer io.Writer, handle func(string, json.RawMessage) (any, error)) *jsonRPCWire {
	w := &jsonRPCWire{writer: writer, pending: map[string]chan rpcAnswer{}, handle: handle}
	if closer, ok := writer.(io.Closer); ok {
		w.closer = closer
	}
	go w.read(reader)
	return w
}

func (w *jsonRPCWire) send(value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	w.writeMu.Lock()
	defer w.writeMu.Unlock()
	_, err = w.writer.Write(append(data, '\n'))
	return err
}

func (w *jsonRPCWire) call(ctx context.Context, method string, params any, out any) error {
	w.mu.Lock()
	if w.failure != nil {
		w.mu.Unlock()
		return w.failure
	}
	w.next++
	id := strconv.Itoa(w.next)
	answer := make(chan rpcAnswer, 1)
	w.pending[id] = answer
	w.mu.Unlock()
	if err := w.send(map[string]any{"jsonrpc": "2.0", "id": w.next, "method": method, "params": params}); err != nil {
		return err
	}
	select {
	case <-ctx.Done():
		w.mu.Lock()
		delete(w.pending, id)
		w.mu.Unlock()
		return ctx.Err()
	case reply := <-answer:
		if reply.err != nil {
			return reply.err
		}
		if out != nil && len(reply.result) > 0 && string(reply.result) != "null" {
			return json.Unmarshal(reply.result, out)
		}
		return nil
	}
}

func (w *jsonRPCWire) notify(method string, params any) error {
	return w.send(map[string]any{"jsonrpc": "2.0", "method": method, "params": params})
}

func (w *jsonRPCWire) close() {
	if w.closer != nil {
		w.closer.Close()
	}
}

func (w *jsonRPCWire) read(reader io.Reader) {
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 64*1024), 16*1024*1024)
	for scanner.Scan() {
		var message struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
			Result json.RawMessage `json:"result"`
			Error  *struct {
				Code    int    `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal(scanner.Bytes(), &message) != nil {
			continue
		}
		if message.Method != "" {
			id := message.ID
			// Notifications keep their order (a turn's last text chunk must
			// arrive before its end); requests may block, so they run apart.
			if len(id) == 0 || string(id) == "null" {
				_, _ = w.handle(message.Method, message.Params)
				continue
			}
			go func() {
				result, err := w.handle(message.Method, message.Params)
				if len(id) == 0 || string(id) == "null" {
					return
				}
				if err != nil {
					code := -32603
					if errors.Is(err, errMethodNotFound) {
						code = -32601
					}
					_ = w.send(map[string]any{"jsonrpc": "2.0", "id": id, "error": map[string]any{"code": code, "message": err.Error()}})
					return
				}
				if result == nil {
					result = map[string]any{}
				}
				_ = w.send(map[string]any{"jsonrpc": "2.0", "id": id, "result": result})
			}()
			continue
		}
		key := string(message.ID)
		if unquoted, err := strconv.Unquote(key); err == nil {
			key = unquoted
		}
		w.mu.Lock()
		answer := w.pending[key]
		delete(w.pending, key)
		w.mu.Unlock()
		if answer == nil {
			continue
		}
		if message.Error != nil {
			answer <- rpcAnswer{err: fmt.Errorf("%s (code %d)", message.Error.Message, message.Error.Code)}
		} else {
			answer <- rpcAnswer{result: message.Result}
		}
	}
	w.mu.Lock()
	w.failure = errors.New("the agent closed its connection")
	for id, answer := range w.pending {
		answer <- rpcAnswer{err: w.failure}
		delete(w.pending, id)
	}
	w.mu.Unlock()
}
