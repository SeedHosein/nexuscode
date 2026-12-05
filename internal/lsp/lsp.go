// Package lsp implements a minimal stdio JSON-RPC client to any configured
// language server (FR-3.1, 4.8): definition, references, hover, document and
// workspace symbols, exposed through the `lsp` tool.
package lsp

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/SeedHosein/nexuscode/internal/config"
)

// Client is one language-server connection with LSP Content-Length framing.
type Client struct {
	name   string
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	stdout *bufio.Reader
	mu     sync.Mutex
	nextID int
}

// Manager lazily connects per configured server and matches file extensions.
type Manager struct {
	Servers map[string]config.LSPServerCfg
	clients map[string]*Client
	mu      sync.Mutex
}

// NewManager builds the manager from the merged lsp config.
func NewManager(servers map[string]config.LSPServerCfg) *Manager {
	return &Manager{Servers: servers, clients: map[string]*Client{}}
}

// Pick selects the first configured server whose filetypes include ext
// (or any server when no filetype matches).
func (m *Manager) Pick(ext string) (string, config.LSPServerCfg, bool) {
	fallback := ""
	for name, c := range m.Servers {
		if len(c.FileTypes) == 0 && fallback == "" {
			fallback = name
			continue
		}
		for _, ft := range c.FileTypes {
			if strings.EqualFold(strings.TrimPrefix(ft, "."), strings.TrimPrefix(ext, ".")) {
				return name, c, true
			}
		}
	}
	if fallback != "" {
		return fallback, m.Servers[fallback], true
	}
	return "", config.LSPServerCfg{}, false
}

func (m *Manager) client(name string) (*Client, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if c, ok := m.clients[name]; ok {
		return c, nil
	}
	cfg, ok := m.Servers[name]
	if !ok {
		return nil, fmt.Errorf("no LSP server named %s (configured: %d)", name, len(m.Servers))
	}
	cmd := exec.Command(cfg.Command, cfg.Args...)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	cmd.Stderr = io.Discard
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("spawn LSP %q: %w", name, err)
	}
	c := &Client{name: name, cmd: cmd, stdin: stdin, stdout: bufio.NewReaderSize(stdout, 1<<20)}
	if err := c.initialize(); err != nil {
		_ = cmd.Process.Kill()
		return nil, err
	}
	m.clients[name] = c
	return c, nil
}

func (c *Client) initialize() error {
	_, err := c.request(context.Background(), "initialize", map[string]any{
		"processId":    os.Getpid(),
		"rootUri":      "",
		"capabilities": map[string]any{},
	})
	return err
}

// request sends one JSON-RPC request with LSP framing and waits for its reply.
func (c *Client) request(ctx context.Context, method string, params any) (json.RawMessage, error) {
	c.mu.Lock()
	c.nextID++
	id := c.nextID
	c.mu.Unlock()
	body, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params})
	if _, err := fmt.Fprintf(c.stdin, "Content-Length: %d\r\n\r\n%s", len(body), body); err != nil {
		return nil, err
	}
	deadline := time.Now().Add(30 * time.Second)
	for {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("LSP %s: %s timed out", c.name, method)
		}
		length, err := readHeader(c.stdout)
		if err != nil {
			return nil, err
		}
		buf := make([]byte, length)
		if _, err := io.ReadFull(c.stdout, buf); err != nil {
			return nil, err
		}
		var msg struct {
			ID     int             `json:"id"`
			Result json.RawMessage `json:"result"`
		}
		if json.Unmarshal(buf, &msg) != nil || msg.ID != id {
			continue // server-to-client requests/notifications skipped
		}
		return msg.Result, nil
	}
}

func readHeader(r *bufio.Reader) (int, error) {
	length := 0
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return 0, err
		}
		line = strings.TrimSpace(line)
		if line == "" {
			if length == 0 {
				continue
			}
			return length, nil
		}
		if strings.HasPrefix(strings.ToLower(line), "content-length:") {
			fmt.Sscanf(strings.TrimSpace(line[15:]), "%d", &length)
		}
	}
}

// Definition returns "path:line:col" locations for the symbol at position.
func (m *Manager) Definition(ctx context.Context, path string, line, col int) (string, error) {
	name, cfg, ok := m.Pick(filepath.Ext(path))
	if !ok {
		return "", fmt.Errorf("no LSP server configured for %s", filepath.Ext(path))
	}
	c, err := m.client(name)
	if err != nil {
		return "", err
	}
	raw, err := c.request(ctx, "textDocument/definition", defParams(cfg, path, line, col))
	if err != nil {
		return "", err
	}
	return renderLocations(raw), nil
}

// References lists locations referencing the symbol at position.
func (m *Manager) References(ctx context.Context, path string, line, col int, includeDecl bool) (string, error) {
	name, cfg, ok := m.Pick(filepath.Ext(path))
	if !ok {
		return "", fmt.Errorf("no LSP server configured for %s", filepath.Ext(path))
	}
	c, err := m.client(name)
	if err != nil {
		return "", err
	}
	params := defParams(cfg, path, line, col)
	params["context"] = map[string]any{"includeDeclaration": includeDecl}
	raw, err := c.request(ctx, "textDocument/references", params)
	if err != nil {
		return "", err
	}
	return renderLocations(raw), nil
}

// Hover returns hover markdown for the symbol at position.
func (m *Manager) Hover(ctx context.Context, path string, line, col int) (string, error) {
	name, cfg, ok := m.Pick(filepath.Ext(path))
	if !ok {
		return "", fmt.Errorf("no LSP server configured for %s", filepath.Ext(path))
	}
	c, err := m.client(name)
	if err != nil {
		return "", err
	}
	raw, err := c.request(ctx, "textDocument/hover", defParams(cfg, path, line, col))
	if err != nil {
		return "", err
	}
	var h struct {
		Contents struct {
			Value string `json:"value"`
		} `json:"contents"`
	}
	json.Unmarshal(raw, &h)
	if h.Contents.Value == "" {
		return "no hover information", nil
	}
	return h.Contents.Value, nil
}

// DocumentSymbols / WorkspaceSymbols render "name kind line" rows.
func (m *Manager) DocumentSymbols(ctx context.Context, path string) (string, error) {
	name, cfg, ok := m.Pick(filepath.Ext(path))
	if !ok {
		return "", fmt.Errorf("no LSP server configured for %s", filepath.Ext(path))
	}
	c, err := m.client(name)
	if err != nil {
		return "", err
	}
	raw, err := c.request(ctx, "textDocument/documentSymbol", map[string]any{
		"textDocument": map[string]any{"uri": pathToURI(cfg, path)},
	})
	if err != nil {
		return "", err
	}
	return renderSymbols(raw), nil
}

func (m *Manager) WorkspaceSymbols(ctx context.Context, query string) (string, error) {
	if len(m.Servers) == 0 {
		return "", fmt.Errorf("no LSP servers configured")
	}
	var name string
	for n := range m.Servers {
		name = n
		break
	}
	c, err := m.client(name)
	if err != nil {
		return "", err
	}
	raw, err := c.request(ctx, "workspace/symbol", map[string]any{"query": query})
	if err != nil {
		return "", err
	}
	return renderSymbols(raw), nil
}

func defParams(cfg config.LSPServerCfg, path string, line, col int) map[string]any {
	return map[string]any{
		"textDocument": map[string]any{"uri": pathToURI(cfg, path)},
		"position":     map[string]any{"line": line - 1, "character": col - 1},
	}
}

func pathToURI(cfg config.LSPServerCfg, path string) string {
	if !filepath.IsAbs(path) {
		if cfg.Root != "" {
			path = filepath.Join(cfg.Root, path)
		} else {
			abs, _ := filepath.Abs(path)
			path = abs
		}
	}
	return "file://" + path
}

func renderLocations(raw json.RawMessage) string {
	var locs []struct {
		URI   string `json:"uri"`
		Range struct {
			Start struct{ Line, Character int }
		} `json:"range"`
	}
	if json.Unmarshal(raw, &locs) != nil || len(locs) == 0 {
		return "no locations"
	}
	var b strings.Builder
	for _, l := range locs {
		fmt.Fprintf(&b, "%s:%d:%d\n", strings.TrimPrefix(l.URI, "file://"), l.Range.Start.Line+1, l.Range.Start.Character+1)
	}
	return strings.TrimSpace(b.String())
}

func renderSymbols(raw json.RawMessage) string {
	var syms []struct {
		Name     string `json:"name"`
		Kind     int    `json:"kind"`
		Location struct {
			Range struct {
				Start struct{ Line int }
			} `json:"range"`
		} `json:"location"`
	}
	if json.Unmarshal(raw, &syms) != nil || len(syms) == 0 {
		return "no symbols"
	}
	var b strings.Builder
	for _, s := range syms {
		fmt.Fprintf(&b, "%s (kind %d) @ line %d\n", s.Name, s.Kind, s.Location.Range.Start.Line+1)
	}
	return strings.TrimSpace(b.String())
}

// CloseAll terminates spawned servers.
func (m *Manager) CloseAll() {
	for _, c := range m.clients {
		if c.cmd != nil && c.cmd.Process != nil {
			_ = c.cmd.Process.Kill()
		}
	}
}
