package engine

import (
	"context"
	"github.com/SeedHosein/nexuscode/internal/permission"
	"github.com/SeedHosein/nexuscode/internal/tools"
	"github.com/SeedHosein/nexuscode/internal/undo"
	"testing"
)

func TestConsentGate(t *testing.T) {
	env := &tools.Env{Root: t.TempDir()}
	env.Snap = undo.NewStore(env.Root)
	reg := tools.New()
	tools.RegisterAll(reg, env)
	p := permission.New("auto")
	e := Engine{opts: Options{Env: env, Tools: reg, Perms: p}}
	for _, name := range []string{"bash", "lsp", "mcp_call", "mcp_add", "agent_add", "skill_add"} {
		tool, ok := reg.Get(name)
		if !ok || !permission.FreshConsent(tool.Op()) {
			t.Errorf("missing consent: %s", name)
		}
	}
	p.Protect = []string{"locked.txt"}
	tool, _ := reg.Get("apply_patch")
	_, status := e.gatedExec(context.Background(), tool, map[string]any{"patch": "--- /dev/null\n+++ b/locked.txt\n@@ -0,0 +1 @@\n+test\n"})
	if status != "denied" {
		t.Fatal(status)
	}
}
