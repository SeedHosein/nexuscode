package gitsnap

import (
	"bytes"
	"compress/zlib"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func gitRepo(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if err := exec.Command("git", "init", "-q", root).Run(); err != nil {
		t.Skipf("git unavailable: %v", err)
	}
	return root
}

func TestSnapshotWritesRealObjects(t *testing.T) {
	root := gitRepo(t)
	f := filepath.Join(root, "main.go")
	if err := os.WriteFile(f, []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	sha, err := Snapshot(root, "write", f)
	if err != nil {
		t.Fatal(err)
	}
	if len(sha) != 40 {
		t.Fatalf("commit sha: %q", sha)
	}
	// git itself must accept the objects (strict fsck)
	out, err := exec.Command("git", "-C", root, "fsck", "--strict").CombinedOutput()
	if err != nil && !strings.Contains(string(out), "dangling") {
		t.Fatalf("git fsck rejected our objects: %v\n%s", err, out)
	}
	// ref file holds the head
	ref, err := os.ReadFile(filepath.Join(root, ".git", "refs", "nexuscode", "auto"))
	if err != nil || strings.TrimSpace(string(ref)) != sha {
		t.Fatalf("ref file: %q vs %q", ref, sha)
	}
	// git log over the ref works
	out, _ = exec.Command("git", "-C", root, "log", RefName, "--oneline").CombinedOutput()
	if !strings.Contains(string(out), "nexuscode: write main.go") {
		t.Fatalf("git log refs/nexuscode/auto: %s", out)
	}
}

func TestSnapshotChainsParents(t *testing.T) {
	root := gitRepo(t)
	f1 := filepath.Join(root, "a.txt")
	f2 := filepath.Join(root, "b/c.txt")
	os.MkdirAll(filepath.Dir(f2), 0o755)
	os.WriteFile(f1, []byte("1"), 0o644)
	c1, err := Snapshot(root, "write", f1)
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(f2, []byte("2"), 0o644)
	c2, err := Snapshot(root, "write", f2)
	if err != nil {
		t.Fatal(err)
	}
	tl, err := Timeline(root)
	if err != nil || len(tl) != 2 {
		t.Fatalf("timeline: %d %v", len(tl), err)
	}
	if tl[0].SHA != c2 || tl[1].SHA != c1 || tl[0].Parent != c1 {
		t.Fatalf("parent chain broken: %+v", tl)
	}
	if !strings.Contains(tl[0].Message, "b/c.txt") {
		t.Fatalf("commit message should name the file: %s", tl[0].Message)
	}
}

func TestTreeEntriesSortLikeGit(t *testing.T) {
	// a directory named "a" must sort before a file "a.txt" (git's '/' rule)
	root := gitRepo(t)
	os.MkdirAll(filepath.Join(root, "a"), 0o755)
	os.WriteFile(filepath.Join(root, "a", "x"), []byte("x"), 0o644)
	os.WriteFile(filepath.Join(root, "a.txt"), []byte("y"), 0o644)
	if _, err := Snapshot(root, "write", filepath.Join(root, "a", "x"), filepath.Join(root, "a.txt")); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("git", "-C", root, "fsck", "--strict").CombinedOutput()
	if err != nil && !strings.Contains(string(out), "dangling") {
		t.Fatalf("tree ordering rejected: %s", out)
	}
}

func TestDeletedFileSkipped(t *testing.T) {
	root := gitRepo(t)
	if _, err := Snapshot(root, "write", filepath.Join(root, "missing.txt")); err == nil {
		t.Fatal("empty snapshot must error")
	}
}

func TestObjectRoundTrip(t *testing.T) {
	root := gitRepo(t)
	f := filepath.Join(root, "f.txt")
	os.WriteFile(f, []byte("content"), 0o644)
	sha, err := Snapshot(root, "write", f)
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(root, ".git", "objects", sha[:2], sha[2:])
	fp, _ := os.Open(p)
	defer fp.Close()
	zr, err := zlib.NewReader(fp)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(zr)
	if !bytes.HasPrefix(raw, []byte("commit ")) || !bytes.Contains(raw, []byte("\x00tree ")) {
		t.Fatalf("object header malformed: %q", raw[:40])
	}
}
