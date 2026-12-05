// Package gitsnap writes real git blob/tree/commit objects into .git/objects
// under refs/nexuscode/auto using only the standard library (zlib + sha1),
// enabling `git log refs/nexuscode/auto` over every automatic snapshot (FR-9.2).
package gitsnap

import (
	"bytes"
	"compress/zlib"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// RefName is the loose ref holding the latest auto-snapshot commit.
const RefName = "refs/nexuscode/auto"

func gitDir(root string) (string, error) {
	dot := filepath.Join(root, ".git")
	st, err := os.Stat(dot)
	if err != nil {
		return "", err
	}
	if st.IsDir() {
		return dot, nil
	}
	b, err := os.ReadFile(dot)
	if err != nil {
		return "", err
	}
	line := strings.TrimSpace(string(b))
	if !strings.HasPrefix(line, "gitdir:") {
		return "", errors.New("unsupported .git file")
	}
	gd := strings.TrimSpace(strings.TrimPrefix(line, "gitdir:"))
	if !filepath.IsAbs(gd) {
		gd = filepath.Join(root, gd)
	}
	return gd, nil
}

// Available reports whether root hosts a git repository.
func Available(root string) bool {
	_, err := gitDir(root)
	return err == nil
}

type object struct {
	kind string
	body []byte
}

func (o object) full() []byte {
	hdr := fmt.Sprintf("%s %d\x00", o.kind, len(o.body))
	return append([]byte(hdr), o.body...)
}

func (o object) sha() string {
	h := sha1.Sum(o.full())
	return hex.EncodeToString(h[:])
}

// store writes the object if missing; returns its hex sha1.
func store(gd string, o object) (string, error) {
	sha := o.sha()
	dir := filepath.Join(gd, "objects", sha[:2])
	path := filepath.Join(dir, sha[2:])
	if _, err := os.Stat(path); err == nil {
		return sha, nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	var buf bytes.Buffer
	zw := zlib.NewWriter(&buf)
	if _, err := zw.Write(o.full()); err != nil {
		return "", err
	}
	if err := zw.Close(); err != nil {
		return "", err
	}
	return sha, os.WriteFile(path, buf.Bytes(), 0o444)
}

type treeEnt struct {
	mode string
	name string
	sha  string
}

// buildTree creates nested tree objects bottom-up; paths are slash-relative.
func buildTree(gd string, paths map[string]string) (string, error) {
	type node struct {
		blobs   map[string]string // name → blob sha
		subdirs map[string]*node
	}
	newNode := func() *node { return &node{blobs: map[string]string{}, subdirs: map[string]*node{}} }
	root := newNode()
	for p, sha := range paths {
		parts := strings.Split(p, "/")
		cur := root
		for _, seg := range parts[:len(parts)-1] {
			nx, ok := cur.subdirs[seg]
			if !ok {
				nx = newNode()
				cur.subdirs[seg] = nx
			}
			cur = nx
		}
		cur.blobs[parts[len(parts)-1]] = sha
	}
	var mk func(n *node) (string, error)
	mk = func(n *node) (string, error) {
		ents := []treeEnt{}
		for name, sha := range n.blobs {
			ents = append(ents, treeEnt{mode: "100644", name: name, sha: sha})
		}
		for name, sub := range n.subdirs {
			sha, err := mk(sub)
			if err != nil {
				return "", err
			}
			ents = append(ents, treeEnt{mode: "40000", name: name, sha: sha})
		}
		// git sorts tree entries as if directories had a trailing '/'
		sort.Slice(ents, func(i, j int) bool {
			a, b := ents[i].name, ents[j].name
			if ents[i].mode == "40000" {
				a += "/"
			}
			if ents[j].mode == "40000" {
				b += "/"
			}
			return a < b
		})
		var body bytes.Buffer
		for _, e := range ents {
			body.WriteString(e.mode + " " + e.name + "\x00")
			raw, _ := hex.DecodeString(e.sha)
			body.Write(raw)
		}
		return store(gd, object{kind: "tree", body: body.Bytes()})
	}
	return mk(root)
}

// parentRef reads the current snapshot head (loose ref, then packed-refs).
func parentRef(gd string) string {
	if b, err := os.ReadFile(filepath.Join(gd, "refs", "nexuscode", "auto")); err == nil {
		return strings.TrimSpace(string(b))
	}
	if b, err := os.ReadFile(filepath.Join(gd, "packed-refs")); err == nil {
		for _, line := range strings.Split(string(b), "\n") {
			if fields := strings.Fields(line); len(fields) == 2 && fields[1] == RefName {
				return fields[0]
			}
		}
	}
	return ""
}

// Snapshot commits the given files (root-relative or absolute, must exist)
// as one commit under refs/nexuscode/auto; returns the commit sha.
func Snapshot(root string, tool string, files ...string) (string, error) {
	gd, err := gitDir(root)
	if err != nil {
		return "", fmt.Errorf("git snapshots unavailable: %w", err)
	}
	blobs := map[string]string{}
	var names []string
	for _, f := range files {
		rel := f
		if filepath.IsAbs(f) {
			if r, err := filepath.Rel(root, f); err == nil {
				rel = r
			}
		}
		rel = filepath.ToSlash(rel)
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			continue // deleted files are not snapshotted
		}
		sha, err := store(gd, object{kind: "blob", body: data})
		if err != nil {
			return "", err
		}
		blobs[rel] = sha
		names = append(names, rel)
	}
	if len(blobs) == 0 {
		return "", errors.New("nothing to snapshot")
	}
	tree, err := buildTree(gd, blobs)
	if err != nil {
		return "", err
	}
	var body bytes.Buffer
	body.WriteString("tree " + tree + "\n")
	if parent := parentRef(gd); parent != "" {
		body.WriteString("parent " + parent + "\n")
	}
	ts := time.Now()
	ident := fmt.Sprintf("nexuscode <nexuscode@local> %d %s", ts.Unix(), ts.Format("-0700"))
	body.WriteString("author " + ident + "\n")
	body.WriteString("committer " + ident + "\n\n")
	body.WriteString("nexuscode: " + tool + " " + strings.Join(names, ", ") + "\n")
	commit, err := store(gd, object{kind: "commit", body: body.Bytes()})
	if err != nil {
		return "", err
	}
	refPath := filepath.Join(gd, "refs", "nexuscode", "auto")
	if err := os.MkdirAll(filepath.Dir(refPath), 0o755); err != nil {
		return "", err
	}
	return commit, os.WriteFile(refPath, []byte(commit+"\n"), 0o644)
}

// CommitInfo is one entry of the snapshot timeline (FR-9.4).
type CommitInfo struct {
	SHA     string
	Parent  string
	Time    time.Time
	Message string
}

// Timeline walks refs/nexuscode/auto from head to root, newest first.
func Timeline(root string) ([]CommitInfo, error) {
	gd, err := gitDir(root)
	if err != nil {
		return nil, err
	}
	var out []CommitInfo
	sha := parentRef(gd)
	for sha != "" {
		raw, err := readObject(gd, sha)
		if err != nil {
			break
		}
		info, parent, ok := parseCommit(raw)
		if !ok {
			break
		}
		info.SHA = sha
		info.Parent = parent
		out = append(out, info)
		sha = parent
	}
	return out, nil
}

func readObject(gd, sha string) ([]byte, error) {
	p := filepath.Join(gd, "objects", sha[:2], sha[2:])
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	zr, err := zlib.NewReader(f)
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	var buf bytes.Buffer
	if _, err := buf.ReadFrom(zr); err != nil {
		return nil, err
	}
	i := bytes.IndexByte(buf.Bytes(), 0)
	if i < 0 {
		return nil, errors.New("corrupt object")
	}
	return buf.Bytes()[i+1:], nil
}

func parseCommit(body []byte) (CommitInfo, string, bool) {
	var info CommitInfo
	lines := strings.SplitN(string(body), "\n\n", 2)
	if len(lines) == 0 {
		return info, "", false
	}
	info.Message = strings.TrimSpace(lines[1])
	parent := ""
	for _, ln := range strings.Split(lines[0], "\n") {
		switch {
		case strings.HasPrefix(ln, "parent "):
			parent = strings.TrimSpace(strings.TrimPrefix(ln, "parent "))
		case strings.HasPrefix(ln, "committer "):
			fields := strings.Fields(strings.TrimPrefix(ln, "committer "))
			if len(fields) >= 3 {
				sec, err1 := strconv.ParseInt(fields[len(fields)-2], 10, 64)
				tz := fields[len(fields)-1]
				if err1 == nil {
					t := time.Unix(sec, 0).UTC()
					if off, err2 := parseTZ(tz); err2 == nil {
						t = t.In(time.FixedZone("snap", off))
					}
					info.Time = t
				}
			}
		}
	}
	return info, parent, true
}

func parseTZ(tz string) (int, error) {
	if len(tz) != 5 {
		return 0, errors.New("bad tz")
	}
	sign := 1
	if tz[0] == '-' {
		sign = -1
	}
	h, err1 := strconv.Atoi(tz[1:3])
	m, err2 := strconv.Atoi(tz[3:5])
	if err1 != nil || err2 != nil {
		return 0, errors.New("bad tz")
	}
	return sign * (h*3600 + m*60), nil
}
