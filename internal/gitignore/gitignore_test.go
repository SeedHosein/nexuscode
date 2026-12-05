package gitignore

import (
	"os"
	"path/filepath"
	"testing"
)

func setup(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, content := range files {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestGitignoreSemantics(t *testing.T) {
	root := setup(t, map[string]string{
		".gitignore":        "# comment\n*.log\n!keep.log\nbuild/\n/root-only.txt\ndocs/**/*.tmp\n",
		"keep.log":          "",
		"app.log":           "",
		"build/output.bin":  "",
		"root-only.txt":     "",
		"sub/root-only.txt": "",
		"docs/a/b.tmp":      "",
		"docs/a/keep.txt":   "",
		"main.go":           "",
	})
	ig := New(root)
	ig.AddDefault()
	cases := []struct {
		rel   string
		isDir bool
		want  bool
	}{
		{"app.log", false, true},
		{"keep.log", false, false}, // negation wins (last match)
		{"build/output.bin", false, true},
		{"build", true, true},
		{"root-only.txt", false, true},
		{"sub/root-only.txt", false, false}, // anchored to root
		{"docs/a/b.tmp", false, true},
		{"docs/a/keep.txt", false, false},
		{"main.go", false, false},
	}
	for _, tc := range cases {
		if got := ig.Match(tc.rel, tc.isDir); got != tc.want {
			t.Errorf("Match(%q, dir=%v) = %v, want %v", tc.rel, tc.isDir, got, tc.want)
		}
	}
}

func TestNestedGitignore(t *testing.T) {
	root := setup(t, map[string]string{
		".gitignore":     "*.log\n",
		"sub/.gitignore": "!debug.log\n",
		"sub/debug.log":  "",
		"sub/trace.log":  "",
	})
	ig := New(root)
	ig.AddDefault()
	_ = ig.AddFile("sub", ".gitignore")
	if !ig.Match("sub/trace.log", false) {
		t.Error("sub/trace.log should stay ignored")
	}
	if ig.Match("sub/debug.log", false) {
		t.Error("sub/debug.log re-included by nested gitignore")
	}
}

func TestMissingFileIsFine(t *testing.T) {
	root := t.TempDir()
	ig := New(root)
	if err := ig.AddFile(root, ".gitignore"); err != nil {
		t.Fatalf("missing ignore file must not error: %v", err)
	}
	if ig.Match("anything", false) {
		t.Error("no patterns → nothing ignored")
	}
}
