package tui

import (
	"fmt"
	"strings"
)

func (cv *companyView) status(id string) (string, string) {
	p := cv.pal
	for _, pr := range cv.perms {
		if pr.Node == id {
			return p.phase("!"), "permission"
		}
	}
	n := cv.st.Nodes[id]
	if n == nil {
		return "?", ""
	}
	switch n.Status {
	case "working":
		return p.ok("▶"), "running"
	case "waiting":
		return p.warn("◇"), "waiting for children"
	case "paused":
		return p.warn(companyIcon["paused"]), "paused"
	case "failed":
		return p.err("✗"), "failed"
	case "stopped":
		if id == cv.st.Root && cv.live != nil {
			return p.accent("○"), "waiting for prompt"
		}
		return p.dim("■"), "stopped"
	case "done":
		return p.accent("✓"), "done"
	}
	return "◌", n.Status
}
func (cv *companyView) name(id string) string {
	if n := cv.st.Nodes[id]; n != nil {
		return companyRowText.Replace(n.Name)
	}
	return id
}

// Each clickable label uses the same terminal cell span as its rendering.
type companyButton struct {
	label string
	key   byte
}

func (cv *companyView) actions() []companyButton {
	if cv.confirm != "" {
		return []companyButton{{"y yes", 'y'}, {"n no", 'n'}}
	}
	if cv.picker.open {
		return []companyButton{{"Ctrl+E close", 5}, {"Ctrl+U up", 21}, {"Ctrl+D down", 4}}
	}
	if cv.focus == 2 {
		a := []companyButton{{"Ctrl+B hide", 2}, {"Esc return", 27}}
		if len(cv.perms) > 0 {
			choices := []companyButton{{"a approve", 'a'}}
			if cv.sideSel < len(cv.perms) && cv.perms[cv.sideSel].CanRemember {
				choices = append(choices, companyButton{"l Always Allow", 'l'})
			}
			choices = append(choices, companyButton{"d deny", 'd'}, companyButton{"Ctrl+C stop", 3})
			a = append(choices, a...)
		}
		return a
	}
	if cv.typing {
		return []companyButton{{"Enter send", 13}, {"Esc save draft", 27}, {"Ctrl+F switch", 6}, {"Ctrl+B sidebar", 2}}
	}
	var a []companyButton
	if cv.activeTab() == companyGraphTab {
		if cv.live != nil {
			a = append(a, companyButton{"Enter open", 13})
		}
	} else {
		a = append(a, companyButton{"Ctrl+W close", 23})
	}
	if cv.live != nil {
		a = append(a, companyButton{"i message", 'i'}, companyButton{"Ctrl+C stop", 3}, companyButton{"Ctrl+B sidebar", 2}, companyButton{"Ctrl+Q quit", 17})
	} else {
		a = append(a, companyButton{"Tab tabs", 9}, companyButton{"q back", 'q'}, companyButton{"Enter open", 13})
	}
	split := "Ctrl+S split"
	if cv.split {
		split = "Ctrl+S unsplit"
	}
	a = append(a, companyButton{split, 19}, companyButton{"Ctrl+F switch", 6}, companyButton{"Ctrl+E output", 5})
	if cv.live != nil {
		a = append(a, companyButton{"b broadcast", 'b'})
	}
	return a
}
func (cv *companyView) footer(w, h, col, row int) ([]string, byte) {
	lines := make([]string, h)
	y := 0
	if cv.live == nil && cv.confirm == "" && h > 1 {
		y = 1
		lines[0] = cv.runningStats()
	}
	if cv.confirm != "" {
		lines[0] = "Quit and stop all? "
		if cv.confirm == "Broadcast" {
			lines[0] = "Broadcast to active or ALL? "
		}
		if w < visibleLen(lines[0])+12 {
			lines[0] = cv.confirm + "? "
		}
	}
	if cv.typing && cv.confirm == "" && !cv.picker.open {
		who := cv.name(cv.typingTo)
		if cv.typingTo == "all" {
			who = "BROADCAST"
		}
		prompt := truncVisible("→ "+who, w/2) + ": "
		n := w - visibleLen(prompt) - 1
		i := len(cv.input)
		for i > 0 && runeWidth(cv.input[i-1]) <= n {
			i--
			n -= runeWidth(cv.input[i])
		}
		lines[0] = cv.pal.strong(prompt) + string(cv.input[i:]) + "▏"
		y++
	}
	for _, a := range cv.actions() {
		if w < 48 {
			a.label = strings.Replace(a.label, "Ctrl+", "^", 1)
			a.label = strings.Replace(a.label, "sidebar", "side", 1)
			a.label = strings.Replace(a.label, "broadcast", "cast", 1)
			a.label = strings.Replace(a.label, "message", "msg", 1)
		}
		if y >= h {
			break
		}
		if visibleLen(lines[y])+len(a.label)+2 > w && lines[y] != "" {
			y++
			if y >= h {
				break
			}
		}
		x := visibleLen(lines[y]) + 2
		lines[y] += " " + a.label + " "
		if row == y && col >= x && col < x+len(a.label) && col <= w {
			return lines, a.key
		}
	}
	if cv.live != nil && y+1 < h && cv.confirm == "" && !cv.picker.open {
		lines[h-1] = cv.runningStats()
	}
	return lines, 0
}
func (cv *companyView) tabsAt(w, col int) (string, int) {
	var out string
	start := 1
	limit := maxInt(5, minInt(24, w-8))
	label := func(i int) string {
		id := cv.tabs[i]
		name := cv.name(id)
		prefix := " "
		if i != 0 {
			icon, _ := cv.status(id)
			prefix += icon + " "
		}
		name = truncVisible(name, limit-visibleLen(prefix)-1)
		if i == cv.index() && cv.focus != 2 {
			name = cv.pal.rev(name)
			prefix = ">" + prefix[1:]
		}
		return prefix + name + " "
	}
	if len(cv.tabs) == 0 {
		return "", -1
	}
	used := 7
	for i := cv.index(); i > 0; i-- {
		used += visibleLen(label(i))
		if used > w {
			start = i + 1
			break
		}
	}
	for i := 0; i < len(cv.tabs); i++ {
		if i != 0 && i < start {
			continue
		}
		l := label(i)
		x := visibleLen(out)
		if x+visibleLen(l) > w {
			break
		}
		out += l
		if col > x && col <= visibleLen(out) {
			return out, i
		}
	}
	return out, -1
}
func (cv *companyView) tabBar(w int) string { s, _ := cv.tabsAt(w, 0); return s }
func (cv *companyView) sideWidth() int {
	if !cv.sideOpen || cv.live == nil {
		return 0
	}
	if cv.width < 60 {
		if cv.focus == 2 {
			return cv.width - 1
		}
		return 0
	}
	return minInt(companySideW, cv.width/3)
}
func (cv *companyView) sideRows(w, h int) ([]string, []int) {
	title := fmt.Sprintf("Permissions (%d)", len(cv.perms))
	if cv.focus == 2 {
		title = cv.pal.rev("> " + title)
	}
	lines := []string{title}
	ids := []int{-1}
	if len(cv.perms) == 0 {
		return append(lines, "none pending"), append(ids, -1)
	}
	top := 0
	for i, pr := range cv.perms {
		l := pr.Agent + " · " + pr.Op
		if i == cv.sideSel {
			top = len(lines)
			l = cv.pal.warn("> " + l)
		}
		lines = append(lines, l)
		ids = append(ids, i)
		for _, s := range strings.Split(wrapVisible(pr.Target, w-2), "\n") {
			lines = append(lines, "  "+s)
			ids = append(ids, i)
		}
	}
	top = maxInt(1, minInt(top, len(lines)-h+1))
	return append(lines[:1], lines[top:]...), append(ids[:1], ids[top:]...)
}

// Pane rectangles relative to the body, zero based.
type companyRect struct{ x, y, w, h int }

func companyRects(w, h int, split bool) []companyRect {
	if !split {
		return []companyRect{{0, 0, w, h}}
	}
	if w < 40 && h >= 6 {
		a := (h - 1) / 2
		return []companyRect{{0, 0, w, a}, {0, a + 1, w, h - a - 1}}
	}
	a := w/2 - 1
	return []companyRect{{0, 0, a, h}, {a + 3, 0, w - a - 3, h}}
}
func (cv *companyView) paneLines(i, w, h int) []string {
	idx, m := cv.active, cv.scrollA
	if i == 1 {
		idx, m = cv.paneB, cv.scrollB
	}
	id := cv.tabs[idx]
	var out []string
	if cv.split && h >= 2 {
		mark := "  "
		if cv.focus == i {
			mark = "> "
		}
		head := fmt.Sprintf("%s%c: %s", mark, 'A'+i, cv.name(id))
		if cv.focus == i {
			head = cv.pal.rev(head)
		}
		out = append(out, head)
		h--
	}
	switch {
	case cv.picker.open && cv.pane() == i:
		lines := cv.picker.lines(w, h, cv.pal)
		lines[0] = cv.pal.dim(fmt.Sprintf("── outputs %d/%d · ↑/↓ or wheel pick", cv.picker.sel+1, len(cv.picker.entries)))
		return append(out, lines...)
	case id == companyGraphTab:
		return append(out, cv.graphLines(w, h)...)
	default:
		return append(out, cv.chatLinesFor(id, w, h, m[id])...)
	}
}
func (cv *companyView) bodyLines(w, h int) []string {
	if cv.split {
		return cv.splitLines(w, h)
	}
	return cv.paneLines(0, w, h)
}
func (cv *companyView) splitLines(w, h int) []string {
	rects := companyRects(w, h, true)
	a, b := rects[0], rects[1]
	left, right := cv.paneLines(0, a.w, a.h), cv.paneLines(1, b.w, b.h)
	if b.y > 0 {
		return append(append(left, cv.pal.dim(strings.Repeat("─", w))), right...)
	}
	for i := range left {
		left[i] = companyCell(left, i, a.w) + " │ " + companyCell(right, i, b.w)
	}
	return left
}

func (cv *companyView) mouseClick(col, row int) { cv.pointer(col, row, 0) }
func (cv *companyView) mouse(up bool, col, row int) {
	delta := 1
	if up {
		delta = -1
	}
	cv.pointer(col, row, delta)
}
func (cv *companyView) pointer(col, row, delta int) {
	w := cv.width - 1
	h := cv.rows - 5
	if col < 1 || col > w || row < 1 || row > cv.rows || w < 29 || h < 3 {
		return
	}
	if row > 2+h {
		if delta == 0 {
			_, key := cv.footer(w, 3, col, row-3-h)
			if key != 0 {
				cv.keyByte(key)
			}
		}
		return
	}
	if cv.confirm != "" {
		return
	}
	if cv.picker.open {
		if delta != 0 {
			cv.picker.move(delta)
		}
		return
	}
	if row == 2 {
		if delta == 0 {
			_, i := cv.tabsAt(w, col)
			cv.selectTab(i)
		}
		return
	}
	if row < 3 {
		return
	}
	sw := cv.sideWidth()
	y := row - 3
	if col > w-sw {
		if cv.focus != 2 {
			cv.sidebar()
		}
		_, ids := cv.sideRows(sw-2, h)
		if delta != 0 {
			cv.sideSel = maxInt(0, minInt(cv.sideSel+delta, len(cv.perms)-1))
		} else if y < len(ids) && ids[y] >= 0 {
			cv.sideSel = ids[y]
		}
		return
	}
	x := col - 3
	for i, r := range companyRects(w-sw-3, h, cv.split) {
		if x < r.x || x >= r.x+r.w || y < r.y || y >= r.y+r.h {
			continue
		}
		if cv.focus != i {
			cv.focusPane(i)
		}
		if delta != 0 {
			if delta < 0 {
				cv.escape("A")
			} else {
				cv.escape("B")
			}
			return
		}
		if cv.activeTab() != companyGraphTab {
			return
		}
		y -= r.y
		if cv.split {
			r.h--
			y--
		}
		treeW, _ := cv.graphColumns(r.w)
		if y >= 0 && x-r.x < treeW {
			idx := cv.graphVisibleRows(r.w, r.h)[y].index
			if idx >= 0 {
				cv.park()
				cv.graphSel = idx
				cv.openTab(cv.currentTarget())
			}
		}
		return
	}
}
