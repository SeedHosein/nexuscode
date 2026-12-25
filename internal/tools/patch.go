package tools

// apply_patch (FR-3.6): one unified diff touching many files, pre-validated
// hunk-by-hunk (context match, target exists/absent as declared) and applied
// atomically with per-file results.

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
)

type patchTool struct{ env *Env }

func (t patchTool) Name() string { return "apply_patch" }
func (t patchTool) Op() string   { return "apply_patch" }
func (t patchTool) Schema() string {
	return `apply_patch(patch) — apply one unified diff (git format) touching many files atomically; per-file results`
}

type hunk struct {
	oldStart, oldCount, newStart, newCount int
	lines                                  []string // raw lines including ' ', '-', '+' prefixes
}

type filePatch struct {
	path  string
	isNew bool
	isDel bool
	hunks []hunk
}

// parsePatch parses a git-style unified diff into per-file patches.
func parsePatch(text string) ([]filePatch, error) {
	var files []filePatch
	var cur *filePatch
	var curHunk *hunk
	flushHunk := func() {
		if cur != nil && curHunk != nil {
			// drop trailing empty context lines (artifacts of trailing newlines)
			for len(curHunk.lines) > 0 && curHunk.lines[len(curHunk.lines)-1] == " " {
				curHunk.lines = curHunk.lines[:len(curHunk.lines)-1]
			}
			cur.hunks = append(cur.hunks, *curHunk)
			curHunk = nil
		}
	}
	flushFile := func() {
		flushHunk()
		if cur != nil && cur.path != "" {
			files = append(files, *cur)
		}
		cur = nil
	}
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	for _, ln := range lines {
		switch {
		case strings.HasPrefix(ln, "--- "):
			flushFile()
			cur = &filePatch{}
			if p := cleanPath(strings.TrimPrefix(ln, "--- ")); p == "/dev/null" {
				cur.isNew = true // created file: old side absent
			} else {
				cur.path = p
			}
		case strings.HasPrefix(ln, "+++ "):
			if cur == nil {
				return nil, fmt.Errorf("+++ header before --- header")
			}
			p := cleanPath(strings.TrimPrefix(ln, "+++ "))
			if p == "/dev/null" {
				cur.isDel = true // deleted file: new side absent
			} else if cur.path == "" {
				cur.path = p
			} else if cur.path != p {
				return nil, fmt.Errorf("patch renames are not supported: %q to %q", cur.path, p)
			}
		case strings.HasPrefix(ln, "@@"):
			if cur == nil {
				return nil, fmt.Errorf("hunk before file header")
			}
			h, err := parseHunkHeader(ln)
			if err != nil {
				return nil, err
			}
			flushHunk()
			curHunk = &h
		case strings.HasPrefix(ln, "\\ No newline"):
			// marker line: ignored, content already exact
		default:
			if curHunk != nil {
				if ln == "" {
					curHunk.lines = append(curHunk.lines, " ")
					continue
				}
				if ln[0] == ' ' || ln[0] == '-' || ln[0] == '+' {
					curHunk.lines = append(curHunk.lines, ln)
				}
			}
		}
	}
	flushFile()
	return files, nil
}

func cleanPath(p string) string {
	p = strings.TrimSpace(p)
	p = strings.TrimSuffix(p, "\t")
	if strings.HasPrefix(p, "a/") {
		return strings.TrimPrefix(p, "a/")
	}
	if strings.HasPrefix(p, "b/") {
		p = strings.TrimPrefix(p, "b/")
	}
	return p
}

func parseHunkHeader(ln string) (hunk, error) {
	var h hunk
	i := strings.Index(ln, "@@ -")
	if i < 0 {
		return h, fmt.Errorf("bad hunk header: %s", ln)
	}
	rest := ln[i+4:]
	j := strings.Index(rest, " @@")
	if j < 0 {
		return h, fmt.Errorf("bad hunk header: %s", ln)
	}
	parts := strings.SplitN(rest[:j], " ", 2)
	if len(parts) != 2 {
		return h, fmt.Errorf("bad hunk header: %s", ln)
	}
	parseRange := func(s string) (start, count int, err error) {
		if strings.HasPrefix(s, ",") || strings.HasSuffix(s, ",") {
			return 0, 0, fmt.Errorf("bad range %q", s)
		}
		k := strings.IndexByte(s, ',')
		if k < 0 {
			start, err = strconv.Atoi(s)
			count = 1
			return
		}
		start, err = strconv.Atoi(s[:k])
		if err != nil {
			return
		}
		count, err = strconv.Atoi(s[k+1:])
		return
	}
	var err1, err2 error
	h.oldStart, h.oldCount, err1 = parseRange(parts[0])
	h.newStart, h.newCount, err2 = parseRange(parts[1])
	if err1 != nil || err2 != nil {
		return h, fmt.Errorf("bad hunk ranges: %s", ln)
	}
	return h, nil
}

// applyToFile applies all hunks of one file; validates context strictly.
func applyToFile(r *os.Root, fp filePatch) (string, error) {
	path := fp.path
	info, err := checkTarget(r, path)
	if err != nil {
		return "", err
	}
	src := ""
	if fp.isNew {
		if info != nil {
			return "", fmt.Errorf("new-file patch targets existing file %s", path)
		}
	} else {
		data, err := r.ReadFile(path)
		if err != nil {
			return "", err
		}
		src = strings.TrimSuffix(string(data), "\n")
	}
	oldLines := splitKeepEmpty(src)
	out := make([]string, 0, len(oldLines)+64)
	pos := 0 // index into oldLines
	for _, h := range fp.hunks {
		// context before first change
		ctx := 0
		for _, ln := range h.lines {
			if strings.HasPrefix(ln, "-") || strings.HasPrefix(ln, "+") {
				break
			}
			ctx++
		}
		want := h.oldStart - 1 // 0-based
		if want < 0 {
			want = 0
		}
		matched := false
		for cand := want; cand <= want+10 && cand <= len(oldLines); cand++ {
			if matchPrefix(oldLines, cand, h.lines, ctx) {
				want = cand
				matched = true
				break
			}
		}
		if !matched {
			return "", fmt.Errorf("hunk context mismatch in %s near line %d", path, h.oldStart)
		}
		// copy unchanged lines up to hunk start
		for pos < want {
			out = append(out, oldLines[pos])
			pos++
		}
		for _, ln := range h.lines {
			switch ln[0] {
			case '-':
				if pos >= len(oldLines) || oldLines[pos] != ln[1:] {
					return "", fmt.Errorf("removed line mismatch in %s: %q", path, ln[1:])
				}
				pos++
			case '+':
				out = append(out, ln[1:])
			case ' ':
				if pos >= len(oldLines) || oldLines[pos] != ln[1:] {
					return "", fmt.Errorf("context mismatch in %s: %q", path, ln[1:])
				}
				out = append(out, oldLines[pos])
				pos++
			}
		}
	}
	for pos < len(oldLines) {
		out = append(out, oldLines[pos])
		pos++
	}
	if fp.isDel {
		if err := r.Remove(path); err != nil {
			return "", err
		}
		return fmt.Sprintf("deleted %s", path), nil
	}
	if err := replaceFile(r, path, []byte(strings.Join(out, "\n")+"\n")); err != nil {
		return "", err
	}
	plus, minus := 0, 0
	for _, h := range fp.hunks {
		for _, ln := range h.lines {
			switch ln[0] {
			case '+':
				plus++
			case '-':
				minus++
			}
		}
	}
	return fmt.Sprintf("patched %s (+%d -%d)", path, plus, minus), nil
}

func splitKeepEmpty(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

func matchPrefix(oldLines []string, at int, hunkLines []string, ctx int) bool {
	for i := 0; i < ctx; i++ {
		if at+i >= len(oldLines) || oldLines[at+i] != hunkLines[i][1:] {
			return false
		}
	}
	return true
}

func (t patchTool) Exec(_ context.Context, args map[string]any, _ func(string)) (string, error) {
	r, err := os.OpenRoot(t.env.Root)
	if err != nil {
		return "", err
	}
	defer r.Close()
	fps, paths, err := checkedPatch(r, ArgsString(args, "patch"))
	if err != nil {
		return "", err
	}
	fin, capErr := t.env.Snap.Capture(t.env.Root, paths...)
	var b strings.Builder
	ok := 0
	for _, fp := range fps {
		res, err := applyToFile(r, fp)
		if err != nil {
			fmt.Fprintf(&b, "FAIL %s: %v\n", fp.path, err)
		} else {
			ok++
			b.WriteString(res + "\n")
		}
	}
	if ok < len(fps) {
		return b.String(), fmt.Errorf("%d/%d files patched; see per-file results", ok, len(fps))
	}
	if capErr == nil && fin != nil {
		_, _ = fin("apply_patch")
	}
	if t.env.PostSnapshot != nil {
		t.env.PostSnapshot("apply_patch", paths...)
	}
	return b.String(), nil
}

func checkedPatch(r *os.Root, text string) ([]filePatch, []string, error) {
	fps, err := parsePatch(text)
	if err != nil {
		return nil, nil, err
	}
	if len(fps) == 0 {
		return nil, nil, fmt.Errorf("no file diffs found in patch")
	}
	paths := make([]string, len(fps))
	for i, fp := range fps {
		rel, err := mutationPath(r, fp.path)
		if err != nil {
			return nil, nil, err
		}
		if fp.isNew {
			if _, err := r.Lstat(rel); err == nil {
				return nil, nil, fmt.Errorf("new-file patch targets existing file %s", rel)
			} else if !os.IsNotExist(err) {
				return nil, nil, err
			}
		}
		fps[i].path = rel
		paths[i] = rel
	}
	return fps, paths, nil
}
