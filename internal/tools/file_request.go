package tools

import (
	"context"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// FileRequest binds an exceptional grant to the exact resolved targets.
type FileRequest struct {
	Paths      []string
	Prompt     string
	files      []destination
	patches    []filePatch
	root, name string
	args       map[string]any
}
type destination struct{ requested, real, anchor, rel string }

// Resolve existing ancestors, allowing creation below a missing directory.
func resolveTarget(abs string) (string, string, error) {
	base := abs
	for {
		_, err := os.Lstat(base)
		if err == nil {
			break
		}
		if !os.IsNotExist(err) || filepath.Dir(base) == base {
			return "", "", err
		}
		base = filepath.Dir(base)
	}
	real, err := filepath.EvalSymlinks(base)
	if err != nil {
		return "", "", err
	}
	suffix, err := filepath.Rel(base, abs)
	if err != nil {
		return "", "", err
	}
	if suffix == "." {
		return real, filepath.Dir(real), nil
	}
	return filepath.Join(real, suffix), real, nil
}
func PrepareFiles(root, name string, args map[string]any) (*FileRequest, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return nil, err
	}
	q := &FileRequest{root: root, name: name, args: maps.Clone(args)}
	paths := []string{ArgsString(args, "path")}
	write := name == "write" || name == "edit" || name == "apply_patch"
	if name == "apply_patch" {
		q.patches, err = parsePatch(ArgsString(args, "patch"))
		if err != nil || len(q.patches) == 0 {
			return nil, fmt.Errorf("invalid patch")
		}
		paths = nil
		for _, f := range q.patches {
			paths = append(paths, f.path)
		}
	}
	var prompts []string
	special := false
	for i, p := range paths {
		if p == "" && (write || name == "read") {
			return nil, fmt.Errorf("empty target")
		}
		abs := p
		if !filepath.IsAbs(p) {
			abs = filepath.Join(root, p)
		}
		abs = filepath.Clean(abs)
		real, anchor, err := resolveTarget(abs)
		if err != nil {
			return nil, err
		}
		rel, err := filepath.Rel(anchor, real)
		if err != nil {
			return nil, err
		}
		exceptional := abs != real
		for _, v := range []string{abs, real} {
			local, err := filepath.Rel(root, v)
			if err != nil || !filepath.IsLocal(local) {
				exceptional = true
				local = v
			}
			key := filepath.ToSlash(local)
			if write {
				if err := guardNames(key, credentialNames); err != nil {
					return nil, err
				}
				if guardWrite(key) != nil {
					exceptional = true
				}
			}
			if !slices.Contains(q.Paths, key) {
				q.Paths = append(q.Paths, key)
			}
		}
		if write {
			if !filepath.IsLocal(rel) || rel == "." || strings.ContainsAny(filepath.ToSlash(rel), "\\:") {
				return nil, fmt.Errorf("invalid file")
			}
			info, err := os.Stat(real)
			if err == nil && (!info.Mode().IsRegular() || name == "apply_patch" && q.patches[i].isNew) {
				return nil, fmt.Errorf("invalid target")
			}
			if err != nil && !os.IsNotExist(err) {
				return nil, err
			}
		}
		special = special || exceptional
		label := fmt.Sprintf("%q", abs)
		if abs != real {
			label += fmt.Sprintf(" -> %q", real)
		}
		if name == "apply_patch" && q.patches[i].isDel {
			label = "DELETE " + label
		}
		prompts = append(prompts, label)
		q.files = append(q.files, destination{abs, real, anchor, filepath.ToSlash(rel)})
	}
	if special {
		warning := "sensitive file access"
		if write {
			warning += "; no undo snapshot"
		}
		q.Prompt = name + " (" + warning + "): " + strings.Join(prompts, ", ")
	}
	return q, nil
}

// ExecApproved runs only the reviewed request, without adding sensitive data to undo storage.
func (q *FileRequest) ExecApproved(ctx context.Context, t Tool) (string, error) {
	again, err := PrepareFiles(q.root, q.name, q.args)
	if err != nil || !slices.Equal(q.files, again.files) || q.Prompt == "" || t.Name() != q.name {
		return "", fmt.Errorf("file request changed; request approval again")
	}
	if t.Op() == "read" {
		a := maps.Clone(q.args)
		a["path"] = q.files[0].real
		return t.Exec(ctx, a, nil)
	}
	var results []string
	for i, f := range q.files {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		r, err := os.OpenRoot(f.anchor)
		if err != nil {
			return "", err
		}
		defer r.Close()
		if _, err = checkTarget(r, f.rel); err != nil {
			return "", err
		}
		switch q.name {
		case "write":
			err = replaceFile(r, f.rel, []byte(ArgsString(q.args, "content")))
		case "edit":
			_, err = editFile(r, f.rel, q.args)
		case "apply_patch":
			fp := q.patches[i]
			fp.path = f.rel
			_, err = applyToFile(r, fp)
		default:
			return "", fmt.Errorf("unknown request")
		}
		if err != nil {
			return strings.Join(results, "\n"), err
		}
		results = append(results, q.name+" "+f.real)
	}
	return strings.Join(results, "\n"), nil
}
