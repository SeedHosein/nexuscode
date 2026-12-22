package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/SeedHosein/nexuscode/internal/config"
	"github.com/SeedHosein/nexuscode/internal/model"
)

func TestPersonaEffectiveSessionAndPermissions(t *testing.T) {
	for _, tt := range []struct {
		name, mode string
		readOnly   bool
	}{
		{"build", "coder", false}, {"docs", "coder", false}, {"test", "coder", false},
		{"plan", "planner", true}, {"orchestrator", "planner", true}, {"architect", "architect", true},
		{"explore", "ask", true}, {"review", "ask", true}, {"supervisor", "ask", true},
		{"director", "agent", false}, {"manager", "agent", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			a := testApp(t)
			a.Cfg.Provider = "mock"
			a.Reg.Cfg["mock"] = config.ProviderCfg{Type: "mock"}
			a.Reg.MockSteps = []model.MockStep{{Tool: "write", Args: mustJSON(t, map[string]string{"path": "probe.txt", "content": "changed"})}, {Text: "done"}}
			sess, _, err := a.NewSession(EngineOpts{}, "", false, true)
			if err != nil {
				t.Fatal(err)
			}
			eng, err := a.NewEngine(EngineOpts{Agent: tt.name, Permission: "bypassPermissions", Ask: func(string, string) bool { return true }}, sess)
			if err != nil {
				t.Fatal(err)
			}
			if sess.Mode != tt.mode || eng.Mode != tt.mode {
				t.Errorf("effective mode: session=%s engine=%s want=%s", sess.Mode, eng.Mode, tt.mode)
			}
			if got := eng.OptionsCopy().Perms.ReadOnly; got != tt.readOnly {
				t.Errorf("read-only=%v want=%v", got, tt.readOnly)
			}
			if _, err = eng.Run(testCtx(), "write probe.txt"); err != nil {
				t.Fatal(err)
			}
			_, err = os.Stat(filepath.Join(a.Root, "probe.txt"))
			if tt.readOnly && !os.IsNotExist(err) {
				t.Errorf("read-only persona wrote file: %v", err)
			}
			if !tt.readOnly && err != nil {
				t.Errorf("writable persona could not write: %v", err)
			}
		})
	}
}

func TestPersonaProviderModelSessionMetadata(t *testing.T) {
	a := testApp(t)
	a.Reg.Cfg["routed"] = config.ProviderCfg{Type: "mock"}
	dir := filepath.Join(a.Root, ".nexuscode", "agents")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "routed.md"), []byte("---\nmode: ask\nprovider: routed\nmodel: routed-model\n---\nInspect only."), 0600); err != nil {
		t.Fatal(err)
	}
	sess, _, err := a.NewSession(EngineOpts{}, "", false, true)
	if err != nil {
		t.Fatal(err)
	}
	eng, err := a.NewEngine(EngineOpts{Agent: "routed"}, sess)
	if err != nil {
		t.Fatal(err)
	}
	resolved := eng.OptionsCopy()
	if resolved.ProviderName != "routed" || resolved.ModelName != "routed-model" {
		t.Fatalf("persona routing: provider=%q model=%q; want routed/routed-model", resolved.ProviderName, resolved.ModelName)
	}
	if sess.Provider != resolved.ProviderName || sess.Model != resolved.ModelName || sess.Mode != eng.Mode {
		t.Fatalf("session metadata not effective: %s/%s/%s; engine %s/%s/%s", sess.Provider, sess.Model, sess.Mode, resolved.ProviderName, resolved.ModelName, eng.Mode)
	}
}
