package session

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func newStore(t *testing.T) *Store {
	t.Helper()
	t.Setenv("NEXUSCODE_DATA_DIR", t.TempDir())
	s, err := NewStore()
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestSaveLoadRoundTrip(t *testing.T) {
	s := newStore(t)
	sess := s.Create("/proj", "coder", "build", "mock", "m")
	sess.Messages = []Message{{Role: "user", Content: "hello"}, {Role: "assistant", Content: "world", Tokens: 42}}
	sess.Tokens = 42
	if err := s.Save(sess); err != nil {
		t.Fatal(err)
	}
	loaded, err := s.Load(sess.ID)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Name != sess.Name || len(loaded.Messages) != 2 || loaded.Tokens != 42 {
		t.Fatalf("round trip mismatch: %+v", loaded)
	}
	// plain JSON on disk (C-6)
	b, _ := os.ReadFile(s.path(sess.ID))
	if !strings.Contains(string(b), `"role"`) {
		t.Error("session file must be readable plain JSON")
	}
}

func TestListPartitionAndPinSort(t *testing.T) {
	s := newStore(t)
	a := s.Create("/projA", "coder", "", "", "")
	s.Save(a)
	b := s.Create("/projB", "coder", "", "", "")
	s.Save(b)
	c := s.Create("/projA", "coder", "", "", "")
	c.Pin = true
	s.Save(c)
	projA, err := s.List(false, "/projA")
	if err != nil {
		t.Fatal(err)
	}
	if len(projA) != 2 {
		t.Fatalf("project filter: %d sessions", len(projA))
	}
	if projA[0].ID != c.ID {
		t.Error("pinned session must sort first")
	}
	if s.OthersCount("/projA") != 1 {
		t.Error("+N other projects row should count projectB")
	}
	all, _ := s.List(true, "")
	if len(all) != 3 {
		t.Fatalf("--all lifted filter: %d", len(all))
	}
}

func TestForkTruncatesMessages(t *testing.T) {
	s := newStore(t)
	sess := s.Create("/p", "coder", "", "", "")
	for i := 0; i < 5; i++ {
		sess.Messages = append(sess.Messages, Message{Role: "user", Content: "msg"})
	}
	s.Save(sess)
	forked, err := s.Fork(sess.ID, 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(forked.Messages) != 3 || forked.ID == sess.ID || forked.Name != sess.Name+" (fork)" {
		t.Fatalf("fork with keep=3 mismatch: %+v", forked)
	}
}

func TestTagPinSearchExport(t *testing.T) {
	s := newStore(t)
	sess := s.Create("/p", "coder", "", "", "")
	sess.Messages = []Message{{Role: "user", Content: "The quick brown fox jumps"}}
	s.Save(sess)
	if err := s.TagAdd(sess.ID, "wip"); err != nil {
		t.Fatal(err)
	}
	if err := s.TogglePin(sess.ID); err != nil {
		t.Fatal(err)
	}
	loaded, _ := s.Load(sess.ID)
	if len(loaded.Tags) != 1 || !loaded.Pin {
		t.Fatal("tag/pin not persisted")
	}
	// pin flips never touch Updated (FR-6.3)
	before := loaded.Updated
	if err := s.TagAdd(sess.ID, "extra"); err != nil {
		t.Fatal(err)
	}
	loaded, _ = s.Load(sess.ID)
	if !loaded.Updated.Equal(before) {
		t.Error("saveNoTouch must not bump Updated")
	}
	hits, err := s.Search("brown fox", "")
	if err != nil || len(hits) == 0 {
		t.Fatalf("full-text search failed: %v", err)
	}
	tagged, _ := s.Search("tag:wip", "")
	if len(tagged) != 1 {
		t.Fatalf("tag-aware search: %d", len(tagged))
	}
	var sb strings.Builder
	if err := s.Export(sess.ID, &sb); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(sb.String(), "quick brown fox") {
		t.Error("export lost transcript content")
	}
}

func TestDeleteRefuseNoneAndImportIdempotent(t *testing.T) {
	s := newStore(t)
	sess := s.Create("/p", "coder", "", "", "")
	s.Save(sess)
	if err := s.Delete(sess.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Load(sess.ID); err == nil {
		t.Fatal("deleted session still loadable")
	}
	// import: legacy dir, existing ids never overwritten (FR-6.3)
	dir := t.TempDir()
	legacy := s.Create("/legacy", "coder", "", "", "")
	lb, _ := json.MarshalIndent(legacy, "", "  ")
	if err := os.WriteFile(filepath.Join(dir, legacy.ID+".json"), lb, 0o644); err != nil {
		t.Fatal(err)
	}
	n, err := s.Import(dir)
	if err != nil || n != 1 {
		t.Fatalf("import: %d %v", n, err)
	}
	n2, _ := s.Import(dir)
	if n2 != 0 {
		t.Fatal("import must be idempotent for existing ids")
	}
}

func TestAutoTitle(t *testing.T) {
	if got := AutoTitle("Fix the parser\nsecond line"); got != "Fix the parser" {
		t.Fatalf("title=%q", got)
	}
	if got := AutoTitle("a\nb"); got != "a" {
		t.Fatalf("title=%q", got)
	}
	long := make([]rune, 100)
	for i := range long {
		long[i] = 'x'
	}
	got := AutoTitle(string(long))
	if len([]rune(got)) > 41 {
		t.Fatalf("title too long: %d runes", len([]rune(got)))
	}
}

func TestHistoryJournal(t *testing.T) {
	root := t.TempDir()
	if err := HistoryAppend(root, "s1", "message", "first prompt"); err != nil {
		t.Fatal(err)
	}
	if err := HistoryAppend(root, "s1", "command", "/stats"); err != nil {
		t.Fatal(err)
	}
	all := HistoryList(root, "s1", 0, "")
	if len(all) != 2 {
		t.Fatalf("journal entries: %d", len(all))
	}
	onlyCmd := HistoryList(root, "s1", 0, "command")
	if len(onlyCmd) != 1 || onlyCmd[0].Text != "/stats" {
		t.Fatalf("kind filter: %+v", onlyCmd)
	}
	long := strings.Repeat("x", 9000)
	_ = HistoryAppend(root, "s1", "message", long)
	got := HistoryList(root, "s1", 1, "message")[0]
	if len([]rune(got.Text)) > 8000 {
		t.Fatal("journal entries must be capped at 8,000 runes")
	}
}
