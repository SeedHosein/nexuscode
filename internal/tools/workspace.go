package tools

import (
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// MutationPaths checks all targets without creating files or directories.
// Execution repeats these checks; a permission decision is not a file handle.
func MutationPaths(root, name string, args map[string]any) ([]string, error) {
	r, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	switch name {
	case "write", "edit":
		rel, err := mutationPath(r, ArgsString(args, "path"))
		if err != nil {
			return nil, err
		}
		return []string{rel}, nil
	case "apply_patch":
		_, paths, err := checkedPatch(r, ArgsString(args, "patch"))
		return paths, err
	default:
		return nil, fmt.Errorf("unsupported mutation %q", name)
	}
}

func mutationPath(r *os.Root, p string) (string, error) {
	if filepath.IsAbs(p) {
		base, err := filepath.Abs(r.Name())
		if err != nil {
			return "", err
		}
		p, err = filepath.Rel(base, p)
		if err != nil {
			return "", err
		}
	}
	rel := filepath.ToSlash(filepath.Clean(p))
	if rel == "." || !filepath.IsLocal(p) || strings.ContainsAny(rel, "\\:\x00") {
		return "", fmt.Errorf("expected a file inside the workspace: %q", p)
	}
	if err := guardWrite(rel); err != nil {
		return "", err
	}
	_, err := checkTarget(r, rel)
	if err != nil {
		return "", err
	}
	return rel, nil
}

// Root confines resolution, but intentionally follows in-tree symlinks.
// Check each component separately, including the final directory entry.
func checkTarget(r *os.Root, rel string) (os.FileInfo, error) {
	var prefix string
	for _, part := range strings.Split(rel, "/") {
		if prefix != "" {
			prefix += "/"
		}
		prefix += part
		info, err := r.Lstat(prefix)
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("refusing symlink %q", prefix)
		}
		if prefix == rel {
			if !info.Mode().IsRegular() {
				return nil, fmt.Errorf("not a regular file: %q", rel)
			}
			return info, nil
		}
		if !info.IsDir() {
			return nil, fmt.Errorf("not a directory: %q", prefix)
		}
	}
	return nil, fmt.Errorf("missing file path")
}

// Never truncate the old inode: other hard links must keep their contents.
func replaceFile(r *os.Root, rel string, data []byte) error {
	info, err := checkTarget(r, rel)
	if err != nil {
		return err
	}
	dir, base := filepath.Split(rel)
	if dir == "" {
		dir = "."
	} else if err := r.MkdirAll(dir, 0755); err != nil {
		return err
	}
	parent, err := r.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer parent.Close()
	mode := os.FileMode(0644)
	if info != nil {
		mode = info.Mode().Perm()
	}
	tmp := ".nexus-tmp-" + rand.Text()
	f, err := parent.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	defer parent.Remove(tmp)
	_, err = f.Write(data)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if _, err := checkTarget(r, rel); err != nil {
		return err
	}
	return parent.Rename(tmp, base)
}
