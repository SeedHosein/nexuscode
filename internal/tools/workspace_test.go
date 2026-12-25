package tools

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWorkspaceReplacement(t *testing.T) {
	for name, args := range map[string]map[string]any{
		"write":       {"path": "file", "content": "after\n"},
		"edit":        {"path": "file", "old_text": "before", "new_text": "after"},
		"apply_patch": {"patch": "--- a/file\n+++ b/file\n@@ -1 +1 @@\n-before\n+after\n"},
	} {
		t.Run(name, func(t *testing.T) {
			env, reg := testEnv(t)
			file := filepath.Join(env.Root, "file")
			alias := filepath.Join(env.Root, "alias")
			if err := os.WriteFile(file, []byte("before\n"), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.Link(file, alias); err != nil {
				t.Skip(err)
			}
			runTool(t, reg, name, args)
			for path, want := range map[string]string{file: "after\n", alias: "before\n"} {
				if got, err := os.ReadFile(path); err != nil || string(got) != want {
					t.Errorf("%s: got %q, %v", path, got, err)
				}
			}
		})
	}
}

func TestWorkspacePaths(t *testing.T) {
	env, reg := testEnv(t)
	args := map[string]any{"patch": "--- /dev/null\n+++ b/sub/./one\n@@ -0,0 +1 @@\n+alpha\n--- /dev/null\n+++ b/sub/two\n@@ -0,0 +1 @@\n+beta\n"}
	paths, err := MutationPaths(env.Root, "apply_patch", args)
	if err != nil || len(paths) != 2 || paths[0] != "sub/one" || paths[1] != "sub/two" {
		t.Fatalf("%v: %v", paths, err)
	}
	if _, err := os.Stat(filepath.Join(env.Root, "sub")); !os.IsNotExist(err) {
		t.Fatal("preflight created directory")
	}
	runTool(t, reg, "apply_patch", args)
	for _, name := range []string{"write", "edit"} {
		paths, err := MutationPaths(env.Root, name, map[string]any{"path": filepath.Join(env.Root, "sub", "one")})
		if err != nil || len(paths) != 1 || paths[0] != "sub/one" {
			t.Fatalf("%s: %v: %v", name, paths, err)
		}
	}
	runTool(t, reg, "apply_patch", map[string]any{"patch": "--- a/sub/one\n+++ /dev/null\n@@ -1 +0,0 @@\n-alpha\n"})
	if _, err := os.Stat(filepath.Join(env.Root, "sub", "one")); !os.IsNotExist(err) {
		t.Fatal("expected deletion")
	}
}

func TestWorkspaceDeniedPaths(t *testing.T) {
	env, reg := testEnv(t)
	if err := os.Mkdir(filepath.Join(env.Root, "dir"), 0755); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"", ".", "dir", "../file", t.TempDir(), "sub/.Git/config", "sub/.NexusCode/settings", "sub/.NexusCode.HIDEN/file", "sub/aGenTs.Md", "sub/.ENV", "sub/.env.DEV/file", "sub/a.PEM", "sub/ID_RSA.pub", "sub/a.KEYSTORE", "sub/Credentials.json"} {
		if _, err := MutationPaths(env.Root, "write", map[string]any{"path": p}); err == nil {
			t.Errorf("accepted %q", p)
		}
	}
	tool, _ := reg.Get("apply_patch")
	for _, diff := range []string{"--- /dev/null\n+++ b/sub/AGENTS.md\n", "--- a/file\n+++ b/sub/AGENTS.md\n"} {
		args := map[string]any{"patch": "--- /dev/null\n+++ b/first\n@@ -0,0 +1 @@\n+line\n" + diff}
		if _, err := MutationPaths(env.Root, "apply_patch", args); err == nil {
			t.Error("accepted invalid patch")
		}
		if _, err := tool.Exec(t.Context(), args, nil); err == nil {
			t.Error("expected rejection")
		}
		if _, err := os.Stat(filepath.Join(env.Root, "first")); !os.IsNotExist(err) {
			t.Fatal("modified first file")
		}
	}
}

func TestWorkspaceSymlinks(t *testing.T) {
	env, reg := testEnv(t)
	runTool(t, reg, "write", map[string]any{"path": "dir/file", "content": "before"})
	for link, target := range map[string]string{"leaf": "dir/file", "parent": "dir"} {
		if err := os.Symlink(filepath.Join(env.Root, target), filepath.Join(env.Root, link)); err != nil {
			t.Skip(err)
		}
	}
	for _, p := range []string{"leaf", "parent/file"} {
		for _, name := range []string{"write", "edit", "apply_patch"} {
			args := map[string]any{"path": p, "old_text": "before", "content": "after", "patch": "--- a/" + p + "\n+++ /dev/null\n"}
			if _, err := MutationPaths(env.Root, name, args); err == nil {
				t.Errorf("accepted %s %s", name, p)
			}
			tool, _ := reg.Get(name)
			if _, err := tool.Exec(t.Context(), args, nil); err == nil {
				t.Errorf("executed %s %s", name, p)
			}
		}
	}
}
