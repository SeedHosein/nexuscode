package permission

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestAnalyzeShellHost(t *testing.T) {
	root := t.TempDir()
	for _, cmd := range []string{"pwd", "ls -la", `cat -n 'a b' "other"`, "ls -- -R"} {
		c := AnalyzeShell(root, cmd)
		if !c.Safe || !c.Stable || c.Kind != "host" || !strings.Contains(c.Detail, root) || len(c.Paths) == 0 {
			t.Errorf("%s: %+v", cmd, c)
		}
	}
	c := AnalyzeShell(root, `cat 'a b' ../other`)
	for _, p := range []string{filepath.Join(root, "a b"), filepath.Join(root, "../other")} {
		if !slices.Contains(c.Paths, p) || !strings.Contains(c.Detail, p) {
			t.Errorf("missing %s: %+v", p, c)
		}
	}
	c = AnalyzeShell(root, "touch output")
	if c.Safe || !c.Stable || !slices.Contains(c.Paths, filepath.Join(root, "output")) {
		t.Errorf("touch: %+v", c)
	}
	for _, cmd := range []string{"ls -laR", "ls --recursive", "ls . -R", "cat --help", "cat -", "pwd file", "grep -r a .", "find .", "sort -o out in", "./cat file", "sh -c 'pwd'", "env ls", "docker exec web sh -c 'pwd'"} {
		if c := AnalyzeShell(root, cmd); c.Safe || c.Stable {
			t.Errorf("%s: %+v", cmd, c)
		}
	}
}

func TestAnalyzeShellUncertain(t *testing.T) {
	root := t.TempDir()
	for _, cmd := range []string{"", "cat a;pwd", "ls && pwd", "ls | cat", "pwd > x", "cat <in", "pwd\nls", "cat $(pwd)", "cat `pwd`", `cat "$FILE"`, "cat *", "cat ?", "cat [ab]", "cat {a,b}", "cat ~/x", `cat a\ b`, "cat 'open", "cat x # y", "X=1 ls", "docker exec app pwd && ls"} {
		if c := AnalyzeShell(root, cmd); c.Safe || c.Stable || c.Kind != "unknown" || c.Detail == "" {
			t.Errorf("%q: %+v", cmd, c)
		}
	}
}

func TestAnalyzeShellLinks(t *testing.T) {
	root, out := t.TempDir(), t.TempDir()
	dir := filepath.Join(out, "dir")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(dir, filepath.Join(root, "link")); err != nil {
		t.Skip(err)
	}
	real, err := filepath.EvalSymlinks(out)
	if err != nil {
		t.Fatal(err)
	}
	for _, arg := range []string{"link/missing/file", "link/../file"} {
		c := AnalyzeShell(root, "cat "+arg)
		for _, p := range []string{filepath.Join(root, arg), filepath.Join(real, "dir", strings.TrimPrefix(arg, "link/"))} {
			if !slices.Contains(c.Paths, p) {
				t.Errorf("missing %s: %+v", p, c)
			}
		}
	}
	if err := os.Symlink("loop", filepath.Join(root, "loop")); err != nil {
		t.Fatal(err)
	}
	if c := AnalyzeShell(root, "cat loop"); c.Safe || c.Stable {
		t.Errorf("loop: %+v", c)
	}
}
func TestAnalyzeShellDocker(t *testing.T) {
	root := t.TempDir()
	for _, cmd := range []string{"docker exec -it -w /app web cat /etc/config", "docker exec --workdir=/app web pwd"} {
		c := AnalyzeShell(root, cmd)
		if c.Kind != "docker" || c.Safe || !c.Stable || len(c.Paths) != 0 || !strings.Contains(c.Detail, "web") || !strings.Contains(c.Detail, "/app") {
			t.Errorf("%s: %+v", cmd, c)
		}
	}
	for _, cmd := range []string{"docker run --rm -v ./data:/app:ro image ls", "docker run --mount=type=bind,source=./data,target=/app image"} {
		c := AnalyzeShell(root, cmd)
		if c.Kind != "docker" || c.Safe || c.Stable || !slices.Contains(c.Paths, filepath.Join(root, "data")) || !strings.Contains(c.Detail, "/app") || !strings.Contains(c.Detail, "image") {
			t.Errorf("%s: %+v", cmd, c)
		}
	}
	for _, cmd := range []string{"docker exec", "docker exec -w web pwd", "docker exec web bash", "docker exec --unknown web pwd", "docker ps"} {
		if c := AnalyzeShell(root, cmd); c.Kind != "docker" || c.Safe || c.Stable {
			t.Errorf("%s: %+v", cmd, c)
		}
	}
}
func TestAnalyzeShellPhysicalCwd(t *testing.T) {
	root, out := t.TempDir(), t.TempDir()
	dir := filepath.Join(out, "dir")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "link")
	if err := os.Symlink(dir, link); err != nil {
		t.Skip(err)
	}
	real, err := filepath.EvalSymlinks(out)
	if err != nil {
		t.Fatal(err)
	}
	c := AnalyzeShell(link+string(filepath.Separator)+"..", "cat file")
	if !slices.Contains(c.Paths, filepath.Join(real, "file")) {
		t.Errorf("wrong cwd: %+v", c)
	}
}
