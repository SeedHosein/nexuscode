// Package gitignore parses .gitignore / .ignore files and answers whether a
// workspace-relative path should be hidden from glob/grep/list. It supports
// negation, comments, trailing-slash dir-only patterns, anchored patterns,
// '!' negation, per-directory files and '**'.
package gitignore

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"

	"github.com/SeedHosein/nexuscode/internal/pathmatch"
)

type pattern struct {
	raw      string // trimmed, comment-stripped pattern text
	negate   bool   // '!' prefix
	dirOnly  bool   // trailing '/'
	anchored bool   // leading '/'
	hasSlash bool   // '/' anywhere besides a trailing one
	base     string // directory of the defining file, relative to root ("" = root)
}

// Ignore is the compiled ignore rule set for a workspace root.
type Ignore struct {
	root string
	pats []pattern
}

// New creates an empty rule set for root (files are added incrementally).
func New(root string) *Ignore {
	return &Ignore{root: root}
}

// AddFile parses dir/.gitignore (or dir/.ignore). dir may be absolute or
// relative to root; missing files are silently skipped.
func (ig *Ignore) AddFile(dir, name string) error {
	path := dir
	if !filepath.IsAbs(path) {
		path = filepath.Join(ig.root, dir)
	}
	path = filepath.Join(path, name)
	f, err := os.Open(path)
	if err != nil {
		return nil //nolint:nilerr — ignore files are optional
	}
	defer f.Close()
	rel, err := filepath.Rel(ig.root, filepath.Dir(path))
	if err != nil || rel == "." {
		rel = ""
	}
	rel = filepath.ToSlash(rel)
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		p := pattern{raw: line, base: rel}
		if strings.HasPrefix(line, "!") {
			p.negate = true
			line = line[1:]
		}
		if strings.HasPrefix(line, `\!`) || strings.HasPrefix(line, `\#`) {
			line = line[1:]
		}
		if strings.HasSuffix(line, "/") {
			p.dirOnly = true
			line = strings.TrimSuffix(line, "/")
		}
		if strings.HasPrefix(line, "/") {
			p.anchored = true
			line = line[1:]
		}
		trimmed := strings.TrimSuffix(line, "/")
		p.hasSlash = strings.Contains(trimmed, "/")
		p.raw = line
		if line != "" {
			ig.pats = append(ig.pats, p)
		}
	}
	return sc.Err()
}

// AddDefault loads root/.gitignore and root/.ignore when present.
func (ig *Ignore) AddDefault() {
	_ = ig.AddFile("", ".gitignore")
	_ = ig.AddFile("", ".ignore")
}

// Match reports whether rel (slash-separated, relative to root) is ignored.
// A directory being ignored hides everything below it, mirroring git's
// no-descent behaviour; the path itself honours last-match-wins negation.
func (ig *Ignore) Match(rel string, isDir bool) bool {
	rel = strings.Trim(rel, "/")
	if rel == "" {
		return false
	}
	parts := strings.Split(rel, "/")
	for i := 1; i < len(parts); i++ { // outermost-first: an ignored dir hides children
		sub := strings.Join(parts[:i], "/")
		if ig.matchPath(sub, true, true) > 0 {
			return true
		}
	}
	return ig.matchPath(rel, isDir, false) > 0
}

// matchPath returns +1 ignored / -1 explicitly re-included / 0 no match.
func (ig *Ignore) matchPath(rel string, isDir, asDirPrefix bool) int {
	name := rel
	if i := strings.LastIndexByte(rel, '/'); i >= 0 {
		name = rel[i+1:]
	}
	res := 0
	for _, p := range ig.pats {
		if p.dirOnly && !isDir && !asDirPrefix {
			continue
		}
		relToBase := rel
		if p.base != "" {
			if rel == p.base || !strings.HasPrefix(rel, p.base+"/") {
				continue
			}
			relToBase = strings.TrimPrefix(rel, p.base+"/")
		}
		target := name
		if p.anchored || p.hasSlash {
			target = relToBase
		}
		if pathmatch.Match(p.raw, target) {
			if p.negate {
				res = -1
			} else {
				res = 1
			}
		}
	}
	return res
}
