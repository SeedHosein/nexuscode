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

func TestAcceptEditsReadOnlyShell(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "src"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "src", "a.go"), []byte("package x\n"), 0600); err != nil {
		t.Fatal(err)
	}
	outsideDir := t.TempDir()
	outside := filepath.Join(outsideDir, "secret")
	if err := os.WriteFile(outside, []byte("secret"), 0600); err != nil {
		t.Fatal(err)
	}
	env := &tools.Env{Root: root}
	reg := tools.New()
	tools.RegisterAll(reg, env)
	p := permission.New("acceptEdits")
	e := Engine{opts: Options{Env: env, Tools: reg, Perms: p}}
	bash, _ := reg.Get("bash")
	run := func(cmd, want string) {
		t.Helper()
		_, status := e.gatedExec(context.Background(), bash, map[string]any{"command": cmd})
		if status != want {
			t.Fatalf("bash %s: %s, want %s", cmd, status, want)
		}
	}
	for _, cmd := range []string{
		"pwd", "ls -la", "cat src/a.go", "grep -rn 'package' src",
		"find . -maxdepth 2 -type f -name '*.go'", "head -n 1 src/a.go",
		"tail -n 1 src/a.go", "wc -l src/a.go", "cat src/a.go | head -5",
		"grep -rn 'package' src | wc -l", "cd src && cat a.go",
		"cat src/a.go; pwd",
	} {
		run(cmd, "ok")
	}
	prompts := 0
	p.AskFn = func(op, target string) bool {
		prompts++
		return false
	}
	for _, cmd := range []string{
		"cat " + outside, "grep -rn x " + outside, "cat ../" + filepath.Base(outsideDir) + "/secret",
		"touch new.txt", "rm src/a.go", "find . -delete", "find . -exec cat {} ';'",
		"npm --version", "cat src/a.go > out.txt", "cat src/a.go; touch new.txt",
		"grep -r pattern --unknown .", "grep -R -n x .", "ls -R --dereference .",
		"find . -newer " + outside,
	} {
		run(cmd, "denied")
	}
	if prompts == 0 {
		t.Fatal("expected prompts for external/mutating/unknown commands")
	}
	if _, err := os.Stat(filepath.Join(root, "new.txt")); !os.IsNotExist(err) {
		t.Fatalf("denied touch created a file: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "src", "a.go")); err != nil {
		t.Fatalf("denied rm removed a file: %v", err)
	}
	p.AskFn = nil
	p.Allow = []string{"read:" + outsideDir + "/**"}
	run("cat "+outside, "ok")
	run("grep -rn secret "+outside, "ok")
	p.Allow = nil
	p.Ask = []string{"read:src/**"}
	p.AskFn = func(op, target string) bool {
		prompts++
		return false
	}
	run("cat src/a.go", "denied")
	run("grep -rn package src", "denied")
	p.AskFn = nil
	p.Ask = nil
	p.Deny = []string{"read:src/a.go"}
	run("cat src/a.go", "denied")
	run("grep -rn package src", "denied")
	run("grep -rn package .", "denied")
	run("find . -name '*.go'", "denied")
	p.Deny = nil
	run("cat src/a.go", "ok")
	run("grep -rn package src", "ok")
	p.Allow = []string{"bash:cat src/a.go"}
	run("cat src/a.go", "ok")
}
