package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestRunnerConcurrentCreateList(t *testing.T) {
	s := New(serverApp(t), 0, "", false, true)
	done := make(chan struct{}, 20)
	webhook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { done <- struct{}{} }))
	defer webhook.Close()
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r := httptest.NewRequest("POST", "/api/jobs", strings.NewReader(`{"prompt":"hello"}`))
			r.Header.Set("X-Webhook-URL", webhook.URL)
			w := httptest.NewRecorder()
			s.mux.ServeHTTP(w, r)
			if w.Code != 202 {
				t.Errorf("create: %d", w.Code)
			}
		}()
	}
	stop := make(chan struct{})
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			select {
			case <-stop:
				return
			default:
				s.mux.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/api/jobs", nil))
			}
		}
	}()
	for i := 0; i < 20; i++ {
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Error("job did not complete")
			close(stop)
			wg.Wait()
			return
		}
	}
	close(stop)
	wg.Wait()
}

func TestRunnerHonorsRouting(t *testing.T) {
	s := New(serverApp(t), 0, "", false, true)
	result := make(chan job, 1)
	webhook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var j job
		if err := json.NewDecoder(r.Body).Decode(&j); err != nil {
			t.Error(err)
		}
		result <- j
	}))
	defer webhook.Close()
	for _, tc := range []struct{ body, want string }{
		{`{"prompt":"hello","agent":"missing-agent"}`, "unknown agent"},
		{`{"prompt":"hello","provider":"missing-provider"}`, "missing-provider"},
		{`{"prompt":"hello","session":"missing-session"}`, "not found"},
	} {
		r := httptest.NewRequest("POST", "/api/jobs", strings.NewReader(tc.body))
		r.Header.Set("X-Webhook-URL", webhook.URL)
		s.mux.ServeHTTP(httptest.NewRecorder(), r)
		select {
		case j := <-result:
			if j.Status != "error" || !strings.Contains(j.Result, tc.want) {
				t.Fatalf("routing discarded for %s: %+v", tc.body, j)
			}
		case <-time.After(10 * time.Second):
			t.Fatal("job did not complete")
		}
	}
}
