package engine

import (
	"context"
	"github.com/SeedHosein/nexuscode/internal/permission"
	"github.com/SeedHosein/nexuscode/internal/tools"
	"os"
	"path/filepath"
	"testing"
)

func TestScopedPolicy(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	root := t.TempDir()
	outside := filepath.Join(t.TempDir(), "example")
	if err := os.WriteFile(outside, []byte("sample"), 0600); err != nil {
		t.Fatal(err)
	}
	env := &tools.Env{Root: root}
	reg := tools.New()
	tools.RegisterAll(reg, env)
	p := permission.New("auto")
	e := Engine{opts: Options{Env: env, Tools: reg, Perms: p}}
	run := func(name, arg, want string) {
		t.Helper()
		tool, _ := reg.Get(name)
		_, status := e.gatedExec(context.Background(), tool, map[string]any{"path": arg, "command": arg})
		if status != want {
			t.Fatalf("%s %s: %s", name, arg, status)
		}
	}
	run("bash", "pwd", "ok")
	run("bash", "cat "+outside, "denied")
	p.AskFn = permission.Remember
	run("read", outside, "ok")
	p.AskFn = nil
	run("read", outside, "ok")
	run("bash", "cat "+outside, "denied")
	p.DisableAlways = true
	run("read", outside, "denied")
	p.AskFn = func(op, target string) bool {
		if permission.CanRemember(op, target) {
			t.Fatal("unexpected Always option")
		}
		return true
	}
	run("read", outside, "ok")
	p.AskFn = nil
	run("read", outside, "denied")
	p.DisableAlways = false
	run("read", outside, "ok")
	p.Allow = []string{"read:" + filepath.Dir(outside) + "/**"}
	run("bash", "cat "+outside, "ok")
	p.Ask = []string{"read:" + outside}
	run("read", outside, "denied")
	run("bash", "cat "+outside, "denied")
	p.Deny = p.Ask
	p.Ask = nil
	p.AskFn = permission.Remember
	run("read", outside, "denied")
	run("bash", "cat "+outside, "denied")
}
