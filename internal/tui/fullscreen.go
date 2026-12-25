package tui

// Fullscreen v2 (FR-14.3): alternate-screen UI with status bar, scrollback,
// inline input, collapsible sidebar (Ctrl+B) with SESSIONS / PROVIDERS /
// MODELS / AGENTS / SKILLS / PLUGINS / FILES panels, and the menu overlay
// (Ctrl+O). Model discovery loads in the background, never blocking the UI
// (FR-4.4, NFR-2).
//
// Rendering notes: every row is composed from plain, ANSI-free cell strings
// (truncated to their cell width BEFORE any styling is applied) with a single
// erase-to-end-of-line after the row content, so styling can never leak into
// the neighbouring column or get cut mid-sequence. The input supports the
// shared slash-command autocomplete popup (↑/↓ navigate, Tab/Enter accept)
// and ↑/↓ history when the popup is closed; Tab moves focus between the
// input and the sidebar.

import (
	"context"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/SeedHosein/nexuscode/internal/engine"
	"github.com/SeedHosein/nexuscode/internal/session"
)

type fsState struct {
	ws                          *fsWorkspace
	pending                     *fsPermission
	unseen                      bool
	askMu, eventMu              sync.Mutex
	sessionIDs                  []string
	modelGen, bodyRows          int
	ui                          *UI
	log                         []string
	input                       []rune
	history                     []string
	histIdx                     int
	historyDraft                string
	sidebar                     bool
	panel                       int
	sel                         int
	focus                       int // 0 = input, 1 = sidebar
	menuOpen                    bool
	menuSel                     int
	running                     bool
	streaming                   bool               // last log line is being streamed into
	pend                        []byte             // partial UTF-8 rune waiting for the rest
	turnCancel                  context.CancelFunc // active agent turn (Ctrl+C stops it)
	exitArmed                   bool               // two-stage Ctrl+C exit window
	pal                         palette            // detected color capability (truecolor/ANSI-16/off)
	mu                          sync.Mutex
	panels                      []string
	models                      []string // async-loaded model list
	sugg                        []slashCmd
	sugOpen                     bool
	sugSel                      int
	q                           compQuery // what the input is completing right now
	chatOff                     int       // mouse-wheel scrollback: 0 = pinned to the bottom
	itemRow, itemTop, itemCount int       // first rendered row (1-based), list offset and visible count
	lastSideW                   int       // rendered sidebar width (wheel hit-testing)
	// company tabs (FR-21.6): main chat + graph + one tab per agent chat
	coLive     *engine.Company
	coState    *engine.CompanyState
	coTabs     []string
	coTab      int // 0 = main chat, 1 = graph, 2.. = node chats
	coGraphSel int
	coGraphIDs []string
	coScroll   map[string]int
	width      int
	height     int
	// live steering and expandable output overlay
	turnEng    *engine.Engine
	detail     string
	detailName string
	detailOpen bool
	picker     outputPicker
}

const (
	focusInput   = 0
	focusSidebar = 1
	sideMaxW     = 30
	popupMaxRows = 7
)

var panelNames = []string{"SESSIONS", "PROVIDERS", "MODELS", "AGENTS", "SKILLS", "PLUGINS", "FILES"}

var menuCategories = []string{"sessions", "providers", "models", "agents", "skills", "config", "plugins", "stats", "files", "New tab   Ctrl+T", "Close tab   Ctrl+W", "Reopen   Ctrl+R", "Split / merge   Ctrl+S", "Switch focus   Ctrl+F", "Next tab   Ctrl+N", "Stop task   Ctrl+C", "Sidebar   Ctrl+B", "Company views   Ctrl+G", "Outputs   Ctrl+E", "Quit   Ctrl+Q"}

// fullscreen runs the alternate-screen UI; degrades to classic when raw mode
// is unavailable (unsupported platform / piped stdin).
func (u *UI) fullscreen() error {
	if !isTTY(os.Stdin) {
		fmt.Println("fullscreen needs a terminal; falling back to classic mode")
		return u.classic()
	}
	st, err := rawOn(stdinFD())
	if err != nil {
		fmt.Println("raw mode unavailable:", err, "— falling back to classic mode")
		return u.classic()
	}
	defer rawOff(st)

	w := newWorkspace(u)
	defer func() {
		w.shutdown()
		// Run prints a resume hint and chains /company through its original UI.
		if v := w.active.ui; v != u {
			u.a, u.sess, u.store = v.a, v.sess, v.store
			u.provider, u.model, u.agent, u.mode = v.provider, v.model, v.agent, v.mode
			u.companyTask = v.companyTask
			u.render = u.renderClassic
		}
	}()
	s := w.active
	s.resize()
	fmt.Print("\x1b[?1049h\x1b[?25l")   // alt screen + hide cursor
	fmt.Print("\x1b[?1000h\x1b[?1006h") // mouse wheel tracking (SGR mode)
	defer fmt.Print("\x1b[?1006l\x1b[?1000l")
	defer fmt.Print("\x1b[?25h\x1b[?1049l")
	winch, stopWinch := notifyWinch()
	defer stopWinch()

	keys, stopInput := terminalInput(os.Stdin)
	defer stopInput()

	tick := time.NewTicker(120 * time.Millisecond)
	defer tick.Stop()
	s.render()
	for s.running {
		select {
		case k, ok := <-keys:
			if !ok {
				return nil
			}
			// A standalone Escape and a fragmented CSI prefix are identical
			// until the next read. Give the input pump a short grace period.
			if len(k) > 0 && k[len(k)-1] == 27 {
				select {
				case more := <-keys:
					k = append(k, more...)
				case <-time.After(30 * time.Millisecond):
				}
			}
			s.key(k)
			s = w.active
			s.render()
		case event := <-w.events:
			event()
			s.render()
		case <-winch:
			s.resize()
			s.render()
		case <-tick.C:
			// poll the size too: not every terminal delivers SIGWINCH (Windows
			// conpty, some multiplexers) — the ioctl is cheap and the render
			// loop repaints anyway
			s.resize()
			s.companyRefresh()
			s.render()
		}
	}
	return nil
}

// toolSpanRe strips raw <tool> protocol spans from transcript messages so the
// loaded history shows only readable prose (the →/← tool lines report calls).
var toolSpanRe = regexp.MustCompile(`(?s)<tool>.*?</tool>`)

// loadTranscript seeds the chat panel with the current session's recent
// messages, so the fullscreen surface opens as a readable conversation instead
// of an empty screen.
func (s *fsState) loadTranscript() {
	s.ui.mu.Lock()
	msgs := append([]session.Message(nil), s.ui.sess.Messages...)
	s.ui.mu.Unlock()
	n := len(msgs)
	start := maxInt(0, n-40)
	for _, m := range msgs[start:] {
		content := toolSpanRe.ReplaceAllString(m.Content, "")
		content = strings.TrimSpace(content)
		if content == "" {
			continue
		}
		if m.Role == "user" {
			s.logLine(glyphs.prompt + strings.ReplaceAll(content, "\n", " "))
		} else {
			for _, l := range strings.Split(content, "\n") {
				if strings.TrimSpace(l) != "" {
					s.logLine(l)
				}
			}
		}
	}
	if n > 0 {
		s.logLine(glyphs.bullet + "transcript of session " + s.ui.sess.ID + " loaded (" + fmt.Sprint(n) + " messages)")
	}
}

func appVersion() string { return appVersionStr }

func (s *fsState) resize() {
	rows, cols, err := termSize(stdinFD())
	if err != nil || rows == 0 {
		rows, cols = 24, 80
	}
	s.height, s.width = rows, cols
}

func (s *fsState) logf(format string, args ...any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.log = append(s.log, fmt.Sprintf(format, args...))
	s.streaming = false
}

func (s *fsState) logLine(line string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.log = append(s.log, line)
	s.streaming = false
}

// loadModels fetches the provider model list in the background (FR-4.4).
func (s *fsState) loadModels() {
	cfg := s.ui.a.Cfg
	provider := cfg.Providers[s.ui.provider]
	s.mu.Lock()
	s.models = nil
	s.modelGen++
	gen := s.modelGen
	s.mu.Unlock()
	go func() {
		ctx, cancel := contextWithTimeout()
		defer cancel()
		models, err := providerModels(ctx, provider)
		s.mu.Lock()
		defer s.mu.Unlock()
		if gen != s.modelGen {
			return
		}
		if err != nil {
			s.models = []string{"(unavailable: " + err.Error() + ")"}
			return
		}
		s.models = models
	}()
}

// --- palette -----------------------------------------------------------------
//
// The frame is styled through this small palette so the UI is colored on every
// terminal: truecolor when COLORTERM announces it, base ANSI-16 otherwise (the
// dim attribute and reverse video render on VTE/Konole/xterm/Termux alike), and
// plain text under NO_COLOR. Every row is measured as plain text first and
// styled afterwards, so the profile can never corrupt the layout.

type palette struct {
	on bool
	tc bool
}

func detectPalette() palette {
	if os.Getenv("NO_COLOR") != "" {
		return palette{}
	}
	ct := strings.ToLower(os.Getenv("COLORTERM"))
	tc := ct == "truecolor" || ct == "24bit" || strings.Contains(strings.ToLower(os.Getenv("TERM")), "truecolor")
	return palette{on: true, tc: tc}
}

func (p palette) wrap(code, s string) string {
	if !p.on || s == "" {
		return s
	}
	return "\x1b[" + code + "m" + s + "\x1b[0m"
}

func (p palette) accent(s string) string {
	if p.tc {
		return p.wrap("38;2;52;211;153", s)
	}
	return p.wrap("36", s)
}
func (p palette) ok(s string) string {
	if p.tc {
		return p.wrap("38;2;134;239;172", s)
	}
	return p.wrap("32", s)
}
func (p palette) warn(s string) string {
	if p.tc {
		return p.wrap("38;2;251;191;36", s)
	}
	return p.wrap("33", s)
}
func (p palette) err(s string) string {
	if p.tc {
		return p.wrap("38;2;248;113;113", s)
	}
	return p.wrap("31", s)
}
func (p palette) phase(s string) string {
	if p.tc {
		return p.wrap("38;2;196;181;253", s)
	}
	return p.wrap("35", s)
}
func (p palette) dim(s string) string    { return p.wrap("2", s) }
func (p palette) bold(s string) string   { return p.wrap("1", s) }
func (p palette) strong(s string) string { return p.wrap("36;1", s) }
func (p palette) rev(s string) string    { return p.wrap("7", s) }

// bar gives identity emphasis without a full-width reversed-color band.
func (p palette) bar(s string) string {
	return p.bold(s)
}

// frame composition -------------------------------------------------------------

// render paints the whole frame: colored header bar, sidebar + chat panels
// drawn with box borders, a colored status bar and the input row. All widths
// come from the live terminal size, so a resize re-lays-out the next frame.
func (s *fsState) render() {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, cols := s.height, s.width
	if rows < 4 || cols < 12 {
		return
	}
	usable := cols - 1 // keep the last column free so cells never wrap
	p := s.pal
	var b writer
	b.WriteString2("\x1b[H\x1b[2J") // home + clear: each frame repaints fully

	mode := s.ui.mode
	if mode == "" {
		mode = s.ui.sess.Mode
	}

	// A quiet identity row, an open transcript, and a dedicated composer.
	headL := " n  nexuscode  /  " + orDash(s.ui.sess.Name)
	headR := "Ctrl+B sidebar · Ctrl+O menu "
	if s.menuOpen || s.picker.open {
		headR = ""
	}
	if headR != "" && usable > visibleLen(headR)+4 {
		headL = truncVisible(headL, usable-visibleLen(headR)-1)
	}
	if s.ws != nil {
		b.WriteString2(s.ws.header(usable), "\r\n")
	} else {
		b.WriteString2(p.bar(fitLeftRight(headL, headR, usable)), "\r\n")
	}
	// Short terminals retain transcript, status and editing; drop decorative
	// rows before taking space from the body. Input stays on rows-1.
	showSection, showRule := rows >= 6, rows >= 7
	bodyRows := rows - 4 // identity, status, input, hints
	if showSection {
		bodyRows--
	}
	if showRule {
		bodyRows--
	}
	sideW := 0
	if s.sidebar && usable >= 79 {
		sideW = minInt(sideMaxW, usable/3)
	}
	drawer := sideW == 0 && s.focus == focusSidebar && !s.menuOpen && !s.picker.open
	if drawer {
		sideW = usable
	}
	chatW := usable - sideW
	s.lastSideW = sideW
	title := " Conversation"
	if s.chatOff > 0 {
		title += " · scrollback"
	} else {
		title += " · latest"
	}
	if s.ws != nil {
		title = " " + s.label() + " · " + cleanLabel(s.ui.a.Root)
		if s.chatOff > 0 {
			title += " · scrollback"
		}
	}
	workspace := " Workspace · " + panelNames[s.panel]
	if s.focus == focusSidebar {
		workspace = " › " + panelNames[s.panel]
	}
	if showSection {
		if sideW > 0 {
			b.WriteString2(p.accent(fitLeftRight(workspace, "", sideW)))
		}
		if !drawer {
			b.WriteString2(p.accent(truncVisible(title, chatW)))
		}
		b.WriteString2("\x1b[K\r\n")
	}
	s.bodyRows = bodyRows
	var chat []string
	if s.ws != nil && drawer {
		s.ws.panes = nil
	}
	if s.ws != nil && !drawer {
		chat = s.panes(chatW-3, bodyRows)
	} else if !drawer {
		chat = s.chatLines(chatW-3, bodyRows)
	}
	var side []string
	if sideW > 0 {
		side = s.sidebarStyled(sideW-2, bodyRows)
	}
	for r := 0; r < bodyRows; r++ {
		if sideW > 0 {
			b.WriteString2(" ", sideCell(side, r, sideW-2), p.dim("│"))
		}
		if !drawer {
			b.WriteString2("  ", chatCellStyled(chat, r, chatW-3, p), " ")
		}
		b.WriteString2("\x1b[K\r\n")
	}
	status := s.ui.routeLabel() + " · " + orDash(mode)
	state := "ready"
	if s.turnCancel != nil {
		state = "running · Ctrl+C stop"
		status = truncVisible(status, max(0, usable-visibleLen(state)-3))
	}
	if question := s.dialog(); question != "" {
		status = question
		state = ""
	}
	b.WriteString2(p.dim(fitLeftRight(" "+status, state+" ", usable)), "\x1b[K\r\n")
	if showRule {
		b.WriteString2(p.dim(" "+strings.Repeat("─", maxInt(0, usable-2))), "\x1b[K\r\n")
	}
	prompt := " › "
	if s.menuOpen {
		prompt = " menu › "
	}
	// Show the tail of long input, so the actual editing position stays visible.
	input := string(s.input)
	if s.dialog() != "" {
		input = ""
		prompt = s.dialogPrompt()
	}
	for visibleLen(input) > usable-visibleLen(prompt)-1 {
		_, n := utf8.DecodeRuneInString(input)
		input = input[n:]
	}
	b.WriteString2(p.strong(prompt), input, "\x1b[K\r\n")
	hints := "Enter send"
	if s.turnCancel != nil {
		hints = "Enter steer"
	}
	if s.companyHasTabs() && s.coTab > 0 {
		if s.coTabs[s.coTab] == "graph" {
			hints = "↑/↓ pick · Enter open chat"
		} else {
			hints += " · ↑/↓ scroll"
		}
	} else {
		hints += " · ↑/↓ history"
	}
	if s.sidebar {
		hints += " · Tab sidebar"
	}
	if s.companyHasTabs() {
		hints += " · Ctrl+G company"
	}
	hints += " · Ctrl+E output · / commands · @ files"
	if s.focus == focusSidebar {
		action := []string{"resume", "select", "select", "select", "insert", "toggle", "insert"}[s.panel]
		hints = "←/→ panel · ↑/↓ item · Enter " + action + " · Esc input"
	}
	if s.sugOpen {
		hints = "↑/↓ choose · Tab/Enter accept · Esc dismiss"
	}
	if s.menuOpen {
		hints = "↑/↓ choose"
	}
	if s.picker.open {
		hints = "Esc back · Ctrl+U/D scroll"
	}
	if s.ws != nil && !s.menuOpen && !s.picker.open && !s.sugOpen && s.focus == focusInput && s.coTab == 0 {
		hints = "Ctrl+T new · Ctrl+W close · Ctrl+S split · Ctrl+F switch · Ctrl+Q quit · " + hints
	}
	if s.dialog() != "" {
		hints = "Y confirm · N cancel"
		if s.pending != nil && !s.ws.confirm {
			hints += " · ↑/↓ review"
		}
	}
	for visibleLen(hints) >= usable && strings.Contains(hints, " · ") {
		hints = hints[:strings.LastIndex(hints, " · ")]
	}
	b.WriteString2(p.dim(truncVisible(" "+hints, usable)), "\x1b[K")
	if s.dialog() == "" && s.focus == focusInput && !s.menuOpen && !s.picker.open {
		b.WriteString2(fmt.Sprintf("\x1b[%d;%dH\x1b[?25h", rows-1, visibleLen(prompt+input)+1))
	} else {
		b.WriteString2("\x1b[?25l")
	}
	if s.ws != nil {
		fmt.Print(s.ws.diff.paint(b.String(), cols, rows))
	} else {
		var diff frameDiff
		fmt.Print(diff.paint(b.String(), cols, rows))
	}
}

// fitLeftRight joins a left and a right fragment into one row of exactly w
// visible cells (both truncated as plain text before any styling).
func fitLeftRight(left, right string, w int) string {
	lw, rw := visibleLen(left), visibleLen(right)
	if lw+rw+1 <= w {
		return left + strings.Repeat(" ", w-lw-rw) + right
	}
	// the pair does not fit: drop the right side, truncate the left
	if lw <= w {
		return left
	}
	return truncVisible(left, w)
}

// styleLogLine colors one chat row by its kind. Applied per cell after the
// row has been measured/truncated as plain text, so no sequence can leak.
func styleLogLine(l string, p palette) string {
	switch {
	case strings.HasPrefix(l, glyphs.prompt[:len(glyphs.prompt)-1]+" "):
		return p.strong(l)
	case strings.HasPrefix(l, glyphs.arrowR):
		return p.ok(l)
	case strings.HasPrefix(l, glyphs.arrowL):
		return p.dim(l)
	case strings.HasPrefix(l, glyphs.phase):
		return p.phase(l)
	case strings.HasPrefix(l, glyphs.cmd+" "):
		return p.warn(l)
	case strings.HasPrefix(l, "[error]"):
		return p.err(l)
	case strings.HasPrefix(l, glyphs.bullet):
		return p.dim(l)
	case strings.HasPrefix(l, "nexuscode "), strings.HasPrefix(l, "session "):
		return p.dim(l)
	case strings.HasPrefix(l, "> "): // menu / popup selection
		return p.accent(p.bold(l))
	case strings.HasPrefix(l, "┌"), strings.HasPrefix(l, "└"),
		strings.HasPrefix(l, "│"), strings.HasPrefix(l, "├"), strings.HasPrefix(l, "─"):
		return p.dim(l)
	}
	return l
}

// chatCellStyled returns chat row r truncated, padded to exactly w cells and
// colored (plain text is measured before styling, per the rendering contract);
// it lives with the other text helpers at the bottom of this file.

// writer is a tiny strings.Builder wrapper with a multi-arg WriteString.
type writer struct {
	strings.Builder
}

func (w *writer) WriteString2(parts ...string) {
	for _, p := range parts {
		w.WriteString(p)
	}
}

func showPanelList(rows int) bool { return rows >= len(panelNames)+4 }

// sidebarStyled renders the sidebar rows with color: panel titles accent-bold,
// inactive panels dim, the separator line dim, panel items highlighted when
// the sidebar holds focus. All content is measured plain first.
func (s *fsState) sidebarStyled(w, rows int) []string {
	p := s.pal
	lines := make([]string, 0, rows)
	if showPanelList(rows) {
		for i, name := range panelNames {
			if i == s.panel {
				lines = append(lines, p.strong(glyphs.mark+name))
			} else {
				lines = append(lines, p.dim("  "+name))
			}
		}
		lines = append(lines, p.dim(strings.Repeat("┈", w)))
	}
	s.itemRow = 2 + len(lines)
	if s.height >= 6 {
		s.itemRow++
	}
	body := s.panelBodyLines(s.panel, rows-len(lines))
	for _, it := range body {
		if s.focus == focusSidebar && strings.HasPrefix(it, "> ") {
			lines = append(lines, p.rev(it))
		} else {
			lines = append(lines, it)
		}
	}
	return lines
}

// panelBodyLines renders the active panel's items as plain lines. The marker
// is applied before the viewport window so a selection moved by ↑/↓ or the
// mouse wheel stays visible in long lists.
func (s *fsState) panelItems(panel int) []string {
	var items []string
	switch panelNames[panel] {
	case "SESSIONS":
		if s.ws != nil {
			return s.sessionItems()
		}
		list, _ := s.ui.store.List(false, s.ui.a.Root)
		for _, sess := range list {
			items = append(items, fmt.Sprintf("%s %s %s", pinMark(sess.Pin), sess.ID, sess.Name))
		}
	case "PROVIDERS":
		for _, name := range sortedProviderNames(s.ui.a.Cfg.Providers) {
			items = append(items, name)
		}
	case "MODELS":
		items = s.models
	case "AGENTS":
		for _, a := range s.ui.a.Agents.List() {
			items = append(items, a.Name+" ("+a.Mode+")")
		}
	case "SKILLS":
		items = s.ui.a.Skills.Names()
	case "PLUGINS":
		for _, p := range s.ui.a.Plugins.Installed() {
			state := "enabled"
			if p.Disabled {
				state = "disabled"
			}
			items = append(items, p.Manifest.Name+" ["+state+"]")
		}
	case "FILES":
		items = workspaceFiles(s.ui.a.Root, 512)
	}
	return items
}
func (s *fsState) panelBodyLines(panel, max int) []string {
	items := s.panelItems(panel)
	s.itemTop, s.itemCount = 0, minInt(max, len(items))
	s.sel = minInt(s.sel, maxInt(0, len(items)-1))
	if len(items) == 0 {
		return []string{"(empty)"}
	}
	// mark the selection on the full list first…
	marked := make([]string, len(items))
	for i, it := range items {
		if i == s.sel && s.focus == focusSidebar {
			marked[i] = "> " + it
		} else {
			marked[i] = "  " + it
		}
	}
	// …then window around it so the cursor can never scroll out of view
	if max > 0 && len(marked) > max {
		top := 0
		if s.sel >= max {
			top = s.sel - max/2
		}
		if top+max > len(marked) {
			top = len(marked) - max
		}
		if top < 0 {
			top = 0
		}
		s.itemTop = top
		marked = marked[top : top+max]
	}
	return marked
}

// chatLines renders the chat log (+ menu overlay + autocomplete popup) as
// plain lines of width w. Wrapped lines are split into separate rows so no
// raw newline ever lands mid-row.
func (s *fsState) chatLines(w, rows int) []string {
	if rows <= 0 || w <= 0 {
		return nil
	}
	if s.pending != nil && s.dialog() != "" && visibleLen(s.pending.question) > w {
		lines := strings.Split(wrap(s.pending.question, w), "\n")
		s.pending.offset = min(s.pending.offset, max(0, len(lines)-rows))
		return lines[s.pending.offset:min(len(lines), s.pending.offset+rows)]
	}
	if s.picker.open {
		if s.companyHasTabs() && s.coTab > 0 {
			strip := s.companyStrip(w)
			return append([]string{strip}, s.picker.lines(w, rows-1, s.pal)...)
		}
		return s.picker.lines(w, rows, s.pal)
	}
	if s.companyHasTabs() && s.coTab > 0 {
		strip := s.companyStrip(w)
		if s.menuOpen {
			return overlayMenu(nil, w, rows, s.menuSel)
		}
		content := s.companyLines(w, rows-1)
		return append([]string{strip}, content...)
	}
	var lines []string
	for _, l := range s.log {
		lines = append(lines, strings.Split(wrap(l, w), "\n")...)
	}
	s.chatOff = min(s.chatOff, max(0, len(lines)-rows))
	if len(lines) > rows {
		// chatOff scrolls back through the transcript (mouse wheel);
		// 0 keeps the view pinned to the newest lines
		off := s.chatOff
		if maxOff := len(lines) - rows; off > maxOff {
			off = maxOff
		}
		if off < 0 {
			off = 0
		}
		lines = lines[len(lines)-rows-off : len(lines)-off]
	}
	if s.menuOpen {
		lines = overlayMenu(lines, w, rows, s.menuSel)
	}
	// autocomplete popup just above the input row
	if s.sugOpen && !s.menuOpen && s.pending == nil {
		popup := s.popupLines(w, rows)
		if len(popup) > rows {
			popup = popup[len(popup)-rows:]
		}
		keep := rows - len(popup)
		if len(lines) > keep {
			lines = lines[len(lines)-keep:]
		}
		for len(lines) < keep {
			lines = append(lines, "")
		}
		lines = append(lines, popup...)
	}
	return lines
}

// popupLines renders the suggestion rows (highlight = inverse) as plain text.
func (s *fsState) popupLines(w, height int) []string {
	rows, selected := suggestionWindow(s.sugg, s.sugSel, min(popupMaxRows, max(1, height-1)))
	out := make([]string, 0, len(rows)+1)
	out = append(out, strings.Repeat("─", minInt(w-1, 40)))
	prefix := ""
	if s.q.kind == compSlashCmd || s.q.kind == compNone {
		prefix = "/"
	}
	for i, c := range rows {
		mark := "  "
		if i == selected {
			mark = "> "
		}
		out = append(out, mark+prefix+c.name+" — "+c.desc)
	}
	return out
}

// overlayMenu keeps selection and action hints visible through resize.
func overlayMenu(lines []string, w, rows, sel int) []string {
	if rows <= 0 || w <= 0 {
		return nil
	}
	out := make([]string, rows)
	copy(out, lines)
	boxW := minInt(40, w)
	start, count, top := fsMenuWindow(rows, sel)
	box := []string{"Commands"}
	for i := start; i < start+count; i++ {
		mark := "  "
		if i == sel {
			mark = "> "
		}
		box = append(box, mark+menuCategories[i])
	}
	box = append(box, "Enter open · Esc back")
	if rows == 1 {
		box = box[1:]
	}
	left := maxInt(0, (w-boxW)/2)
	for i, line := range box {
		if top+i < rows {
			out[top+i] = strings.Repeat(" ", left) + sideCell([]string{line}, 0, boxW)
		}
	}
	return out
}

// --- input handling ----------------------------------------------------------

// key processes one raw read: a chunk may pack several keys ("abc\r", arrow
// sequences, partial UTF-8), so it is walked byte-by-byte.
func (s *fsState) key(k []byte) {
	if len(s.pend) > 0 {
		k = append(s.pend, k...)
		s.pend = nil
	}
	for i := 0; i < len(k); {
		if s.ws != nil {
			s = s.ws.active
			if !s.running {
				return
			}
		}
		b := k[i]
		if b == 27 { // ESC
			if i+1 < len(k) && (k[i+1] == '[' || k[i+1] == 'O') && (i+2 == len(k) || i+3 == len(k) && (k[i+2] == '5' || k[i+2] == '6')) {
				s.pend = append([]byte(nil), k[i:]...)
				return
			}
			if i+2 < len(k) && (k[i+1] == '[' || k[i+1] == 'O') {
				c := k[i+2]
				switch c {
				case 'A', 'B', 'C', 'D':
					s.escape(string(c))
					i += 3
					continue
				case '5', '6': // PageUp / PageDown
					if i+3 < len(k) && k[i+3] == '~' {
						if c == '5' {
							s.escape("5~")
						} else {
							s.escape("6~")
						}
						i += 4
						continue
					}
				case '<': // SGR mouse: ESC [ < btn ; col ; row M/m
					end := -1
					for j := i + 3; j < len(k); j++ {
						if k[j] == 'M' || k[j] == 'm' {
							end = j
							break
						}
					}
					if end < 0 {
						// sequence split across reads — wait for the rest
						s.pend = append([]byte(nil), k[i:]...)
						i = len(k)
						break
					}
					if k[end] == 'M' {
						params := strings.Split(string(k[i+3:end]), ";")
						if len(params) == 3 {
							switch params[0] {
							case "64", "65":
								s.wheelAt(params[0] == "64", atoiFS(params[1]), atoiFS(params[2]))
							case "0":
								s.mouseClick(atoiFS(params[1]), atoiFS(params[2]))
							}
						}
					}
					i = end + 1
					continue
				case 'M': // legacy mouse: ESC [ M btn col row
					if i+5 >= len(k) {
						s.pend = append([]byte(nil), k[i:]...)
						i = len(k)
						break
					}
					switch k[i+3] - 32 {
					case 64:
						s.wheelAt(true, int(k[i+4])-32, int(k[i+5])-32)
					case 65:
						s.wheelAt(false, int(k[i+4])-32, int(k[i+5])-32)
					case 0:
						s.mouseClick(int(k[i+4])-32, int(k[i+5])-32)
					}
					i += 6
					continue
				}
				// unknown CSI: skip params, then the final byte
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
			s.keyByte(27)
			i++
			continue
		}
		if b >= 0x80 { // multi-byte rune, possibly split across reads
			need := utf8SeqLen(b)
			if i+need > len(k) {
				s.pend = append([]byte(nil), k[i:]...)
				break
			}
			r, _ := utf8.DecodeRune(k[i : i+need])
			s.typeRune(r)
			i += need
			continue
		}
		s.keyByte(b)
		i++
	}
}

// atoiFS parses a small non-negative int (mouse coords); 0 on garbage.
func atoiFS(s string) int {
	n := 0
	for _, r := range s {
		if r < '0' || r > '9' {
			return 0
		}
		n = n*10 + int(r-'0')
	}
	return n
}

// wheel scrolls the surface under the pointer: the menu overlay when open,
// the sidebar when the column falls inside it, the chat log otherwise.
func (s *fsState) wheel(up bool, col int) {
	if s.picker.open {
		if up {
			s.picker.move(-1)
		} else {
			s.picker.move(1)
		}
		return
	}
	if s.menuOpen {
		if up && s.menuSel > 0 {
			s.menuSel--
		} else if !up && s.menuSel < len(menuCategories)-1 {
			s.menuSel++
		}
		return
	}
	if s.sidebar && !s.sugOpen && s.lastSideW > 0 && col <= s.lastSideW {
		s.focus = focusSidebar
		max := s.panelMaxSel()
		if up {
			s.sel -= wheelStep
			if s.sel < 0 {
				s.sel = 0
			}
		} else {
			s.sel += wheelStep
			if s.sel > max {
				s.sel = max
			}
		}
		return
	}
	if s.companyHasTabs() && s.coTab > 0 {
		if s.coTabs[s.coTab] == "graph" {
			if up && s.coGraphSel > 0 {
				s.coGraphSel--
			} else if !up && s.coGraphSel < len(s.coGraphIDs)-1 {
				s.coGraphSel++
			}
			return
		}
		id := s.coTabs[s.coTab]
		if up {
			s.coScroll[id] += wheelStep
		} else if s.coScroll[id] > 0 {
			s.coScroll[id] -= wheelStep
			if s.coScroll[id] < 0 {
				s.coScroll[id] = 0
			}
		}
		return
	}
	if up {
		s.chatOff += wheelStep
	} else {
		s.chatOff -= wheelStep
		if s.chatOff < 0 {
			s.chatOff = 0
		}
	}
}

const wheelStep = 3

func (s *fsState) closePicker() {
	s.picker.close()
	s.detailOpen = false
}

// pickerEntries collects selectable messages and full tool outputs for the
// active tab: the transcript, the current agent chat, or all agents on graph.
func (s *fsState) pickerEntries() []outputEntry {
	if s.companyHasTabs() {
		tab := s.coTabs[minInt(s.coTab, len(s.coTabs)-1)]
		if s.coLive != nil {
			chats := s.coLive.Chats()
			if tab == "graph" {
				var out []outputEntry
				for _, id := range s.coState.Order {
					n := s.coState.Nodes[id]
					if n == nil {
						continue
					}
					for _, e := range chatOutputEntries(chats[id]) {
						e.Label = n.Name + " · " + e.Label
						out = append(out, e)
					}
				}
				if len(out) > 0 {
					return out
				}
			} else if tab != "main" {
				if out := chatOutputEntries(chats[tab]); len(out) > 0 {
					return out
				}
				if n := s.coState.Nodes[tab]; n != nil {
					if out := messageOutputEntries(n.Name, n.Messages); len(out) > 0 {
						return out
					}
				}
			}
		}
	}
	s.mu.Lock()
	log := append([]string(nil), s.log...)
	out := textOutputEntries(log)
	if s.detail != "" {
		name := s.detailName
		if name == "" {
			name = "tool"
		}
		out = append(out, outputEntry{Label: name + " output", Body: s.detail})
	}
	s.mu.Unlock()
	return out
}

// keyByte dispatches one control/printable byte.
func (s *fsState) keyByte(b byte) {
	if s.ws != nil {
		if s.ws.confirm {
			if b == 'y' || b == 'Y' {
				s.running = false
			}
			s.ws.confirm = false
			return
		}
		if s.menuOpen {
			switch b {
			case 3, 27, 15:
				s.menuOpen = false
				return
			case 10, 13:
				s.menuActivate()
				return
			default:
				if b != 17 {
					return
				}
			}
		}
		if (!s.picker.open || b == 17 || b == 6 || b == 14 || b == 20 || b == 19 || b == 23) && s.workspaceKey(b) {
			return
		}
		if s.pending != nil && !s.menuOpen && !s.picker.open && s.focus == focusInput {
			switch b {
			case 'y', 'Y':
				s.answer(true)
			case 'a', 'A':
				if s.pending.canRemember {
					s.pending.always = true
					s.answer(true)
				}
			case 'n', 'N', 27:
				s.answer(false)
			case 15, 2, 9:
			default:
				return
			}
			if b >= 32 || b == 27 {
				return
			}
		}
	}

	if s.picker.open {
		switch b {
		case 5, 3, 27: // Ctrl+E / Ctrl+C: leave the picker, back to normal
			s.closePicker()
			return
		case 21: // Ctrl+U: scroll full text up
			s.picker.scrollText(-8)
			return
		case 4: // Ctrl+D: scroll full text down
			s.picker.scrollText(8)
			return
		default:
			return
		}
	}
	switch b {
	case 5: // Ctrl+E: browse messages and full tool/subagent outputs
		entries := s.pickerEntries()
		if !s.picker.show(entries) {
			s.logLine(glyphs.bullet + "no messages or tool outputs captured yet")
			return
		}
		s.detailOpen = true
		return
	case 3: // Ctrl+C: stop the running agent turn; two-stage exit otherwise
		if s.turnCancel != nil {
			s.turnCancel()
			s.logf("%sstopping the current agent turn…", glyphs.bullet)
			return
		}
		s.mu.Lock()
		armed := s.exitArmed
		s.mu.Unlock()
		if armed {
			s.running = false
			return
		}
		s.mu.Lock()
		s.exitArmed = true
		s.mu.Unlock()
		s.logf("%spress Ctrl+C again within %s to quit", glyphs.bullet, exitWindow)
		time.AfterFunc(exitWindow, func() {
			s.mu.Lock()
			s.exitArmed = false
			s.mu.Unlock()
		})
	case 2: // Ctrl+B sidebar
		if s.menuOpen || s.sugOpen && s.pending == nil {
			return
		}
		s.sidebar = !s.sidebar || (s.width < 80 && s.focus == focusInput)
		if s.sidebar {
			s.focus = focusSidebar
			s.sel = 0
		} else {
			s.focus = focusInput
		}
	case 7, 20: // Ctrl+G: cycle company tabs (chat / graph / agent chats)
		if s.companyHasTabs() {
			s.coTab = (s.coTab + 1) % len(s.coTabs)
		}
	case 15: // Ctrl+O menu
		s.menuOpen = !s.menuOpen
		s.menuSel = 0
		s.sugOpen = false
	case 9: // Tab: accept suggestion, else toggle focus
		if s.sugOpen && s.pending == nil {
			s.acceptSuggestion()
			return
		}
		if s.sidebar && !s.menuOpen {
			if s.focus == focusInput {
				s.focus = focusSidebar
			} else {
				s.focus = focusInput
			}
		}
	case 13, 10: // Enter
		if !s.menuOpen && s.focus == focusInput && s.companyHasTabs() && s.coTab > 0 && s.coTabs[s.coTab] == "graph" {
			if s.coGraphSel < len(s.coGraphIDs) {
				id := s.coGraphIDs[s.coGraphSel]
				for i, t := range s.coTabs {
					if t == id {
						s.coTab = i
						break
					}
				}
			}
			return
		}
		s.enter()
	case 127, 8: // backspace
		if n := len(s.input); n > 0 {
			s.input = s.input[:n-1]
			s.recomputeSuggestions(false)
		}
	case 27: // Esc: close popup, menu or output overlay
		if s.detailOpen {
			s.detailOpen = false
		} else if s.sugOpen {
			s.sugOpen = false
		} else if s.menuOpen {
			s.menuOpen = false
		} else {
			s.focus = focusInput
		}
	default:
		if b >= 32 {
			s.typeRune(rune(b))
		}
	}
}

// typeRune inserts a printable rune; typing always returns focus to input.
func (s *fsState) typeRune(r rune) {
	if s.menuOpen || s.picker.open || s.pending != nil || s.ws != nil && s.ws.confirm {
		return
	}
	s.focus = focusInput
	s.input = append(s.input, r)
	s.recomputeSuggestions(false)
}

// escape handles CSI sequences: arrows for autocomplete, history, sidebar
// selection and the menu.
func (s *fsState) escape(seq string) {
	if s.dialog() != "" {
		if s.pending != nil && !s.ws.confirm {
			switch seq {
			case "A", "5~":
				s.pending.offset = max(0, s.pending.offset-1)
			case "B", "6~":
				s.pending.offset++
			}
		}
		return
	}
	if s.picker.open {
		switch seq {
		case "A":
			s.picker.move(-1)
		case "B":
			s.picker.move(1)
		case "5~":
			s.picker.scrollText(-8)
		case "6~":
			s.picker.scrollText(8)
		}
		return
	}
	if s.ws != nil && s.ws.confirm {
		return
	}
	if (seq == "5~" || seq == "6~") && !s.menuOpen {
		s.wheel(seq == "5~", s.width)
		return
	}
	switch seq {
	case "A", "OA": // up
		if !s.menuOpen && s.focus == focusInput && s.companyHasTabs() && s.coTab > 0 {
			if s.coTabs[s.coTab] == "graph" {
				if s.coGraphSel > 0 {
					s.coGraphSel--
				}
				return
			}
			id := s.coTabs[s.coTab]
			if s.coScroll[id] < 100000 {
				s.coScroll[id] += 3
			}
			return
		}
		if s.sugOpen {
			if s.sugSel > 0 {
				s.sugSel--
			}
			return
		}
		if s.menuOpen {
			if s.menuSel > 0 {
				s.menuSel--
			}
			return
		}
		if s.focus == focusSidebar {
			if s.sel > 0 {
				s.sel--
			}
			return
		}
		if len(s.history) > 0 {
			if s.histIdx == len(s.history) {
				s.historyDraft = string(s.input)
			}
			if s.histIdx > 0 {
				s.histIdx--
			}
			s.input = []rune(s.history[s.histIdx])
			s.recomputeSuggestions(false)
		}
	case "B", "OB": // down
		if !s.menuOpen && s.focus == focusInput && s.companyHasTabs() && s.coTab > 0 {
			if s.coTabs[s.coTab] == "graph" {
				if s.coGraphSel < len(s.coGraphIDs)-1 {
					s.coGraphSel++
				}
				return
			}
			id := s.coTabs[s.coTab]
			if s.coScroll[id] > 0 {
				s.coScroll[id] -= 3
				if s.coScroll[id] < 0 {
					s.coScroll[id] = 0
				}
			}
			return
		}
		if s.sugOpen {
			if s.sugSel < len(s.sugg)-1 {
				s.sugSel++
			}
			return
		}
		if s.menuOpen {
			if s.menuSel < len(menuCategories)-1 {
				s.menuSel++
			}
			return
		}
		if s.focus == focusSidebar {
			if s.sel < s.panelMaxSel() {
				s.sel++
			}
			return
		}
		if s.histIdx < len(s.history)-1 {
			s.histIdx++
			s.input = []rune(s.history[s.histIdx])
		} else {
			if s.histIdx < len(s.history) {
				s.input = []rune(s.historyDraft)
			}
			s.histIdx = len(s.history)
		}
		s.recomputeSuggestions(false)
	case "C", "OC": // right: next panel / menu item
		if s.menuOpen {
			if s.menuSel < len(menuCategories)-1 {
				s.menuSel++
			}
			return
		}
		if s.focus == focusSidebar && s.panel < len(panelNames)-1 {
			s.panel++
			s.sel = 0
		}
	case "D", "OD": // left: previous panel
		if s.menuOpen {
			if s.menuSel > 0 {
				s.menuSel--
			}
			return
		}
		if s.focus == focusSidebar && s.panel > 0 {
			s.panel--
			s.sel = 0
		}
	}
}

// panelMaxSel bounds the sidebar selection to the panel's item count.
func (s *fsState) panelMaxSel() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := len(s.panelItems(s.panel))
	if n <= 1 {
		return 0
	}
	return n - 1
}

// recomputeSuggestions rebuilds the popup for the current input: /commands
// (a lone "/" opens it), their arguments after a space, and @file references
// anywhere — the same shared engine the classic editor uses.
func (s *fsState) recomputeSuggestions(force bool) {
	s.sugOpen = false
	if s.menuOpen {
		return
	}
	text := string(s.input)
	s.q = analyzeLine(s.input)
	if s.q.kind == compNone {
		if force && strings.HasPrefix(text, "/") {
			s.q = compQuery{kind: compSlashCmd, word: strings.TrimPrefix(text, "/"), tokStart: 1}
		} else {
			return
		}
	}
	switch {
	case s.ws != nil && s.q.kind == compSlashCmd:
		all := append(s.ui.allSlashCommands(), slashCmd{"new", "new tab [project path]"}, slashCmd{"open", "sessions or open <id>"}, slashCmd{"close", "close tab"}, slashCmd{"reopen", "restore last closed tab"})
		s.sugg = slashSuggestions(all, s.q.word, 0)
	case s.ws != nil && s.q.kind == compSlashArg && s.q.cmd == "model":
		s.mu.Lock()
		var list []slashCmd
		for _, m := range s.models {
			if !strings.HasPrefix(m, "(") {
				list = append(list, slashCmd{m, "model"})
			}
		}
		s.mu.Unlock()
		s.sugg = filterCandidates(list, s.q.word)
	default:
		s.sugg = s.ui.completionsFor(s.q)
	}
	s.sugOpen = len(s.sugg) > 0
	if s.sugSel >= len(s.sugg) {
		s.sugSel = 0
	}
}

// acceptSuggestion completes the highlighted suggestion into the input and
// keeps the popup fresh (a folder lists its entries, a command its arguments).
func (s *fsState) acceptSuggestion() {
	if s.sugSel >= len(s.sugg) || s.q.tokStart > len(s.input) {
		return
	}
	repl := []rune(tokenText(s.q, s.sugg[s.sugSel]))
	s.input = append(s.input[:s.q.tokStart], repl...)
	s.recomputeSuggestions(false)
}

// enter submits input or activates the sidebar selection.
func (s *fsState) enter() {
	if s.menuOpen {
		s.menuActivate()
		return
	}
	if s.focus == focusSidebar {
		s.panelSelect()
		return
	}
	if s.sugOpen {
		if s.sugSel < len(s.sugg) {
			if tok := tokenText(s.q, s.sugg[s.sugSel]); string(s.input[s.q.tokStart:]) != tok {
				s.acceptSuggestion()
				return
			}
		}
		s.sugOpen = false
	}
	text := strings.TrimSpace(string(s.input))
	if text == "" {
		return
	}
	s.input = nil
	s.sugOpen = false
	s.chatOff = 0 // submitting jumps back to the newest transcript lines
	s.history = append(s.history, text)
	s.histIdx = len(s.history)
	if s.ws != nil && strings.HasPrefix(text, "/") {
		text = "/" + strings.TrimSpace(text[1:])
		if s.turnCancel == nil {
			_ = session.HistoryAppend(s.ui.a.Root, s.ui.sess.ID, "command", text)
		}
		if s.workspaceCommand(text) {
			return
		}
		text = s.rootCommand(text)
	}
	if text == "/config sources" {
		s.picker.show([]outputEntry{{Label: "Config sources", Body: s.ui.a.Cfg.Sources()}})
		return
	}
	s.mu.Lock()
	eng := s.turnEng
	s.mu.Unlock()
	if s.turnCancel != nil || eng != nil {
		if eng == nil || strings.HasPrefix(text, "/") || !eng.Steer(text) {
			s.input = []rune(text)
			s.logLine(glyphs.bullet + "steering was not accepted right now — wait for the next step")
		}
		return
	}
	kind := "message"
	if strings.HasPrefix(text, "/") || strings.HasPrefix(text, "!") {
		kind = "command"
	}
	if s.ws == nil || !strings.HasPrefix(text, "/") {
		_ = session.HistoryAppend(s.ui.a.Root, s.ui.sess.ID, kind, text)
	}
	if strings.HasPrefix(text, "/") {
		s.logLine(glyphs.cmd + " " + text)
		if strings.TrimSpace(strings.TrimPrefix(text, "/")) == "clear" {
			// /clear empties the chat log here — printing the terminal clear
			// sequence into a log row would wipe the frame itself
			s.mu.Lock()
			s.log = nil
			s.streaming = false
			s.mu.Unlock()
			s.logf("screen cleared")
			return
		}
		oldProvider := s.ui.provider
		outcome := s.runSlashCaptured(strings.TrimPrefix(text, "/"))
		if oldProvider != s.ui.provider {
			s.loadModels()
		}
		if outcome == actionQuit {
			if s.ws != nil {
				s.ws.quit()
			} else {
				s.running = false
			}
		} else if outcome == actionFullscreen {
			s.logLine("already in fullscreen")
		} else if outcome == actionCompany {
			if s.ws != nil && s.ws.busy() > 0 {
				s.ui.companyTask = ""
				s.logLine("Stop all tasks before switching to company")
				return
			}
			s.running = false
		}
		return
	}
	if strings.HasPrefix(text, "!") {
		s.shell(text)
		return
	}
	s.logLine(glyphs.prompt + text)
	s.run(text)
}

// ansiRe strips terminal control sequences from captured command output so
// they can never reach a log row and corrupt the frame.
var ansiRe = regexp.MustCompile("\x1b\\[[0-9;?]*[A-Za-z]")

// runSlashCaptured runs a slash command with its stdout redirected into the
// chat log — printing directly to the terminal would corrupt the frame.
func (s *fsState) runSlashCaptured(rest string) int {
	outcome := actionNone
	out := s.captureStdout(func() {
		outcome = s.ui.slash(rest)
	})
	out = ansiRe.ReplaceAllString(out, "")
	for _, l := range strings.Split(strings.TrimRight(out, "\n"), "\n") {
		if strings.TrimSpace(l) != "" {
			s.logLine(l)
		}
	}
	return outcome
}

// captureStdout runs fn with os.Stdout redirected to a pipe and returns what
// was written. The render loop is the only other writer and uses fmt.Print on
// the swapped variable too, so frames stay inside the pipe.
func (s *fsState) captureStdout(fn func()) string {
	r, w, err := os.Pipe()
	if err != nil {
		fn()
		return ""
	}
	old := os.Stdout
	done := make(chan []byte, 1)
	go func() { out, _ := io.ReadAll(r); done <- out }()
	os.Stdout = w
	fn()
	w.Close()
	os.Stdout = old
	out := <-done
	r.Close()
	return string(out)
}

func firstWord(s string) string {
	if i := strings.IndexAny(s, " \t"); i >= 0 {
		return s[:i]
	}
	return s
}

// bindRender adapts UI.render for fullscreen log capture. Streaming tokens go
// through the shared streamFilter (no raw <tool> text) and the final answer is
// not logged twice by the result event.
func (s *fsState) bindRender() {
	u := s.ui
	u.render = func(ev engineEvent) {
		s.eventMu.Lock()
		defer s.eventMu.Unlock()
		src, _ := ev.Data["source"].(string)
		agent, _ := ev.Data["agent"].(string)
		parent, _ := ev.Data["parent_agent"].(string)
		switch ev.Type {
		case "token":
			if tok := u.sf.feed(ev.Content); tok != "" {
				if src == "subagent" || src == "parent" {
					s.flushStream()
					s.logLine("[" + src + agentSuffix(agent) + "] " + tok)
				} else {
					s.appendStream(tok)
				}
			}
		case "tool_start":
			s.flushStream()
			s.logLine("→ [tool] " + ev.Tool)
		case "tool_end":
			s.flushStream()
			out := ev.Content
			s.mu.Lock()
			s.detail = out
			s.detailName = "tool " + ev.Tool
			s.mu.Unlock()
			u.lastOutput = out
			u.lastOutTitle = "tool " + ev.Tool
			s.logLine("← [tool] " + ev.Tool + " [" + fmt.Sprint(ev.Data["status"]) + "]")
		case "tool_token":
			// streamed tool output is kept for the expandable view; the chat
			// log only shows the compact tool rows
		case "phase":
			s.flushStream()
			s.logLine("◇ [system] " + ev.Content)
		case "user_steer":
			s.flushStream()
			s.logLine("[you · steering] " + ev.Content)
		case "parent_guidance":
			s.flushStream()
			s.logLine("[parent" + agentSuffix(parent) + "] " + ev.Content)
		case "steer_start":
			s.flushStream()
			s.logLine("[agent · steering] ")
		case "steer_token":
			s.appendTail(ev.Content)
		case "steer_result":
			s.flushTail()
		case "steer_error":
			s.logLine("[steering error] " + ev.Content)
		case "subagent":
			s.flushStream()
			s.logLine("[subagent" + agentSuffix(agent) + "] " + ev.Content)
		case "result":
			s.flushStream()
		case "status", "step", "info":
		}
	}
}

// appendTail appends streaming steering text to the current steering row.
func (s *fsState) appendTail(tok string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.log) == 0 {
		s.log = append(s.log, tok)
		return
	}
	s.log[len(s.log)-1] += tok
}

func (s *fsState) flushTail() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.streaming = false
}

func (s *fsState) flushStream() {
	s.mu.Lock()
	tok := s.ui.sf.flush()
	if tok != "" {
		s.appendLocked(tok)
	}
	s.streaming = false
	s.mu.Unlock()
}

func (s *fsState) appendStream(tok string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.appendLocked(tok)
}

func (s *fsState) appendLocked(tok string) {
	if s.streaming && len(s.log) > 0 {
		s.log[len(s.log)-1] += tok
		return
	}
	s.log = append(s.log, tok)
	s.streaming = true
}

// panelSelect activates the highlighted sidebar row.
func (s *fsState) panelSelect() {
	sel := s.sel
	switch panelNames[s.panel] {
	case "SESSIONS":
		if s.ws != nil {
			if len(s.sessionIDs) == 0 {
				s.sessionItems()
			}
			if sel < len(s.sessionIDs) {
				s.ws.open("", s.sessionIDs[sel])
			}
			return
		}
		list, _ := s.ui.store.List(false, s.ui.a.Root)
		if sel < len(list) {
			sess, err := s.ui.store.Load(list[sel].ID)
			if err == nil {
				s.ui.sess = sess
				s.history = s.ui.historyTexts()
				s.histIdx = len(s.history)
				s.logf("resumed session %s (%s)", sess.ID, sess.Name)
			}
		}
	case "AGENTS":
		list := s.ui.a.Agents.List()
		if sel < len(list) {
			s.ui.agent = list[sel].Name
			s.logf("agent → %s", s.ui.agent)
		}
	case "PROVIDERS":
		names := sortedProviderNames(s.ui.a.Cfg.Providers)
		if sel < len(names) {
			s.ui.provider = names[sel]
			s.loadModels()
			s.logf("provider → %s", s.ui.provider)
		}
	case "MODELS":
		s.mu.Lock()
		models := s.models
		s.mu.Unlock()
		if sel < len(models) && !strings.HasPrefix(models[sel], "(") {
			s.ui.model = models[sel]
			s.logf("model → %s", s.ui.model)
		}
	case "PLUGINS":
		list := s.ui.a.Plugins.Installed()
		if sel < len(list) {
			if err := s.ui.a.Plugins.SetEnabled(list[sel].Manifest.Name, list[sel].Disabled); err != nil {
				s.logLine("plugin toggle: " + err.Error())
			} else {
				s.logf("plugin %s → %s", list[sel].Manifest.Name, enabledLabel(!list[sel].Disabled))
			}
		}
	case "FILES":
		files := workspaceFiles(s.ui.a.Root, 512)
		if sel < len(files) {
			s.input = append(s.input, []rune("@"+files[sel])...)
			s.focus = focusInput
		}
	case "SKILLS":
		names := s.ui.a.Skills.Names()
		if sel < len(names) {
			s.input = append(s.input, []rune("use the "+names[sel]+" skill: ")...)
			s.focus = focusInput
		}
	}
}

// menuActivate drives the Ctrl+O overlay (single-stage: Enter activates).
func (s *fsState) menuActivate() {
	cat := menuCategories[minInt(s.menuSel, len(menuCategories)-1)]
	if s.ws != nil && s.menuSel >= 9 {
		s.menuOpen = false
		key := []byte{20, 23, 18, 19, 6, 14, 3, 2, 7, 5, 17}[s.menuSel-9]
		if key == 3 {
			s.stop()
		} else {
			s.keyByte(key)
		}
		return
	}
	switch cat {
	case "stats":
		s.logLine(s.ui.a.Stats(30).String())
	case "config":
		s.logLine("provider=" + s.ui.a.Cfg.Provider + " model=" + s.ui.a.Cfg.Model + " permission=" + s.ui.a.Cfg.Permission)
		s.logLine("config files: " + strings.Join(s.ui.a.Files, ", "))
	case "sessions", "providers", "models", "agents", "skills", "plugins", "files":
		for i, p := range panelNames {
			if strings.EqualFold(p, cat) {
				s.panel, s.sidebar, s.menuOpen, s.focus, s.sel = i, true, false, focusSidebar, 0
				return
			}
		}
	}
	s.menuOpen = false
}

// --- text helpers -----------------------------------------------------------

// truncVisible lives in width.go — ANSI-aware since v1.8.1.

// sideCell returns sidebar row r truncated AND padded to exactly w cells so
// the box border always lands on the same column.
func sideCell(lines []string, r, w int) string {
	if w <= 0 {
		return ""
	}
	c := ""
	if r < len(lines) {
		c = lines[r]
	}
	vw := visibleLen(c)
	if vw > w {
		c = truncVisible(c, w)
		vw = visibleLen(c)
	}
	if vw < w {
		c += strings.Repeat(" ", w-vw)
	}
	return c
}

// chatCellStyled returns chat row r truncated, padded to exactly w cells and
// colored (plain text is measured before styling, per the rendering contract).
func chatCellStyled(lines []string, r, w int, p palette) string {
	if r >= len(lines) {
		if w > 0 {
			return strings.Repeat(" ", w)
		}
		return ""
	}
	c := lines[r]
	vw := visibleLen(c)
	if vw > w {
		c = truncVisible(c, w)
		vw = visibleLen(c)
	}
	if vw < w {
		c += strings.Repeat(" ", w-vw)
	}
	return styleLogLine(c, p)
}

func wrap(s string, w int) string {
	if w <= 0 {
		return s
	}
	var out []string
	for _, para := range strings.Split(s, "\n") {
		indent := len(para) - len(strings.TrimLeft(para, " "))
		// Deep help-table indentation must not consume a narrow pane.
		if indent > w/3 {
			indent = minInt(2, w/3)
			para = strings.Repeat(" ", indent) + strings.TrimLeft(para, " ")
		}
		padding := strings.Repeat(" ", indent)
		for visibleLen(para) > w {
			r := []rune(para)
			end, cells, space := 0, 0, -1
			for end < len(r) && cells+runeWidth(r[end]) <= w {
				if r[end] == ' ' && end >= indent {
					space = end
				}
				cells += runeWidth(r[end])
				end++
			}
			if end == 0 { // a wide glyph in a one-cell pane: consume it
				end = 1
			}
			if space > indent {
				end = space
			}
			out = append(out, strings.TrimRight(string(r[:end]), " "))
			para = padding + strings.TrimLeft(string(r[end:]), " ")
		}
		out = append(out, para)
	}
	return strings.Join(out, "\n")
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func pinMark(pin bool) string {
	if pin {
		return "*"
	}
	return " "
}

func enabledLabel(on bool) string {
	if on {
		return "enabled"
	}
	return "disabled"
}

// --- company tabs (FR-21.6) ------------------------------------------------------

// companyInit loads a company into the tab strip: the live run when one is
// active, else the newest saved run (view-only).
func (s *fsState) companyInit() {
	s.coScroll = map[string]int{}
	if s.ui.companyLive != nil {
		s.coLive = s.ui.companyLive
	} else if st, err := engine.LoadCompany(s.ui.a.Root, ""); err == nil {
		s.coState = st
	}
	s.companyRefresh()
	if s.coState == nil {
		return
	}
	s.coTabs = []string{"main", "graph"}
	for _, id := range s.coState.Order {
		s.coTabs = append(s.coTabs, id)
	}
}

// companyRefresh re-snapshots the live run into the tab strip.
func (s *fsState) companyRefresh() {
	if s.coLive != nil {
		st := s.coLive.State()
		s.coState = &st
		if s.coTabs == nil {
			s.coTabs = []string{"main", "graph"}
		}
		seen := make(map[string]bool, len(s.coTabs))
		for _, t := range s.coTabs {
			seen[t] = true
		}
		for _, id := range st.Order {
			if !seen[id] {
				s.coTabs = append(s.coTabs, id)
			}
		}
	}
}

func (s *fsState) companyHasTabs() bool { return s.coState != nil && s.coState.Root != "" }

// companyStrip renders the tab row shown at the top of the chat panel.
func (s *fsState) companyStrip(w int) string {
	p := s.pal
	var out strings.Builder
	for i, t := range s.coTabs {
		label := " "
		switch {
		case t == "main":
			label += "chat"
		case t == "graph":
			label += "graph"
		default:
			if n := s.coState.Nodes[t]; n != nil {
				label += companyIcon[n.Status] + " " + n.Name
			} else {
				label += "?"
			}
		}
		label += " "
		if i == s.coTab {
			out.WriteString(p.rev(label))
		} else {
			out.WriteString(p.dim(label))
		}
	}
	return truncVisible(out.String(), w)
}

// companyLines renders the company graph or one agent chat as chat-panel rows.
func (s *fsState) companyLines(w, rows int) []string {
	p := s.pal
	if s.coState == nil {
		return nil
	}
	if s.coTabs[s.coTab] == "graph" {
		var lines []string
		ids := []string{}
		var walk func(id string, depth int)
		walk = func(id string, depth int) {
			n := s.coState.Nodes[id]
			if n == nil {
				return
			}
			ids = append(ids, id)
			line := fmt.Sprintf("%s├─%s %s · %s [%s/%s] · %s", strings.Repeat("  ", depth), companyIcon[n.Status],
				n.Name, n.Agent, n.Provider, n.Model, n.Status)
			if n.Tokens > 0 {
				line += fmt.Sprintf(" · %d tok", n.Tokens)
			}
			if n.Summary != "" && (n.Status == "done" || n.Status == "failed") {
				one := strings.ReplaceAll(strings.SplitN(n.Summary, "\n", 2)[0], "\n", " ")
				if len(one) > 60 {
					one = one[:60] + "…"
				}
				line += " · " + one
			}
			if len(ids)-1 == s.coGraphSel {
				line = p.rev(line)
			} else if n.Status == "working" {
				line = p.ok(line)
			} else if n.Status == "failed" {
				line = p.err(line)
			}
			lines = append(lines, strings.Split(wrapVisible(truncVisible(line, w), w), "\n")...)
			for _, kid := range s.companyChildren(id) {
				walk(kid, depth+1)
			}
		}
		walk(s.coState.Root, 0)
		s.coGraphIDs = ids

		if len(lines) > rows {
			lines = lines[len(lines)-rows:]
		}
		for len(lines) < rows {
			lines = append(lines, "")
		}
		return lines
	}
	// one agent's chat (persisted transcript — view-oriented)
	id := s.coTabs[s.coTab]
	n := s.coState.Nodes[id]
	if n == nil {
		return nil
	}
	var lines []string
	lines = append(lines, p.accent(p.bold(fmt.Sprintf("%s %s — %s [%s/%s]", companyIcon[n.Status], n.Name, n.Agent, n.Provider, n.Model))))
	for _, m := range n.Messages {
		switch m.Role {
		case "user":
			lines = append(lines, p.warn("▼ "+strings.SplitN(m.Content, "\n", 2)[0]))
		case "assistant":
			text := toolSpanRe.ReplaceAllString(m.Content, "")
			if strings.TrimSpace(text) == "" {
				continue
			}
			lines = append(lines, strings.Split(wrapVisible(strings.TrimSpace(text), w), "\n")...)
		case "tool":
			one := strings.SplitN(strings.TrimPrefix(m.Content, "TOOL RESULTS for "), ":", 2)
			lines = append(lines, p.dim("→ "+strings.TrimSpace(one[0])))
		}
	}
	off := s.coScroll[id]
	if off > 0 && len(lines) > rows {
		if off > len(lines)-rows {
			off = len(lines) - rows
		}
		lines = lines[:len(lines)-off]
	}
	if len(lines) > rows {
		lines = lines[len(lines)-rows:]
	}
	for len(lines) < rows {
		lines = append(lines, "")
	}
	return lines
}

func (s *fsState) companyChildren(id string) []string {
	var out []string
	for _, k := range s.coState.Order {
		if n := s.coState.Nodes[k]; n != nil && n.Parent == id {
			out = append(out, k)
		}
	}
	return out
}

// mouseClick routes a mouse press: the company tab strip (first chat-panel
// row) selects tabs; elsewhere it is ignored (wheel already scrolls).
func (s *fsState) mouseClick(col, row int) {
	if s.ws != nil && s.workspaceClick(col, row) {
		return
	}
	if s.ws != nil && col <= s.lastSideW {
		s.sugOpen = false
		s.closePicker()
	}
	if s.picker.open || s.menuOpen || s.sugOpen {
		return
	}
	if row == s.height-1 {
		s.focus = focusInput
		return
	}
	if col <= s.lastSideW && s.sidebar {
		if row >= 3 && row < 3+len(panelNames) && showPanelList(s.height-6) {
			s.panel, s.sel, s.focus = row-3, 0, focusSidebar
		} else if i := row - s.itemRow; i >= 0 && i < s.itemCount {
			s.sel, s.focus = s.itemTop+i, focusSidebar
			if s.ws != nil {
				s.panelSelect()
			}
		}
		return
	}
	if !s.companyHasTabs() {
		return
	}
	// chat panel: header row 1, top border row 2, strip row 3 (1-based)
	if row != 3 {
		return
	}
	s.companyClick(col, s.lastSideW+3)
}
func (s *fsState) companyClick(col, x int) {
	for i, t := range s.coTabs {
		label := " chat"
		switch {
		case t == "graph":
			label = " graph"
		default:
			if n := s.coState.Nodes[t]; n != nil {
				label = " " + companyIcon[n.Status] + " " + n.Name
			}
		}
		w := visibleLen(label) + 1
		if col >= x && col < x+w {
			s.coTab = i
			return
		}
		x += w
	}
}
func (s *fsState) wheelAt(up bool, col, row int) {
	if s.ws != nil && !s.menuOpen {
		if s.ws.confirm {
			return
		}
		if p := s.ws.paneAt(col, row); p != nil {
			s = p.tab
			if s.pending != nil && s.dialog() != "" {
				if up {
					s.escape("A")
				} else {
					s.escape("B")
				}
				return
			}
			col = s.width + 1
		}
	}
	s.wheel(up, col)
}
