// Package acp implements the Agent Client Protocol surface (FR-15.3): ndjson
// over stdio with initialize, session/new, session/load and prompt methods,
// streaming session/update chunks during runs.
package acp

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync"

	"github.com/SeedHosein/nexuscode/internal/app"
	"github.com/SeedHosein/nexuscode/internal/engine"
)

// message is one ndjson frame.
type message struct {
	ID     int             `json:"id,omitempty"`
	Method string          `json:"method,omitempty"`
	Params json.RawMessage `json:"params,omitempty"`
	Result any             `json:"result,omitempty"`
	Error  *acpError       `json:"error,omitempty"`
}

type acpError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// Serve runs the ACP loop over stdio until EOF.
func Serve(a *app.App) error {
	sc := bufio.NewScanner(os.Stdin)
	sc.Buffer(make([]byte, 0, 256*1024), 8<<20)
	var mu sync.Mutex
	sessions := map[string]*sessionHandle{}
	write := func(v any) {
		b, err := json.Marshal(v)
		if err != nil {
			return
		}
		mu.Lock()
		defer mu.Unlock()
		fmt.Fprintln(os.Stdout, string(b))
	}
	reply := func(msg message, result any) {
		write(message{ID: msg.ID, Result: result})
	}
	fail := func(msg message, text string) {
		write(message{ID: msg.ID, Error: &acpError{Code: -32603, Message: text}})
	}

	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var msg message
		if json.Unmarshal([]byte(line), &msg) != nil || msg.Method == "" {
			continue
		}
		switch msg.Method {
		case "initialize":
			reply(msg, map[string]any{
				"protocolVersion":   1,
				"agentCapabilities": map[string]any{"loadSession": true},
				"agentInfo":         map[string]any{"name": "nexuscode", "version": app.Version},
			})
		case "session/new":
			sess := a.Store.Create(a.Root, "coder", "build", a.Cfg.Provider, a.Cfg.Model)
			h := &sessionHandle{id: sess.ID}
			sessions[sess.ID] = h
			reply(msg, map[string]any{"sessionId": sess.ID})
		case "session/load":
			var p struct {
				SessionID string `json:"sessionId"`
			}
			json.Unmarshal(msg.Params, &p)
			if _, err := a.Store.Load(p.SessionID); err != nil {
				fail(msg, err.Error())
				continue
			}
			sessions[p.SessionID] = &sessionHandle{id: p.SessionID}
			reply(msg, map[string]any{"sessionId": p.SessionID})
		case "prompt":
			var p struct {
				SessionID string `json:"sessionId"`
				Prompt    []struct {
					Type string `json:"type"`
					Text string `json:"text"`
				} `json:"prompt"`
			}
			if json.Unmarshal(msg.Params, &p) != nil {
				fail(msg, "malformed prompt params")
				continue
			}
			var text strings.Builder
			for _, blk := range p.Prompt {
				text.WriteString(blk.Text)
			}
			h, ok := sessions[p.SessionID]
			if !ok {
				fail(msg, "unknown sessionId "+p.SessionID)
				continue
			}
			sess, err := a.Store.Load(h.id)
			if err != nil {
				fail(msg, err.Error())
				continue
			}
			eng, err := a.NewEngine(app.EngineOpts{
				Events: func(ev engine.Event) {
					update := map[string]any{}
					switch ev.Type {
					case "token":
						update = map[string]any{"sessionUpdate": "agent_message_chunk",
							"content": map[string]any{"type": "text", "text": ev.Content}}
					case "tool_start":
						update = map[string]any{"sessionUpdate": "tool_call",
							"content": map[string]any{"type": "text", "text": "→ " + ev.Tool}}
					case "tool_end":
						update = map[string]any{"sessionUpdate": "tool_call_update",
							"content": map[string]any{"type": "text", "text": "← " + ev.Tool + ": " + ev.Content}}
					case "phase", "status", "step", "info":
						update = map[string]any{"sessionUpdate": "agent_message_chunk",
							"content": map[string]any{"type": "text", "text": "[" + ev.Type + "] " + ev.Content}}
					default:
						return
					}
					write(message{Method: "session/update", Params: mustJSON(map[string]any{
						"sessionId": h.id, "update": update})})
				},
			}, sess)
			if err != nil {
				fail(msg, err.Error())
				continue
			}
			final, rerr := eng.Run(context.Background(), text.String())
			_ = final
			if rerr != nil {
				fail(msg, rerr.Error())
				continue
			}
			reply(msg, map[string]any{"stopReason": "end_turn"})
		case "session/set_mode":
			reply(msg, map[string]any{})
		default:
			write(message{ID: msg.ID, Error: &acpError{Code: -32601, Message: "method not found: " + msg.Method}})
		}
	}
	return sc.Err()
}

func mustJSON(v any) json.RawMessage {
	b, _ := json.Marshal(v)
	return b
}

type sessionHandle struct{ id string }
