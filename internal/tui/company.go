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
	// inline prompt and expandable output
	typing     bool
	input      []rune
	typingTo   string
	detail     string
	detailName string
	detailOpen bool
	picker     outputPicker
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
		cv.rememberDetail(cv.chatFeed)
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
				case '5', '6': // PageUp / PageDown
					if i+3 < len(k) && k[i+3] == '~' {
						if c == '5' {
							cv.escape("5~")
						} else {
							cv.escape("6~")
						}
						i += 4
						continue
					}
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
			r, _ := utf8.DecodeRune(k[i : i+need])
			if cv.typing {
				cv.input = append(cv.input, r)
			}
			i += need
			continue
		}
		cv.keyByte(b)
		i++
	}
}

func (cv *companyView) keyByte(b byte) {
	if cv.picker.open {
		switch b {
		case 5, 3, 27: // Ctrl+E / Ctrl+C: return to the normal view
			cv.closePicker()
			return
		case 21: // Ctrl+U: scroll full output up
			cv.picker.scrollText(-8)
			return
		case 4: // Ctrl+D: scroll full output down
			cv.picker.scrollText(8)
			return
		case 13, 10: // Enter stays in the picker until Ctrl+E/Ctrl+C
			return
		default:
			return
		}
	}
	if cv.typing {
		switch b {
		case 27:
			cv.typing, cv.input = false, nil
		case 13, 10:
			cv.sendInput()
		case 127, 8:
			if n := len(cv.input); n > 0 {
				cv.input = cv.input[:n-1]
			}
		case 3:
			cv.typing, cv.input = false, nil
		default:
			if b >= 32 {
				cv.input = append(cv.input, rune(b))
			}
		}
		return
	}
	switch b {
	case 5: // Ctrl+E: toggle latest tool/subagent output
		cv.toggleDetail()
		return
	case 'i', 'm': // message the active/selected agent
		if cv.live != nil {
			cv.beginTyping(cv.currentTarget())
		} else {
			cv.logf("history is read-only — run /company \"task\" to start a live company")
		}
	case 'b': // broadcast to every active agent (or continue root when done)
		if cv.live != nil {
			cv.beginTyping("all")
		} else {
			cv.logf("history is read-only — run /company \"task\" to start a live company")
		}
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
		if cv.detailOpen {
			cv.detailOpen = false
		} else if cv.split {
			cv.split = false
			cv.focus = 0
		} else if cv.sideOpen {
			cv.sideOpen = false
		}
	}
}

func (cv *companyView) currentTarget() string {
	if cv.split && cv.focus == 1 && len(cv.tabs) > 0 {
		if id := cv.tabs[minInt(cv.paneB, len(cv.tabs)-1)]; id != companyGraphTab {
			return id
		}
	}
	if id := cv.activeTab(); id != companyGraphTab {
		return id
	}
	if len(cv.graphRows) > 0 {
		return cv.graphRows[minInt(cv.graphSel, len(cv.graphRows)-1)].id
	}
	return cv.st.Root
}

func (cv *companyView) beginTyping(target string) {
	if target == "" {
		cv.logf("no company node selected")
		return
	}
	if target != "all" {
		if cv.st.Nodes[target] == nil {
			cv.logf("company node not found")
			return
		}
	}
	cv.typing = true
	cv.input = nil
	cv.typingTo = target
}

func (cv *companyView) sendInput() {
	text := strings.TrimSpace(string(cv.input))
	target := cv.typingTo
	cv.typing, cv.input = false, nil
	if text == "/config sources" {
		cv.picker.show([]outputEntry{{Label: "Config sources", Body: cv.ui.a.Cfg.Sources()}})
		return
	}
	if text == "" || cv.live == nil {
		return
	}
	if target == "all" {
		n := cv.live.Broadcast(text)
		if n == 0 && cv.st.Root != "" && cv.live.Steer(cv.st.Root, text) {
			n = 1
		}
		if n == 0 {
			cv.logf("no active agent accepted the broadcast — try again during the next step")
		} else {
			cv.logf("broadcast delivered to %d agent(s)", n)
		}
		return
	}
	if cv.live.Steer(target, text) {
		name := target
		if n := cv.st.Nodes[target]; n != nil {
			name = n.Name
		}
		cv.logf("message delivered to %s — live steering or resumed chat", name)
	} else {
		cv.logf("%s is between steps — press i and send again in a moment", target)
	}
}

func (cv *companyView) closePicker() {
	cv.picker.close()
	cv.detailOpen = false
}

func (cv *companyView) toggleDetail() {
	if cv.picker.open {
		cv.closePicker()
		return
	}
	id := cv.currentTarget()
	entries := chatOutputEntries(cv.chatFeed[id])
	if len(entries) == 0 && cv.live != nil {
		chats := cv.live.Chats()
		entries = chatOutputEntries(chats[id])
	}
	if len(entries) == 0 {
		cv.logf("no messages or tool outputs captured yet")
		return
	}
	cv.picker.show(entries)
	cv.detailOpen = true
	last := entries[len(entries)-1]
	cv.detail = last.Body
	cv.detailName = last.Label
}

// rememberDetail keeps the newest tool output for the Ctrl+E overlay.
func (cv *companyView) rememberDetail(feed map[string][]engine.ChatLine) {
	id := cv.currentTarget()
	for i := len(feed[id]) - 1; i >= 0; i-- {
		if feed[id][i].Detail != "" {
			if cv.detailOpen {
				return // keep what the user is currently reading
			}
			cv.detail = feed[id][i].Detail
			cv.detailName = feed[id][i].Author
			return
		}
	}
}

func (cv *companyView) escape(seq string) {
	if cv.picker.open {
		switch seq {
		case "A":
			cv.picker.move(-1)
		case "B":
			cv.picker.move(1)
		case "5~":
			cv.picker.scrollText(-8)
		case "6~":
			cv.picker.scrollText(8)
		}
		return
	}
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
	if cv.picker.open {
		if up {
			cv.picker.move(-1)
		} else {
			cv.picker.move(1)
		}
		return
	}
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
	if cv.width < 30 || cv.rows < 8 || cv.picker.open {
		return
	}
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
	sideW := 0
	if cv.sideOpen && cv.live != nil && cv.width-1 >= 72 {
		sideW = minInt(companySideW, (cv.width-1)/3)
	}
	if sideW > 0 && col > cv.width-sideW {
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
	if cv.width < 12 || cv.rows < 4 {
		return
	}
	usable := cv.width - 1
	if cv.width < 30 || cv.rows < 8 {
		fmt.Print(cv.renderMini(usable))
		return
	}
	p := cv.pal
	var b writer
	b.WriteString2("\x1b[H\x1b[2J")

	sideW := 0
	if cv.sideOpen && cv.live != nil && usable >= 72 {
		sideW = minInt(companySideW, usable/3)
	}

	// Identity and task are separated from the navigation strip.
	headL := " n  nexuscode  /  Company"
	b.WriteString2(p.bar(fitLeftRight(headL, cv.headerStats(), usable)), "\r\n")
	b.WriteString2("\x1b[K", cv.tabBar(usable), "\r\n")
	bodyRows := cv.rows - 5
	chatW := usable - sideW
	var body []string
	if cv.picker.open {
		body = cv.picker.lines(chatW-3, bodyRows, cv.pal)
	} else {
		body = cv.bodyLines(chatW-3, bodyRows)
	}
	side := cv.sidebarLines(sideW-2, bodyRows)
	for r := 0; r < bodyRows; r++ {
		if sideW > 0 {
			b.WriteString2(" ", sideCell(side, r, sideW-2), p.dim("│"))
		}
		b.WriteString2("  ", companyCell(body, r, chatW-3), " ", "\x1b[K\r\n")
	}
	b.WriteString2(p.dim(truncVisible(" "+cv.st.Task, usable)), "\x1b[K\r\n")
	b.WriteString2(p.dim(truncVisible(" "+cv.runningStats(), usable)), "\x1b[K\r\n")
	hint := "Tab tabs · i message · b broadcast · Ctrl+E output · q back"
	if usable >= 76 {
		hint = "Tab tabs · ←/→ switch · Enter open · v split · i message · b broadcast · Ctrl+E output · q back"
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
	if cv.typing {
		who := cv.typingTo
		if who == "all" {
			who = "all active (or root)"
		} else if n := cv.st.Nodes[who]; n != nil {
			who = n.Name
		}
		prompt := " msg → " + who + ": "
		in := string(cv.input)
		for visibleLen(in) > usable-visibleLen(prompt)-1 {
			_, n := utf8.DecodeRuneInString(in)
			in = in[n:]
		}
		b.WriteString2(p.strong(truncVisible(prompt, usable)), in, "\x1b[K")
	} else {
		b.WriteString2(p.dim(truncVisible(" "+hint, usable)), "\x1b[K")
	}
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
	if !cv.running {
		return "company " + cv.st.ID + " · ready for follow-up — i message · b broadcast · Ctrl+E output"
	}
	return "company " + cv.st.ID + " · running — i message · b broadcast · Ctrl+E output"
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

// detailLines renders the expandable tool/subagent output overlay.
func (cv *companyView) detailLines(w, rows int) []string {
	if w < 10 || rows < 1 {
		return nil
	}
	out := []string{"── " + cv.detailName + " output · Ctrl+E to close ──"}
	for _, l := range strings.Split(cv.detail, "\n") {
		out = append(out, strings.Split(wrapVisible(l, w), "\n")...)
	}
	if len(out) > rows {
		out = out[:rows]
	}
	return padTo(out, rows)
}

// renderMini keeps the company usable on very narrow or short terminals
// instead of rendering nothing at all: identity, transcript/picker, hint.
func (cv *companyView) renderMini(usable int) string {
	p := cv.pal
	var b writer
	b.WriteString2("\x1b[H\x1b[2J")
	b.WriteString2(p.bar(fitLeftRight(" n  nexuscode  /  Company", orDash(cv.st.ID), usable)), "\x1b[K\r\n")
	bodyRows := cv.rows - 2
	if bodyRows < 1 {
		bodyRows = 1
	}
	var body []string
	if cv.picker.open {
		body = cv.picker.lines(usable-1, bodyRows, cv.pal)
	} else {
		body = cv.bodyLines(usable-1, bodyRows)
	}
	for r := 0; r < bodyRows; r++ {
		b.WriteString2(" ", companyCell(body, r, usable-1), "\x1b[K\r\n")
	}
	hint := "Tab i b Ctrl+E q"
	if cv.picker.open {
		hint = "↑/↓ pick PgUp/PgDn scroll Ctrl+E close"
	} else if cv.typing {
		hint = "msg → " + cv.typingTo + ": " + string(cv.input)
	}
	b.WriteString2(p.dim(truncVisible(" "+hint, usable)), "\x1b[K")
	return b.String()
}

// bodyLines renders the active tab (graph tree, chat, or split panes).
func (cv *companyView) bodyLines(w, rows int) []string {
	if cv.picker.open {
		if cv.split && cv.tabs[cv.active] != companyGraphTab {
			return cv.splitLines(w, rows)
		}
		return cv.picker.lines(w, rows, cv.pal)
	}
	if cv.split && cv.tabs[cv.active] != companyGraphTab {
		return cv.splitLines(w, rows)
	}
	id := cv.tabs[cv.active]
	if id == companyGraphTab {
		return cv.graphLines(w, rows)
	}
	return cv.chatLinesFor(id, w, rows, cv.scrollA[id])
}

func (cv *companyView) splitLines(w, rows int) []string {
	paneLines := func(tabID string, pw, ph int, left bool) []string {
		showingPicker := cv.picker.open && ((left && cv.focus != 1) || (!left && cv.focus == 1))
		if showingPicker {
			return cv.picker.lines(pw, ph, cv.pal)
		}
		if tabID == companyGraphTab {
			return cv.graphLines(pw, ph)
		}
		m := cv.scrollA
		if !left {
			m = cv.scrollB
		}
		return cv.chatLinesFor(tabID, pw, ph, m[tabID])
	}
	// Very narrow terminals stack the split vertically so both panes keep a
	// readable width; each pane still owns its own tab/picker independently.
	if w < 40 && rows >= 6 {
		topRows := (rows - 1) / 2
		botRows := rows - 1 - topRows
		leftTab := cv.tabs[cv.active]
		rightTab := cv.tabs[minInt(cv.paneB, len(cv.tabs)-1)]
		out := paneLines(leftTab, w, topRows, true)
		out = append(out, cv.pal.dim(strings.Repeat("─", maxInt(0, w))))
		out = append(out, paneLines(rightTab, w, botRows, false)...)
		return out
	}
	half := w / 2
	leftTab := cv.tabs[cv.active]
	rightTab := cv.tabs[minInt(cv.paneB, len(cv.tabs)-1)]
	left := paneLines(leftTab, maxInt(8, half-1), rows, true)
	right := paneLines(rightTab, maxInt(1, w-half-2), rows, false)
	out := make([]string, 0, rows)
	for r := 0; r < rows; r++ {
		l := sideCell(left, r, maxInt(8, half-1))
		rr := sideCell(right, r, maxInt(1, w-half-2))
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
				label := "[user]"
				if m.Origin == "steer" {
					label = "[user · steering]"
				} else if m.Origin == "parent" {
					label = "[parent" + agentSuffix(m.Agent) + "]"
				}
				text = p.warn("▼ " + label + " " + text)
			case "assistant":
				text = p.accent("[agent"+agentSuffix(n.Name)+"] ") + strings.TrimSpace(toolSpanRe.ReplaceAllString(text, ""))
			case "tool":
				text = p.dim("→ [tool] " + text)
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
			author := l.Author
			if author == "" {
				author = n.Name
			}
			badge := "[agent" + agentSuffix(author) + "] "
			switch l.Kind {
			case "reply":
				for i, seg := range strings.Split(l.Text, "\n") {
					if i == 0 {
						lines = append(lines, p.accent(badge)+seg)
					} else {
						lines = append(lines, seg)
					}
				}
			case "steer":
				for i, seg := range strings.Split(l.Text, "\n") {
					if i == 0 {
						lines = append(lines, p.ok("[agent · steering"+agentSuffix(author)+"] ")+seg)
					} else {
						lines = append(lines, seg)
					}
				}
			case "user":
				lines = append(lines, p.warn("[user · steering] "+oneLine(l.Text)))
			case "parent":
				lines = append(lines, p.phase("[parent"+agentSuffix(l.Author)+"] "+oneLine(l.Text)))
			case "tool":
				lines = append(lines, p.dim("[tool"+agentSuffix(l.Author)+"] "+oneLine(l.Text)))
			case "note":
				lines = append(lines, p.phase("[system] "+oneLine(l.Text)))
			default:
				lines = append(lines, p.dim("["+l.Kind+"] "+oneLine(l.Text)))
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
