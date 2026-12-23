package session

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStoreAuxiliaryPathsConfined(t *testing.T) {
	for _, target := range []string{"index.json", "safe.json.tmp", "safe.json.rewind-backup"} {
		t.Run(target, func(t *testing.T) {
			s := newStore(t)
			if err := s.Save(&Session{ID: "safe", Messages: []Message{{Role: "user", Content: "hello"}}}); err != nil {
				t.Fatal(err)
			}
			outside := filepath.Join(t.TempDir(), "private")
			original := []byte("private data")
			if err := os.WriteFile(outside, original, 0600); err != nil {
				t.Fatal(err)
			}
			link := filepath.Join(s.Dir, target)
			if target == "index.json" {
				if err := os.Remove(link); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.Symlink(outside, link); err != nil {
				t.Fatal(err)
			}
			_ = s.Save(&Session{ID: "safe", Messages: []Message{{Role: "user", Content: "hello"}}})
			_, _ = s.Rewind("safe", 0)
			_, _ = s.Reindex()
			got, err := os.ReadFile(outside)
			if err != nil || string(got) != string(original) {
				t.Errorf("outside data changed: %q %v", got, err)
			}
		})
	}
}

func TestStoreEnumerationAndImportConfined(t *testing.T) {
	s := newStore(t)
	outside := filepath.Join(t.TempDir(), "private.json")
	if err := os.WriteFile(outside, []byte(`{"id":"linked","name":"secret"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, s.path("linked")); err != nil {
		t.Fatal(err)
	}
	list, err := s.List(true, "")
	if err != nil || len(list) != 0 {
		t.Fatalf("outside transcript listed: %v %v", list, err)
	}
	n, err := s.Reindex()
	if err != nil || n != 0 {
		t.Fatalf("outside transcript indexed: %d %v", n, err)
	}
	src := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(src, "linked.json")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "bad.json"), []byte(`{"id":"../escaped"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "good.json"), []byte(`{"id":"legacy_1","name":"old"}`), 0600); err != nil {
		t.Fatal(err)
	}
	n, err = s.Import(src)
	if err != nil || n != 1 {
		t.Fatalf("import: %d %v", n, err)
	}
	// Preserve even corrupt preexisting user files on repeated migration.
	original := []byte("old corrupt transcript")
	if err := os.WriteFile(s.path("legacy_1"), original, 0600); err != nil {
		t.Fatal(err)
	}
	n, err = s.Import(src)
	if err != nil || n != 0 {
		t.Fatalf("reimport: %d %v", n, err)
	}
	got, err := os.ReadFile(s.path("legacy_1"))
	if err != nil || string(got) != string(original) {
		t.Fatalf("existing user data overwritten: %q %v", got, err)
	}
}
