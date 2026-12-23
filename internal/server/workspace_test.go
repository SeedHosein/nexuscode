package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/SeedHosein/nexuscode/internal/config"
)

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
	want := `{"provider":"custom","model":"override-model","permission":"acceptEdits","providers":[{"name":"custom","model":"base-model"},{"name":"zeta","model":"z-model"}]}`
	var expected map[string]any
	json.Unmarshal([]byte(want), &expected)
	b, _ := json.Marshal(got)
	e, _ := json.Marshal(expected)
	if string(b) != string(e) {
		t.Fatalf("metadata = %s, want %s", b, e)
	}
	for _, secret := range []string{"private", "PRIVATE_KEY_ENV", "api_key", "base_url", "headers", "env"} {
		if strings.Contains(w.Body.String(), secret) {
			t.Errorf("metadata leaks %q", secret)
		}
	}
	a.Cfg.Model = ""
	w = httptest.NewRecorder()
	s.mux.ServeHTTP(w, httptest.NewRequest("GET", "/api/workspace", nil))
	if !strings.Contains(w.Body.String(), `"model":"base-model"`) {
		t.Fatal("missing provider model fallback")
	}
}
