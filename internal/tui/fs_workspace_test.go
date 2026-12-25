package tui

import (
	"context"
	"encoding/json"
	"github.com/SeedHosein/nexuscode/internal/app"
	"github.com/SeedHosein/nexuscode/internal/model"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func testWorkspace(t *testing.T) *fsWorkspace {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("NEXUSCODE_DATA_DIR", t.TempDir())
	a, e := app.Load(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	a.Cfg.Provider = "mock"
	a.Cfg.Model = "mock"
	sess, store, e := a.NewSession(app.EngineOpts{}, "", false, false)
	if e != nil {
		t.Fatal(e)
	}
	w := newWorkspace(&UI{a: a, sess: sess, store: store, provider: a.Cfg.Provider, model: a.Cfg.Model})
	w.active.width, w.active.height = 120, 25
	return w
}
func TestFSWorkspaceLifecycle(t *testing.T) {
	w := testWorkspace(t)
	a := w.active
	a.key([]byte("draft\x14second"))
	b := w.active
	if a == b || string(b.input) != "second" || string(a.input) != "draft" || a.ui.a == b.ui.a {
		t.Fatal("shared draft/app")
	}
	b.key([]byte("\x17"))
	if w.active != a {
		t.Fatal("close")
	}
	a.key([]byte("\x12"))
	if string(w.active.input) != "second" {
		t.Fatal("reopen")
	}
	root := t.TempDir()
	other, e := app.Load(root)
	if e != nil {
		t.Fatal(e)
	}
	sess := other.Store.Create(root, "ask", "", "mock", "test")
	sess.Name = "foreign"
	if e = other.Store.Save(sess); e != nil {
		t.Fatal(e)
	}
	w.active.input = nil
	w.active.key([]byte("/open " + sess.ID + "\r"))
	c := w.active
	if c.ui.a.Root != root || c.ui.mode != "ask" || !strings.Contains(strings.Join(c.panelItems(0), " "), "foreign") {
		t.Fatal("wrong root")
	}
	c.key([]byte("/open " + sess.ID + "\r"))
	if c != w.active || len(w.tabs) != 3 {
		t.Fatal("duplicate")
	}
}

func pumpFS(t *testing.T, w *fsWorkspace, until func() bool) {
	t.Helper()
	timeout := time.After(4 * time.Second)
	for !until() {
		select {
		case event := <-w.events:
			event()
		case <-timeout:
			t.Fatal("timeout")
		}
	}
}
func TestFSWorkspaceHiddenTurns(t *testing.T) {
	w := testWorkspace(t)
	a := w.active
	a.key([]byte("alpha"))
	a.start(func(ctx context.Context) error {
		if !a.ask(ctx, "write", "file A") {
			t.Error("expected allow")
		}
		return nil
	})
	a.keyByte(20)
	b := w.active
	b.start(func(ctx context.Context) error {
		if b.ask(ctx, "write", "file B") {
			t.Error("expected denial")
		}
		return nil
	})
	pumpFS(t, w, func() bool { return a.pending != nil && b.pending != nil })
	b.keyByte(23)
	if w.active != a || w.busy() != 2 || b.pending == nil {
		t.Fatal("close must detach, not stop")
	}
	a.keyByte(17)
	if !w.confirm {
		t.Fatal("missing quit prompt")
	}
	a.keyByte(27)
	a.keyByte(18)
	if w.active != b || b.pending == nil {
		t.Fatal("lost permission on reopen")
	}
	b.keyByte(3)
	pumpFS(t, w, func() bool { return b.turnCancel == nil })
	b.keyByte(17)
	if !b.running || a.pending == nil {
		t.Fatal("unguarded quit")
	}
	b.keyByte(27)
	b.keyByte(6)
	a.keyByte('y')
	a.keyByte(6)
	pumpFS(t, w, func() bool { return a.turnCancel == nil })
	if !a.unseen || string(a.input) != "alpha" {
		t.Fatal("lost unseen or draft")
	}
	b.keyByte(6)
	if a.unseen {
		t.Fatal("still unseen")
	}
}
func TestFSWorkspaceConcurrentMock(t *testing.T) {
	w := testWorkspace(t)
	a := w.active
	a.ui.a.Reg.MockSteps = []model.MockStep{{Text: "first response"}}
	a.key([]byte("hello\r\x14"))
	b := w.active
	b.ui.provider = "mock"
	b.ui.model = "mock"
	b.ui.a.Reg.MockSteps = []model.MockStep{{Text: "second response"}}
	b.key([]byte("world\r"))
	if a.turnCancel == nil || b.turnCancel == nil {
		t.Fatal("turn not reserved synchronously")
	}
	pumpFS(t, w, func() bool { a.pickerEntries(); b.pickerEntries(); return a.turnCancel == nil && b.turnCancel == nil })
	for _, s := range w.tabs {
		if !strings.Contains(strings.Join(s.log, " "), "response") || len(s.ui.sess.Messages) < 2 {
			t.Fatalf("missing transcript %v", s.log)
		}
	}
}

func TestFSWorkspaceSplitAndMenu(t *testing.T) {
	w := testWorkspace(t)
	a := w.active
	a.ui.sess.Name = "Alpha"
	a.keyByte(20)
	b := w.active
	b.ui.sess.Name = "Beta"
	b.keyByte(19)
	for _, width := range []int{120, 40, 120} {
		b.width = width
		frame := captureFrame(t, b.render)
		for _, name := range []string{"Alpha", "Beta"} {
			if strings.Count(frame, name) < 2 {
				t.Fatalf("missing named pane: %s", frame)
			}
		}
		for _, line := range strings.Split(frame, "\r\n") {
			if visibleLen(line) >= width {
				t.Fatalf("overflow %q", line)
			}
		}
	}
	b.mouseClick(110, 5)
	if w.active != a {
		t.Fatal("pane focus")
	}
	a.key([]byte("a\x1b[5~\x06b"))
	if string(a.input) != "a" || string(b.input) != "b" || a.chatOff == 0 || b.chatOff != 0 {
		t.Fatal("focus")
	}
	b.keyByte(15)
	w.diff = frameDiff{} // hit-test coordinates require a full initial frame
	frame := captureFrame(t, b.render)
	for i, l := range strings.Split(frame, "\r\n") {
		if j := strings.Index(l, "New tab"); j >= 0 {
			b.mouseClick(visibleLen(l[:j])+1, i+1)
		}
	}
	if len(w.tabs) != 3 {
		t.Fatal("menu click failed", frame)
	}
}
func TestFSWorkspaceSignals(t *testing.T) {
	w := testWorkspace(t)
	a := w.active
	a.keyByte(20)
	b := w.active
	b.keyByte(20)
	c := w.active
	a.turnCancel = func() {}
	b.unseen = true
	c.pending = &fsPermission{question: "Allow write file?"}
	c.pal = palette{on: true}
	frame := captureFrame(t, c.render)
	for _, mark := range []string{"\x1b[36m▶", "\x1b[32m✓", "\x1b[33m?"} {
		if strings.Count(frame, mark) < 2 {
			t.Fatalf("missing signal %q %q", mark, frame[:480])
		}
	}
	if !strings.Contains(frame, "Allow write file?") {
		t.Fatal("no question")
	}
	c.keyByte(17)
	if !strings.Contains(captureFrame(t, c.render), "Quit") {
		t.Fatal("no guard")
	}
}
func TestFSWorkspaceEngineApproval(t *testing.T) {
	w := testWorkspace(t)
	a := w.active
	a.ui.a.Reg.MockSteps = []model.MockStep{{Tool: "write", Args: json.RawMessage(`{"path":"trial.txt","content":"allowed"}`)}, {Text: "done"}}
	a.key([]byte("try\r\x14draft"))
	b := w.active
	pumpFS(t, w, func() bool { return a.pending != nil || a.turnCancel == nil })
	if a.pending == nil {
		t.Fatal(a.log)
	}
	b.keyByte('y')
	if a.pending == nil {
		t.Fatal("cross-tab approval")
	}
	b.keyByte(6)
	captureFrame(t, a.render)
	a.mouseClick(2, a.height-1)
	pumpFS(t, w, func() bool { return a.turnCancel == nil })
	body, err := os.ReadFile(filepath.Join(a.ui.a.Root, "trial.txt"))
	if err != nil || string(body) != "allowed" {
		t.Fatal(err, a.log)
	}
}
func TestFSWorkspaceModalSafety(t *testing.T) {
	w := testWorkspace(t)
	s := w.active
	s.key([]byte("draft\x0f\x7f\x1b"))
	if string(s.input) != "draft" {
		t.Fatal("menu ate draft")
	}
	s.pending = &fsPermission{question: "Allow?", reply: make(chan bool, 1)}
	s.key([]byte("\x1b[A"))
	if string(s.input) != "draft" {
		t.Fatal("approval ate draft")
	}
	s.mouseClick(75, s.height-1)
	if s.pending == nil {
		t.Fatal("clicked outside buttons")
	}
}
func TestFSWorkspaceRootAndHistory(t *testing.T) {
	w := testWorkspace(t)
	s := w.active
	root := t.TempDir()
	s.key([]byte("/new " + root + "\r"))
	b := w.active
	if b.ui.a.Root != root {
		t.Fatal("new root")
	}
	b.key([]byte("!pwd\r"))
	pumpFS(t, w, func() bool { return b.turnCancel == nil })
	if !strings.Contains(strings.Join(b.log, " "), root) {
		t.Fatal("shell root")
	}
	b.key([]byte("draft\x1b[A\x1b[B"))
	if string(b.input) != "draft" {
		t.Fatal("history lost draft")
	}
}

func TestFSWorkspaceCrossRootExport(t *testing.T) {
	w := testWorkspace(t)
	s := w.active
	if err := s.ui.store.Save(s.ui.sess); err != nil {
		t.Fatal(err)
	}
	s.input = []rune("/export .nexuscode.hiden/out.md")
	s.enter()
	if _, err := os.Stat(filepath.Join(s.ui.a.Root, ".nexuscode.hiden/out.md")); err != nil {
		t.Fatal(err)
	}
}
func TestFSWorkspaceQuitFromPicker(t *testing.T) {
	w := testWorkspace(t)
	s := w.active
	s.keyByte(5)
	s.keyByte(17)
	if s.running {
		t.Fatal("quit inaccessible")
	}
}
func TestFSWorkspaceSplitInput(t *testing.T) {
	w := testWorkspace(t)
	s := w.active
	s.key([]byte("/set \x1b["))
	s.key([]byte("B"))
	if s.sugSel != 1 || string(s.input) != "/set " {
		t.Fatal("fragmented CSI typed into draft")
	}
}
func TestFSWorkspaceMenuAndWheel(t *testing.T) {
	w := testWorkspace(t)
	a := w.active
	a.keyByte(20)
	b := w.active
	b.keyByte(19)
	captureFrame(t, b.render)
	b.key([]byte("\x1b[<64;110;5M"))
	if a.chatOff == 0 || b.chatOff != 0 || w.active != b {
		t.Fatal("wrong pane scrolled")
	}
	b.keyByte(15)
	b.menuSel = len(menuCategories) - 1
	w.diff = frameDiff{} // hit-test coordinates require a full initial frame
	frame := captureFrame(t, b.render)
	for i, line := range strings.Split(frame, "\r\n") {
		if j := strings.Index(line, "Quit   Ctrl+Q"); j >= 0 {
			b.mouseClick(visibleLen(line[:j])+1, i+1)
		}
	}
	if b.running {
		t.Fatal("scrolled menu click missed")
	}
}
func TestFSWorkspaceLongApproval(t *testing.T) {
	w := testWorkspace(t)
	s := w.active
	s.width = 55
	s.pending = &fsPermission{question: "Allow " + strings.Repeat("path/", 18) + "destination?", reply: make(chan bool, 1)}
	if !strings.Contains(captureFrame(t, s.render), "destination?") {
		t.Fatal("permission target truncated")
	}
}
func TestFSWorkspaceFreshSidebar(t *testing.T) {
	w := testWorkspace(t)
	s := w.active
	s.key([]byte("\x14\x0f\r\r"))
	if w.active != s {
		t.Fatal("menu session open before repaint")
	}
}
