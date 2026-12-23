package tui

// Company surface (FR-21.6/7, v1.8.0): an alternate-screen UI like fullscreen
// that shows the whole company as a browsable graph plus one chat tab per
// agent. Chats open in tabs or side-by-side panes; the graph is a permanent
// tab; pending permission requests queue up in a right-hand sidebar the user
// navigates with arrows/Enter, shortcuts (a/l/d) or the mouse. Works on live
// runs (permissions actionable) and on saved history (view-only).

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/SeedHosein/nexuscode/internal/engine"
)

const (
	companyGraphTab = "graph"
	companySideW    = 36
)

var companyIcon = map[string]string{
	"pending": "◌", "working": "▶", "waiting": "⏳", "done": "✓", "failed": "✗", "stopped": "⏹",
}

// companyView is one company surface session.
type companyView struct {
	ui    *UI
	live  *engine.Company
	pal   palette
	st    engine.CompanyState
	width int
	rows  int

	tabs     []string // "graph" first, then node ids
	labels   map[string]string
	active   int
	split    bool
	paneB    int
	focus    int // 0 = pane A, 1 = pane B, 2 = sidebar
	sideOpen bool
	sideSel  int

	graphRows []graphRow
	graphSel  int

	scrollA map[string]int
	scrollB map[string]int

	perms    []engine.PermRequest
	running  bool
	log      []string
	chatFeed map[string][]engine.ChatLine
	pend     []byte
	mu       sync.Mutex
	quit     bool
}

type graphRow struct {
	id    string
	depth int
}

// companySurface runs the company UI; live may be nil (history browsing).
func (u *UI) companySurface(live *engine.Company, st engine.CompanyState) error {
	cv := &companyView{
		ui:       u,
		live:     live,
		pal:      detectPalette(),
		tabs:     []string{companyGraphTab},
		labels:   map[string]string{},
		scrollA:  map[string]int{},
		scrollB:  map[string]int{},
		sideOpen: live != nil,
		running:  live != nil,
	}
	cv.refresh(st)
	cv.openTab(st.Root)
	cv.active = 0 // start on the graph

	st2, err := rawOn(stdinFD())
	if err != nil {
		fmt.Println("raw mode unavailable:", err)
		return nil
	}
	defer rawOff(st2)
	fmt.Print("\x1b[?1049h\x1b[?25l")
	fmt.Print("\x1b[?1000h\x1b[?1006h")
	defer fmt.Print("\x1b[?1006l\x1b[?1000l")
	defer fmt.Print("\x1b[?25h\x1b[?1049l")
	if live != nil {
		cv.logf("company %s — live: the graph tab browses the org, Tab cycles chats, v splits, Ctrl+P permissions", st.ID)
	} else {
		cv.logf("company %s — history view (read-only)", st.ID)
	}

	winch, stopWinch := notifyWinch()
	defer stopWinch()
	keys, stopInput := terminalInput(os.Stdin)
	defer stopInput()
	tick := time.NewTicker(150 * time.Millisecond)
	defer tick.Stop()
	cv.render()
	for !cv.quit {
		select {
		case k, ok := <-keys:
			if !ok {
				cv.quit = true
				break
			}
			cv.key(k)
			cv.render()
		case <-winch:
			cv.resize()
			cv.render()
		case <-tick.C:
			cv.resize()
			if cv.live != nil {
				cv.refresh(cv.live.State())
			}
			cv.render()
		}
	}
	if cv.live != nil && cv.running {
		cv.stopLive()
	}
	return nil
}

// refresh re-snapshots live state and rebuilds the graph + tab labels.
func (cv *companyView) refresh(st engine.CompanyState) {
	cv.st = st
	if cv.live != nil {
		cv.chatFeed = cv.live.Chats()
		cv.perms = cv.live.PendingPerms()
		cv.running = !st.Done
	}
	cv.graphRows = buildGraphRows(&st)
	cv.labels = map[string]string{}
	for id, n := range st.Nodes {
		cv.labels[id] = fmt.Sprintf("%s %s", n.Name, n.Provider+"/"+n.Model)
	}
	// drop tabs of nodes that no longer exist, keep the graph first
	var tabs []string = []string{companyGraphTab}
	for _, t := range cv.tabs {
		if t == companyGraphTab {
			continue
		}
		if _, ok := st.Nodes[t]; ok {
			tabs = append(tabs, t)
		}
	}
	cv.tabs = tabs
	if cv.active >= len(cv.tabs) {
		cv.active = 0
	}
	if cv.paneB >= len(cv.tabs) {
		cv.paneB = 0
	}
}

func buildGraphRows(st *engine.CompanyState) []graphRow {
	var out []graphRow
	var walk func(id string, depth int)
	walk = func(id string, depth int) {
		out = append(out, graphRow{id: id, depth: depth})
		for _, kid := range orderChildren(st, id) {
			walk(kid, depth+1)
		}
	}
	if st.Root != "" {
		walk(st.Root, 0)
	}
	return out
}

func orderChildren(st *engine.CompanyState, id string) []string {
	var out []string
	for _, k := range st.Order {
		if n := st.Nodes[k]; n != nil && n.Parent == id {
			out = append(out, k)
		}
	}
	return out
}

func (cv *companyView) resize() {
	rows, cols, err := termSize(stdinFD())
	if err != nil || rows == 0 {
		rows, cols = 24, 80
	}
	cv.width, cv.rows = cols, rows
}

func (cv *companyView) logf(format string, args ...any) {
	cv.mu.Lock()
	cv.log = append(cv.log, "· "+fmt.Sprintf(format, args...))
	cv.mu.Unlock()
}

func (cv *companyView) openTab(id string) {
	if id == companyGraphTab {
		cv.active = 0
		return
	}
	if _, ok := cv.st.Nodes[id]; !ok {
		return
	}
	for i, t := range cv.tabs {
		if t == id {
			cv.active = i
			return
		}
	}
	cv.tabs = append(cv.tabs, id)
	cv.active = len(cv.tabs) - 1
}

func (cv *companyView) closeTab(i int) {
	if i <= 0 || i >= len(cv.tabs) { // graph tab is not closable
		return
	}
	cv.tabs = append(cv.tabs[:i], cv.tabs[i+1:]...)
	if cv.active >= len(cv.tabs) {
		cv.active = len(cv.tabs) - 1
	}
	if cv.split && cv.paneB >= len(cv.tabs) {
		cv.paneB = 0
		cv.split = false
	}
}

func (cv *companyView) stopLive() {
	if cv.live != nil {
		if u := cv.ui; u != nil && u.companyCancel != nil {
			u.companyCancel()
		}
		cv.running = false
	}
}

// --- key handling ---------------------------------------------------------------

func (cv *companyView) key(k []byte) {
	if len(cv.pend) > 0 {
		k = append(cv.pend, k...)
		cv.pend = nil
	}
	for i := 0; i < len(k); {
		b := k[i]
		if b == 27 {
			if i+2 < len(k) && (k[i+1] == '[' || k[i+1] == 'O') {
				c := k[i+2]
				switch c {
				case 'A', 'B', 'C', 'D':
					cv.escape(string(c))
					i += 3
					continue
				case '<': // SGR mouse
					end := -1
					for j := i + 3; j < len(k); j++ {
						if k[j] == 'M' || k[j] == 'm' {
							end = j
							break
						}
					}
					if end < 0 {
						cv.pend = append([]byte(nil), k[i:]...)
						i = len(k)
						break
					}
					if k[end] == 'M' {
						params := strings.Split(string(k[i+3:end]), ";")
						if len(params) == 3 {
							btn, col, row := params[0], atoiFS(params[1]), atoiFS(params[2])
							switch btn {
							case "64":
								cv.mouse(true, col, row)
							case "65":
								cv.mouse(false, col, row)
							default:
								cv.mouseClick(col, row)
							}
						}
					}
					i = end + 1
					continue
				case 'M': // legacy mouse
					if i+5 >= len(k) {
						cv.pend = append([]byte(nil), k[i:]...)
						i = len(k)
						break
					}
					switch k[i+3] - 32 {
					case 64:
						cv.mouse(true, atoiFS(string(k[i+4]-32)), 0)
					case 65:
						cv.mouse(false, atoiFS(string(k[i+4]-32)), 0)
					case 0, 1, 2:
						cv.mouseClick(atoiFS(string(k[i+5]-32)), 0)
					}
					i += 6
					continue
				}
				j := i + 2
				for j < len(k) && k[j] >= 0x30 && k[j] <= 0x3f {
					j++
				}
				if j < len(k) {
					j++
				}
				i = j
				continue
			}
			cv.keyByte(27)
			i++
			continue
		}
		if b >= 0x80 {
			need := utf8SeqLen(b)
			if i+need > len(k) {
				cv.pend = append([]byte(nil), k[i:]...)
				i = len(k)
				break
			}
			i += need
			continue
		}
		cv.keyByte(b)
		i++
	}
}

func (cv *companyView) keyByte(b byte) {
	switch b {
	case 3: // Ctrl+C: stop the live run / two-stage exit
		if cv.live != nil && cv.running {
			cv.stopLive()
			cv.logf("company stopped — nodes keep their partial reports")
			return
		}
		cv.quit = true
	case 16: // Ctrl+P: permission sidebar
		cv.sideOpen = !cv.sideOpen
		if cv.sideOpen {
			cv.focus = 2
		} else if cv.focus == 2 {
			cv.focus = 0
		}
	case 9: // Tab: cycle tabs (pane focus wins when split)
		if cv.split {
			if cv.focus == 0 {
				cv.focus = 1
			} else {
				cv.focus = 0
			}
			return
		}
		cv.active = (cv.active + 1) % len(cv.tabs)
	case 118: // v: toggle side-by-side split of the two most recent chats
		cv.split = !cv.split
		if cv.split {
			cv.paneB = cv.active
			if cv.active > 0 {
				cv.paneB = cv.active - 1
			}
		}
	case 'g':
		cv.active = 0
		cv.focus = 0
	case '1', '2', '3', '4', '5', '6', '7', '8', '9':
		idx := int(b - '1')
		if idx < len(cv.tabs) {
			cv.active = idx
			cv.focus = 0
		}
	case 'a', 'l', 'd':
		if cv.sideOpen && len(cv.perms) > 0 {
			decide := map[byte]string{'a': "approved", 'l': "always", 'd': "denied"}[b]
			if cv.sideSel < len(cv.perms) {
				cv.live.DecidePerm(cv.perms[cv.sideSel].ID, decide)
			}
			return
		}
		if b == 'a' { // accept a graph node's chat quickly
			if cv.tabs[cv.active] == companyGraphTab && len(cv.graphRows) > 0 {
				cv.openTab(cv.graphRows[minInt(cv.graphSel, len(cv.graphRows)-1)].id)
			}
		}
	case 13, 10: // Enter: open node from graph / approve permission
		if cv.sideOpen && cv.focus == 2 && len(cv.perms) > 0 && cv.live != nil {
			if cv.sideSel < len(cv.perms) {
				cv.live.DecidePerm(cv.perms[cv.sideSel].ID, "approved")
			}
			return
		}
		if cv.tabs[cv.active] == companyGraphTab && len(cv.graphRows) > 0 {
			cv.openTab(cv.graphRows[minInt(cv.graphSel, len(cv.graphRows)-1)].id)
		}
	case 'q', 4: // q / Ctrl+D: leave the company surface
		cv.quit = true
	case 127, 8: // backspace / Esc-ish: close the active chat tab
		cv.closeTab(cv.active)
	case 27:
		if cv.split {
			cv.split = false
			cv.focus = 0
		} else if cv.sideOpen {
			cv.sideOpen = false
		}
	}
}

func (cv *companyView) escape(seq string) {
	switch seq {
	case "A": // up
		if cv.sideOpen && cv.focus == 2 {
			if cv.sideSel > 0 {
				cv.sideSel--
			}
			return
		}
		if cv.tabs[cv.active] == companyGraphTab {
			if cv.graphSel > 0 {
				cv.graphSel--
			}
			return
		}
		cv.scrollActive(1)
	case "B": // down
		if cv.sideOpen && cv.focus == 2 {
			if cv.sideSel < len(cv.perms)-1 {
				cv.sideSel++
			}
			return
		}
		if cv.tabs[cv.active] == companyGraphTab {
			if cv.graphSel < len(cv.graphRows)-1 {
				cv.graphSel++
			}
			return
		}
		cv.scrollActive(-1)
	case "C", "D": // left/right: cycle tabs
		if seq == "C" {
			cv.active = (cv.active + 1) % len(cv.tabs)
		} else if cv.active > 0 {
			cv.active--
		}
	}
}

func (cv *companyView) activeTab() string { return cv.tabs[cv.active] }

func (cv *companyView) scrollActive(delta int) {
	id := cv.activeTab()
	if id == companyGraphTab {
		return
	}
	m := cv.scrollA
	if cv.focus == 1 && cv.split {
		m = cv.scrollB
		id = cv.tabs[cv.paneB]
	}
	cur := m[id]
	cur += delta
	if cur < 0 {
		cur = 0
	}
	m[id] = cur
}

// mouse: wheel scrolls, clicks pick tabs / graph rows / sidebar rows.
func (cv *companyView) mouse(up bool, col, row int) {
	if up {
		if cv.tabs[cv.active] == companyGraphTab && cv.focus != 2 {
			if cv.graphSel > 0 {
				cv.graphSel--
			}
			return
		}
		cv.scrollActive(3)
		return
	}
	if cv.tabs[cv.active] == companyGraphTab && cv.focus != 2 {
		if cv.graphSel < len(cv.graphRows)-1 {
			cv.graphSel++
		}
		return
	}
	cv.scrollActive(-3)
}

// mouseClick handles button-down clicks (SGR with 'm' handled as press here).
func (cv *companyView) mouseClick(col, row int) {
	// tab bar sits on screen row 2 (1-based): click selects a tab
	if row == 2 {
		x := 1
		for i := range cv.tabs {
			label := cv.tabLabel(i)
			w := utf8.RuneCountInString(label) + 2
			if col >= x && col < x+w {
				cv.active = i
				cv.focus = 0
				return
			}
			x += w
		}
	}
	// sidebar rows
	if cv.sideOpen && col > cv.width-companySideW {
		rel := row - 4
		if rel >= 0 && rel < len(cv.perms) {
			cv.sideSel = rel
			cv.focus = 2
		}
		return
	}
	// graph rows: open the clicked node's chat
	if cv.tabs[cv.active] == companyGraphTab {
		if cv.width < 30 || cv.rows < 8 {
			return
		}
		sideW := 0
		if cv.sideOpen && cv.live != nil {
			sideW = minInt(companySideW, (cv.width-1)/3)
		}
		visible := cv.graphVisibleRows(cv.width-1-sideW-3, cv.rows-5)
		rel := row - 3 // body begins immediately below identity and tabs
		if rel >= 0 && rel < len(visible) && visible[rel].index >= 0 {
			cv.graphSel = visible[rel].index
			cv.openTab(cv.graphRows[cv.graphSel].id)
		}
		return
	}
	// chat area: focus the clicked pane
	if cv.split && col > cv.width/2 {
		cv.focus = 1
	} else {
		cv.focus = 0
	}
}

func (cv *companyView) tabLabel(i int) string {
	if cv.tabs[i] == companyGraphTab {
		return "graph"
	}
	if n := cv.st.Nodes[cv.tabs[i]]; n != nil {
		return companyIcon[n.Status] + " " + n.Name
	}
	return "?"
}

// --- rendering -----------------------------------------------------------------

// render paints the whole company frame.
func (cv *companyView) render() {
	cv.mu.Lock()
	defer cv.mu.Unlock()
	if cv.width < 30 || cv.rows < 8 {
		return
	}
	usable := cv.width - 1
	p := cv.pal
	var b writer
	b.WriteString2("\x1b[H\x1b[2J")

	sideW := 0
	if cv.sideOpen && cv.live != nil {
		sideW = minInt(companySideW, usable/3)
	}

	// Identity and task are separated from the navigation strip.
	headL := " n  nexuscode  /  Company"
	b.WriteString2(p.bar(fitLeftRight(headL, cv.headerStats(), usable)), "\r\n")
	b.WriteString2("\x1b[K", cv.tabBar(usable), "\r\n")
	bodyRows := cv.rows - 5
	chatW := usable - sideW
	body := cv.bodyLines(chatW-3, bodyRows)
	side := cv.sidebarLines(sideW-2, bodyRows)
	for r := 0; r < bodyRows; r++ {
		if sideW > 0 {
			b.WriteString2(" ", sideCell(side, r, sideW-2), p.dim("│"))
		}
		b.WriteString2("  ", companyCell(body, r, chatW-3), " ", "\x1b[K\r\n")
	}
	b.WriteString2(p.dim(truncVisible(" "+cv.st.Task, usable)), "\x1b[K\r\n")
	b.WriteString2(p.dim(truncVisible(" "+cv.runningStats(), usable)), "\x1b[K\r\n")
	hint := "Tab tabs · Enter open · q back"
	if usable >= 76 {
		hint = "Tab tabs · ←/→ switch · Enter open · v split · ↑/↓ scroll · q back"
	}
	if cv.live != nil && usable >= 100 {
		hint += " · Ctrl+P permissions"
	}
	if cv.sideOpen && cv.focus == 2 {
		hint = "↑/↓ pick · a approve · l always · d deny · Ctrl+P close"
	}
	if cv.split && chatW-3 < 78 && cv.focus != 2 {
		hint = "Tab focus pane · v unsplit · ↑/↓ scroll · q back"
	}
	b.WriteString2(p.dim(truncVisible(" "+hint, usable)), "\x1b[K")
	fmt.Print(b.String())
}

func (cv *companyView) headerStats() string {
	if cv.live == nil {
		return "history — read-only "
	}
	work, wait, done := 0, 0, 0
	for _, n := range cv.st.Nodes {
		switch n.Status {
		case "working":
			work++
		case "waiting":
			wait++
		case "done", "failed", "stopped":
			done++
		}
	}
	max := "∞"
	if cv.st.MaxParallel > 0 {
		max = fmt.Sprint(cv.st.MaxParallel)
	}
	return fmt.Sprintf("running %d/%s · waiting %d · done %d/%d · %s", work, max, wait, done, len(cv.st.Nodes), orDash(cv.st.RootAgent))
}

func (cv *companyView) runningStats() string {
	if cv.live == nil {
		return "company history"
	}
	pend := len(cv.perms)
	if pend > 0 {
		return fmt.Sprintf("%d permission request(s) waiting", pend)
	}
	return "company " + cv.st.ID
}

// tabBar renders the tab strip; the graph tab is always first and permanent.
func (cv *companyView) tabBar(w int) string {
	p := cv.pal
	var out strings.Builder
	x := 0
	for i, t := range cv.tabs {
		label := " " + cv.tabLabel(i) + " "
		styled := label
		if i == cv.active && (cv.focus == 0 || !cv.split) {
			styled = p.rev(label)
		} else if i == cv.active && cv.split && cv.focus == 1 {
			styled = label
		}
		if t == companyGraphTab {
			styled = p.accent(label)
			if i == cv.active {
				styled = p.rev(label)
			}
		}
		out.WriteString(styled)
		x += utf8.RuneCountInString(label)
		if x > w-10 {
			out.WriteString("…")
			break
		}
	}
	return out.String()
}

// bodyLines renders the active tab (graph tree, chat, or split panes).
func (cv *companyView) bodyLines(w, rows int) []string {
	if cv.split && cv.tabs[cv.active] != companyGraphTab {
		if w < 78 {
			id := cv.tabs[cv.active]
			off := cv.scrollA[id]
			if cv.focus == 1 {
				id = cv.tabs[cv.paneB]
				off = cv.scrollB[id]
			}
			return cv.chatLinesFor(id, w, rows, off)
		}
		return cv.splitLines(w, rows)
	}
	id := cv.tabs[cv.active]
	if id == companyGraphTab {
		return cv.graphLines(w, rows)
	}
	return cv.chatLinesFor(id, w, rows, cv.scrollA[id])
}

func (cv *companyView) splitLines(w, rows int) []string {
	half := w / 2
	left := cv.chatLinesFor(cv.tabs[cv.active], half-1, rows, cv.scrollA[cv.tabs[cv.active]])
	right := cv.chatLinesFor(cv.tabs[cv.paneB], w-half-2, rows, cv.scrollB[cv.tabs[cv.paneB]])
	out := make([]string, 0, rows)
	for r := 0; r < rows; r++ {
		l := sideCell(left, r, half-1)
		rr := sideCell(right, r, w-half-2)
		sep := "│"
		out = append(out, l+" "+sep+" "+rr)
	}
	return out
}

// graphDisplayRow keeps hit-testing attached to the actual rendered row.
// Non-node content (logs, spacing, hints) always has index -1.
type graphDisplayRow struct {
	text  string
	index int
}

// graphLines renders the same viewport used by mouse hit-testing.
func (cv *companyView) graphLines(w, rows int) []string {
	var lines []string
	for _, row := range cv.graphVisibleRows(w, rows) {
		lines = append(lines, row.text)
	}
	return lines
}

func (cv *companyView) graphVisibleRows(w, rows int) []graphDisplayRow {
	if rows <= 0 {
		return nil
	}
	p := cv.pal
	var lines []graphDisplayRow
	appendLine := func(text string, index int) {
		for _, line := range strings.Split(wrapVisible(truncVisible(text, w), w), "\n") {
			lines = append(lines, graphDisplayRow{text: line, index: index})
		}
	}
	for _, l := range cv.log {
		appendLine(p.dim(l), -1)
	}
	appendLine("", -1)
	selected := len(lines)
	for i, r := range cv.graphRows {
		n := cv.st.Nodes[r.id]
		if n == nil {
			continue
		}
		icon := companyIcon[n.Status]
		branch := "├─"
		line := fmt.Sprintf("%s%s%s %s · %s [%s/%s] · %s", strings.Repeat("  ", r.depth), branch+" ", icon, n.Name, n.Agent, n.Provider, n.Model, n.Status)
		if n.Tokens > 0 {
			line += fmt.Sprintf(" · %d tok", n.Tokens)
		}
		if n.Summary != "" && (n.Status == "done" || n.Status == "failed") {
			line += " · " + firstLineStr(n.Summary)
		}
		if i == cv.graphSel && cv.focus != 2 {
			line = p.rev(line)
		} else {
			switch n.Status {
			case "working":
				line = p.ok(line)
			case "failed":
				line = p.err(line)
			case "waiting":
				line = p.warn(line)
			}
		}
		if i == cv.graphSel {
			selected = len(lines)
		}
		appendLine(line, i)
	}
	appendLine("", -1)
	appendLine(p.dim(glyphs.bullet+"Enter opens the agent's chat; chats stack up as tabs (v = side-by-side)."), -1)
	if len(lines) > rows {
		// Window around the selected node, not the tail of the organization.
		top := maxInt(0, selected-rows/2)
		top = minInt(top, len(lines)-rows)
		lines = lines[top : top+rows]
	}
	for len(lines) < rows {
		lines = append(lines, graphDisplayRow{index: -1})
	}
	return lines
}

// chatLinesFor renders one agent's chat: live feed rows when the run is
// active, the persisted transcript for history.
func (cv *companyView) chatLinesFor(id string, w, rows, scroll int) []string {
	p := cv.pal
	var lines []string
	n := cv.st.Nodes[id]
	if n == nil {
		lines = append(lines, p.dim("(node gone)"))
		return padTo(lines, rows)
	}
	head := fmt.Sprintf("%s %s — %s [%s/%s]", companyIcon[n.Status], n.Name, n.Agent, n.Provider, n.Model)
	lines = append(lines, p.accent(p.bold(head)))
	// History uses the persisted conversation, not the ephemeral live feed.
	// Keep brief/report fallbacks for older or partially saved runs, but do
	// not repeat them when they are already present in the transcript.
	history := cv.live == nil && len(n.Messages) > 0
	briefShown, reportShown := false, false
	if history {
		for _, m := range n.Messages {
			if m.Role == "user" && strings.TrimSpace(m.Content) == strings.TrimSpace(n.Instruction) {
				briefShown = true
			}
			if m.Role == "assistant" && strings.TrimSpace(toolSpanRe.ReplaceAllString(m.Content, "")) == strings.TrimSpace(n.Summary) {
				reportShown = true
			}
		}
	}
	if !briefShown {
		lines = append(lines, p.dim("▼ brief: "+oneLine(n.Instruction)))
	}
	if history {
		for _, m := range n.Messages {
			text := m.Content
			switch m.Role {
			case "user":
				text = p.warn("▼ " + text)
			case "assistant":
				text = strings.TrimSpace(toolSpanRe.ReplaceAllString(text, ""))
			case "tool":
				text = p.dim("→ " + text)
			default:
				continue // system prompts are not chat rows
			}
			if strings.TrimSpace(text) != "" {
				lines = append(lines, strings.Split(text, "\n")...)
			}
		}
	}
	if cv.live != nil && len(cv.chatFeed[id]) > 0 {
		for _, l := range cv.chatFeed[id] {
			switch l.Kind {
			case "reply":
				for _, seg := range strings.Split(l.Text, "\n") {
					lines = append(lines, seg)
				}
			case "tool":
				lines = append(lines, p.dim(l.Text))
			case "note":
				lines = append(lines, p.phase(oneLine(l.Text)))
			}
		}
	}
	if n.Summary != "" && !reportShown {
		lines = append(lines, p.ok("✓ report: "+oneLine(n.Summary)))
	}
	// scroll offset: 0 = pinned to the newest rows
	wrapped := []string{}
	for _, l := range lines {
		wrapped = append(wrapped, strings.Split(wrapVisible(l, w), "\n")...)
	}
	if scroll > 0 && len(wrapped) > rows {
		off := scroll
		if off > len(wrapped)-rows {
			off = len(wrapped) - rows
		}
		wrapped = wrapped[:len(wrapped)-off]
	}
	if len(wrapped) > rows {
		wrapped = wrapped[len(wrapped)-rows:]
	}
	return padTo(wrapped, rows)
}

// sidebarLines renders the permission queue (live runs).
func (cv *companyView) sidebarLines(w, rows int) []string {
	p := cv.pal
	var lines []string
	lines = append(lines, p.warn(p.bold(" PERMISSIONS")))
	if cv.live == nil {
		lines = append(lines, p.dim(" (no live run)"))
		return padTo(lines, rows)
	}
	if len(cv.perms) == 0 {
		lines = append(lines, p.dim(" (none pending)"))
		return padTo(lines, rows)
	}
	for i, pr := range cv.perms {
		row := fmt.Sprintf(" %s wants %s", pr.Agent, pr.Op)
		if i == cv.sideSel && cv.focus == 2 {
			row = p.rev(row)
		} else {
			row = p.warn(row)
		}
		lines = append(lines, row)
		for _, seg := range strings.Split(wrapVisible(pr.Target, w-4), "\n") {
			lines = append(lines, "   "+seg)
		}
		if i == cv.sideSel && cv.focus == 2 {
			lines = append(lines, p.dim("  [a] approve  [l] always  [d] deny"))
		}
	}
	lines = append(lines, p.dim(" ↑/↓ pick · Enter approve · l always · d deny · click a row"))
	return padTo(lines, rows)
}

func padTo(lines []string, rows int) []string {
	for len(lines) < rows {
		lines = append(lines, "")
	}
	if len(lines) > rows {
		return lines[len(lines)-rows:]
	}
	return lines
}

func oneLine(s string) string {
	s = strings.ReplaceAll(s, "\n", " ")
	if len(s) > 120 {
		return s[:120] + "…"
	}
	return s
}

func firstLineStr(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return oneLine(s[:i])
	}
	return oneLine(s)
}

// companyCell is chatCell for the company body (no per-row styling pass —
// rows are already styled).
func companyCell(lines []string, r, w int) string {
	l := ""
	if r < len(lines) {
		l = lines[r]
	}
	lw := visibleLen(l)
	if lw > w {
		return truncVisible(l, w)
	}
	return l + strings.Repeat(" ", w-lw)
}
