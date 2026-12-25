package tui

import (
	"github.com/SeedHosein/nexuscode/internal/engine"
	"github.com/SeedHosein/nexuscode/internal/session"
	"os"
	"strings"
	"testing"
)

func TestFitLeftRightRequiresGap(t *testing.T) {
	if got := fitLeftRight("tokens 0", "plain", 13); strings.Contains(got, "0plain") {
		t.Fatalf("footer fragments collided: %q", got)
	}
}

func TestNarrowRenderCollapsesSidebarAndRestoresOnWiden(t *testing.T) {
	f, err := os.CreateTemp(t.TempDir(), "frame")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	old := os.Stdout
	os.Stdout = f
	defer func() { os.Stdout = old }()
	s := &fsState{ui: &UI{sess: &session.Session{}}, sidebar: true, panel: 2, width: 55, height: 20}
	s.render()
	if s.lastSideW != 0 {
		t.Fatalf("narrow sidebar consumes %d columns", s.lastSideW)
	}
	s.width = 110
	s.render()
	if s.lastSideW == 0 {
		t.Fatal("sidebar preference lost after widening")
	}
}

func TestWrapIndentedWideTokenMakesProgress(t *testing.T) {
	if got := wrap(" 界界", 2); got != "界\n界" {
		t.Fatalf("wrap = %q", got)
	}
}

func TestWrapKeepsHelpWordsAndIndent(t *testing.T) {
	got := wrap("  Tab focus and history", 20)
	want := "  Tab focus and\n  history"
	if got != want {
		t.Fatalf("wrap = %q, want %q", got, want)
	}
	for _, line := range strings.Split(wrap("界界界 history", 6), "\n") {
		if visibleLen(line) > 6 {
			t.Fatalf("wide row overflow: %q", line)
		}
	}
}
func TestFullscreenWorkspaceNavigation(t *testing.T) {
	s := &fsState{ui: &UI{sess: &session.Session{}}, width: 55, height: 10, sidebar: true, panel: 2, models: []string{"first", "second"}, input: []rune("draft")}
	s.key([]byte("	\x1b[B"))
	frame := captureStdoutTUI(t, s.render)
	for _, want := range []string{"MODELS", "> second", "←/→ panel", "↑/↓ item", "Enter select", "Esc input"} {
		if !strings.Contains(frame, want) {
			t.Fatalf("missing %q: %s", want, frame)
		}
	}
	s.key([]byte("\r\x1b"))
	if s.ui.model != "second" || s.focus != focusInput || string(s.input) != "draft" {
		t.Fatal("selection or draft lost")
	}
	s.key([]byte("\x1b[C"))
	if s.panel != 2 {
		t.Fatal("unfocused sidebar moved")
	}
	s.key([]byte("\x02"))
	if s.focus != focusSidebar || !s.sidebar {
		t.Fatal("Ctrl+B did not open collapsed sidebar")
	}
	s.key([]byte("\x1b[C"))
	if s.panel != 3 || s.sel != 0 {
		t.Fatal("panel navigation did not reset selection")
	}
}
func TestFullscreenWorkspaceHints(t *testing.T) {
	s := &fsState{ui: &UI{sess: &session.Session{}}, width: 122, height: 22, sidebar: true, panel: 2, turnCancel: func() {}}
	frame := captureStdoutTUI(t, s.render)
	if strings.Count(frame, "Enter") != 1 || !strings.Contains(frame, "Enter steer") || strings.Contains(frame, "Ctrl+T") || !strings.Contains(frame, "Tab sidebar") {
		t.Errorf("bad running hints: %s", frame[len(frame)-390:])
	}
	s.keyByte(15)
	frame = captureStdoutTUI(t, s.render)
	for _, key := range []string{"Enter", "Esc", "↑/↓"} {
		if strings.Count(frame, key) != 1 {
			t.Errorf("expected one %s", key)
		}
	}
	s.keyByte(27)
	s.key([]byte("\x1b[<0;4;6M"))
	if s.focus != focusSidebar || s.panel != 3 {
		t.Error("panel click did not focus agents")
	}
}
func TestFullscreenWorkspaceItemClickAndWheel(t *testing.T) {
	s := &fsState{ui: &UI{sess: &session.Session{}}, width: 100, height: 19, sidebar: true, panel: 2, models: []string{"a", "b", "c", "d", "e", "f", "g", "h"}}
	captureStdoutTUI(t, s.render)
	s.key([]byte("\x1b[<65;4;12M"))
	if s.focus != focusSidebar || s.sel == 0 {
		t.Fatal("wheel selection invisible")
	}
	s.sel = 7
	captureStdoutTUI(t, s.render)
	s.key([]byte("\x1b[<0;4;11M"))
	if s.sel != 3 || s.ui.model != "" {
		t.Fatalf("click should highlight first visible model without activating: %d", s.sel)
	}
	s.keyByte(13)
	if s.ui.model != "d" {
		t.Fatal("wrong model")
	}
}
func TestFullscreenWorkspaceAboveGraph(t *testing.T) {
	s := &fsState{ui: &UI{sess: &session.Session{}}, sidebar: true, panel: 2, models: []string{"a", "b"}, coState: &engine.CompanyState{Root: "root"}, coTabs: []string{"main", "graph"}, coTab: 1}
	s.key([]byte("	\x1b[B\r"))
	if s.ui.model != "b" {
		t.Error("graph intercepted sidebar keys")
	}
	s.key([]byte("\x0f\x1b[B"))
	if s.menuSel != 1 || !strings.Contains(strings.Join(s.chatLines(70, 14), "\n"), "> providers") {
		t.Error("graph intercepted menu")
	}
}
