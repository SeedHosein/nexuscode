package server

import (
	"bufio"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/SeedHosein/nexuscode/internal/app"
	"github.com/SeedHosein/nexuscode/internal/config"
	"github.com/SeedHosein/nexuscode/internal/model"
)

func serverApp(t *testing.T) *app.App {
	t.Helper()
	t.Setenv("NEXUSCODE_DATA_DIR", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	root := t.TempDir()
	a, err := app.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	a.Cfg.Provider = "mock"
	a.Reg.Active = "mock"
	a.Reg.Cfg["mock"] = config.ProviderCfg{Type: "mock"}
	a.Reg.MockSteps = []model.MockStep{{Text: "server says hi"}}
	return a
}

func TestHealthAndListings(t *testing.T) {
	s := New(serverApp(t), 0, "127.0.0.1", false, false)
	ts := httptest.NewServer(s.mux)
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/api/health")
	if err != nil {
		t.Fatal(err)
	}
	var health map[string]any
	json.NewDecoder(resp.Body).Decode(&health)
	if health["service"] != "nexuscode" {
		t.Fatalf("health: %v", health)
	}

	for _, path := range []string{"/api/agents", "/api/skills", "/api/tools", "/api/sessions", "/api/jobs"} {
		if r, err := http.Get(ts.URL + path); err != nil || r.StatusCode != 200 {
			t.Fatalf("GET %s: %v", path, err)
		}
	}
	// first-party dashboard served at / (FR-15.4)
	r, _ := http.Get(ts.URL + "/")
	body := readAll(r)
	if !strings.Contains(body, "nexuscode dashboard") || !strings.Contains(body, "/api/run") {
		t.Fatal("dashboard missing")
	}
}

func TestRunStreamsSSE(t *testing.T) {
	s := New(serverApp(t), 0, "127.0.0.1", false, false)
	ts := httptest.NewServer(s.mux)
	defer ts.Close()
	resp, err := http.Post(ts.URL+"/api/run", "application/json",
		strings.NewReader(`{"prompt":"hello","mode":"coder"}`))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	sc := bufio.NewScanner(resp.Body)
	sawToken, sawResult := false, false
	for sc.Scan() {
		line := sc.Text()
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		var ev struct {
			Type    string `json:"type"`
			Content string `json:"content"`
		}
		json.Unmarshal([]byte(strings.TrimPrefix(line, "data:")), &ev)
		switch ev.Type {
		case "token":
			sawToken = true
		case "result":
			sawResult = strings.Contains(ev.Content, "server says hi")
		case "error":
			t.Fatalf("SSE error event: %s", ev.Content)
		}
	}
	if !sawToken || !sawResult {
		t.Fatalf("SSE stream incomplete: token=%v result=%v", sawToken, sawResult)
	}
}

func TestBasicAuthGuardsAPI(t *testing.T) {
	a := serverApp(t)
	a.Cfg.Serve.User = "u"
	a.Cfg.Serve.Pass = "p"
	s := New(a, 0, "127.0.0.1", false, false)
	ts := httptest.NewServer(s.mux)
	defer ts.Close()
	if r, _ := http.Get(ts.URL + "/api/health"); r.StatusCode != http.StatusUnauthorized {
		t.Fatal("protected /api must demand Basic auth (FR-15.2)")
	}
	req, _ := http.NewRequest("GET", ts.URL+"/api/health", nil)
	req.SetBasicAuth("u", "p")
	if r, _ := http.DefaultClient.Do(req); r.StatusCode != 200 {
		t.Fatal("correct credentials must pass")
	}
	req2, _ := http.NewRequest("GET", ts.URL+"/api/health", nil)
	req2.SetBasicAuth("u", "wrong")
	if r, _ := http.DefaultClient.Do(req2); r.StatusCode != http.StatusUnauthorized {
		t.Fatal("wrong password must fail")
	}
}

func TestCORSHeaders(t *testing.T) {
	s := New(serverApp(t), 0, "127.0.0.1", true, false)
	ts := httptest.NewServer(s.mux)
	defer ts.Close()
	r, _ := http.Get(ts.URL + "/api/health")
	if r.Header.Get("Access-Control-Allow-Origin") == "" {
		t.Fatal("CORS header missing with --cors")
	}
}

func readAll(r *http.Response) string {
	buf := new(strings.Builder)
	if r.Body == nil {
		return ""
	}
	sc := bufio.NewScanner(r.Body)
	for sc.Scan() {
		buf.WriteString(sc.Text())
	}
	r.Body.Close()
	return buf.String()
}
