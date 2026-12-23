package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/SeedHosein/nexuscode/internal/app"
	"github.com/SeedHosein/nexuscode/internal/config"
	"github.com/SeedHosein/nexuscode/internal/model"
	"github.com/SeedHosein/nexuscode/internal/session"
)

// The provider blocks after the engine's initial durable save, not just before
// the handler's final save. Each request uses a fresh engine and session copy.
func blockedSessionServer(t *testing.T) (*app.App, *Server, *session.Session, <-chan int, func()) {
	t.Helper()
	a := serverApp(t)
	entered := make(chan int, 8)
	release := make(chan struct{})
	var once sync.Once
	unblock := func() { once.Do(func() { close(release) }) }
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Messages []model.Message `json:"messages"`
			Stream   bool            `json:"stream"`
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
		select {
		case <-release:
		case <-r.Context().Done():
			return
		}
		if !req.Stream {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"reply"}}]}`))
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"reply\"}}]}\n\ndata: [DONE]\n\n"))
	}))
	t.Cleanup(provider.Close)
	t.Cleanup(unblock)
	a.Cfg.Provider = "local"
	a.Reg.Cfg["local"] = config.ProviderCfg{Type: "openai-compatible", BaseURL: provider.URL, Model: "test"}
	sess := a.Store.Create(a.Root, "coder", "", "local", "test")
	sess.Messages = []model.Message{{Role: "user", Content: "seed"}, {Role: "assistant", Content: "seed reply"}}
	if err := a.Store.Save(sess); err != nil {
		t.Fatal(err)
	}
	return a, New(a, 0, "", false, true), sess, entered, unblock
}

func asyncSessionRequest(s *Server, ctx context.Context, method, path, body string) <-chan *httptest.ResponseRecorder {
	done := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		w := httptest.NewRecorder()
		s.mux.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)).WithContext(ctx))
		done <- w
	}()
	return done
}

func awaitSessionResponse(t *testing.T, done <-chan *httptest.ResponseRecorder) *httptest.ResponseRecorder {
	t.Helper()
	select {
	case w := <-done:
		return w
	case <-time.After(5 * time.Second):
		t.Fatal("session request did not finish")
		return nil
	}
}

func awaitSessionProvider(t *testing.T, entered <-chan int) int {
	t.Helper()
	select {
	case n := <-entered:
		return n
	case <-time.After(5 * time.Second):
		t.Fatal("run never reached provider")
		return 0
	}
}

func TestHTTPDurableSessionConcurrentRuns(t *testing.T) {
	for _, cont := range []bool{false, true} {
		name := "explicit"
		if cont {
			name = "continue"
		}
		t.Run(name, func(t *testing.T) {
			a, s, sess, entered, unblock := blockedSessionServer(t)
			first := asyncSessionRequest(s, context.Background(), "POST", "/api/run", `{"prompt":"first","session":"`+sess.ID+`"}`)
			if n := awaitSessionProvider(t, entered); n != 2 {
				t.Fatalf("first saw %d turns", n)
			}
			body := `{"prompt":"second","session":"` + sess.ID + `"}`
			if cont {
				body = `{"prompt":"second","continue":true}`
			}
			// A separate Server must share the transaction boundary too.
			second := asyncSessionRequest(New(a, 0, "", false, false), context.Background(), "POST", "/api/run", body)
			overlapped := false
			select {
			case <-entered:
				overlapped = true
			case <-time.After(150 * time.Millisecond):
			}
			unblock()
			for _, done := range []<-chan *httptest.ResponseRecorder{first, second} {
				w := awaitSessionResponse(t, done)
				if w.Code != 200 || !strings.Contains(w.Body.String(), `"type":"result"`) {
					t.Errorf("run: %d %s", w.Code, w.Body.String())
				}
			}
			if overlapped {
				t.Error("second run loaded and ran before first transaction completed")
			} else if n := awaitSessionProvider(t, entered); n != 3 {
				t.Errorf("second saw %d turns, want 3", n)
			}
			saved, err := a.Store.Load(sess.ID)
			if err != nil {
				t.Fatal(err)
			}
			if len(saved.Messages) != 6 {
				t.Errorf("lost turns: got %d messages, want 6", len(saved.Messages))
			}
		})
	}
}

func TestHTTPDurableSessionRunCoordinatesReadersAndMutations(t *testing.T) {
	for _, operation := range []string{"GET", "DELETE", "compact", "runner"} {
		t.Run(operation, func(t *testing.T) {
			a, s, sess, entered, unblock := blockedSessionServer(t)
			first := asyncSessionRequest(s, context.Background(), "POST", "/api/run", `{"prompt":"first","session":"`+sess.ID+`"}`)
			awaitSessionProvider(t, entered)
			var done <-chan *httptest.ResponseRecorder
			if operation == "runner" {
				ch := make(chan *httptest.ResponseRecorder, 1)
				done = ch
				go func() {
					j := &job{ID: "job-" + session.NewID(), Prompt: "runner", request: runReq{Session: sess.ID, Prompt: "runner"}}
					s.runJob(j)
					w := httptest.NewRecorder()
					if j.Status != "done" {
						w.WriteHeader(500)
					}
					ch <- w
				}()
			} else if operation == "compact" {
				done = asyncSessionRequest(s, context.Background(), "POST", "/api/compact", `{"session":"`+sess.ID+`"}`)
			} else {
				done = asyncSessionRequest(s, context.Background(), operation, "/api/sessions/"+sess.ID, "")
			}
			var early *httptest.ResponseRecorder
			select {
			case early = <-done:
				t.Error("operation completed inside active run transaction")
			case <-time.After(150 * time.Millisecond):
			}
			unblock()
			awaitSessionResponse(t, first)
			if early == nil {
				early = awaitSessionResponse(t, done)
			}
			if early.Code != 200 {
				t.Errorf("operation: %d %s", early.Code, early.Body.String())
			}
			saved, err := a.Store.Load(sess.ID)
			if operation == "DELETE" {
				if err == nil {
					t.Error("deleted session resurrected by run")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			want := 4
			if operation == "runner" {
				want = 6
			}
			if len(saved.Messages) != want {
				t.Errorf("got %d messages, want %d", len(saved.Messages), want)
			}
			if operation == "GET" {
				var got session.Session
				if err := json.Unmarshal(early.Body.Bytes(), &got); err != nil {
					t.Fatal(err)
				}
				if len(got.Messages) != 4 {
					t.Errorf("GET exposed partial transaction: %d messages", len(got.Messages))
				}
			}
		})
	}
}

func TestHTTPDurableSessionCanceledWaiter(t *testing.T) {
	a, s, sess, entered, unblock := blockedSessionServer(t)
	first := asyncSessionRequest(s, context.Background(), "POST", "/api/run", `{"prompt":"first","session":"`+sess.ID+`"}`)
	awaitSessionProvider(t, entered)
	ctx, cancel := context.WithCancel(context.Background())
	second := asyncSessionRequest(s, ctx, "POST", "/api/run", `{"prompt":"canceled","session":"`+sess.ID+`"}`)
	cancel()
	if w := awaitSessionResponse(t, second); w.Code != http.StatusRequestTimeout {
		t.Errorf("canceled waiter: %d", w.Code)
	}
	unblock()
	awaitSessionResponse(t, first)
	saved, err := a.Store.Load(sess.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(saved.Messages) != 4 {
		t.Errorf("canceled request mutated transcript: %+v", saved.Messages)
	}
	select {
	case <-entered:
		t.Error("canceled waiter reached provider")
	default:
	}
}
