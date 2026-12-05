package eval

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/SeedHosein/nexuscode/internal/app"
)

func evalApp(t *testing.T) *app.App {
	t.Helper()
	t.Setenv("NEXUSCODE_DATA_DIR", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	root := t.TempDir()
	a, err := app.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func TestGoldenFixturePassAndFail(t *testing.T) {
	a := evalApp(t)
	dir := t.TempDir()
	pass := `{
  "name": "write-then-final",
  "prompt": "create the file",
  "steps": [
    {"tool": "write", "args": {"path": "g.txt", "content": "hi"}},
    {"text": "created g.txt"}
  ],
  "expect_tools": ["write"],
  "expect_final_contains": "created g.txt",
  "expect_no_denials": true
}`
	fail := `{
  "name": "wrong-sequence",
  "prompt": "read stuff",
  "steps": [
    {"tool": "list", "args": {}},
    {"text": "listed"}
  ],
  "expect_tools": ["read", "list"]
}`
	os.WriteFile(filepath.Join(dir, "pass.json"), []byte(pass), 0o644)
	os.WriteFile(filepath.Join(dir, "fail.json"), []byte(fail), 0o644)
	reports, err := RunDir(a, dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(reports) != 2 {
		t.Fatalf("reports: %d", len(reports))
	}
	out := Render(reports)
	if !strings.Contains(out, "PASS  write-then-final") || !strings.Contains(out, "FAIL  wrong-sequence") || !strings.Contains(out, "1/2 fixture(s) passed") {
		t.Fatalf("render:\n%s", out)
	}
	// the deterministic mock provider was injected through the registry
	if a.Reg.Active != "mock" {
		t.Fatal("eval must pin the mock provider (FR-20.2)")
	}
}

func TestFixtureRejectionOnBadJSON(t *testing.T) {
	a := evalApp(t)
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "bad.json"), []byte("{oops"), 0o644)
	if _, err := RunDir(a, dir); err == nil {
		t.Fatal("malformed fixture must error")
	}
}
