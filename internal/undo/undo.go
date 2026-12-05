// Package undo implements portable file snapshots powering undo/redo and the
// `snapshot` tool (FR-9.1). Every entry stores before/after contents under
// .nexuscode.hiden/snapshots/<id>/ as plain, gitignore-friendly files.
package undo

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// FileSnap holds the before/after state of one mutated path.
type FileSnap struct {
	Path    string `json:"path"`              // root-relative, slash-separated
	Before  string `json:"before"`            // file name under <id>/before ("" = absent)
	After   string `json:"after"`             // file name under <id>/after  ("" = absent)
	Skipped string `json:"skipped,omitempty"` // reason when too large
}

// Entry is one snapshot.
type Entry struct {
	ID    string     `json:"id"`
	Time  string     `json:"time"`
	Tool  string     `json:"tool"`
	Files []FileSnap `json:"files"`
}

// Store is the machine-local snapshot store.
type Store struct {
	Dir     string // <root>/.nexuscode.hiden/snapshots
	MaxFile int64
}

// NewStore points at <root>/.nexuscode.hiden/snapshots.
func NewStore(root string) *Store {
	return &Store{Dir: filepath.Join(root, ".nexuscode.hiden", "snapshots"), MaxFile: 2 << 20}
}

func (s *Store) statePath() string { return filepath.Join(s.Dir, "state.json") }

// state tracks the redo stack (undo list is derived from entry files).
type state struct {
	Redo []string `json:"redo"`
}

func (s *Store) readState() state {
	var st state
	if b, err := os.ReadFile(s.statePath()); err == nil {
		_ = json.Unmarshal(b, &st)
	}
	return st
}

func (s *Store) writeState(st state) {
	b, _ := json.Marshal(st)
	_ = os.WriteFile(s.statePath(), b, 0o644)
}

// Capture reads the pre-mutation state of paths and returns a finisher.
// Call finish(tool) after the mutation: it stores the post-state and clears
// the redo stack, completing the entry.
func (s *Store) Capture(root string, paths ...string) (finish func(tool string) (*Entry, error), err error) {
	if err := os.MkdirAll(s.Dir, 0o755); err != nil {
		return nil, err
	}
	id := fmt.Sprintf("%d-%d", time.Now().UnixMilli(), time.Now().UnixNano()%100000)
	dir := filepath.Join(s.Dir, id)
	beforeDir := filepath.Join(dir, "before")
	if err := os.MkdirAll(beforeDir, 0o755); err != nil {
		return nil, err
	}
	var snaps []FileSnap
	var befores []string
	for i, p := range paths {
		rel := relPath(root, p)
		fs := FileSnap{Path: rel}
		before, berr := os.ReadFile(filepath.Join(root, rel))
		switch {
		case berr == nil:
			if int64(len(before)) > s.MaxFile {
				fs.Skipped = "too large"
			} else {
				name := fmt.Sprintf("%d.dat", i)
				if werr := os.WriteFile(filepath.Join(beforeDir, name), before, 0o644); werr == nil {
					fs.Before = name
				}
			}
		case os.IsNotExist(berr):
			// file does not exist yet — Before stays empty
		default:
			return nil, berr
		}
		snaps = append(snaps, fs)
		befores = append(befores, string(before))
	}
	return func(tool string) (*Entry, error) {
		afterDir := filepath.Join(dir, "after")
		if err := os.MkdirAll(afterDir, 0o755); err != nil {
			return nil, err
		}
		for i := range snaps {
			after, aerr := os.ReadFile(filepath.Join(root, snaps[i].Path))
			if aerr == nil && int64(len(after)) <= s.MaxFile {
				name := fmt.Sprintf("%d.dat", i)
				if werr := os.WriteFile(filepath.Join(afterDir, name), after, 0o644); werr == nil {
					snaps[i].After = name
				}
			}
			_ = befores[i]
		}
		entry := &Entry{ID: id, Time: time.Now().UTC().Format(time.RFC3339), Tool: tool, Files: snaps}
		b, _ := json.MarshalIndent(entry, "", "  ")
		if err := os.WriteFile(filepath.Join(dir, "meta.json"), b, 0o644); err != nil {
			return nil, err
		}
		s.writeState(state{Redo: nil}) // a fresh mutation clears redo
		return entry, nil
	}, nil
}

// Mark stores a restore point for paths without a mutation (manual `snapshot`).
func (s *Store) Mark(root string, tool string, paths ...string) (*Entry, error) {
	fin, err := s.Capture(root, paths...)
	if err != nil {
		return nil, err
	}
	return fin(tool)
}

func relPath(root, p string) string {
	if filepath.IsAbs(p) {
		if r, err := filepath.Rel(root, p); err == nil {
			return filepath.ToSlash(r)
		}
		return filepath.ToSlash(p)
	}
	return filepath.ToSlash(p)
}

// entries lists all finished snapshots, oldest first.
func (s *Store) entries() ([]Entry, error) {
	dirs, _ := os.ReadDir(s.Dir)
	var out []Entry
	for _, d := range dirs {
		if !d.IsDir() {
			continue
		}
		b, err := os.ReadFile(filepath.Join(s.Dir, d.Name(), "meta.json"))
		if err != nil {
			continue
		}
		var e Entry
		if json.Unmarshal(b, &e) == nil && e.ID != "" {
			out = append(out, e)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

// List returns entries newest-first for `undo list` / `snapshot timeline`.
func (s *Store) List() ([]Entry, error) {
	es, err := s.entries()
	if err != nil {
		return nil, err
	}
	for i, j := 0, len(es)-1; i < j; i, j = i+1, j-1 {
		es[i], es[j] = es[j], es[i]
	}
	return es, nil
}

// Undo restores the before-state of the latest (or given) entry and pushes it
// onto the redo stack. Returns the entry and the restored root-relative paths.
func (s *Store) Undo(root, id string) (*Entry, []string, error) {
	es, err := s.entries()
	if err != nil {
		return nil, nil, err
	}
	if len(es) == 0 {
		return nil, nil, fmt.Errorf("nothing to undo")
	}
	var target *Entry
	for i := range es {
		if id == "" || es[i].ID == id {
			target = &es[i]
			if id == "" {
				target = &es[len(es)-1]
			}
			break
		}
	}
	if target == nil {
		return nil, nil, fmt.Errorf("unknown snapshot id %s", id)
	}
	var restored []string
	for _, f := range target.Files {
		if f.Skipped != "" {
			continue
		}
		dst := filepath.Join(root, filepath.FromSlash(f.Path))
		if f.Before == "" {
			_ = os.Remove(dst) // file did not exist before
		} else {
			b, err := os.ReadFile(filepath.Join(s.Dir, target.ID, "before", f.Before))
			if err != nil {
				return target, restored, err
			}
			if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
				return target, restored, err
			}
			if err := os.WriteFile(dst, b, 0o644); err != nil {
				return target, restored, err
			}
		}
		restored = append(restored, f.Path)
	}
	st := s.readState()
	st.Redo = append(st.Redo, target.ID)
	s.writeState(st)
	return target, restored, nil
}

// Redo re-applies the after-state of the most recently undone entry.
func (s *Store) Redo(root string) (*Entry, []string, error) {
	st := s.readState()
	if len(st.Redo) == 0 {
		return nil, nil, fmt.Errorf("nothing to redo")
	}
	id := st.Redo[len(st.Redo)-1]
	st.Redo = st.Redo[:len(st.Redo)-1]
	s.writeState(st)
	b, err := os.ReadFile(filepath.Join(s.Dir, id, "meta.json"))
	if err != nil {
		return nil, nil, fmt.Errorf("redo target %s missing", id)
	}
	var e Entry
	if err := json.Unmarshal(b, &e); err != nil {
		return nil, nil, err
	}
	var restored []string
	for _, f := range e.Files {
		if f.Skipped != "" {
			continue
		}
		dst := filepath.Join(root, filepath.FromSlash(f.Path))
		if f.After == "" {
			_ = os.Remove(dst)
		} else {
			b, err := os.ReadFile(filepath.Join(s.Dir, e.ID, "after", f.After))
			if err != nil {
				return &e, restored, err
			}
			if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
				return &e, restored, err
			}
			if err := os.WriteFile(dst, b, 0o644); err != nil {
				return &e, restored, err
			}
		}
		restored = append(restored, f.Path)
	}
	return &e, restored, nil
}

// Report renders one entry as a human-readable line.
func (e *Entry) Report() string {
	paths := make([]string, 0, len(e.Files))
	for _, f := range e.Files {
		paths = append(paths, f.Path)
	}
	return fmt.Sprintf("%s  %s  [%s]  %s", e.ID, e.Time, e.Tool, strings.Join(paths, ", "))
}
