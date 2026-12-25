package engine

import (
	"context"
	"github.com/SeedHosein/nexuscode/internal/permission"
	"github.com/SeedHosein/nexuscode/internal/tools"
	"github.com/SeedHosein/nexuscode/internal/undo"
	"os"
	"path/filepath"
	"strings"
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
func TestFileConsent(t *testing.T) {
	root, other := t.TempDir(), t.TempDir()
	env := &tools.Env{Root: root, Snap: undo.NewStore(t.TempDir())}
	reg := tools.New()
	tools.RegisterAll(reg, env)
	p := permission.New("bypassPermissions")
	e := Engine{opts: Options{Env: env, Tools: reg, Perms: p}}
	allow := false
	calls := 0
	var prompt string
	p.AskFn = func(op, target string) bool {
		if op != "file_once" || !permission.FreshConsent(op) {
			t.Fatalf("expected one-time file approval, got %s", op)
		}
		calls++
		prompt = target
		return allow
	}
	run := func(name string, args map[string]any, want string) {
		t.Helper()
		tool, _ := reg.Get(name)
		out, status := e.gatedExec(context.Background(), tool, args)
		if status != want {
			t.Fatalf("%s: %s %s", name, status, out)
		}
	}
	file := filepath.Join(other, "sample.txt")
	args := map[string]any{"path": file, "content": "one"}
	run("write", args, "denied")
	if calls != 1 || !strings.Contains(prompt, "sample.txt") {
		t.Fatal("missing prompt", prompt)
	}
	allow = true
	run("write", args, "ok")
	allow = false
	run("read", args, "denied")
	allow = true
	run("read", args, "ok")
	run("write", map[string]any{"path": ".nexuscode/settings.json", "content": "{}"}, "ok")
	run("apply_patch", map[string]any{"patch": "--- /dev/null\n+++ b/AGENTS.md\n@@ -0,0 +1 @@\n+hello\n"}, "ok")
	if calls != 6 {
		t.Fatal(calls)
	}
	if err := os.Symlink(file, filepath.Join(root, "link")); err != nil {
		t.Skip(err)
	}
	run("edit", map[string]any{"path": "link", "old_text": "one", "new_text": "two"}, "ok")
	if data, _ := os.ReadFile(file); string(data) != "two" || calls != 7 {
		t.Fatal("link target not edited")
	}
	p.Deny = []string{"write:link"}
	run("write", map[string]any{"path": "link", "content": "three"}, "denied")
	if calls != 7 {
		t.Fatal("deny must win")
	}
	p.AskFn = nil
	run("write", args, "denied")
	p.AskFn = func(op, target string) bool { return false }
	run("apply_patch", map[string]any{"patch": "--- /dev/null\n+++ b/local.txt\n@@ -0,0 +1 @@\n+hello\n--- /dev/null\n+++ b/.nexuscode/meta\n@@ -0,0 +1 @@\n+hello\n"}, "denied")
	if _, err := os.Stat(filepath.Join(root, "local.txt")); !os.IsNotExist(err) {
		t.Fatal("declined patch changed local file")
	}
	p.AskFn = func(op, target string) bool {
		if err := os.Rename(filepath.Join(root, "link"), filepath.Join(root, "original-link")); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(filepath.Join(root, "AGENTS.md"), filepath.Join(root, "link")); err != nil {
			t.Fatal(err)
		}
		return true
	}
	run("edit", map[string]any{"path": "link", "old_text": "two", "new_text": "three"}, "error")
	if data, _ := os.ReadFile(file); string(data) != "two" {
		t.Fatal("stale approval changed file")
	}
}
