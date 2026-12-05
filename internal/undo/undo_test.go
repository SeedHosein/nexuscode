package undo

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCaptureUndoRedoCycle(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "work.txt")
	if err := os.WriteFile(path, []byte("v1"), 0o644); err != nil {
		t.Fatal(err)
	}
	s := NewStore(root)

	// capture before a mutation, then mutate and finish
	fin, err := s.Capture(root, path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("v2"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := fin("edit"); err != nil {
		t.Fatal(err)
	}

	entry, restored, err := s.Undo(root, "")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(path)
	if string(b) != "v1" || len(restored) != 1 || restored[0] != "work.txt" {
		t.Fatalf("undo should restore v1: %q %v", b, restored)
	}
	if entry.Tool != "edit" {
		t.Fatalf("entry tool: %s", entry.Tool)
	}

	// redo re-applies the after-state
	e2, _, err := s.Redo(root)
	if err != nil {
		t.Fatal(err)
	}
	b, _ = os.ReadFile(path)
	if string(b) != "v2" || e2.ID != entry.ID {
		t.Fatalf("redo should re-apply v2: %q", b)
	}

	// a fresh mutation clears the redo stack (FR-9.1)
	fin2, _ := s.Capture(root, path)
	os.WriteFile(path, []byte("v3"), 0o644)
	fin2("write")
	if _, _, err := s.Redo(root); err == nil {
		t.Fatal("redo stack must be cleared by a new capture")
	}
}

func TestUndoNewFileRemovesIt(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "new.txt")
	s := NewStore(root)
	fin, _ := s.Capture(root, path) // file does not exist yet
	os.WriteFile(path, []byte("created"), 0o644)
	fin("write")
	_, _, err := s.Undo(root, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("undo of a created file must delete it")
	}
}

func TestUndoByIDAndList(t *testing.T) {
	root := t.TempDir()
	a := filepath.Join(root, "a.txt")
	os.WriteFile(a, []byte("1"), 0o644)
	s := NewStore(root)
	fin, _ := s.Capture(root, a)
	os.WriteFile(a, []byte("2"), 0o644)
	e1, _ := fin("write")
	fin2, _ := s.Capture(root, a)
	os.WriteFile(a, []byte("3"), 0o644)
	e2, _ := fin2("write")

	list, err := s.List()
	if err != nil || len(list) != 2 {
		t.Fatalf("list: %d %v", len(list), err)
	}
	// undo by id targets e1 (the v1→v2 transition), not the latest
	_, _, err = s.Undo(root, e1.ID)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(a)
	if string(b) != "1" {
		t.Fatalf("undo by id should restore e1's before-state: %q (ids %s / %s)", b, e1.ID, e2.ID)
	}
}
