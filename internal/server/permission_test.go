package server

import (
	"bufio"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/SeedHosein/nexuscode/internal/engine"
	"github.com/SeedHosein/nexuscode/internal/model"
	"github.com/SeedHosein/nexuscode/internal/permission"
)

func postPermission(t *testing.T, s *Server, path, body string) int {
	t.Helper()
	w := httptest.NewRecorder()
	s.mux.ServeHTTP(w, httptest.NewRequest("POST", path, strings.NewReader(body)))
	return w.Code
}

func TestPermissionBrokerAllowAlwaysAndDeny(t *testing.T) {
	s := New(serverApp(t), 0, "127.0.0.1", false, false)
	events := make(chan engine.Event, 8)
	b := newPermBroker("run-1", func(ev engine.Event) { events <- ev })
	s.addPermBroker(b)
	defer s.removePermBroker(b)

	// First ask surfaces as an SSE permission event and blocks.
	answer := make(chan bool, 1)
	perms := permission.New("default")
	perms.AskFn = b.Ask
	go func() { answer <- perms.Prompt("write", "out.txt", "web-file", true) }()
	var ev engine.Event
	select {
	case ev = <-events:
	case <-time.After(2 * time.Second):
		t.Fatal("no permission event emitted")
	}
	if ev.Type != "permission" || ev.Data["permission_id"] == "" || ev.Data["op"] != "write" || !strings.HasPrefix(ev.Data["target"].(string), "out.txt") || ev.Data["can_remember"] != true {
		t.Fatalf("unexpected permission event: %#v", ev)
	}
	id := ev.Data["permission_id"].(string)
	if code := postPermission(t, s, "/api/permission", `{"id":"`+id+`","decision":"always"}`); code != 200 {
		t.Fatalf("answer permission status %d", code)
	}
	if !<-answer {
		t.Fatal("allowed request did not return true")
	}
	resolved := <-events
	if resolved.Type != "permission_resolved" || resolved.Data["permission_id"] != id {
		t.Fatalf("missing resolution event: %#v", resolved)
	}

	if !permission.Saved("web-file") {
		t.Fatal("explicit Always did not save the grant")
	}
	// A new prompt without a grant cannot reuse the previous answer.
	go func() { answer <- b.Ask("write", ev.Data["target"].(string)) }()
	select {
	case <-answer:
		t.Fatal("broker bypassed the prompt")
	case next := <-events:
		if next.Data["can_remember"] != false || !b.decide(next.Data["permission_id"].(string), "always") || <-answer {
			t.Fatal("ineligible Always must deny")
		}
		<-events
	}

	// A different target asks again and can be denied.
	go func() { answer <- b.Ask("write", "other.txt") }()
	ev = <-events
	if ev.Type != "permission" {
		t.Fatalf("expected second permission event, got %#v", ev)
	}
	if code := postPermission(t, s, "/api/permission", `{"id":"`+ev.Data["permission_id"].(string)+`","decision":"deny"}`); code != 200 {
		t.Fatalf("deny status %d", code)
	}
	if <-answer {
		t.Fatal("denied request returned true")
	}
	<-events // resolved
	if code := postPermission(t, s, "/api/permission", `{"id":"missing","decision":"allow"}`); code != 404 {
		t.Fatalf("unknown permission status %d", code)
	}
	if code := postPermission(t, s, "/api/permission", `{"id":"","decision":"allow"}`); code != 400 {
		t.Fatalf("missing id status %d", code)
	}
}

func TestCompanyPermissionDialogFlow(t *testing.T) {
	a := serverApp(t)
	target := filepath.Join(a.Root, "approved.txt")
	args, _ := json.Marshal(map[string]string{"path": target, "content": "approved by modal"})
	a.Reg.MockSteps = []model.MockStep{
		{Tool: "write", Args: args},
		{Text: "company finished after approval"},
	}
	s := New(a, 0, "127.0.0.1", false, false)
	ts := httptest.NewServer(s.mux)
	defer ts.Close()

	resp, err := http.Post(ts.URL+"/api/company/start", "application/json", strings.NewReader(`{"task":"write a file","permission":"default"}`))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	open := make(chan string, 1)
	done := make(chan string, 1)
	go func() {
		sc := bufio.NewScanner(resp.Body)
		for sc.Scan() {
			line := sc.Text()
			if !strings.HasPrefix(line, "data:") {
				continue
			}
			var ev struct {
				Type    string         `json:"type"`
				Content string         `json:"content"`
				Data    map[string]any `json:"data"`
			}
			if json.Unmarshal([]byte(strings.TrimPrefix(line, "data:")), &ev) != nil {
				continue
			}
			if ev.Type == "company_open" {
				run, _ := ev.Data["run"].(string)
				select {
				case open <- run:
				default:
				}
			}
			if ev.Type == "company_done" {
				done <- ev.Content
			}
		}
	}()
	var runID string
	select {
	case runID = <-open:
	case <-time.After(3 * time.Second):
		t.Fatal("company did not open")
	}
	if runID == "" {
		t.Fatal("company_open missing run id")
	}

	var pending engine.PermRequest
	deadline := time.Now().Add(5 * time.Second)
	for pending.ID == "" && time.Now().Before(deadline) {
		r, err := http.Get(ts.URL + "/api/company/live/" + runID)
		if err != nil {
			t.Fatal(err)
		}
		var snap liveCompanySnapshot
		json.NewDecoder(r.Body).Decode(&snap)
		r.Body.Close()
		for _, p := range snap.Perms {
			if p.Answer == "" {
				pending = p
			}
		}
		if pending.ID == "" {
			time.Sleep(20 * time.Millisecond)
		}
	}
	if pending.ID == "" {
		t.Fatal("company write never surfaced a pending approval in the live snapshot")
	}
	body := `{"company":"` + runID + `","id":"` + pending.ID + `","decision":"allow"}`
	r, err := http.Post(ts.URL+"/api/company/permission", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	if r.StatusCode != 200 {
		t.Fatalf("company permission status %d", r.StatusCode)
	}
	select {
	case final := <-done:
		if !strings.Contains(final, "company finished after approval") {
			t.Fatalf("unexpected company final: %q", final)
		}
	case <-time.After(8 * time.Second):
		t.Fatal("company did not finish after approval")
	}
	if _, err := os.Stat(target); err != nil {
		r2, _ := http.Get(ts.URL + "/api/company/live/" + runID)
		var snap liveCompanySnapshot
		json.NewDecoder(r2.Body).Decode(&snap)
		r2.Body.Close()
		t.Fatalf("approved write did not happen: %v; chats=%#v", err, snap.Chats)
	}
}
