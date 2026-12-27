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
	"pending": "◌", "working": "▶", "waiting": "⏳", "done": "✓", "failed": "✗", "stopped": "⏹", "paused": "⏸",
}

// companyView is one company surface session.
type companyView struct {
	diff           frameDiff
	paintedRunning bool
	paintedTab     string
	paintedSplit   bool
	ui             *UI
	live           *engine.Company
	pal            palette
	st             engine.CompanyState
	width          int
	rows           int

	tabs       []string // "graph" first, then node ids
	rootOpened bool
	active     int
	split      bool
	paneB      int
	focus      int // 0 = pane A, 1 = pane B, 2 = sidebar
	sideOpen   bool
	sideSel    int
	previous   int
	confirm    string
	drafts     map[string][]rune

	graphRows []graphRow
	graphSel  int

	scrollA map[string]int
	scrollB map[string]int

	perms    []engine.PermRequest
	running  bool
	log      []string
	chatFeed map[string][]engine.ChatLine
	pend     []byte
	pasting  bool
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
		ui:   u,
		live: live,
		pal:  detectPalette(),
		tabs: []string{companyGraphTab},

		scrollA:  map[string]int{},
		scrollB:  map[string]int{},
		sideOpen: false,
		running:  live != nil,
	}
	cv.resize()
	cv.refresh(st)

	st2, err := rawOn(stdinFD())
	if err != nil {
		fmt.Println("raw mode unavailable:", err)
		return nil
	}
	defer rawOff(st2)
	fmt.Print("\x1b[?1049h\x1b[?25l")
	fmt.Print("\x1b[?1000h\x1b[?1006h\x1b[?2004h")
	defer fmt.Print("\x1b[?1006l\x1b[?2004l\x1b[?1000l")
	defer fmt.Print("\x1b[?25h\x1b[?1049l")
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
	if cv.live != nil {
		cv.stopLive()
	}
	return nil
}

// refresh re-snapshots live state and rebuilds the graph + tab labels.
func (cv *companyView) refresh(st engine.CompanyState) {
	cv.st = st
	if cv.live != nil {
		cv.chatFeed = cv.live.Chats()

		askID := ""
		if cv.sideSel < len(cv.perms) {
			askID = cv.perms[cv.sideSel].ID
		}
		cv.perms = cv.live.PendingPerms()
		cv.sideSel = 0
		for i, p := range cv.perms {
			if p.ID == askID {
				cv.sideSel = i
				break
			}
		}
		if cv.focus == 2 && askID != "" && (len(cv.perms) == 0 || cv.perms[cv.sideSel].ID != askID) {
			cv.focusPane(cv.previous)
		}
		cv.running = !st.Done
		cv.rememberDetail(cv.chatFeed)
	}
	selected := ""
	if cv.graphSel < len(cv.graphRows) {
		selected = cv.graphRows[cv.graphSel].id
	}
	cv.graphRows = buildGraphRows(&st)
	cv.graphSel = 0
	for i, row := range cv.graphRows {
		if row.id == selected {
			cv.graphSel = i
			break
		}
	}
	if !cv.rootOpened && st.Nodes[st.Root] != nil {
		cv.rootOpened = true
		found := false
		for _, id := range cv.tabs {
			if id == st.Root {
				found = true
			}
		}
		if !found {
			cv.tabs = append(cv.tabs, st.Root)
		}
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
	cv.log = []string{"· " + fmt.Sprintf(format, args...)}
	cv.mu.Unlock()
}

func (cv *companyView) stopLive() {
	if cv.live != nil {
		// Resumed turns may outlive the launch context. Only a confirmed
		// exit (or lost terminal) reaches this whole-company shutdown.
		if root := cv.live.State().Root; root != "" {
			_ = cv.live.StopNode(root)
		}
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
		if b == 27 && i+1 < len(k) && k[i+1] == '[' {
			if i+6 <= len(k) && (string(k[i:i+6]) == "\x1b[200~" || string(k[i:i+6]) == "\x1b[201~") {
				cv.pasting = k[i+4] == '0'
				i += 6
				continue
			}
			if i+6 > len(k) && (strings.HasPrefix("\x1b[201~", string(k[i:])) || strings.HasPrefix("\x1b[200~", string(k[i:]))) {
				cv.pend = append([]byte(nil), k[i:]...)
				return
			}
		}
		if cv.pasting && b < 128 {
			if cv.typing && !cv.picker.open && cv.confirm == "" {
				if b == 10 || b == 13 {
					b = ' '
				}
				if b >= 32 && b < 127 {
					cv.input = append(cv.input, rune(b))
				}
			}
			i++
			continue
		}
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
							case "0":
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
					col, row := int(k[i+4])-32, int(k[i+5])-32
					switch k[i+3] - 32 {
					case 64, 65:
						cv.mouse(k[i+3] == 96, col, row)
					case 0:
						cv.mouseClick(col, row)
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
			if cv.typing && cv.confirm == "" && !cv.picker.open {
				cv.input = append(cv.input, r)
			}
			i += need
			continue
		}
		cv.keyByte(b)
		i++
	}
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
	cv.input = cv.drafts[target]
	delete(cv.drafts, target)
	cv.typingTo = target
}

func (cv *companyView) deliver() {
	draft := cv.input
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
		if n == 0 {
			cv.input, cv.typing = draft, true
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
		cv.input, cv.typing = draft, true
		cv.logf("%s between steps — retry with Enter", target)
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
	if cv.confirm != "" {
		return
	}
	if seq == "C" || seq == "D" {
		if cv.focus != 2 {
			delta := 1
			if seq == "D" {
				delta = -1
			}
			cv.selectTab((cv.index() + delta + len(cv.tabs)) % len(cv.tabs))
		}
		return
	}
	delta := 1
	if seq == "5~" || seq == "6~" {
		delta = 8
	}
	if seq == "A" || seq == "5~" {
		delta = -delta
	}
	if cv.focus == 2 {
		cv.sideSel = maxInt(0, minInt(cv.sideSel+delta, len(cv.perms)-1))
		return
	}
	if cv.activeTab() == companyGraphTab {
		cv.park()
		cv.graphSel = maxInt(0, minInt(cv.graphSel+delta, len(cv.graphRows)-1))
		return
	}
	cv.scrollActive(-delta)
}
func (cv *companyView) scrollActive(delta int) {
	id := cv.activeTab()
	if id == companyGraphTab {
		return
	}
	if cv.scrollA == nil {
		cv.scrollA = map[string]int{}
		cv.scrollB = map[string]int{}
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

// --- rendering -----------------------------------------------------------------

// render paints the whole company frame.
func (cv *companyView) render() {
	cv.mu.Lock()
	defer cv.mu.Unlock()
	if cv.width < 12 || cv.rows < 4 {
		return
	}
	// Live engine events can also reach the classic terminal writer and
	// scroll rows behind the cache. Re-anchor on completion and pane changes
	// without erasing the screen or repainting idle ticks.
	tab := cv.activeTab()
	if cv.live != nil && (cv.paintedRunning != cv.running || cv.paintedTab != tab || cv.paintedSplit != cv.split) {
		cv.diff.lines = nil
	}
	cv.paintedRunning, cv.paintedTab, cv.paintedSplit = cv.running, tab, cv.split
	usable := cv.width - 1
	if cv.width < 30 || cv.rows < 8 {
		fmt.Print(cv.diff.paint(cv.renderMini(usable), cv.width, cv.rows))
		return
	}
	p := cv.pal
	var b writer
	b.WriteString2("\x1b[H\x1b[2J")

	sideW := cv.sideWidth()
	chatW := usable - sideW
	runID := companyRowText.Replace(orDash(cv.st.ID))
	if cv.st.ID == "" {
		if cv.live != nil {
			runID = "live"
		} else {
			runID = "saved"
		}
	}
	title := p.bar(" n  nexuscode") + p.dim("  /  Company  ·  ") + p.strong(truncVisible(runID, 28))
	stats := cv.headerStats()
	if usable < 90 {
		title = p.bar(" n  Company")
	}
	b.WriteString2(companyHeaderLine(title, stats, usable), "\r\n", cv.tabBar(usable), "\x1b[K\r\n")
	bodyRows := cv.rows - 5
	var body, side []string
	if chatW > 0 {
		body = cv.bodyLines(chatW-3, bodyRows)
	}
	if sideW > 0 {
		side, _ = cv.sideRows(sideW-2, bodyRows)
	}
	for r := 0; r < bodyRows; r++ {
		if chatW > 0 {
			b.WriteString2("  ", companyCell(body, r, chatW-3), " ")
		}
		if sideW > 0 {
			b.WriteString2(p.dim("│"), " ", companyCell(side, r, sideW-2))
		}
		b.WriteString2("\x1b[K\r\n")
	}
	footer, _ := cv.footer(usable, 3, 0, -1)
	for i, l := range footer {
		if i > 0 {
			b.WriteString2("\r\n")
		}
		b.WriteString2(truncVisible(l, usable), "\x1b[K")
	}
	fmt.Print(cv.diff.paint(b.String(), cv.width, cv.rows))
}

func (cv *companyView) headerStats() string {
	p := cv.pal
	counts := map[string]int{}
	tokens := 0
	for _, n := range cv.st.Nodes {
		counts[n.Status]++
		tokens += n.Tokens
	}
	var parts []string
	sep := p.dim(" · ")
	if cv.live == nil {
		parts = append(parts, p.dim("read-only"))
	} else {
		if len(cv.perms) > 0 {
			word := "approvals"
			if len(cv.perms) == 1 {
				word = "approval"
			}
			parts = append(parts, p.warn(fmt.Sprintf("⚠ %d %s", len(cv.perms), word)))
		}
		root := cv.st.Nodes[cv.st.Root]
		switch {
		case cv.running && (root == nil || root.Status != "stopped"):
			max := "∞"
			if cv.st.MaxParallel > 0 {
				max = fmt.Sprint(cv.st.MaxParallel)
			}
			parts = append(parts, fmt.Sprintf("running %d/%s", counts["working"], max))
		case cv.running:
			parts = append(parts, p.dim("idle"))
		case counts["paused"] == 0:
			parts = append(parts, p.dim("finished"))
		}
	}
	if counts["paused"] > 0 {
		parts = append(parts, p.warn(fmt.Sprintf("paused %d", counts["paused"])))
	}
	if counts["waiting"] > 0 {
		parts = append(parts, fmt.Sprintf("waiting %d", counts["waiting"]))
	}
	if counts["done"] > 0 {
		parts = append(parts, p.ok(fmt.Sprintf("done %d", counts["done"])))
	}
	if counts["failed"] > 0 {
		parts = append(parts, p.err(fmt.Sprintf("failed %d", counts["failed"])))
	}
	if counts["stopped"] > 0 {
		parts = append(parts, p.dim(fmt.Sprintf("stopped %d", counts["stopped"])))
	}
	if len(cv.st.Nodes) > 0 {
		if cv.width >= 90 {
			parts = append(parts, fmt.Sprintf("%d agents", len(cv.st.Nodes)))
		}
	}
	if tokens > 0 && cv.width >= 90 {
		parts = append(parts, p.dim(companyTokenCount(tokens)))
	}
	return strings.Join(parts, sep)
}

func (cv *companyView) runningStats() string {
	p := cv.pal
	if cv.live == nil {
		return p.dim(" company history · read-only")
	}
	if len(cv.perms) > 0 {
		word := "approvals"
		if len(cv.perms) == 1 {
			word = "approval"
		}
		return p.warn(fmt.Sprintf(" ⚠ %d %s pending — Ctrl+B to review", len(cv.perms), word))
	}
	root := cv.st.Nodes[cv.st.Root]
	if !cv.running || (root != nil && root.Status == "stopped") {
		if cv.st.Paused() {
			return p.warn(" Recovery paused — select a paused agent and press i to resume")
		}
		if cv.st.Done {
			return p.dim(" Company finished — Ctrl+Q to quit")
		}
		return p.accent(" Root idle — i messages the selected agent")
	}
	if len(cv.log) > 0 {
		return p.dim(" " + companyRowText.Replace(cv.log[len(cv.log)-1]))
	}
	return p.dim(" " + oneLine(cv.st.Task))
}

// renderMini keeps the company usable on very narrow or short terminals
// instead of rendering nothing at all: identity, transcript/picker, hint.
func (cv *companyView) renderMini(usable int) string {
	p := cv.pal
	var b writer
	b.WriteString2("\x1b[H\x1b[2J")
	b.WriteString2(p.bar(fitLeftRight(" n  nexuscode  /  Company", companyRowText.Replace(orDash(cv.st.ID)), usable)), "\x1b[K\r\n")
	bodyRows := cv.rows - 2
	if bodyRows < 1 {
		bodyRows = 1
	}
	var body []string
	if cv.focus == 2 {
		body, _ = cv.sideRows(usable-1, bodyRows)
	} else {
		body = cv.bodyLines(usable-1, bodyRows)
	}
	for r := 0; r < bodyRows; r++ {
		b.WriteString2(" ", companyCell(body, r, usable-1), "\x1b[K\r\n")
	}
	footer, _ := cv.footer(usable, 1, 0, -1)
	b.WriteString2(truncVisible(footer[0], usable), "\x1b[K")
	return b.String()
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

// graphColumns splits the graph pane into the agent tree and a selected-agent
// inspector when the pane is wide enough to make the inspector useful.
func (cv *companyView) graphColumns(w int) (treeW, inspW int) {
	if len(cv.graphRows) == 0 || w < 96 || cv.rows < 12 {
		return w, 0
	}
	inspW = w * 36 / 100
	if inspW < 34 {
		inspW = 34
	}
	if inspW > 46 {
		inspW = 46
	}
	treeW = w - inspW - 3
	if treeW < 48 {
		return w, 0
	}
	return treeW, inspW
}

func (cv *companyView) graphVisibleRows(w, rows int) []graphDisplayRow {
	if rows <= 0 {
		return nil
	}
	p := cv.pal
	treeW, inspW := cv.graphColumns(w)
	var tree []graphDisplayRow
	add := func(text string, idx int) {
		for _, l := range strings.Split(wrapVisible(truncVisible(text, treeW), treeW), "\n") {
			tree = append(tree, graphDisplayRow{text: l, index: idx})
		}
	}
	if len(cv.graphRows) == 0 {
		msg := "No company agents yet — waiting for the first hire…"
		if cv.live == nil {
			msg = "No agents in this company history."
		}
		add("", -1)
		add(p.dim(msg), -1)
		if strings.TrimSpace(cv.st.Task) != "" {
			add("", -1)
			add(p.dim("task · "+oneLine(cv.st.Task)), -1)
		}
		return padGraphRows(tree, rows)
	}
	lastChild := map[string]string{}
	for _, row := range cv.graphRows {
		if n := cv.st.Nodes[row.id]; n != nil {
			lastChild[n.Parent] = row.id
		}
	}
	lastAt := map[int]bool{}
	selected := 0
	for i, r := range cv.graphRows {
		n := cv.st.Nodes[r.id]
		if n == nil {
			continue
		}
		prefix := ""
		for d := 1; d <= r.depth; d++ {
			switch {
			case d < r.depth && lastAt[d]:
				prefix += "   "
			case d < r.depth:
				prefix += "│  "
			case lastChild[n.Parent] == r.id:
				prefix += "└─ "
			default:
				prefix += "├─ "
			}
		}
		lastAt[r.depth] = lastChild[n.Parent] == r.id

		icon, statusLabel := cv.status(r.id)
		marker, markerPlain := "  ", 2
		selectedRow := i == cv.graphSel && cv.focus != 2 && cv.activeTab() == companyGraphTab
		if selectedRow {
			marker = p.accent("▌ ")
		}
		name := companyRowText.Replace(n.Name)
		short := companyShortStatus(statusLabel)
		rightStyled := companyStatusStyle(p, short)
		rightPlain := short
		if tok := companyTokenCount(n.Tokens); tok != "" {
			rightStyled = p.dim(tok) + "  " + rightStyled
			rightPlain = tok + "  " + short
		}
		meta := ""
		if n.Agent != "" || n.Model != "" {
			m := n.Agent
			if model := companyShortModel(n.Provider, n.Model); model != "" {
				if m != "" {
					m += " · "
				}
				m += model
			}
			if m != "" {
				meta = "  " + companyRowText.Replace(m)
			}
		}
		baseLen := markerPlain + visibleLen(prefix) + 2 // icon + space
		nameRoom := treeW - baseLen - visibleLen(rightPlain) - 1
		// Drop secondary columns before truncating the agent name.
		if visibleLen(meta) > nameRoom-visibleLen(name) {
			meta = ""
		}
		if nameRoom < 6 {
			rightStyled, rightPlain = companyStatusStyle(p, short), short
			nameRoom = treeW - baseLen - visibleLen(short) - 1
		}
		name = truncVisible(name, maxInt(6, nameRoom))
		line := marker + p.dim(prefix) + icon + " "
		if statusLabel == "failed" {
			line += p.err(p.bold(name))
		} else {
			line += p.bold(name)
		}
		line += p.dim(meta)
		gap := treeW - baseLen - visibleLen(name) - visibleLen(meta) - visibleLen(rightPlain)
		if gap < 1 {
			gap = 1
		}
		line += strings.Repeat(" ", gap) + rightStyled
		if i == cv.graphSel {
			selected = len(tree)
		}
		add(line, i)
	}
	// Window around the selected row, never the tail of the organization.
	if len(tree) > rows {
		top := maxInt(0, selected-rows/2)
		top = minInt(top, len(tree)-rows)
		tree = tree[top : top+rows]
	}
	tree = padGraphRows(tree, rows)
	if inspW == 0 {
		return tree
	}
	id := cv.st.Root
	if cv.graphSel >= 0 && cv.graphSel < len(cv.graphRows) {
		id = cv.graphRows[cv.graphSel].id
	}
	insp := cv.graphInspector(id, inspW, rows)
	texts := make([]string, rows)
	for r := range texts {
		texts[r] = tree[r].text
	}
	out := make([]graphDisplayRow, rows)
	for r := 0; r < rows; r++ {
		out[r] = graphDisplayRow{
			text:  companyCell(texts, r, treeW) + " " + p.dim("│") + " " + companyCell(insp, r, inspW),
			index: tree[r].index,
		}
	}
	return out
}

func padGraphRows(rows []graphDisplayRow, n int) []graphDisplayRow {
	for len(rows) < n {
		rows = append(rows, graphDisplayRow{index: -1})
	}
	if len(rows) > n {
		rows = rows[:n]
	}
	return rows
}

// graphInspector renders the selected agent's full brief, report or error so
// the graph does not have to squeeze them into truncated one-liners.
func (cv *companyView) graphInspector(id string, w, rows int) []string {
	p := cv.pal
	n := cv.st.Nodes[id]
	if n == nil {
		return padTo([]string{p.dim("Select an agent to inspect.")}, rows)
	}
	icon, label := cv.status(id)
	var lines []string
	lines = append(lines, icon+" "+p.bold(truncVisible(companyRowText.Replace(n.Name), w-2)))
	lines = append(lines, companyStatusStyle(p, label))
	var meta []string
	if n.Agent != "" {
		meta = append(meta, n.Agent)
	}
	if n.Provider != "" || n.Model != "" {
		meta = append(meta, strings.Trim(strings.TrimSpace(n.Provider)+"/"+strings.TrimSpace(n.Model), "/"))
	}
	if len(meta) > 0 {
		lines = append(lines, wrapAll(p.dim(companyRowText.Replace(strings.Join(meta, " · "))), w)...)
	}
	var info []string
	if n.Tokens > 0 {
		info = append(info, companyTokenCount(n.Tokens))
	}
	if n.Depth > 0 || n.Parent != "" {
		info = append(info, fmt.Sprintf("depth %d", n.Depth))
	}
	if kids := orderChildren(&cv.st, id); len(kids) > 0 {
		info = append(info, fmt.Sprintf("%d children", len(kids)))
	}
	if len(info) > 0 {
		lines = append(lines, wrapAll(p.dim(strings.Join(info, " · ")), w)...)
	}
	section := func(title, text string, style func(string) string) {
		if strings.TrimSpace(text) == "" {
			return
		}
		lines = append(lines, "")
		lines = append(lines, style(title))
		for _, l := range strings.Split(wrap(companyRowText.Replace(text), w), "\n") {
			lines = append(lines, l)
		}
	}
	if label == "permission" {
		section("APPROVAL", "Waiting for your approval — open the sidebar with Ctrl+B.", p.phase)
	}
	if n.Status == "paused" {
		section("RECOVERY", n.Err, p.warn)
	} else {
		section("ERROR", n.Err, p.err)
	}
	section("REPORT", n.Summary, p.ok)
	section("BRIEF", n.Instruction, p.dim)
	if cv.live != nil && len(cv.chatFeed[id]) > 0 {
		last := cv.chatFeed[id][len(cv.chatFeed[id])-1]
		section("LATEST", oneLine(last.Text), p.dim)
	}
	if len(lines) > rows {
		lines = lines[:rows]
		if rows > 0 {
			lines[rows-1] = p.dim("…")
		}
	}
	return padTo(lines, rows)
}

// parentLabel names a parent sender without the redundant "parent · parent".
func (cv *companyView) parentLabel(author, self string) string {
	author = strings.TrimSpace(author)
	if author == "" || author == "parent" || author == self {
		return "parent"
	}
	return "parent · " + author
}

func (cv *companyView) chatLinesFor(id string, w, rows, scroll int) []string {
	p := cv.pal
	n := cv.st.Nodes[id]
	if n == nil {
		return padTo([]string{p.dim("(node gone)")}, rows)
	}
	if w < 8 {
		w = 8
	}
	icon, label := cv.status(id)
	headParts := []string{icon + " " + p.accent(p.bold(companyRowText.Replace(n.Name)))}
	if n.Agent != "" {
		headParts = append(headParts, p.dim(n.Agent))
	}
	if route := strings.Trim(strings.TrimSpace(n.Provider)+"/"+strings.TrimSpace(n.Model), "/"); route != "" {
		headParts = append(headParts, p.dim(route))
	}
	if n.Tokens > 0 {
		headParts = append(headParts, p.dim(companyTokenCount(n.Tokens)))
	}
	headParts = append(headParts, companyStatusStyle(p, label))
	head := companyRowText.Replace(strings.Join(headParts, p.dim(" · ")))

	// History uses the persisted conversation, not the ephemeral live feed.
	// Keep brief/report fallbacks for older or partially saved runs, but do
	// not repeat them when they already appear in the transcript or feed.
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
	} else {
		for _, l := range cv.chatFeed[id] {
			t := strings.TrimSpace(l.Text)
			if t == "" {
				continue
			}
			switch l.Kind {
			case "parent", "user", "steer", "brief":
				if t == strings.TrimSpace(n.Instruction) {
					briefShown = true
				}
			case "reply":
				if t == strings.TrimSpace(n.Summary) {
					reportShown = true
				}
			}
		}
	}

	body := []string{}
	appendMsg := func(badge, text string) {
		text = strings.ReplaceAll(text, "\r\n", "\n")
		for i, seg := range strings.Split(text, "\n") {
			seg = companyRowText.Replace(seg)
			if i == 0 {
				body = append(body, companyRowText.Replace(badge)+seg)
			} else {
				body = append(body, "  "+seg)
			}
		}
	}
	if !briefShown && strings.TrimSpace(n.Instruction) != "" {
		appendMsg(p.dim("▼ brief: "), n.Instruction)
	}
	if history {
		for _, m := range n.Messages {
			if strings.TrimSpace(m.Content) == "" {
				continue
			}
			switch m.Role {
			case "user":
				label, badge := "user", p.warn
				if m.Origin == "parent" {
					label, badge = cv.parentLabel(m.Agent, ""), p.phase
				} else if m.Origin == "steer" {
					label = "user · steering"
				}
				appendMsg(badge("["+label+"] "), m.Content)
			case "assistant":
				appendMsg(p.accent("[agent"+agentSuffix(n.Name)+"] "), strings.TrimSpace(toolSpanRe.ReplaceAllString(m.Content, "")))
			case "tool":
				appendMsg(p.dim("→ [tool] "), m.Content)
			}
		}
	}
	if cv.live != nil {
		for _, l := range cv.chatFeed[id] {
			author := l.Author
			if author == "" && (l.Kind == "reply" || l.Kind == "steer") {
				author = n.Name
			}
			switch l.Kind {
			case "reply":
				appendMsg(p.accent("[agent"+agentSuffix(author)+"] "), l.Text)
			case "steer":
				appendMsg(p.ok("[agent · steering"+agentSuffix(author)+"] "), l.Text)
			case "user":
				appendMsg(p.warn("[user · steering] "), l.Text)
			case "parent":
				appendMsg(p.phase("["+cv.parentLabel(l.Author, n.Name)+"] "), l.Text)
			case "tool":
				appendMsg(p.dim("[tool"+agentSuffix(author)+"] "), l.Text)
			case "note":
				appendMsg(p.phase("[system] "), l.Text)
			default:
				appendMsg(p.dim("["+l.Kind+"] "), l.Text)
			}
		}
	}
	if n.Summary != "" && !reportShown {
		appendMsg(p.ok("✓ report: "), n.Summary)
	}
	if n.Status == "paused" {
		appendMsg(p.warn("⏸ paused: "), n.Err)
	} else if n.Err != "" {
		appendMsg(p.err("✗ error: "), n.Err)
	}
	if len(body) == 0 {
		body = append(body, p.dim("No activity yet — this agent has not replied."))
	}
	if rows < 2 {
		return padTo([]string{truncVisible(head, w)}, rows)
	}

	bodyRows := rows - 1
	var wrapped []string
	for _, l := range body {
		wrapped = append(wrapped, strings.Split(wrapVisible(l, w), "\n")...)
	}
	maxOff := maxInt(0, len(wrapped)-bodyRows)
	off := minInt(maxInt(0, scroll), maxOff)
	end := len(wrapped) - off
	if end > len(wrapped) {
		end = len(wrapped)
	}
	start := maxInt(0, end-bodyRows)
	tag := ""
	if start > 0 {
		tag = "  " + p.dim(fmt.Sprintf("↑ %d earlier", start))
	}
	out := []string{truncVisible(head+tag, w)}
	out = append(out, wrapped[start:end]...)
	return padTo(out, rows)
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

// Keep each layout cell on one physical row, including pasted metadata.
var companyRowText = strings.NewReplacer("\r\n", " ", "\r", " ", "\n", " ", "\x09", " ")

func oneLine(s string) string {
	s = companyRowText.Replace(s)
	if len(s) > 120 {
		end := 120
		for end > 0 && !utf8.RuneStart(s[end]) {
			end--
		}
		return s[:end] + "…"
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
		l = companyRowText.Replace(lines[r])
	}
	lw := visibleLen(l)
	if lw > w {
		l = truncVisible(l, w)
		if strings.Contains(l, "\x1b[") {
			l += "\x1b[0m"
		}
		lw = visibleLen(l)
	}
	return l + strings.Repeat(" ", w-lw)
}
