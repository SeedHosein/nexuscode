package tui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/SeedHosein/nexuscode/internal/model"
)

func TestFSShutdownJoinsTool(t *testing.T) {
	w := testWorkspace(t)
	s := w.active
	s.ui.a.Reg.MockSteps = []model.MockStep{{Tool: "write", Args: json.RawMessage(`{"path":"trial.txt","content":"test"}`)}}
	// Pause dispatch until we can substitute an approval that takes time to unwind.
	ready, entered, release := make(chan struct{}), make(chan struct{}), make(chan struct{})
	s.ui.render = func(ev engineEvent) {
		if ev.Type == "tool_start" {
			<-ready
		}
	}
	s.run("try")
	pumpFS(t, w, func() bool { return s.turnEng != nil })
	s.turnEng.OptionsCopy().Perms.AskFn = func(string, string) bool { close(entered); <-release; return false }
	close(ready)
	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		t.Fatal("tool did not start")
	}
	done := make(chan struct{})
	go func() { w.shutdown(); close(done) }()
	select {
	case <-done:
		t.Error("shutdown returned while the tool was still running")
	case <-time.After(100 * time.Millisecond):
	}
	close(release)
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("shutdown blocked after tool finished")
	}
}

func TestFSProviderChangeClearsModels(t *testing.T) {
	s := testWorkspace(t).active
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { <-release; w.Write([]byte(`{"data":[]}`)) }))
	defer srv.Close()
	defer close(release)
	s.ui.a.Cfg.Providers["slow"] = model.ProviderCfg{ModelsURL: srv.URL}
	s.mu.Lock()
	s.modelGen++ // discard initial discovery
	s.models = []string{"stale"}
	s.mu.Unlock()
	s.key([]byte("/provider slow\r"))
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ui.provider != "slow" || len(s.models) != 0 {
		t.Fatalf("provider %q models %v", s.ui.provider, s.models)
	}
}
