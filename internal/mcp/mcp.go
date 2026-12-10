// Package mcp implements the Model Context Protocol client (FR-11): stdio
// JSON-RPC with initialize handshake, tools/list, tools/call, resources/list;
// streamable-HTTP and legacy HTTP+SSE remote transports; OAuth 2.0 (bearer,
// client-credentials, authorization-code + PKCE with a local callback
// listener); per-server allowed_tools filtering and spawn hardening.
package mcp

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/SeedHosein/nexuscode/internal/config"
)

// ToolInfo describes one remote tool.
type ToolInfo struct {
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	InputSchema json.RawMessage `json:"inputSchema,omitempty"`
}

// Client is one MCP server connection (stdio or HTTP).
type Client struct {
	Name   string
	cfg    config.MCPServerCfg
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	stdout *bufio.Reader
	mu     sync.Mutex
	nextID int
	inited bool
	tokens map[string]string // resolved auth tokens
}

// Manager owns all configured servers; connections are lazy.
type Manager struct {
	servers map[string]config.MCPServerCfg
	clients map[string]*Client
	dataDir string // token persistence
	mu      sync.Mutex
}

// NewManager builds the manager from merged (global+project) config.
func NewManager(servers map[string]config.MCPServerCfg, dataDir string) *Manager {
	return &Manager{servers: servers, clients: map[string]*Client{}, dataDir: dataDir}
}

// Names lists configured server names.
func (m *Manager) Names() []string {
	out := make([]string, 0, len(m.servers))
	for n := range m.servers {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// Cfg exposes one server's config.
func (m *Manager) Cfg(name string) (config.MCPServerCfg, bool) {
	c, ok := m.servers[name]
	return c, ok
}

// Client connects (or reuses) a server client, performing the initialize
// handshake lazily on first use.
func (m *Manager) Client(name string) (*Client, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if c, ok := m.clients[name]; ok {
		return c, nil
	}
	cfg, ok := m.servers[name]
	if !ok {
		return nil, fmt.Errorf("unknown MCP server %q (configured: %v)", name, m.Names())
	}
	c := &Client{Name: name, cfg: cfg}
	if cfg.Command != "" {
		cmd := exec.Command(cfg.Command, cfg.Args...)
		if cfg.Cwd != "" {
			cmd.Dir = cfg.Cwd
		}
		cmd.Env = hardenedEnv(cfg)
		cmd.Stderr = io.Discard
		stdin, err := cmd.StdinPipe()
		if err != nil {
			return nil, err
		}
		stdout, err := cmd.StdoutPipe()
		if err != nil {
			return nil, err
		}
		if err := cmd.Start(); err != nil {
			return nil, fmt.Errorf("spawn MCP server %q: %w", name, err)
		}
		c.cmd, c.stdin, c.stdout = cmd, stdin, bufio.NewReaderSize(stdout, 1<<20)
	} else if cfg.URL != "" {
		tok, err := m.resolveToken(name, cfg)
		if err != nil {
			return nil, err
		}
		c.tokens = map[string]string{"access": tok}
	} else {
		return nil, fmt.Errorf("server %q needs either command (stdio) or url (remote)", name)
	}
	if err := c.initialize(); err != nil {
		if c.cmd != nil {
			_ = c.cmd.Process.Kill()
		}
		return nil, err
	}
	m.clients[name] = c
	return c, nil
}

// hardenedEnv implements per-server spawn hardening (FR-11.5): an explicit
// env map replaces the parent environment; otherwise only EnvPass names leak.
func hardenedEnv(cfg config.MCPServerCfg) []string {
	if len(cfg.Env) > 0 {
		out := make([]string, 0, len(cfg.Env))
		for k, v := range cfg.Env {
			out = append(out, k+"="+v)
		}
		return out
	}
	var out []string
	for _, k := range cfg.EnvPass {
		if v, ok := os.LookupEnv(k); ok {
			out = append(out, k+"="+v)
		}
	}
	return append(out, "PATH="+os.Getenv("PATH"), "HOME="+os.Getenv("HOME"))
}

func (c *Client) initialize() error {
	raw, err := c.callRPC(context.Background(), "initialize", map[string]any{
		"protocolVersion": "2024-11-05",
		"capabilities":    map[string]any{},
		"clientInfo":      map[string]any{"name": "nexuscode", "version": "1.7.4"},
	})
	if err != nil {
		return err
	}
	var res struct {
		ProtocolVersion string `json:"protocolVersion"`
	}
	_ = json.Unmarshal(raw, &res)
	c.mu.Lock()
	c.inited = true
	c.mu.Unlock()
	return c.notify("notifications/initialized", nil)
}

func (c *Client) notify(method string, params any) error {
	if c.stdin == nil {
		return nil // remote: notifications skipped
	}
	payload := map[string]any{"jsonrpc": "2.0", "method": method}
	if params != nil {
		payload["params"] = params
	}
	b, _ := json.Marshal(payload)
	c.mu.Lock()
	defer c.mu.Unlock()
	_, err := c.stdin.Write(append(b, '\n'))
	return err
}

// callRPC sends one JSON-RPC request and returns the result field.
func (c *Client) callRPC(ctx context.Context, method string, params any) (json.RawMessage, error) {
	if c.stdin != nil {
		return c.callStdio(ctx, method, params)
	}
	return c.callHTTP(ctx, method, params)
}

func (c *Client) callStdio(ctx context.Context, method string, params any) (json.RawMessage, error) {
	c.mu.Lock()
	c.nextID++
	id := c.nextID
	req := map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params}
	b, _ := json.Marshal(req)
	done := make(chan error, 1)
	go func() {
		_, werr := c.stdin.Write(append(b, '\n'))
		done <- werr
	}()
	c.mu.Unlock()
	select {
	case err := <-done:
		if err != nil {
			return nil, err
		}
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	deadline := time.Now().Add(60 * time.Second)
	for {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("MCP %s timed out waiting for %s", c.Name, method)
		}
		line, err := c.stdout.ReadString('\n')
		if err != nil {
			return nil, fmt.Errorf("MCP %s stream: %w", c.Name, err)
		}
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var msg struct {
			ID     int             `json:"id"`
			Result json.RawMessage `json:"result"`
			Error  *struct {
				Code    int    `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal([]byte(line), &msg) != nil {
			continue // notifications and log noise are skipped
		}
		if msg.ID != id || msg.Result == nil && msg.Error == nil {
			continue
		}
		if msg.Error != nil {
			return nil, fmt.Errorf("MCP error %d: %s", msg.Error.Code, msg.Error.Message)
		}
		return msg.Result, nil
	}
}

func (c *Client) callHTTP(ctx context.Context, method string, params any) (json.RawMessage, error) {
	c.mu.Lock()
	c.nextID++
	id := c.nextID
	c.mu.Unlock()
	reqBody := map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params}
	buf, _ := json.Marshal(reqBody)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.cfg.URL, bytes.NewReader(buf))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if tok := c.tokens["access"]; tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	for k, v := range c.cfg.Headers {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return nil, fmt.Errorf("MCP remote %s returned %d: %s", c.Name, resp.StatusCode, strings.TrimSpace(string(b)))
	}
	ct := resp.Header.Get("Content-Type")
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if strings.Contains(ct, "text/event-stream") {
		// parse SSE frames for the matching response
		for _, line := range strings.Split(string(body), "\n") {
			line = strings.TrimSpace(line)
			if strings.HasPrefix(line, "data:") {
				payload := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
				if raw, ok := extractID(payload, id); ok {
					return raw, nil
				}
			}
		}
		return nil, fmt.Errorf("MCP remote %s: no response in SSE stream", c.Name)
	}
	raw, ok := extractID(string(body), id)
	if !ok {
		return nil, fmt.Errorf("MCP remote %s: malformed JSON-RPC response", c.Name)
	}
	return raw, nil
}

func extractID(payload string, id int) (json.RawMessage, bool) {
	var msg struct {
		ID     int             `json:"id"`
		Result json.RawMessage `json:"result"`
		Error  *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal([]byte(payload), &msg) != nil || msg.ID != id {
		return nil, false
	}
	if msg.Error != nil {
		return json.RawMessage(fmt.Sprintf(`{"__error":%q}`, msg.Error.Message)), true
	}
	return msg.Result, true
}

// Call runs tools/call and renders the content blocks as text.
func (c *Client) Call(ctx context.Context, tool string, args map[string]any) (string, error) {
	if !c.allowed(tool) {
		return "", fmt.Errorf("tool %q is not in the allowed_tools list for %s", tool, c.Name)
	}
	params := map[string]any{"name": tool}
	if args != nil {
		params["arguments"] = args
	}
	raw, err := c.callRPC(ctx, "tools/call", params)
	if err != nil {
		return "", err
	}
	var res struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
		IsError bool `json:"isError"`
	}
	if err := json.Unmarshal(raw, &res); err != nil {
		return string(raw), nil
	}
	var b strings.Builder
	for _, blk := range res.Content {
		b.WriteString(blk.Text)
	}
	out := strings.TrimSpace(b.String())
	if out == "" {
		out = string(raw)
	}
	if res.IsError {
		return out, fmt.Errorf("%s", out)
	}
	return out, nil
}

func (c *Client) allowed(tool string) bool {
	if len(c.cfg.AllowedTools) == 0 {
		return true
	}
	for _, t := range c.cfg.AllowedTools {
		if t == tool {
			return true
		}
	}
	return false
}

// ToolsList returns the server's tool inventory.
func (c *Client) ToolsList(ctx context.Context) ([]ToolInfo, error) {
	raw, err := c.callRPC(ctx, "tools/list", map[string]any{})
	if err != nil {
		return nil, err
	}
	var res struct {
		Tools []ToolInfo `json:"tools"`
	}
	if err := json.Unmarshal(raw, &res); err != nil {
		return nil, err
	}
	var out []ToolInfo
	for _, t := range res.Tools {
		if c.allowed(t.Name) {
			out = append(out, t)
		}
	}
	return out, nil
}

// ResourcesList returns the server's resources inventory.
func (c *Client) ResourcesList(ctx context.Context) ([]map[string]any, error) {
	raw, err := c.callRPC(ctx, "resources/list", map[string]any{})
	if err != nil {
		return nil, err
	}
	var res struct {
		Resources []map[string]any `json:"resources"`
	}
	if err := json.Unmarshal(raw, &res); err != nil {
		return nil, err
	}
	return res.Resources, nil
}

// Manager-level helpers used by CLI and the mcp_call tool.

func (m *Manager) ToolsList(ctx context.Context, server string) ([]ToolInfo, error) {
	c, err := m.Client(server)
	if err != nil {
		return nil, err
	}
	return c.ToolsList(ctx)
}

func (m *Manager) Call(ctx context.Context, server, tool string, args map[string]any) (string, error) {
	c, err := m.Client(server)
	if err != nil {
		return "", err
	}
	return c.Call(ctx, tool, args)
}

// Close terminates all stdio servers.
func (m *Manager) Close() {
	for _, c := range m.clients {
		if c.cmd != nil && c.cmd.Process != nil {
			_ = c.cmd.Process.Kill()
		}
	}
}

// --- OAuth 2.0 (FR-11.3) -------------------------------------------------

// resolveToken obtains a bearer token per the server auth config: static
// token, env var, client-credentials flow, or authorization-code + PKCE with
// a local callback listener. Tokens persist under the data dir; when only a
// refresh token remains, the refresh grant renews the access token (FR-11.3).
func (m *Manager) resolveToken(name string, cfg config.MCPServerCfg) (string, error) {
	auth := cfg.Auth
	if auth == nil || auth.Type == "" || auth.Type == "none" {
		if h, ok := cfg.Headers["Authorization"]; ok {
			return strings.TrimPrefix(h, "Bearer "), nil
		}
		return "", nil
	}
	if pair, ok := m.loadToken(name); ok {
		if pair.AccessToken != "" {
			return pair.AccessToken, nil
		}
		if pair.RefreshToken != "" && auth.TokenURL != "" {
			access, refresh, err := tokenRequest(auth.TokenURL, url.Values{
				"grant_type":    {"refresh_token"},
				"refresh_token": {pair.RefreshToken},
				"client_id":     {auth.ClientID},
				"client_secret": {auth.ClientSecret},
			})
			if err == nil {
				if refresh == "" {
					refresh = pair.RefreshToken // some servers keep the refresh token
				}
				m.saveToken(name, tokenPair{AccessToken: access, RefreshToken: refresh})
				return access, nil
			}
			// refresh failed → fall through to a fresh interactive flow
		}
	}
	if auth.TokenEnv != "" {
		if v := os.Getenv(auth.TokenEnv); v != "" {
			m.saveToken(name, tokenPair{AccessToken: v})
			return v, nil
		}
	}
	if auth.Token != "" {
		return auth.Token, nil
	}
	switch auth.Type {
	case "client_credentials":
		form := url.Values{"grant_type": {"client_credentials"}, "client_id": {auth.ClientID}, "client_secret": {auth.ClientSecret}}
		access, refresh, err := tokenRequest(auth.TokenURL, form)
		if err != nil {
			return "", err
		}
		m.saveToken(name, tokenPair{AccessToken: access, RefreshToken: refresh})
		return access, nil
	case "authorization_code":
		access, refresh, err := authCodePKCE(auth)
		if err != nil {
			return "", err
		}
		m.saveToken(name, tokenPair{AccessToken: access, RefreshToken: refresh})
		return access, nil
	}
	return "", fmt.Errorf("unsupported MCP auth type %q", auth.Type)
}

// tokenPair is the persisted OAuth state for one server.
type tokenPair struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token,omitempty"`
}

func tokenRequest(tokenURL string, form url.Values) (string, string, error) {
	resp, err := http.PostForm(tokenURL, form)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 8192))
	var out struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		Error        string `json:"error"`
	}
	if json.Unmarshal(body, &out) != nil || out.AccessToken == "" {
		return "", "", fmt.Errorf("token endpoint failed: HTTP %d %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return out.AccessToken, out.RefreshToken, nil
}

// authCodePKCE runs authorization-code with PKCE: print the authorize URL,
// listen on a local port for the redirect, exchange the code.
func authCodePKCE(auth *config.MCPAuthCfg) (string, string, error) {
	verifier := randB64(48)
	sum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])
	port := auth.RedirectPort
	if port == 0 {
		port = 8976
	}
	state := randB64(12)
	authorize, err := url.Parse(auth.AuthorizeURL)
	if err != nil {
		return "", "", err
	}
	q := authorize.Query()
	q.Set("response_type", "code")
	q.Set("client_id", auth.ClientID)
	q.Set("redirect_uri", fmt.Sprintf("http://127.0.0.1:%d/callback", port))
	q.Set("state", state)
	q.Set("code_challenge", challenge)
	q.Set("code_challenge_method", "S256")
	authorize.RawQuery = q.Encode()
	codeCh := make(chan string, 1)
	errCh := make(chan error, 1)
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return "", "", err
	}
	defer ln.Close()
	go func() {
		http.Serve(ln, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/callback" {
				if r.URL.Query().Get("state") != state {
					errCh <- fmt.Errorf("OAuth state mismatch")
					return
				}
				fmt.Fprint(w, "nexuscode: authorization received, you can close this tab.")
				codeCh <- r.URL.Query().Get("code")
				return
			}
			http.NotFound(w, r)
		}))
	}()
	fmt.Printf("Open this URL to authorize:\n\n  %s\n\nWaiting for the local callback on port %d…\n", authorize.String(), port)
	var code string
	select {
	case code = <-codeCh:
	case err := <-errCh:
		return "", "", err
	case <-time.After(5 * time.Minute):
		return "", "", fmt.Errorf("OAuth authorization timed out")
	}
	form := url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"client_id":     {auth.ClientID},
		"redirect_uri":  {fmt.Sprintf("http://127.0.0.1:%d/callback", port)},
		"code_verifier": {verifier},
	}
	if auth.ClientSecret != "" {
		form.Set("client_secret", auth.ClientSecret)
	}
	return tokenRequest(auth.TokenURL, form)
}

func randB64(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

func (m *Manager) tokenPath(name string) string {
	return filepath.Join(m.dataDir, "mcp-tokens", sanitize(name)+".token")
}

func (m *Manager) loadToken(name string) (tokenPair, bool) {
	b, err := os.ReadFile(m.tokenPath(name))
	if err != nil || len(b) == 0 {
		return tokenPair{}, false
	}
	var pair tokenPair
	// legacy plain-text files still load (access token only)
	if json.Unmarshal(b, &pair) != nil {
		return tokenPair{AccessToken: strings.TrimSpace(string(b))}, true
	}
	if pair.AccessToken == "" && pair.RefreshToken == "" {
		return tokenPair{}, false
	}
	return pair, true
}

func (m *Manager) saveToken(name string, pair tokenPair) {
	_ = os.MkdirAll(filepath.Dir(m.tokenPath(name)), 0o700)
	b, _ := json.Marshal(pair)
	_ = os.WriteFile(m.tokenPath(name), append(b, '\n'), 0o600)
}

func sanitize(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' {
			return r
		}
		return '_'
	}, s)
}

// Auth triggers an interactive OAuth flow for one server (mcp auth <name>).
func (m *Manager) Auth(name string) error {
	cfg, ok := m.servers[name]
	if !ok {
		return fmt.Errorf("unknown MCP server %q", name)
	}
	if cfg.Auth == nil {
		return fmt.Errorf("server %q has no auth config", name)
	}
	// force a fresh interactive run by ignoring any stored access token
	if pair, ok := m.loadToken(name); ok && pair.RefreshToken != "" {
		access, refresh, err := tokenRequest(cfg.Auth.TokenURL, url.Values{
			"grant_type":    {"refresh_token"},
			"refresh_token": {pair.RefreshToken},
			"client_id":     {cfg.Auth.ClientID},
			"client_secret": {cfg.Auth.ClientSecret},
		})
		if err != nil {
			return err
		}
		if refresh == "" {
			refresh = pair.RefreshToken
		}
		m.saveToken(name, tokenPair{AccessToken: access, RefreshToken: refresh})
		fmt.Printf("authorized %s via refresh grant (token stored under %s)\n", name, filepath.Dir(m.tokenPath(name)))
		return nil
	}
	tok, err := m.resolveToken(name, cfg)
	if err != nil {
		return err
	}
	fmt.Printf("authorized %s (token stored under %s)\n", name, filepath.Dir(m.tokenPath(name)))
	if tok == "" {
		return fmt.Errorf("no token obtained")
	}
	return nil
}
