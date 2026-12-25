package tui

import (
	"strings"
	"testing"
)

func TestScrollCompletion(t *testing.T) {
	items := make([]slashCmd, 15)
	items[12].name = "target"
	e := editor{u: &UI{}, sugOpen: true, sugg: items, sugSel: 12, cols: 110}
	e.repaint()
	if e.sugSel != 12 || e.drawn != 4 {
		t.Errorf("classic %d selected, %d visible", e.sugSel, e.drawn)
	}
	s := fsState{sugg: items, sugSel: 12}
	s.ui = &UI{}
	s.sugOpen = true
	if !strings.Contains(strings.Join(s.chatLines(110, 4), ""), "target") {
		t.Error("short terminal lost selection")
	}
	rows := s.popupLines(110, 8)
	if s.sugSel != 12 || len(rows) != 8 || !strings.Contains(rows[7], "target") {
		t.Errorf("fullscreen: %v", rows)
	}
}
