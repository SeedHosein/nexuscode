package tools

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/SeedHosein/nexuscode/internal/undo"
)

func testEnv(t *testing.T) (*Env, *Registry) {
	t.Helper()
	root := t.TempDir()
	env := &Env{Root: root, HiddenDir: filepath.Join(root, ".nexuscode.hiden"), Snap: undo.NewStore(root)}
	reg := New()
	RegisterAll(reg, env)
	return env, reg
}

func runTool(t *testing.T, reg *Registry, name string, args map[string]any) string {
	t.Helper()
	tool, ok := reg.Get(name)
	if !ok {
		t.Fatalf("tool %s missing", name)
	}
	out, err := tool.Exec(context.Background(), args, func(string) {})
	if err != nil {
		t.Fatalf("tool %s error: %v (%s)", name, err, out)
	}
	return out
}

func TestSchemaValidation(t *testing.T) {
	_, reg := testEnv(t)
	cases := []struct {
		tool    string
		args    map[string]any
		wantErr bool
	}{
		{"read", map[string]any{}, true},                               // missing required path
		{"read", map[string]any{"path": 42}, true},                     // wrong type
		{"read", map[string]any{"path": "x.go"}, false},                // ok
		{"read", map[string]any{"path": "x.go", "limit": "abc"}, true}, // bad int
		{"bash", map[string]any{"command": "ls"}, false},               // ok
		{"bash", map[string]any{}, true},                               // missing command
		{"todo_write", map[string]any{"action": "explode"}, true},      // enum
		{"todo_write", map[string]any{"action": "list"}, false},        // enum ok
		{"apply_patch", map[string]any{"patch": "--- a/f\n+++ b/f\n"}, false},
	}
	for _, tc := range cases {
		errs := reg.Validate(tc.tool, tc.args)
		if (len(errs) > 0) != tc.wantErr {
			t.Errorf("Validate(%s, %v) errs=%v wantErr=%v", tc.tool, tc.args, errs, tc.wantErr)
		}
	}
}

func TestWriteEditReadCycle(t *testing.T) {
	env, reg := testEnv(t)
	env.Active = nil
	runTool(t, reg, "write", map[string]any{"path": "src/app.go", "content": "one\ntwo\nthree\n"})
	out := runTool(t, reg, "read", map[string]any{"path": "src/app.go"})
	if !strings.Contains(out, "1\tone") {
		t.Fatalf("read output format: %q", out)
	}
	// edit: exact replace
	runTool(t, reg, "edit", map[string]any{"path": "src/app.go", "old_text": "two", "new_text": "TWO"})
	out = runTool(t, reg, "read", map[string]any{"path": "src/app.go"})
	if !strings.Contains(out, "TWO") {
		t.Fatal("edit did not apply")
	}
	// edit: 0 occurrences errors
	tool, _ := reg.Get("edit")
	if _, err := tool.Exec(context.Background(), map[string]any{"path": "src/app.go", "old_text": "absent", "new_text": "x"}, nil); err == nil {
		t.Fatal("edit with absent old_text must fail")
	}
	// edit: multiple occurrences without replace_all errors
	runTool(t, reg, "write", map[string]any{"path": "dup.txt", "content": "aa aa"})
	if _, err := tool.Exec(context.Background(), map[string]any{"path": "dup.txt", "old_text": "aa", "new_text": "b"}, nil); err == nil {
		t.Fatal("ambiguous edit must fail without replace_all")
	}
	runTool(t, reg, "edit", map[string]any{"path": "dup.txt", "old_text": "aa", "new_text": "b", "replace_all": true})
	out = runTool(t, reg, "read", map[string]any{"path": "dup.txt"})
	if strings.Contains(out, "aa") {
		t.Fatal("replace_all did not replace everything")
	}
}

func TestGuardWriteBlocksSensitivePaths(t *testing.T) {
	_, reg := testEnv(t)
	for _, p := range []string{".env", ".env.local", "server.pem", "id_rsa"} {
		w, _ := reg.Get("write")
		if _, err := w.Exec(context.Background(), map[string]any{"path": p, "content": "x"}, nil); err == nil {
			t.Errorf("write to %s must be refused", p)
		}
	}
}

func TestGlobGrepListGitignoreAware(t *testing.T) {
	env, reg := testEnv(t)
	env.HiddenDir = filepath.Join(env.Root, ".nexuscode.hiden")
	os.MkdirAll(filepath.Join(env.Root, "src"), 0o755)
	os.MkdirAll(filepath.Join(env.Root, "build"), 0o755)
	os.WriteFile(filepath.Join(env.Root, ".gitignore"), []byte("build/\n*.log\n"), 0o644)
	os.WriteFile(filepath.Join(env.Root, "src/a.go"), []byte("func main() {}\n// needle\n"), 0o644)
	os.WriteFile(filepath.Join(env.Root, "build/out.go"), []byte("needle\n"), 0o644)
	os.WriteFile(filepath.Join(env.Root, "noise.log"), []byte("needle\n"), 0o644)

	out := runTool(t, reg, "glob", map[string]any{"pattern": "**/*.go"})
	if strings.Contains(out, "build/out.go") {
		t.Fatal("glob must honor .gitignore")
	}
	if !strings.Contains(out, "src/a.go") {
		t.Fatalf("glob missed src/a.go: %s", out)
	}
	out = runTool(t, reg, "grep", map[string]any{"pattern": "needle"})
	if strings.Contains(out, "noise.log") || strings.Contains(out, "build/") {
		t.Fatalf("grep must honor .gitignore: %s", out)
	}
	if !strings.Contains(out, "src/a.go") {
		t.Fatalf("grep missed the match: %s", out)
	}
	out = runTool(t, reg, "list", map[string]any{})
	if strings.Contains(out, "build/") || strings.Contains(out, "noise.log") {
		t.Fatalf("shallow tree must skip ignored entries: %s", out)
	}
}

func TestApplyPatchMultiFile(t *testing.T) {
	env, reg := testEnv(t)
	root := env.Root
	os.WriteFile(filepath.Join(root, "one.txt"), []byte("alpha\nbeta\ngamma\n"), 0o644)
	os.WriteFile(filepath.Join(root, "two.txt"), []byte("1\n2\n"), 0o644)
	patch := `--- a/one.txt
+++ b/one.txt
@@ -1,3 +1,3 @@
 alpha
-beta
+BETA
 gamma
--- a/two.txt
+++ b/two.txt
@@ -1,2 +1,3 @@
 1
 2
+3
`
	out := runTool(t, reg, "apply_patch", map[string]any{"patch": patch})
	if !strings.Contains(out, "patched one.txt") || !strings.Contains(out, "patched two.txt") {
		t.Fatalf("apply_patch results: %s", out)
	}
	b, _ := os.ReadFile(filepath.Join(root, "one.txt"))
	if !strings.Contains(string(b), "BETA") {
		t.Fatal("patch not applied")
	}
	// context mismatch fails with per-file FAIL, no crash
	bad := `--- a/one.txt
+++ b/one.txt
@@ -1,2 +1,2 @@
 wrong
 context
`
	tool, _ := reg.Get("apply_patch")
	if _, err := tool.Exec(context.Background(), map[string]any{"patch": bad}, nil); err == nil {
		t.Fatal("mismatched hunk must fail")
	}
}

func TestFetchHTMLEToText(t *testing.T) {
	html := "<html><head><style>x{}</style></head><body><p>Hello&nbsp;world</p><script>alert(1)</script><br><ul><li>one</li></ul></body></html>"
	text := htmlToText(html)
	if strings.Contains(text, "alert") || strings.Contains(text, "<") {
		t.Fatalf("script/tags must be stripped: %q", text)
	}
	if !strings.Contains(text, "Hello world") {
		t.Fatalf("text extraction: %q", text)
	}
}

func TestArgsHelpers(t *testing.T) {
	args := map[string]any{"s": "x", "i": 3.0, "b": true, "l": []any{"a", "b"}}
	if ArgsString(args, "s") != "x" || ArgsString(args, "missing") != "" {
		t.Fatal("ArgsString")
	}
	if n, ok := ArgsInt(args, "i"); !ok || n != 3 {
		t.Fatal("ArgsInt")
	}
	if !ArgsBool(args, "b") || ArgsBool(args, "missing") {
		t.Fatal("ArgsBool")
	}
	if l := ArgsList(args, "l"); len(l) != 2 {
		t.Fatal("ArgsList")
	}
}

func TestRegistryFilterAllowlist(t *testing.T) {
	_, reg := testEnv(t)
	filtered := reg.Filter([]string{"read", "grep"})
	if len(filtered.Names()) != 2 {
		t.Fatalf("allowlist filter: %v", filtered.Names())
	}
	if reg.Filter(nil) != reg {
		t.Fatal("nil allowlist returns the same registry")
	}
}

func TestToolJSONShape(t *testing.T) {
	// catalog schema lines must be parseable by the model-side doc builder
	var b strings.Builder
	_, reg := testEnv(t)
	for _, name := range reg.Names() {
		tool, _ := reg.Get(name)
		b.WriteString("- " + tool.Schema() + "\n")
	}
	if !strings.Contains(b.String(), "read(path, [offset], [limit])") {
		t.Fatal("catalog missing read schema")
	}
}
