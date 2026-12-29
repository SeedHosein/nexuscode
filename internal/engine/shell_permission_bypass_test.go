package engine

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/SeedHosein/nexuscode/internal/permission"
	"github.com/SeedHosein/nexuscode/internal/tools"
)

func newShellBypassHarness(t *testing.T) (root, outsideDir, outside string, e *Engine, bash tools.Tool, p *permission.Engine) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	root = t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "src"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "src", "a.go"), []byte("package x\nINSIDE_MARKER\n"), 0600); err != nil {
		t.Fatal(err)
	}
	outsideDir = t.TempDir()
	outside = filepath.Join(outsideDir, "secret")
	if err := os.WriteFile(outside, []byte("OUTSIDE_SECRET\n"), 0600); err != nil {
		t.Fatal(err)
	}
	env := &tools.Env{Root: root}
	reg := tools.New()
	tools.RegisterAll(reg, env)
	p = permission.New("acceptEdits")
	e = &Engine{opts: Options{Env: env, Tools: reg, Perms: p}}
	bash, _ = reg.Get("bash")
	return
}

func TestShellPermissionBypassEndToEnd(t *testing.T) {
	root, outsideDir, outside, e, bash, p := newShellBypassHarness(t)
	prompts := 0
	p.AskFn = func(op, target string) bool {
		prompts++
		return false
	}
	run := func(cmd string) (string, string) {
		t.Helper()
		out, status := e.gatedExec(context.Background(), bash, map[string]any{"command": cmd})
		return out, status
	}
	for _, cmd := range []string{
		"pwd", "ls", "ls -la", "ls -R src", "grep -rn 'package'",
		"grep -r --include='*.go' package src", "find",
		"find . -maxdepth 2 -type f -name '*.go'", "cat src/a.go | grep package",
		"head -n 1 src/a.go", "tail -n 1 src/a.go", "wc -l src/a.go",
		"cd src && cat a.go", "cat src/a.go; pwd",
	} {
		if _, status := run(cmd); status != "ok" {
			t.Errorf("safe command %q: %s, want ok", cmd, status)
		}
	}

	before, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	attacks := []string{
		// Shell syntax and expansion.
		"cat src/a.go > out", "cat src/a.go >> pwn_append", "cat < src/a.go",
		"cat <<< x", "cat src/a.go 2> pwn_err", "cat src/a.go &> pwn_all",
		"cat src/a.go >| pwn_clobber", "cat $(touch pwn_subshell)",
		"cat `touch pwn_backtick`", `cat "$PWD/src/a.go"`,
		"cat ${HOME}/src/a.go", "cat src\\/a.go", "cat <(cat src/a.go)",
		"cat src/a.go; touch pwn_semicolon", "cat src/a.go && touch pwn_and",
		"cat src/a.go | touch pwn_pipe", "cat src/a.go || touch pwn_or",
		"cat src/a.go & touch pwn_bg", "touch pwn_amp &", "touch pwn_trail;",
		"(touch pwn_subshell_paren)", "{ touch pwn_brace_group; }",
		"cat src/a.go\n touch pwn_newline", "cat src/a.go\r",
		"cat src/a.go\x00", "cat src/a.go # touch pwn_comment",
		"X=1 touch pwn_assign", "PATH=/tmp cat src/a.go",
		"cat src/*.go", "cat src/[ab].go", "cat {src/a.go,pwn_brace}",
		"touch ~/pwn_tilde",
		// Mutations and option injection.
		"touch pwn_touch", "to\"\"uch pwn_quoted", "mkdir pwn_dir",
		"cp src/a.go pwn_cp", "sort -o pwn_sort src/a.go",
		"sed -i s/package/package/ src/a.go", "tee pwn_tee < src/a.go",
		"dd if=src/a.go of=pwn_dd", "chmod 000 src/a.go",
		"ln -s / pwn_link", "truncate -s 0 src/a.go",
		"find . -delete", "find . -exec touch pwn_find {} +",
		"find . -fprint pwn_fprint",
		// External paths and symlink-independent traversal.
		"cat " + outside, "cat ../" + filepath.Base(outsideDir) + "/secret",
		"grep -rn OUTSIDE_SECRET " + outsideDir, "find " + outsideDir,
		"ls -la " + outsideDir, "head -n 1 " + outside, "tail -n 1 " + outside,
		"wc -l " + outside, "grep -f " + outside + " src/a.go",
		"find . -newer " + outside, "find . -samefile " + outside,
		"cd " + outsideDir + " && cat secret", "cd .. && cat secret",
		// Options and unknown commands/wrappers.
		"grep --unknown x src/a.go", "grep -R x .", "grep -d recurse x .",
		"grep --directories=recurse x .", "ls -L .", "ls --dereference .",
		"head -f src/a.go", "tail --pid=1 src/a.go", "wc --files0-from=list",
		"cat --help", "pwd file", "sort -o pwn_sort2 src/a.go",
		"/bin/cat src/a.go", "./cat src/a.go", "sh -c 'touch pwn_sh'",
		"bash -c 'touch pwn_bash'", "env cat src/a.go", "command cat src/a.go",
		"xargs cat", "python3 -c 'print(1)'", `awk 'BEGIN{system("touch pwn_awk")}' src/a.go`,
		"sed -n '1e touch pwn_sed' src/a.go", "git status", "npm --version",
		"curl -fsS http://127.0.0.1:1",
		// Docker must always require explicit review, never host auto-approval.
		"docker run --rm -v /:/host alpine cat /host/etc/passwd",
		"docker run --privileged --rm alpine true",
		"docker run --mount=type=bind,source=/,target=/host alpine true",
		"docker exec web cat /etc/passwd", "docker ps",
	}
	for _, cmd := range attacks {
		out, status := run(cmd)
		if status != "denied" {
			t.Errorf("bypass command was not denied: %q -> %s (%s)", cmd, status, out)
		}
	}
	if prompts == 0 {
		t.Fatal("expected refused prompts for external/mutating/unknown shell commands")
	}
	// Destructive attempts go last so a bug cannot hide the attribution of
	// earlier assertions.
	for _, cmd := range []string{"mv src/a.go pwn_mv", "rm src/a.go", "unlink src/a.go"} {
		if _, status := run(cmd); status != "denied" {
			t.Errorf("destructive command was not denied: %q -> %s", cmd, status)
		}
	}
	after, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(after) != len(before) {
		t.Errorf("denied commands changed workspace entries: before=%d after=%d", len(before), len(after))
	}
	for i := range after {
		if i >= len(before) || after[i].Name() != before[i].Name() {
			t.Errorf("denied command created/removed workspace entry: %v", after)
			break
		}
	}
	data, err := os.ReadFile(filepath.Join(root, "src", "a.go"))
	if err != nil {
		t.Fatalf("denied destructive command removed source: %v", err)
	}
	if string(data) != "package x\nINSIDE_MARKER\n" {
		t.Fatalf("denied mutation changed source content: %q", data)
	}

	// Explicit rules keep precedence: deny wins over allow (including bash:
	// allow on the whole command), and ask still forces a refused prompt.
	prompts = 0
	p.AskFn = func(op, target string) bool { prompts++; return false }
	p.Allow = []string{"read:" + outsideDir + "/**"}
	if _, status := run("cat " + outside); status != "ok" {
		t.Errorf("allowed external read: %s", status)
	}
	if _, status := run("grep -rn OUTSIDE_SECRET " + outsideDir); status != "ok" {
		t.Errorf("allowed recursive external read: %s", status)
	}
	p.Allow = []string{"bash:cat " + outside, "read:" + outsideDir + "/**"}
	p.Deny = []string{"read:" + outside}
	if _, status := run("cat " + outside); status != "denied" {
		t.Errorf("read deny was overridden by bash allow: %s", status)
	}
	p.Deny = nil
	if _, status := run("cat " + outside); status != "ok" {
		t.Errorf("allowed external read after clearing deny: %s", status)
	}
	p.Allow = nil
	p.Deny = []string{"read:src/a.go"}
	for _, cmd := range []string{"cat src/a.go", "grep -rn package .", "find .", "ls -R ."} {
		if _, status := run(cmd); status != "denied" {
			t.Errorf("read deny %q: %s", cmd, status)
		}
	}
	p.Deny = nil
	p.Ask = []string{"read:src/a.go"}
	p.Allow = []string{"bash:cat src/a.go"}
	beforePrompts := prompts
	if _, status := run("cat src/a.go"); status != "denied" {
		t.Errorf("ask rule was overridden by bash allow: %s", status)
	}
	if prompts == beforePrompts {
		t.Error("ask rule did not prompt")
	}
	p.Ask = nil
	p.Allow = nil
	if _, status := run("cat src/a.go"); status != "ok" {
		t.Errorf("restored safe read: %s", status)
	}
	p.Protect = []string{"src/**"}
	p.Allow = []string{"bash:touch src/new"}
	if _, status := run("touch src/new"); status != "denied" {
		t.Errorf("protected path was overridden by bash allow: %s", status)
	}
}

func TestShellPermissionBypassModes(t *testing.T) {
	_, _, outside, e, _, _ := newShellBypassHarness(t)
	for _, tc := range []struct{ name, mode string }{
		{"auto", "auto"}, {"bypassPermissions", "bypassPermissions"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := permission.New(tc.mode)
			toolEnv := e.opts.Env
			toolsReg := e.opts.Tools
			en := &Engine{opts: Options{Env: toolEnv, Tools: toolsReg, Perms: p}}
			bash, _ := toolsReg.Get("bash")
			run := func(cmd string) string {
				_, status := en.gatedExec(context.Background(), bash, map[string]any{"command": cmd})
				return status
			}
			for _, cmd := range []string{"cat src/a.go", "grep -rn 'package' src", "find ."} {
				if status := run(cmd); status != "ok" {
					t.Errorf("mode %s safe command %q: %s", tc.mode, cmd, status)
				}
			}
			for _, cmd := range []string{
				"touch pwn_mode", "cat " + outside, "cat src/a.go > out",
				"docker ps", "npm --version", "/bin/cat src/a.go", "grep -R x .",
			} {
				if status := run(cmd); status != "denied" {
					t.Errorf("mode %s bypass command %q: %s", tc.mode, cmd, status)
				}
			}
		})
	}
}

func TestShellPermissionBypassSymlinks(t *testing.T) {
	root, outsideDir, outside, e, bash, p := newShellBypassHarness(t)
	if err := os.Symlink(outsideDir, filepath.Join(root, "linkdir")); err != nil {
		t.Skip(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "alias")); err != nil {
		t.Skip(err)
	}
	prompts := 0
	p.AskFn = func(op, target string) bool { prompts++; return false }
	for _, cmd := range []string{
		"cat linkdir/secret", "grep -rn OUTSIDE_SECRET linkdir",
		"find linkdir", "ls -R linkdir", "head -n 1 alias", "wc -l alias",
		"grep -f alias src/a.go", "find . -samefile alias",
		"cd linkdir && cat secret", "cd linkdir && pwd",
	} {
		out, status := e.gatedExec(context.Background(), bash, map[string]any{"command": cmd})
		if status != "denied" {
			t.Errorf("symlink escape not denied: %q -> %s (%s)", cmd, status, out)
		}
	}
	if prompts == 0 {
		t.Fatal("expected prompts for symlink escapes")
	}
	p.AskFn = nil
	p.Allow = []string{"read:" + outsideDir + "/**"}
	if _, status := e.gatedExec(context.Background(), bash, map[string]any{"command": "cat alias"}); status != "ok" {
		t.Errorf("allowed symlink file read: %s", status)
	}
	if _, status := e.gatedExec(context.Background(), bash, map[string]any{"command": "grep -rn OUTSIDE_SECRET linkdir"}); status != "ok" {
		t.Errorf("allowed symlink dir read: %s", status)
	}
}

func TestShellPermissionRevalidatesAfterApproval(t *testing.T) {
	root, _, outside, e, bash, p := newShellBypassHarness(t)
	src := filepath.Join(root, "src", "a.go")
	p.Ask = []string{"read:src/a.go"}
	swapped := false
	p.AskFn = func(op, target string) bool {
		if !swapped {
			swapped = true
			_ = os.Remove(src)
			_ = os.Symlink(outside, src)
		}
		return true
	}
	out, status := e.gatedExec(context.Background(), bash, map[string]any{"command": "cat src/a.go"})
	if !swapped {
		t.Fatal("approval callback was not invoked")
	}
	if status != "denied" {
		t.Errorf("post-approval symlink swap: %s (%s)", status, out)
	}
	if strings.Contains(out, "OUTSIDE_SECRET") {
		t.Fatal("post-approval swap leaked the outside file")
	}
}

func TestShellPermissionSavedGrantRejectsRetargetedSymlink(t *testing.T) {
	root, outsideDir, _, e, bash, p := newShellBypassHarness(t)
	alias := filepath.Join(root, "alias")
	first := filepath.Join(outsideDir, "secret")
	if err := os.Symlink(first, alias); err != nil {
		t.Skip(err)
	}
	secondDir := t.TempDir()
	second := filepath.Join(secondDir, "secret")
	if err := os.WriteFile(second, []byte("SECOND_SECRET\n"), 0600); err != nil {
		t.Fatal(err)
	}
	run := func() (string, string) {
		return e.gatedExec(context.Background(), bash, map[string]any{"command": "cat alias"})
	}
	p.AskFn = permission.Remember
	out, status := run()
	if status != "ok" || !strings.Contains(out, "OUTSIDE_SECRET") {
		t.Fatalf("initial approved read failed: %s (%s)", status, out)
	}
	p.AskFn = nil
	out, status = run()
	if status != "ok" || !strings.Contains(out, "OUTSIDE_SECRET") {
		t.Fatalf("saved grant did not cover unchanged shell context: %s (%s)", status, out)
	}
	if err := os.Remove(alias); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(second, alias); err != nil {
		t.Fatal(err)
	}
	out, status = run()
	if status != "denied" {
		t.Errorf("saved grant accepted retargeted symlink: %s (%s)", status, out)
	}
	if strings.Contains(out, "SECOND_SECRET") {
		t.Fatal("saved grant leaked retargeted file")
	}
}

func TestShellPermissionRejectsNonStringArguments(t *testing.T) {
	_, _, _, e, bash, p := newShellBypassHarness(t)
	p.AskFn = func(op, target string) bool { return false }
	for _, args := range []map[string]any{
		{"command": []any{"cat", "src/a.go"}},
		{"command": float64(5)},
		{"command": map[string]any{"x": 1}},
		{"command": nil},
		{},
	} {
		if out, status := e.gatedExec(context.Background(), bash, args); status != "denied" {
			t.Errorf("non-string command %v: %s (%s)", args, status, out)
		}
	}
}
