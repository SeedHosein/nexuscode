package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHTTPSessionTraversalRejected(t *testing.T) {
	a := serverApp(t)
	// A readable transcript outside sessions makes traversal success observable.
	outside := filepath.Join(filepath.Dir(a.Store.Dir), "outside.json")
	original := []byte(`{"id":"outside","name":"outside-secret","messages":[]}`)
	if err := os.WriteFile(outside, original, 0600); err != nil {
		t.Fatal(err)
	}
	s := New(a, 0, "", false, false)
	for _, id := range []string{"../outside", `..\outside`, "index", "%2e%2e%2foutside"} {
		for _, op := range []string{"GET", "DELETE", "compact", "explicit", "continue"} {
			t.Run(op+"/"+id, func(t *testing.T) {
				method, path, body := "POST", "/api/run", ""
				switch op {
				case "GET", "DELETE":
					method = op
					encoded := strings.ReplaceAll(strings.ReplaceAll(strings.ReplaceAll(id, "%", "%25"), "/", "%2f"), `\`, "%5c")
					path = "/api/sessions/" + encoded
				case "compact":
					path = "/api/compact"
					b, _ := json.Marshal(map[string]any{"session": id})
					body = string(b)
				default:
					b, _ := json.Marshal(map[string]any{"prompt": "do not run", "session": id, "continue": op == "continue"})
					body = string(b)
				}
				w := httptest.NewRecorder()
				s.mux.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)))
				if w.Code < 400 || w.Code >= 500 {
					t.Errorf("unsafe status %d: %s", w.Code, w.Body.String())
				}
				if strings.Contains(w.Body.String(), "outside-secret") {
					t.Error("leaked outside transcript")
				}
				got, err := os.ReadFile(outside)
				if err != nil || !bytes.Equal(got, original) {
					t.Errorf("outside transcript changed: %s %v", got, err)
				}
			})
		}
	}
	// ServeMux must decode traversal inside a path segment without allowing it.
	for _, method := range []string{"GET", "DELETE"} {
		w := httptest.NewRecorder()
		s.mux.ServeHTTP(w, httptest.NewRequest(method, "/api/sessions/%2e%2e%2foutside", nil))
		if w.Code < 400 || w.Code >= 500 {
			t.Errorf("encoded %s traversal: %d %s", method, w.Code, w.Body.String())
		}
	}
	// Validation remains behind authentication, including malformed IDs.
	a.Cfg.Serve.User = "u"
	a.Cfg.Serve.Pass = "p"
	for _, path := range []string{"/api/sessions/%2e%2e%2foutside", "/api/compact", "/api/run"} {
		method := "POST"
		if strings.Contains(path, "/sessions/") {
			method = "GET"
		}
		w := httptest.NewRecorder()
		s.mux.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(`{"prompt":"x","session":"../outside"}`)))
		if w.Code != http.StatusUnauthorized {
			t.Errorf("auth bypass: %s returned %d", path, w.Code)
		}
	}
}
