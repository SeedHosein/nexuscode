package session

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestStoreRejectsUnsafeIDs(t *testing.T) {
	for _, op := range []string{"Load", "Delete", "Save"} {
		t.Run(op, func(t *testing.T) {
			absoluteID := filepath.Join(t.TempDir(), "absolute-outside")
			for _, id := range []string{absoluteID, "../outside", "../../outside", "/outside", `C:\outside`, `..\outside`, "%2e%2e%2foutside", "%252e%252e%252foutside", "nested/id", "", ".", "..", "index", "a\x00b", "a b"} {
				t.Run(id, func(t *testing.T) {
					base := t.TempDir()
					dir := filepath.Join(base, "sessions")
					if err := os.Mkdir(dir, 0755); err != nil {
						t.Fatal(err)
					}
					s := &Store{Dir: dir}
					outside := filepath.Join(base, "outside.json")
					if id == absoluteID {
						outside = absoluteID + ".json"
					}
					original := []byte(`{"id":"../outside","name":"private"}`)
					if err := os.WriteFile(outside, original, 0600); err != nil {
						t.Fatal(err)
					}
					var err error
					switch op {
					case "Load":
						_, err = s.Load(id)
					case "Delete":
						err = s.Delete(id)
					case "Save":
						err = s.Save(&Session{ID: id})
					}
					if err == nil {
						t.Error("unsafe ID accepted")
					}
					got, readErr := os.ReadFile(outside)
					if readErr != nil || string(got) != string(original) {
						t.Errorf("outside data changed: %q, %v", got, readErr)
					}
				})
			}
		})
	}
}

func TestStoreSymlinkConfinement(t *testing.T) {
	for _, op := range []string{"Load", "Delete", "Save"} {
		t.Run(op, func(t *testing.T) {
			s := newStore(t)
			outside := filepath.Join(t.TempDir(), "private.json")
			original := []byte(`{"id":"linked","name":"private"}`)
			if err := os.WriteFile(outside, original, 0600); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(outside, s.path("linked")); err != nil {
				t.Fatal(err)
			}
			var err error
			switch op {
			case "Load":
				_, err = s.Load("linked")
			case "Delete":
				err = s.Delete("linked")
			case "Save":
				err = s.Save(&Session{ID: "linked"})
			}
			if err == nil {
				t.Error("outside symlink accepted")
			}
			got, readErr := os.ReadFile(outside)
			if readErr != nil || string(got) != string(original) {
				t.Errorf("outside data changed: %q, %v", got, readErr)
			}
		})
	}
}

func TestStoreHistoricalIDs(t *testing.T) {
	s := newStore(t)
	for _, id := range []string{NewID(), "s20260102-030405-0001", "adhoc", "adhoc-" + NewID(), "eval-" + NewID(), "legacy_1", "s1"} {
		if err := s.Save(&Session{ID: id}); err != nil {
			t.Fatal(id, err)
		}
		if _, err := s.Load(id); err != nil {
			t.Fatal(id, err)
		}
		if err := s.Delete(id); err != nil {
			t.Fatal(id, err)
		}
	}
}

func TestStoreRejectsEmbeddedUnsafeID(t *testing.T) {
	s := newStore(t)
	b, _ := json.Marshal(&Session{ID: "../outside"})
	if err := os.WriteFile(s.path("safe"), b, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Load("safe"); err == nil {
		t.Error("loaded poisoned ID")
	}
	list, err := s.List(true, "")
	if err != nil || len(list) != 0 {
		t.Errorf("listed poisoned session: %v, %v", list, err)
	}
	n, err := s.Reindex()
	if err != nil || n != 0 {
		t.Errorf("indexed poisoned session: %d, %v", n, err)
	}
}
