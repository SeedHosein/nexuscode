package tools

// Filesystem tools (FR-3.1): read, write, edit, glob, grep, list and the
// v1.6 apply_patch multi-file unified-diff tool (FR-3.6). glob/grep/list
// honor .gitignore/.ignore with negation, anchoring and '**' (FR-3.3).

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/SeedHosein/nexuscode/internal/gitignore"
	"github.com/SeedHosein/nexuscode/internal/pathmatch"
)

// builtinProtected hard-deny writes even without user configuration (NFR-5).
var metadataNames = []string{".nexuscode", ".nexuscode.hiden", ".git", "agents.md"}
var credentialNames = []string{".env", ".env.*", "*.pem", "id_rsa*", "*.keystore", "credentials*"}

func (e *Env) resolve(p string) (string, error) {
	if p == "" {
		return "", errors.New("path is required")
	}
	clean := filepath.Clean(p)
	if filepath.IsAbs(clean) {
		return clean, nil
	}
	return filepath.Join(e.Root, clean), nil
}

func (e *Env) rel(p string) string {
	if r, err := filepath.Rel(e.Root, p); err == nil && !strings.HasPrefix(r, "..") {
		return filepath.ToSlash(r)
	}
	return filepath.ToSlash(p)
}

// guardWrite refuses sensitive paths regardless of permission mode.
func guardWrite(rel string) error { return guardNames(rel, append(metadataNames, credentialNames...)) }
func guardNames(rel string, builtinProtected []string) error {
	for _, part := range strings.Split(rel, "/") {
		if pathmatch.MatchAny(builtinProtected, strings.ToLower(strings.TrimRight(part, " ."))) {
			return fmt.Errorf("refusing to modify protected path %q", rel)
		}
	}
	return nil
}

// --- read ---------------------------------------------------------------

type readTool struct{ env *Env }

func (t readTool) Name() string { return "read" }
func (t readTool) Op() string   { return "read" }
func (t readTool) Schema() string {
	return `read(path, [offset], [limit]) — read a text file with optional line offset/limit; returns numbered lines`
}
func (t readTool) Exec(_ context.Context, args map[string]any, _ func(string)) (string, error) {
	abs, err := t.env.resolve(ArgsString(args, "path"))
	if err != nil {
		return "", err
	}
	data, err := os.ReadFile(abs)
	if err != nil {
		return "", err
	}
	if len(data) > 4<<20 {
		data = data[:4<<20]
	}
	lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	start := 0
	if n, ok := ArgsInt(args, "offset"); ok && n > 1 {
		start = n - 1
	}
	if start > len(lines) {
		start = len(lines)
	}
	end := len(lines)
	if n, ok := ArgsInt(args, "limit"); ok && n > 0 {
		if start+n < end {
			end = start + n
		}
	}
	if end-start > 2000 {
		end = start + 2000
	}
	var b strings.Builder
	for i := start; i < end; i++ {
		fmt.Fprintf(&b, "%6d\t%s\n", i+1, lines[i])
	}
	out := b.String()
	if len(out) > OutCap {
		out = out[:OutCap] + "\n… (truncated at 24,000 chars)"
	}
	return out, nil
}

// --- write ---------------------------------------------------------------

type writeTool struct{ env *Env }

func (t writeTool) Name() string { return "write" }
func (t writeTool) Op() string   { return "write" }
func (t writeTool) Schema() string {
	return `write(path, content) — create or overwrite a file (parent dirs auto-created); triggers a snapshot`
}
func (t writeTool) Exec(_ context.Context, args map[string]any, _ func(string)) (string, error) {
	r, err := os.OpenRoot(t.env.Root)
	if err != nil {
		return "", err
	}
	defer r.Close()
	rel, err := mutationPath(r, ArgsString(args, "path"))
	if err != nil {
		return "", err
	}
	abs := filepath.Join(t.env.Root, filepath.FromSlash(rel))
	content := ArgsString(args, "content")
	fin, capErr := t.env.Snap.Capture(t.env.Root, abs)
	if err := replaceFile(r, rel, []byte(content)); err != nil {
		return "", err
	}
	if capErr == nil && fin != nil {
		_, _ = fin("write")
	}
	if t.env.PostSnapshot != nil {
		t.env.PostSnapshot("write", abs)
	}
	return fmt.Sprintf("wrote %s (%d bytes)", rel, len(content)), nil
}

// --- edit ----------------------------------------------------------------

type editTool struct{ env *Env }

func (t editTool) Name() string { return "edit" }
func (t editTool) Op() string   { return "edit" }
func (t editTool) Schema() string {
	return `edit(path, old_text, new_text, [replace_all]) — exact-match replace inside one file; fails when the text occurs 0 or >1 times unless replace_all`
}
func (t editTool) Exec(_ context.Context, args map[string]any, _ func(string)) (string, error) {
	r, err := os.OpenRoot(t.env.Root)
	if err != nil {
		return "", err
	}
	defer r.Close()
	rel, err := mutationPath(r, ArgsString(args, "path"))
	if err != nil {
		return "", err
	}
	abs := filepath.Join(t.env.Root, filepath.FromSlash(rel))
	fin, capErr := t.env.Snap.Capture(t.env.Root, abs)
	replaced, err := editFile(r, rel, args)
	if err != nil {
		return "", err
	}
	if capErr == nil && fin != nil {
		_, _ = fin("edit")
	}
	if t.env.PostSnapshot != nil {
		t.env.PostSnapshot("edit", abs)
	}
	return fmt.Sprintf("edited %s (%d replacement(s))", rel, replaced), nil
}

// --- glob ----------------------------------------------------------------

type globTool struct{ env *Env }

func (t globTool) Name() string { return "glob" }
func (t globTool) Op() string   { return "read" }
func (t globTool) Schema() string {
	return `glob(pattern, [path]) — gitignore-aware file search: '**' spans dirs, e.g. src/**/*.go`
}
func (t globTool) Exec(_ context.Context, args map[string]any, _ func(string)) (string, error) {
	pattern := ArgsString(args, "pattern")
	if pattern == "" {
		return "", errors.New("pattern is required")
	}
	base := t.env.Root
	if p := ArgsString(args, "path"); p != "" {
		abs, err := t.env.resolve(p)
		if err != nil {
			return "", err
		}
		base = abs
	}
	walkIg := gitignore.New(base)
	walkIg.AddDefault()
	anchored := strings.Contains(pattern, "/")
	var hits []string
	max := 200
	_ = filepath.WalkDir(base, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		relToRoot, _ := filepath.Rel(t.env.Root, path)
		relToRoot = filepath.ToSlash(relToRoot)
		if relToRoot == "." {
			return nil
		}
		isDir := d.IsDir()
		if walkIg.Match(relToRoot, isDir) || strings.HasPrefix(relToRoot, ".git/") || relToRoot == ".git" {
			if isDir && relToRoot != "." {
				return filepath.SkipDir
			}
			return nil
		}
		relToBase, _ := filepath.Rel(base, path)
		relToBase = filepath.ToSlash(relToBase)
		target := relToBase
		if !anchored {
			target = filepath.Base(relToBase)
		}
		if !isDir && pathmatch.Match(pattern, target) {
			hits = append(hits, relToRoot)
			if len(hits) >= max {
				return filepath.SkipAll
			}
		}
		return nil
	})
	sort.Strings(hits)
	if len(hits) == 0 {
		return "no files match " + pattern, nil
	}
	out := strings.Join(hits, "\n")
	if len(out) > OutCap {
		out = out[:OutCap]
	}
	return fmt.Sprintf("%d match(es):\n%s", len(hits), out), nil
}

// --- grep ----------------------------------------------------------------

type grepTool struct{ env *Env }

func (t grepTool) Name() string { return "grep" }
func (t grepTool) Op() string   { return "read" }
func (t grepTool) Schema() string {
	return `grep(pattern, [glob], [path], [max], [ignore_case], [fixed]) — pure-Go ripgrep-style content search over the workspace`
}
func (t grepTool) Exec(_ context.Context, args map[string]any, _ func(string)) (string, error) {
	pat := ArgsString(args, "pattern")
	if pat == "" {
		return "", errors.New("pattern is required")
	}
	if ArgsBool(args, "ignore_case") {
		pat = "(?i)" + pat
	}
	var re *regexp.Regexp
	var err error
	if ArgsBool(args, "fixed") {
		re = regexp.MustCompile(regexp.QuoteMeta(pat))
	} else {
		re, err = regexp.Compile(pat)
	}
	if err != nil {
		return "", fmt.Errorf("invalid regex: %v", err)
	}
	globPat := ArgsString(args, "glob")
	base := t.env.Root
	if p := ArgsString(args, "path"); p != "" {
		abs, err2 := t.env.resolve(p)
		if err2 != nil {
			return "", err2
		}
		base = abs
	}
	max := 50
	if n, ok := ArgsInt(args, "max"); ok && n > 0 {
		max = n
	}
	ig := gitignore.New(t.env.Root)
	ig.AddDefault()
	var b strings.Builder
	total := 0
	_ = filepath.WalkDir(base, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		rel, _ := filepath.Rel(t.env.Root, path)
		rel = filepath.ToSlash(rel)
		if ig.Match(rel, false) || strings.HasPrefix(rel, ".git/") {
			return nil
		}
		if globPat != "" && !pathmatch.Match(globPat, filepath.Base(rel)) && !pathmatch.Match(globPat, rel) {
			return nil
		}
		if t.env.HiddenDir != "" && strings.HasPrefix(rel, filepath.ToSlash(t.env.HiddenDir)+"/") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil || len(data) > 8<<20 {
			return nil
		}
		for i, line := range strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n") {
			if re.MatchString(line) {
				total++
				if total <= max {
					fmt.Fprintf(&b, "%s:%d:%s\n", rel, i+1, truncateLine(line))
				}
			}
		}
		return nil
	})
	out := b.String()
	if total > max {
		out += fmt.Sprintf("\n… %d more matches beyond max=%d", total-max, max)
	}
	if total == 0 {
		return "no matches", nil
	}
	if len(out) > OutCap {
		out = out[:OutCap] + "\n… (truncated)"
	}
	return fmt.Sprintf("%d match(es):\n%s", total, out), nil
}

func truncateLine(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 240 {
		return s[:240] + "…"
	}
	return s
}

// --- list ----------------------------------------------------------------

type listTool struct{ env *Env }

func (t listTool) Name() string { return "list" }
func (t listTool) Op() string   { return "read" }
func (t listTool) Schema() string {
	return `list([path]) — list directory entries (name, kind, size) or a shallow tree of the workspace`
}
func (t listTool) Exec(_ context.Context, args map[string]any, _ func(string)) (string, error) {
	ig := gitignore.New(t.env.Root)
	ig.AddDefault()
	if p := ArgsString(args, "path"); p != "" {
		abs, err := t.env.resolve(p)
		if err != nil {
			return "", err
		}
		entries, err := os.ReadDir(abs)
		if err != nil {
			return "", err
		}
		var b strings.Builder
		for _, en := range entries {
			rel := filepath.Join(t.env.rel(abs), en.Name())
			if ig.Match(filepath.ToSlash(rel), en.IsDir()) {
				continue
			}
			size := int64(0)
			if info, err := en.Info(); err == nil {
				size = info.Size()
			}
			kind := "file"
			if en.IsDir() {
				kind = "dir"
			}
			fmt.Fprintf(&b, "%s\t%s\t%d\n", en.Name(), kind, size)
		}
		return b.String(), nil
	}
	// shallow tree: depth 2 / 120 entries (FR-1.4)
	var b strings.Builder
	count := 0
	_ = filepath.WalkDir(t.env.Root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(t.env.Root, path)
		rel = filepath.ToSlash(rel)
		if rel == "." {
			return nil
		}
		depth := strings.Count(rel, "/")
		if ig.Match(rel, d.IsDir()) || rel == ".git" || strings.HasPrefix(rel, ".git/") ||
			(t.env.HiddenDir != "" && (rel == filepath.ToSlash(t.env.HiddenDir) || strings.HasPrefix(rel, filepath.ToSlash(t.env.HiddenDir)+"/"))) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if depth > 2 {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if count >= 120 {
			return filepath.SkipAll
		}
		fmt.Fprintf(&b, "%s%s%s\n", strings.Repeat("  ", depth), d.Name(), map[bool]string{true: "/", false: ""}[d.IsDir()])
		count++
		return nil
	})
	return b.String(), nil
}
func editFile(r *os.Root, rel string, args map[string]any) (int, error) {
	oldText := ArgsString(args, "old_text")
	newText := ArgsString(args, "new_text")
	if oldText == "" {
		return 0, errors.New("old_text is required (read the file first)")
	}
	data, err := r.ReadFile(rel)
	if err != nil {
		return 0, err
	}
	src := string(data)
	count := strings.Count(src, oldText)
	if count == 0 {
		return 0, errors.New("old_text not found in " + rel + "; read the file and copy the exact text")
	}
	if count > 1 && !ArgsBool(args, "replace_all") {
		return 0, fmt.Errorf("old_text occurs %d times in %s; pass replace_all=true or provide more context", count, rel)
	}

	var out string
	if ArgsBool(args, "replace_all") {
		out = strings.ReplaceAll(src, oldText, newText)
	} else {
		out = strings.Replace(src, oldText, newText, 1)
	}
	if err := replaceFile(r, rel, []byte(out)); err != nil {
		return 0, err
	}
	if !ArgsBool(args, "replace_all") {
		count = 1
	}
	return count, nil
}
