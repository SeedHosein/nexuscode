package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/SeedHosein/nexuscode/internal/engine"
	"github.com/SeedHosein/nexuscode/internal/model"
)

func persistCompany(t *testing.T, root, id, created string) {
	t.Helper()
	dir := filepath.Join(root, ".nexuscode", "company")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	state := engine.CompanyState{ID: id, Task: "real objective " + id, Created: created, RootAgent: "director", Root: "chief", Done: true, Final: "final report", MaxParallel: 2, Order: []string{"chief"}, AlwaysAllowed: []string{"private permission target"}, PermLog: []engine.PermRequest{{Target: "private log target"}}, Nodes: map[string]*engine.CompanyNode{
		"chief": {ID: "chief", Name: "Director", Agent: "director", Provider: "mock", Model: "mock-model", Instruction: "brief", Status: "done", Summary: "report", Err: "private runtime error", Messages: []model.Message{
			{Role: "system", Content: "private system instruction"}, {Role: "developer", Content: "private developer instruction"}, {Role: "user", Content: "question"}, {Role: "assistant", Content: "answer"}, {Role: "tool", Content: "result"},
		}},
	}}
	b, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, id+".json"), b, 0644); err != nil {
		t.Fatal(err)
	}
}

func TestCompanyHistorySecurity(t *testing.T) {
	a := serverApp(t)
	persistCompany(t, a.Root, "allowed", "2026-01")
	dir := filepath.Join(a.Root, ".nexuscode", "company")
	// Even an in-store symlink must not alias a run file.
	persistCompany(t, a.Root, "alias", "2026-02")
	b, err := os.ReadFile(filepath.Join(dir, "alias.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "backing.json"), b, 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dir, "alias.json")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("backing.json", filepath.Join(dir, "alias.json")); err != nil {
		t.Fatal(err)
	}
	other := t.TempDir()
	persistCompany(t, other, "outside", "2026-03")
	if err := os.Symlink(filepath.Join(other, ".nexuscode", "company", "outside.json"), filepath.Join(dir, "outside.json")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "broken.json"), []byte(`{"id":"broken",`), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "mismatch.json"), b, 0644); err != nil {
		t.Fatal(err)
	}
	a.Cfg.Serve.User = "reader"
	a.Cfg.Serve.Pass = "password"
	s := New(a, 0, "", false, false)
	for _, path := range []string{"/api/workspace", "/api/company/runs", "/api/company/runs/allowed"} {
		for _, password := range []string{"", "wrong", "password"} {
			req := httptest.NewRequest("GET", path, nil)
			if password != "" {
				req.SetBasicAuth("reader", password)
			}
			w := httptest.NewRecorder()
			s.mux.ServeHTTP(w, req)
			want := 401
			if password == "password" {
				want = 200
			}
			if w.Code != want {
				t.Errorf("%s auth %q = %d want %d", path, password, w.Code, want)
			}
		}
	}
	for _, tc := range []struct {
		id     string
		status int
	}{
		{"missing", 404}, {"broken", 404}, {"mismatch", 404}, {"alias", 404}, {"outside", 404},
		{"..%2Foutside", 400}, {"%2Fetc%2Fpasswd", 400}, {"..%5Coutside", 400}, {"%00", 400}, {"%2e%2e", 400}, {strings.Repeat("a", 129), 400},
	} {
		req := httptest.NewRequest("GET", "/api/company/runs/"+tc.id, nil)
		req.SetBasicAuth("reader", "password")
		w := httptest.NewRecorder()
		s.mux.ServeHTTP(w, req)
		if w.Code != tc.status {
			t.Errorf("id %q = %d want %d: %s", tc.id, w.Code, tc.status, w.Body.String())
		}
		if strings.Contains(w.Body.String(), a.Root) || strings.Contains(w.Body.String(), other) {
			t.Error("filesystem path leaked")
		}
	}
	req := httptest.NewRequest("GET", "/api/company/runs", nil)
	req.SetBasicAuth("reader", "password")
	w := httptest.NewRecorder()
	s.mux.ServeHTTP(w, req)
	var rows []map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &rows); err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0]["id"] != "allowed" {
		t.Fatalf("unsafe list: %s", w.Body.String())
	}
}

func TestCompanyHistoryMissingAndEscapedStore(t *testing.T) {
	a := serverApp(t)
	s := New(a, 0, "", false, false)
	for _, path := range []string{"/api/company/runs", "/api/company/runs/missing"} {
		w := httptest.NewRecorder()
		s.mux.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if strings.HasSuffix(path, "missing") {
			if w.Code != 404 {
				t.Errorf("missing status %d", w.Code)
			}
		} else if w.Code != 200 || strings.TrimSpace(w.Body.String()) != "[]" {
			t.Fatalf("empty store: %d %s", w.Code, w.Body.String())
		}
	}
	outside := t.TempDir()
	persistCompany(t, outside, "foreign", "2026-01")
	if err := os.Symlink(filepath.Join(outside, ".nexuscode"), filepath.Join(a.Root, ".nexuscode")); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/api/company/runs", "/api/company/runs/foreign"} {
		w := httptest.NewRecorder()
		s.mux.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if strings.Contains(w.Body.String(), "real objective") || w.Code == 200 {
			t.Fatalf("escaped store exposed: %d %s", w.Code, w.Body.String())
		}
	}
}

func TestCompanyHistoryReadsPersistedWorkspace(t *testing.T) {
	a := serverApp(t)
	persistCompany(t, a.Root, "older", "2026-01")
	persistCompany(t, a.Root, "newer", "2026-02")
	other := t.TempDir()
	persistCompany(t, other, "foreign", "2026-03")
	s := New(a, 0, "", false, false)
	ts := httptest.NewServer(s.mux)
	defer ts.Close()
	resp, err := http.Get(ts.URL + "/api/company/runs")
	if err != nil {
		t.Fatal(err)
	}
	body := readAll(resp)
	if resp.StatusCode != 200 {
		t.Fatalf("list status %d: %s", resp.StatusCode, body)
	}
	var rows []map[string]any
	if err := json.Unmarshal([]byte(body), &rows); err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[0]["id"] != "newer" || rows[1]["id"] != "older" || rows[0]["node_count"] != float64(1) {
		t.Fatalf("rows: %s", body)
	}
	if len(rows[0]) != 7 {
		t.Fatalf("summary includes unexpected fields: %s", body)
	}
	resp, err = http.Get(ts.URL + "/api/company/runs/newer")
	if err != nil {
		t.Fatal(err)
	}
	body = readAll(resp)
	if resp.StatusCode != 200 {
		t.Fatalf("detail status %d: %s", resp.StatusCode, body)
	}
	var detail map[string]any
	if err := json.Unmarshal([]byte(body), &detail); err != nil {
		t.Fatal(err)
	}
	if detail["id"] != "newer" || detail["final"] != "final report" || detail["max_parallel"] != float64(2) {
		t.Fatalf("detail: %s", body)
	}
	node := detail["nodes"].(map[string]any)["chief"].(map[string]any)
	messages := node["messages"].([]any)
	if len(messages) != 3 {
		t.Fatalf("transcript: %s", body)
	}
	for _, m := range messages {
		if len(m.(map[string]any)) != 2 {
			t.Fatalf("message not projected: %s", body)
		}
	}
	if strings.Contains(body, "private") || strings.Contains(body, "always_allowed") || strings.Contains(body, "perm_log") {
		t.Fatalf("private state leak: %s", body)
	}
	resp, err = http.Get(ts.URL + "/api/company/runs/foreign")
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != 404 {
		t.Fatalf("foreign workspace status = %d", resp.StatusCode)
	}
	resp.Body.Close()
}
