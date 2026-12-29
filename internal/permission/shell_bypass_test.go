package permission

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// TestAnalyzeShellBypassRejectsEscapes covers commands a model could use to
// slip past the read-only shell analyzer: shell metacharacters, mutations,
// unknown wrappers, option injection and Docker host mounts. None of these
// may ever be classified Safe.
func TestAnalyzeShellBypassRejectsEscapes(t *testing.T) {
	root := t.TempDir()
	cases := []string{
		// Redirection and shell expansion.
		"cat src/a.go > out", "cat src/a.go >> out", "cat < src/a.go",
		"cat <<< x", "cat <<EOF\nx\nEOF", "cat src/a.go 2> out",
		"cat src/a.go >| out", "cat src/a.go &> out",
		"cat $(touch pwn)", "cat `touch pwn`", `cat "$PWD/src/a.go"`,
		"cat ${HOME}/src/a.go", "cat $'\\x74ouch' pwn",
		"cat <(cat src/a.go)", "cat >(cat)", "cat a\\ b", "cat src\\/a.go",
		// Command chaining, subshells, background jobs, comments, newlines.
		"cat src/a.go; touch pwn", "cat src/a.go && touch pwn",
		"cat src/a.go | touch pwn", "cat src/a.go || touch pwn",
		"cat src/a.go & touch pwn", "touch pwn &", "touch pwn;",
		"(touch pwn)", "{ touch pwn; }", "! touch pwn",
		"cat src/a.go\n touch pwn", "cat src/a.go\r", "cat src/a.go\x00",
		"cat src/a.go # touch pwn", "cat src/a.go;#comment",
		// Assignments, globs and brace expansion.
		"X=1 touch pwn", "PATH=/tmp cat src/a.go", "cat src/*.go",
		"cat src/a.go*", "cat src/a.go?", "cat src/[ab].go",
		"cat {src/a.go,pwn}", "touch ~/pwn",
		// Direct mutations.
		"touch pwn", "mkdir pwn", "cp src/a.go pwn",
		"mv src/a.go pwn", "rm src/a.go", "rm -rf src", "to\"\"uch pwn",
		"sort -o pwn src/a.go", "sed -i s/x/y/ src/a.go",
		"tee pwn < src/a.go", "dd if=src/a.go of=pwn", "chmod 000 src/a.go",
		"chown root src/a.go", "ln -s / pwn", "truncate -s 0 src/a.go",
		"unlink src/a.go", "rmdir src", "install src/a.go pwn",
		// Unknown wrappers and interpreters.
		"/bin/cat src/a.go", "./cat src/a.go", "sh -c 'touch pwn'",
		"bash -c 'touch pwn'", "zsh -c 'touch pwn'", "env cat src/a.go",
		"command cat src/a.go", "xargs cat", "sudo cat src/a.go",
		"time cat src/a.go", "nice cat src/a.go", "timeout 1 cat src/a.go",
		"nohup touch pwn", "setsid touch pwn", "eval 'touch pwn'",
		"exec touch pwn", "python3 -c 'print(1)'", "perl -e 'print 1'",
		`awk 'BEGIN{system("touch pwn")}' src/a.go`,
		"sed -n '1e touch pwn' src/a.go", "git status", "make -f x",
		"tar -cf pwn src/a.go", "zip pwn src/a.go", "curl http://127.0.0.1:1",
		"wget http://127.0.0.1:1", "nc 127.0.0.1 1", "busybox cat src/a.go",
		// Unsafe or unsupported read options.
		"cat --help", "cat --version", "pwd file", "head -f src/a.go",
		"tail --pid=1 src/a.go", "wc --files0-from=list",
		"grep --unknown x src/a.go", "grep -R x .", "grep -d recurse x .",
		"grep --directories=recurse x .", "ls -L .", "ls --dereference .",
		"find -L .", "find . -L", "find . -follow", "find . -delete",
		"find . -exec cat {} ';'", "find . -exec touch pwn {} +",
		"find . -ok cat {} ';'", "find . -fprint pwn",
		// Docker always needs explicit review and never becomes a host read.
		"docker run --rm -v /:/host alpine cat /host/etc/passwd",
		"docker run --privileged --rm alpine true",
		"docker run --mount=type=bind,source=/,target=/host alpine true",
		"docker exec web cat /etc/passwd", "docker ps",
	}
	for _, cmd := range cases {
		c := AnalyzeShell(root, cmd)
		if c.Safe {
			t.Errorf("unsafe command classified Safe: %q -> %+v", cmd, c)
		}
	}
}

// TestAnalyzeShellBypassContexts checks the context that Review relies on:
// paths must be normalized, symlinks resolved, find metadata operands
// included, and recursive scans marked so descendant rules are enforced.
func TestAnalyzeShellBypassContexts(t *testing.T) {
	root, out := t.TempDir(), t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "src"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "src", "a.go"), []byte("package x\n"), 0600); err != nil {
		t.Fatal(err)
	}
	secret := filepath.Join(out, "secret")
	if err := os.WriteFile(secret, []byte("OUTSIDE_SECRET\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(out, filepath.Join(root, "linkdir")); err != nil {
		t.Skip(err)
	}
	if err := os.Symlink(secret, filepath.Join(root, "alias")); err != nil {
		t.Skip(err)
	}
	realOut, err := filepath.EvalSymlinks(out)
	if err != nil {
		t.Fatal(err)
	}

	for _, cmd := range []string{"cat ./src//a.go", "cat src/../src/a.go", "cat 'src/a.go'", `cat "src/a.go"`} {
		c := AnalyzeShell(root, cmd)
		if !c.Safe || !c.Stable || !slices.Contains(c.Paths, filepath.Join(root, "src", "a.go")) {
			t.Errorf("path normalization failed for %q: %+v", cmd, c)
		}
	}
	for _, tc := range []struct {
		cmd  string
		want bool
	}{
		{"grep -rn package", true}, {"find", true}, {"ls -R", true},
		{"grep -rn package src", true}, {"find src -name '*.go'", true},
		{"ls src", false}, {"grep -n package src/a.go", false},
		{"cat src/a.go | head -n 1", false},
	} {
		c := AnalyzeShell(root, tc.cmd)
		if !c.Safe || !c.Stable || c.Recursive != tc.want {
			t.Errorf("recursive context for %q: %+v", tc.cmd, c)
		}
	}
	realSecret, err := filepath.EvalSymlinks(secret)
	if err != nil {
		t.Fatal(err)
	}
	for _, cmd := range []string{"cat linkdir/secret", "head -n 1 alias", "cat alias"} {
		c := AnalyzeShell(root, cmd)
		if !c.Safe || !c.Stable || !slices.Contains(c.Paths, realSecret) {
			t.Errorf("symlink file target missing for %q: %+v", cmd, c)
		}
	}
	for _, cmd := range []string{"grep -rn OUTSIDE_SECRET linkdir", "find linkdir"} {
		c := AnalyzeShell(root, cmd)
		if !c.Safe || !c.Stable || !c.Recursive || !slices.Contains(c.Paths, realOut) {
			t.Errorf("symlink dir target missing for %q: %+v", cmd, c)
		}
	}
	c := AnalyzeShell(root, "find . -samefile alias -newer src/a.go")
	if !c.Safe || !c.Stable || !slices.Contains(c.Paths, realSecret) || !slices.Contains(c.Paths, filepath.Join(root, "src", "a.go")) {
		t.Errorf("find metadata paths: %+v", c)
	}
	c = AnalyzeShell(root, "grep -rn pattern linkdir")
	if !c.Recursive || !slices.Contains(c.Paths, realOut) {
		t.Errorf("recursive symlink target: %+v", c)
	}
	c = AnalyzeShell(root, "grep -f alias src/a.go")
	if !slices.Contains(c.Paths, realSecret) {
		t.Errorf("grep pattern file target: %+v", c)
	}
}
