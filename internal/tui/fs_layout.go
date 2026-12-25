package tui

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
)

type fsPane struct {
	tab                 *fsState
	x, y, width, height int
}
type fsHit struct {
	x, end int
	tab    *fsState
}

func cleanLabel(text string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, text)
}
func (t *fsState) signal(p palette) string {
	switch {
	case t.pending != nil:
		return p.warn("?")
	case t.turnCancel != nil:
		return p.accent("▶")
	case t.unseen:
		return p.ok("✓")
	}
	return p.dim("·")
}
func (t *fsState) label() string {
	return fmt.Sprintf("%d %s", slices.Index(t.ws.tabs, t)+1, cleanLabel(t.ui.sess.Name))
}
func (w *fsWorkspace) header(width int) string {
	p := w.active.pal
	menu := " Menu "
	if width >= 55 {
		menu = " Ctrl+O menu "
	}
	if width >= 85 {
		menu = " Ctrl+B sidebar " + menu
	}
	w.menuX = width - visibleLen(menu) + 1
	prefix := ""
	if width >= 55 {
		prefix = p.bold(" nexuscode ")
	}
	left := visibleLen(prefix)
	room := w.menuX - 1 - left
	size := min(22, max(1, room/min(3, len(w.tabs))))
	count := min(len(w.tabs), room/size)
	first := max(0, min(slices.Index(w.tabs, w.active)-count/2, len(w.tabs)-count))
	w.hits = nil
	for _, t := range w.tabs[first : first+count] {
		name := sideCell([]string{t.label()}, 0, size-1)
		if t == w.active {
			name = p.rev(name)
		}
		prefix += t.signal(p) + name
		w.hits = append(w.hits, fsHit{left + 1, left + size, t})
		left += size
	}
	return sideCell([]string{prefix}, 0, w.menuX-1) + p.bold(menu)
}
func (w *fsWorkspace) split() {
	if w.left != nil {
		w.left, w.right = nil, nil
		return
	}
	s := w.active
	if len(w.tabs) == 1 {
		w.open("", "")
		if s == w.active {
			return
		}
		w.selectTab(s)
	}
	w.left = s
	w.right = w.tabs[(slices.Index(w.tabs, s)+1)%len(w.tabs)]
}
func (w *fsWorkspace) focusOther() {
	if w.left == nil {
		w.cycle()
	} else if w.active == w.left {
		w.selectTab(w.right)
	} else {
		w.selectTab(w.left)
	}
}
func (s *fsState) panes(width, rows int) []string {
	w := s.ws
	x, y := s.lastSideW+3, 2
	if s.height >= 6 {
		y++
	}
	w.panes = nil
	if s.menuOpen {
		return overlayMenu(nil, width, rows, s.menuSel)
	}
	if w.left == nil || rows < 2 {
		w.panes = []fsPane{{s, x, y, width, rows}}
		return s.chatLines(width, rows)
	}
	horizontal := width >= 64 || rows < 5
	if horizontal {
		n := (width - 1) / 2
		w.panes = []fsPane{{w.left, x, y, n, rows}, {w.right, x + n + 1, y, width - n - 1, rows}}
	} else {
		n := (rows - 1) / 2
		w.panes = []fsPane{{w.left, x, y, width, n}, {w.right, x, y + n + 1, width, rows - n - 1}}
	}
	var parts [2][]string
	for i, pane := range w.panes {
		t := pane.tab
		if t != s {
			t.mu.Lock()
		}
		mark := "  "
		if t == s {
			mark = "› "
		}
		heading := mark + t.signal(s.pal) + " " + t.label() + " · " + cleanLabel(filepath.Base(t.ui.a.Root))
		lines := []string{s.pal.bold(sideCell([]string{heading}, 0, pane.width))}
		if pane.height > 1 {
			lines = append(lines, t.chatLines(pane.width, pane.height-1)...)
		}
		if t != s {
			t.mu.Unlock()
		}
		for len(lines) < pane.height {
			lines = append(lines, "")
		}
		parts[i] = lines
	}
	if !horizontal {
		return append(append(parts[0], s.pal.dim(strings.Repeat("─", width))), parts[1]...)
	}
	out := make([]string, rows)
	for i := range out {
		out[i] = chatCellStyled(parts[0], i, w.panes[0].width, s.pal) + s.pal.dim("│") + chatCellStyled(parts[1], i, w.panes[1].width, s.pal)
	}
	return out
}
func (w *fsWorkspace) paneAt(col, row int) *fsPane {
	for i, p := range w.panes {
		if col >= p.x-2 && col < p.x+p.width+1 && row >= p.y && row < p.y+p.height {
			return &w.panes[i]
		}
	}
	return nil
}
func (s *fsState) dialog() string {
	if s.ws != nil && s.ws.confirm {
		return fmt.Sprintf("Quit and stop %d task(s)?", s.ws.busy())
	}
	if s.pending != nil && !s.menuOpen && !s.picker.open && s.focus == focusInput {
		return s.pending.question
	}
	return ""
}
func fsMenuWindow(rows, sel int) (start, count, top int) {
	count = min(len(menuCategories), max(1, rows-3))
	start = max(0, min(sel-count/2, len(menuCategories)-count))
	top = max(0, (rows-count-2)/2)
	return
}
func (s *fsState) dialogPrompt() string {
	const base = "[Y]es [N]o"
	if s.ws.confirm || s.pending == nil || !s.pending.canRemember {
		return base
	}
	if s.width > len(base+" [A] Always Allow") {
		return base + " [A] Always Allow"
	}
	if s.width > len(base+" [A]") {
		return base + " [A]"
	}
	return "Y/N/A"
}
func (s *fsState) workspaceClick(col, row int) bool {
	w := s.ws
	if row == s.height-1 && s.dialog() != "" {
		prompt := s.dialogPrompt()
		if prompt == "Y/N/A" {
			if col == 1 || col == 3 || col == 5 {
				s.keyByte(prompt[col-1])
			}
		} else if col <= 5 {
			s.keyByte('y')
		} else if col >= 7 && col <= 10 {
			s.keyByte('n')
		} else if col >= 12 && col <= len(prompt) {
			s.keyByte('a')
		}
		return true
	}
	if w.confirm {
		return true
	}
	if row == 1 {
		if col >= w.menuX {
			if s.width >= 86 && col < w.menuX+16 {
				s.keyByte(2)
			} else {
				s.keyByte(15)
			}
		} else {
			for _, h := range w.hits {
				if col >= h.x && col <= h.end {
					w.selectTab(h.tab)
					break
				}
			}
		}
		return true
	}
	if s.menuOpen {
		width := s.width - 1 - s.lastSideW - 3
		left := s.lastSideW + 3 + max(0, (width-40)/2)
		start, count, top := fsMenuWindow(s.bodyRows, s.menuSel)
		i := row - 3 - top
		if s.bodyRows == 1 {
			i++
		}
		if s.height >= 6 {
			i--
		}
		if col >= left && col < left+min(40, width) && i >= 0 && i < count {
			s.menuSel = start + i
			s.menuActivate()
		} else {
			s.menuOpen = false
		}
		return true
	}
	if row == s.height-1 {
		s.focus = focusInput
		return true
	}
	if col <= s.lastSideW {
		return false
	}
	pane := w.paneAt(col, row)
	if pane == nil {
		return true
	}
	t := pane.tab
	w.selectTab(t)
	if t.picker.open {
		t.closePicker()
		return true
	}
	y := pane.y
	if len(w.panes) > 1 {
		y++
	}
	if t.sugOpen {
		items, selected := suggestionWindow(t.sugg, t.sugSel, min(popupMaxRows, max(1, pane.height-(y-pane.y)-1)))
		i := row - (pane.y + pane.height - len(items))
		if i >= 0 && i < len(items) {
			t.sugSel += i - selected
			t.acceptSuggestion()
		} else {
			t.sugOpen = false
		}
		return true
	}
	if t.companyHasTabs() && t.coTab > 0 && row == y {
		t.companyClick(col, pane.x)
	}
	return true
}
