package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/SeedHosein/nexuscode/internal/config"
)

func TestConfigSourcesReadOnly(t *testing.T) {
	a := serverApp(t)
	a.Cfg.Serve.User, a.Cfg.Serve.Pass = "tester", "private-test-value"
	s := New(a, 0, "", false, false)
	request := func(method string, auth bool) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "/api/config/sources", nil)
		if auth {
			r.SetBasicAuth(a.Cfg.Serve.User, a.Cfg.Serve.Pass)
		}
		w := httptest.NewRecorder()
		s.mux.ServeHTTP(w, r)
		return w
	}
	if request("GET", false).Code != http.StatusUnauthorized || request("POST", true).Code != http.StatusMethodNotAllowed {
		t.Fatal("config sources must be guarded and read-only")
	}
	w := request("GET", true)
	if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "text/plain; charset=utf-8" || w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("unexpected report response: %d %v", w.Code, w.Header())
	}
	if w.Body.String() != a.Cfg.Sources() || w.Body.Len() == 0 || strings.Contains(w.Body.String(), a.Cfg.Serve.Pass) {
		t.Fatal("empty report or private value exposed")
	}
}

func TestWorkspaceMetadataAllowlist(t *testing.T) {
	a := serverApp(t)
	a.Cfg.Provider = "custom"
	a.Cfg.Model = "override-model"
	a.Cfg.Permission = "acceptEdits"
	a.Cfg.Providers = map[string]config.ProviderCfg{
		"zeta":   {Model: "z-model", BaseURL: "https://private.invalid/secret", Headers: map[string]string{"Authorization": "private-api-key"}, APIKeyEnv: "PRIVATE_KEY_ENV"},
		"custom": {Model: "base-model"},
	}
	a.Cfg.Serve.Pass = "private-password"
	s := New(a, 0, "", false, false)
	w := httptest.NewRecorder()
	s.mux.ServeHTTP(w, httptest.NewRequest("GET", "/api/workspace", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("status %d: %s", w.Code, w.Body.String())
	}
	var got map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	want := `{"provider":"custom","model":"override-model","permission":"acceptEdits","providers":[{"name":"custom","model":"base-model","destination":"https://api.openai.com"},{"name":"zeta","model":"z-model","destination":"https://private.invalid"}]}`
	var expected map[string]any
	json.Unmarshal([]byte(want), &expected)
	b, _ := json.Marshal(got)
	e, _ := json.Marshal(expected)
	if string(b) != string(e) {
		t.Fatalf("metadata = %s, want %s", b, e)
	}
	for _, secret := range []string{"private-api-key", "PRIVATE_KEY_ENV", "api_key", "base_url", "headers", "env", "/secret"} {
		if strings.Contains(w.Body.String(), secret) {
			t.Errorf("metadata leaks %q", secret)
		}
	}
	if !strings.Contains(w.Body.String(), `"destination":"https://private.invalid"`) || strings.Contains(w.Body.String(), "/secret") {
		t.Fatal("destination must be a safe origin only")
	}
	a.Cfg.Model = ""
	w = httptest.NewRecorder()
	s.mux.ServeHTTP(w, httptest.NewRequest("GET", "/api/workspace", nil))
	if !strings.Contains(w.Body.String(), `"model":"base-model"`) {
		t.Fatal("missing provider model fallback")
	}
}
