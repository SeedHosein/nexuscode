package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/SeedHosein/nexuscode/internal/config"
	"github.com/SeedHosein/nexuscode/internal/model"
	"github.com/SeedHosein/nexuscode/internal/session"
)

func TestRunnerSharedExistingSession(t *testing.T) {
	for _, cont := range []bool{false, true} {
		name := "explicit"
		if cont {
			name = "continue"
		}
		t.Run(name, func(t *testing.T) {
			a := serverApp(t)
			entered := make(chan int, 2)
			release := make(chan struct{})
			var once sync.Once
			unblock := func() { once.Do(func() { close(release) }) }
			defer unblock()
			provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var req struct {
					Messages []model.Message `json:"messages"`
				}
				if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
					t.Error(err)
				}
				users := 0
				for _, m := range req.Messages {
					if m.Role == "user" {
						users++
					}
				}
				entered <- users
				<-release
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"reply"}}]}`))
			}))
			defer provider.Close()
			// Release blocked provider handlers before closing the HTTP server on failure.
			defer unblock()
			a.Cfg.Provider = "local"
			a.Reg.Cfg["local"] = config.ProviderCfg{Type: "openai-compatible", BaseURL: provider.URL, Model: "test"}
			sess := a.Store.Create(a.Root, "coder", "", "local", "test")
			sess.Messages = []model.Message{{Role: "user", Content: "seed"}, {Role: "assistant", Content: "seed reply"}}
			if err := a.Store.Save(sess); err != nil {
				t.Fatal(err)
			}
			s := New(a, 0, "", false, true)
			first := &job{ID: "job-" + sessionID(), Prompt: "first", request: runReq{Session: sess.ID, Prompt: "first"}}
			secondReq := runReq{Session: sess.ID, Prompt: "second"}
			if cont {
				secondReq.Session = ""
				secondReq.Continue = true
			}
			second := &job{ID: "job-" + sessionID(), Prompt: "second", request: secondReq}
			done := make(chan struct{}, 2)
			go func() { s.runJob(first); done <- struct{}{} }()
			select {
			case n := <-entered:
				if n != 2 {
					t.Errorf("first saw %d user turns, want 2", n)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("first job never reached provider")
			}
			go func() { s.runJob(second); done <- struct{}{} }()
			overlapped := false
			select {
			case <-entered:
				overlapped = true
			case <-time.After(200 * time.Millisecond):
			}
			unblock()
			for i := 0; i < 2; i++ {
				select {
				case <-done:
				case <-time.After(5 * time.Second):
					t.Fatal("jobs did not finish")
				}
			}
			if overlapped {
				t.Error("shared session jobs ran concurrently before the first saved")
			} else {
				select {
				case n := <-entered:
					if n != 3 {
						t.Errorf("second saw %d user turns, want 3 (including first job)", n)
					}
				default:
					t.Error("second job never reached provider")
				}
			}
			for _, j := range []*job{first, second} {
				if j.Status != "done" {
					t.Errorf("job failed: %+v", j)
				}
			}
			saved, err := a.Store.Load(sess.ID)
			if err != nil {
				t.Fatal(err)
			}
			if len(saved.Messages) != 6 {
				t.Errorf("persisted %d messages, want all 6", len(saved.Messages))
			}
		})
	}
}

func sessionID() string { return session.NewID() }

func TestRunnerContinueGitWorktree(t *testing.T) {
	a := serverApp(t)
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", a.Root}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	git("init")
	// A disk-backed script survives app.Load in the linked worktree; the
	// original app's in-memory mock returns a different response.
	script := filepath.Join(t.TempDir(), "script.json")
	if err := os.WriteFile(script, []byte(`[{"text":"worktree reply"}]`), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := json.Marshal(map[string]any{"provider": "mock", "providers": map[string]any{"mock": map[string]string{"type": "mock", "script": script}}})
	if err != nil {
		t.Fatal(err)
	}
	projectConfig := filepath.Join(a.Root, ".nexuscode")
	if err := os.MkdirAll(projectConfig, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(projectConfig, "config.json"), cfg, 0600); err != nil {
		t.Fatal(err)
	}
	git("add", "-f", ".nexuscode/config.json")
	git("-c", "user.name=Test", "-c", "user.email=test@example.invalid", "commit", "-m", "fixture")
	sess := a.Store.Create(a.Root, "coder", "", "mock", "test")
	sess.Messages = []model.Message{{Role: "user", Content: "original turn"}, {Role: "assistant", Content: "original reply"}}
	if err := a.Store.Save(sess); err != nil {
		t.Fatal(err)
	}
	s := New(a, 0, "", false, true)
	j := &job{ID: "job-" + sessionID(), Prompt: "continue turn", request: runReq{Prompt: "continue turn", Continue: true, Provider: "mock"}}
	s.runJob(j)
	if j.Status != "done" || j.Result != "worktree reply" {
		t.Fatalf("Git-backed continue did not run in worktree: %+v", j)
	}
	saved, err := a.Store.Load(sess.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(saved.Messages) != 4 || saved.Messages[2].Content != "continue turn" {
		t.Fatalf("original session not continued: %+v", saved.Messages)
	}
	if saved.Root != a.Root {
		t.Errorf("session root changed: %s", saved.Root)
	}
}
