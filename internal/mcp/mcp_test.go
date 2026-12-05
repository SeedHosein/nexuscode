package mcp

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/SeedHosein/nexuscode/internal/config"
)

// fakeServer.sh implements the stdio JSON-RPC shape: newline-delimited
// requests in, responses out.
const fakeServer = `#!/bin/sh
while IFS= read -r line; do
  case "$line" in
    *'"initialize"'*)
      echo '{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":"2024-11-05","serverInfo":{"name":"fake"}}}'
      ;;
    *'"tools/list"'*)
      echo '{"jsonrpc":"2.0","id":2,"result":{"tools":[{"name":"echo","description":"echoes","inputSchema":{"type":"object"}}]}}'
      ;;
    *'"tools/call"'*)
      echo '{"jsonrpc":"2.0","id":3,"result":{"content":[{"type":"text","text":"echoed!"}]}}'
      ;;
    *'"resources/list"'*)
      echo '{"jsonrpc":"2.0","id":4,"result":{"resources":[{"uri":"file:///x"}]}}'
      ;;
  esac
done
`

func managerWithFake(t *testing.T, allowed []string) (*Manager, string) {
	t.Helper()
	dir := t.TempDir()
	script := filepath.Join(dir, "fake-server.sh")
	if err := os.WriteFile(script, []byte(fakeServer), 0o755); err != nil {
		t.Fatal(err)
	}
	m := NewManager(map[string]config.MCPServerCfg{
		"fake": {Command: "sh", Args: []string{script}, AllowedTools: allowed, EnvPass: []string{"PATH", "HOME"}},
	}, dir)
	t.Cleanup(m.Close)
	return m, dir
}

func TestStdioHandshakeToolsListAndCall(t *testing.T) {
	m, _ := managerWithFake(t, nil)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	tools, err := m.ToolsList(ctx, "fake")
	if err != nil {
		t.Fatalf("initialize + tools/list: %v", err)
	}
	if len(tools) != 1 || tools[0].Name != "echo" {
		t.Fatalf("tools: %+v", tools)
	}
	out, err := m.Call(ctx, "fake", "echo", map[string]any{"x": 1})
	if err != nil || out != "echoed!" {
		t.Fatalf("tools/call: %q %v", out, err)
	}
}

func TestAllowedToolsFilter(t *testing.T) {
	m, _ := managerWithFake(t, []string{"other-tool"})
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	tools, err := m.ToolsList(ctx, "fake")
	if err != nil {
		t.Fatal(err)
	}
	if len(tools) != 0 {
		t.Fatalf("allowed_tools filter must hide echo: %+v", tools)
	}
	if _, err := m.Call(ctx, "fake", "echo", nil); err == nil || !strings.Contains(err.Error(), "allowed_tools") {
		t.Fatalf("call outside allowlist must fail: %v", err)
	}
}

func TestHardenedEnvDoesNotLeakParent(t *testing.T) {
	t.Setenv("NEXUSCODE_SECRET_TEST", "leak-me")
	cfg := config.MCPServerCfg{Command: "sh", EnvPass: []string{"PATH"}}
	env := hardenedEnv(cfg)
	for _, kv := range env {
		if strings.HasPrefix(kv, "NEXUSCODE_SECRET_TEST=") {
			t.Fatal("spawn hardening must not leak parent env beyond env_pass (FR-11.5)")
		}
	}
	cfg.Env = map[string]string{"EXPLICIT": "1"}
	env = hardenedEnv(cfg)
	if len(env) != 1 || env[0] != "EXPLICIT=1" {
		t.Fatalf("explicit env must replace parent env entirely: %v", env)
	}
}

func TestUnknownServerErrors(t *testing.T) {
	m := NewManager(map[string]config.MCPServerCfg{}, t.TempDir())
	if _, err := m.Client("nope"); err == nil {
		t.Fatal("unknown server must error")
	}
}

func TestTokenPersistenceAndRefresh(t *testing.T) {
	m := NewManager(map[string]config.MCPServerCfg{}, t.TempDir())
	m.saveToken("srv", tokenPair{AccessToken: "tok-1", RefreshToken: "ref-1"})
	pair, ok := m.loadToken("srv")
	if !ok || pair.AccessToken != "tok-1" || pair.RefreshToken != "ref-1" {
		t.Fatalf("token persistence: %+v %v", pair, ok)
	}
	// refresh grant: a lapsed access token renews from the stored refresh
	// token instead of a fresh interactive flow (FR-11.3)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(body), "grant_type=refresh_token") {
			t.Errorf("expected refresh grant, got %s", body)
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"access_token": "tok-2", "refresh_token": ""})
	}))
	defer ts.Close()
	cfg := config.MCPServerCfg{URL: "http://mcp.invalid", Auth: &config.MCPAuthCfg{Type: "authorization_code", TokenURL: ts.URL}}
	m.saveToken("srv2", tokenPair{RefreshToken: "ref-2"})
	tok, err := m.resolveToken("srv2", cfg)
	if err != nil || tok != "tok-2" {
		t.Fatalf("refresh grant: %q %v", tok, err)
	}
	if pair, _ := m.loadToken("srv2"); pair.RefreshToken != "ref-2" {
		t.Fatal("servers that keep the refresh token must retain it")
	}
	// legacy plain-text token files still load as access tokens
	legacy := filepath.Join(m.dataDir, "mcp-tokens", "legacy.token")
	os.MkdirAll(filepath.Dir(legacy), 0o700)
	os.WriteFile(legacy, []byte("plain-token\n"), 0o600)
	if pair, ok := m.loadToken("legacy"); !ok || pair.AccessToken != "plain-token" {
		t.Fatalf("legacy token file: %+v %v", pair, ok)
	}
}
