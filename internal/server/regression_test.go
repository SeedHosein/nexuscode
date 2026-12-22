package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCORSPreflight(t *testing.T) {
	a := serverApp(t)
	a.Cfg.Serve.User, a.Cfg.Serve.Pass = "user", "pass"
	for _, enabled := range []bool{false, true} {
		s := New(a, 0, "", enabled, false)
		for _, path := range []string{"/api/run", "/api/jobs", "/api/sessions/example"} {
			r := httptest.NewRequest(http.MethodOptions, path, nil)
			r.Header.Set("Origin", "https://example.test")
			r.Header.Set("Access-Control-Request-Method", "POST")
			w := httptest.NewRecorder()
			s.mux.ServeHTTP(w, r)
			if !enabled {
				if w.Header().Get("Access-Control-Allow-Origin") != "" {
					t.Fatal("CORS enabled unexpectedly")
				}
				continue
			}
			if w.Code != http.StatusNoContent {
				t.Fatalf("OPTIONS %s: %d, want 204", path, w.Code)
			}
			if w.Header().Get("Access-Control-Allow-Origin") != "*" {
				t.Fatal("missing allowed origin")
			}
			if !strings.Contains(w.Header().Get("Access-Control-Allow-Methods"), "POST") || !strings.Contains(w.Header().Get("Access-Control-Allow-Methods"), "DELETE") {
				t.Fatal("missing allowed methods")
			}
			if !strings.Contains(w.Header().Get("Access-Control-Allow-Headers"), "X-Webhook-URL") {
				t.Fatal("runner webhook header not allowed")
			}
		}
		w := httptest.NewRecorder()
		s.mux.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/run", strings.NewReader(`{"prompt":"hi"}`)))
		if w.Code != http.StatusUnauthorized {
			t.Fatal("preflight must not bypass auth on actual requests")
		}
	}
}
