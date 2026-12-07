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
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/SeedHosein/nexuscode/internal/session"
)

type fsState struct {
	ui         *UI
	log        []string
	input      []rune
	history    []string
	histIdx    int
	sidebar    bool
	panel      int
	sel        int
	focus      int // 0 = input, 1 = sidebar
	menuOpen   bool
	menuSel    int
	running    bool
	streaming  bool               // last log line is being streamed into
	pend       []byte             // partial UTF-8 rune waiting for the rest
	turnCancel context.CancelFunc // active agent turn (Ctrl+C stops it)
	exitArmed  bool               // two-stage Ctrl+C exit window
	mu         sync.Mutex
	panels     []string
	models     []string // async-loaded model list
	sugg       []slashCmd
	sugOpen    bool
	sugSel     int
	width      int
	height     int
}

const (
	focusInput   = 0
	focusSidebar = 1
	sideMaxW     = 30
	popupMaxRows = 7
)

var panelNames = []string{"SESSIONS", "PROVIDERS", "MODELS", "AGENTS", "SKILLS", "PLUGINS", "FILES"}

var menuCategories = []string{"sessions", "providers", "models", "agents", "skills", "config", "plugins", "stats"}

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

	s := &fsState{ui: u, sidebar: true, running: true, panels: panelNames, focus: focusInput}
	s.resize()
	fmt.Print("\x1b[?1049h\x1b[?25l") // alt screen + hide cursor
	defer fmt.Print("\x1b[?25h\x1b[?1049l")
	s.logf("nexuscode %s fullscreen — Ctrl+B sidebar · Ctrl+O menu · Tab focus · Tab/Enter completes /commands", appVersion())
	s.logf("session %s (%s)", u.sess.ID, u.sess.Name)
	s.bindRender()
	s.history = u.historyTexts()
	s.histIdx = len(s.history)
	go s.loadModels() // non-blocking background model loading

	winch, stopWinch := notifyWinch()
	defer stopWinch()

	keys := make(chan []byte, 64)
	go func() {
		buf := make([]byte, 32)
		for {
			n, err := os.Stdin.Read(buf)
			if err != nil {
				close(keys)
				return
			}
			b := make([]byte, n)
			copy(b, buf[:n])
			keys <- b
		}
	}()

	tick := time.NewTicker(120 * time.Millisecond)
	defer tick.Stop()
	s.render()
	for s.running {
		select {
		case k, ok := <-keys:
			if !ok {
				return nil
			}
			s.key(k)
			s.render()
		case <-winch:
			s.resize()
			s.render()
		case <-tick.C:
			if s.width == 0 {
				s.resize()
			}
			s.render()
		}
	}
	return nil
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
	ctx, cancel := contextWithTimeout()
	defer cancel()
	models, err := providerModels(ctx, provider)
	s.mu.Lock()
	defer s.mu.Unlock()
	if err != nil {
		s.models = []string{"(unavailable: " + err.Error() + ")"}
		return
	}
	s.models = models
}

// --- frame composition -------------------------------------------------------

// render paints the whole frame: sidebar + chat + status bar + input.
func (s *fsState) render() {
	s.mu.Lock()
	defer s.mu.Unlock()
	var b writer
	rows, cols := s.height, s.width
	bodyRows := rows - 2 // status bar + input
	if bodyRows < 1 {
		return
	}
	b.WriteString2("\x1b[H\x1b[2J") // home + clear: each frame repaints fully
	usable := cols - 1              // keep the last column free so cells never wrap

	sideW := 0
	if s.sidebar {
		sideW = sideMaxW
		if sideW > usable/3 {
			sideW = usable / 3
		}
	}
	chatW := usable - sideW
	if chatW < 10 {
		chatW = 10
		sideW = usable - chatW
		if sideW < 0 {
			sideW = 0
		}
	}
	var side []string
	if sideW > 0 {
		side = s.sidebarLines(sideW, bodyRows)
	}
	chat := s.chatLines(chatW, bodyRows)
	for r := 0; r < bodyRows; r++ {
		var line string
		l := sideCell(side, r, sideW)
		if sideW > 0 {
			line = l + " " + chatCell(chat, r)
		} else {
			line = chatCell(chat, r)
		}
		b.WriteString2("\x1b[K", truncVisible(line, usable), "\r\n")
	}
	// status bar
	mode := s.ui.mode
	if mode == "" {
		mode = s.ui.sess.Mode
	}
	status := fmt.Sprintf(" %s · %s/%s · agent %s · mode %s · tokens %d · Ctrl+B sidebar · Ctrl+O menu",
		s.ui.sess.ID, s.ui.provider, s.ui.model, orDash(s.ui.agent), orDash(mode), s.ui.sess.Tokens)
	b.WriteString2("\x1b[7m", truncVisible(status, usable), "\x1b[0m\x1b[K\r\n")
	// input row
	prompt := "❯ "
	if s.menuOpen {
		prompt = "menu › "
	}
	inputRow := prompt + string(s.input)
	b.WriteString2("\x1b[K", truncVisible(inputRow, usable))
	// cursor visible only while typing
	if s.focus == focusInput && !s.menuOpen {
		b.WriteString2("\x1b[?25h")
	}
	fmt.Print(b.String())
}

// writer is a tiny strings.Builder wrapper with a multi-arg WriteString.
type writer struct {
	strings.Builder
}

func (w *writer) WriteString2(parts ...string) {
	for _, p := range parts {
		w.WriteString(p)
	}
}

// sidebarLines renders the sidebar as plain, ANSI-free lines (width = w).
func (s *fsState) sidebarLines(w, rows int) []string {
	lines := make([]string, 0, rows)
	head := " PANELS"
	if s.focus == focusSidebar {
		head = " PANELS ◆ focused"
	}
	lines = append(lines, head)
	for i, name := range panelNames {
		marker := "  "
		if i == s.panel {
			marker = "▸ "
		}
		lines = append(lines, marker+name)
	}
	lines = append(lines, strings.Repeat("─", maxInt(0, minInt(w-1, 24))))
	body := s.panelBodyLines(s.panel, rows-len(lines))
	lines = append(lines, body...)
	return lines
}

// panelBodyLines renders the active panel's items as plain lines.
func (s *fsState) panelBodyLines(panel, max int) []string {
	var items []string
	switch panelNames[panel] {
	case "SESSIONS":
		list, _ := s.ui.store.List(false, s.ui.a.Root)
		for i, sess := range list {
			if i >= max {
				break
			}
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
		items = workspaceFiles(s.ui.a.Root, max)
	}
	if len(items) == 0 {
		return []string{"(empty)"}
	}
	if max > 0 && len(items) > max {
		items = items[:max]
	}
	out := make([]string, 0, len(items))
	for i, it := range items {
		cur := "  "
		if i == s.sel && s.focus == focusSidebar {
			cur = "> "
		}
		out = append(out, cur+it)
	}
	return out
}

// chatLines renders the chat log (+ menu overlay + autocomplete popup) as
// plain lines of width w. Wrapped lines are split into separate rows so no
// raw newline ever lands mid-row.
func (s *fsState) chatLines(w, rows int) []string {
	s.ui.mu.Lock()
	var lines []string
	for _, l := range s.log {
		lines = append(lines, strings.Split(wrap(l, w), "\n")...)
	}
	s.ui.mu.Unlock()
	if len(lines) > rows {
		lines = lines[len(lines)-rows:]
	}
	if s.menuOpen {
		lines = overlayMenu(lines, w, rows, s.menuSel)
	}
	// autocomplete popup just above the input row
	if s.sugOpen && !s.menuOpen {
		for _, pl := range s.popupLines(w) {
			lines = append(lines, pl)
		}
	}
	return lines
}

// popupLines renders the suggestion rows (highlight = inverse) as plain text.
func (s *fsState) popupLines(w int) []string {
	rows := s.sugg
	if len(rows) > popupMaxRows {
		rows = rows[:popupMaxRows]
	}
	if s.sugSel >= len(rows) {
		s.sugSel = len(rows) - 1
	}
	out := make([]string, 0, len(rows)+1)
	out = append(out, strings.Repeat("─", minInt(w-1, 40)))
	for i, c := range rows {
		mark := "  "
		if i == s.sugSel {
			mark = "> "
		}
		out = append(out, mark+"/"+c.name+" — "+c.desc)
	}
	return out
}

// overlayMenu draws the Ctrl+O menu box centered over the chat lines.
func overlayMenu(lines []string, w, rows, sel int) []string {
	boxW := 34
	for _, c := range menuCategories {
		if l := len(c) + 8; l > boxW {
			boxW = l
		}
	}
	box := []string{"┌" + strings.Repeat("─", boxW-2) + "┐", "│ MENU (Ctrl+O closes)          │"}
	for i, c := range menuCategories {
		cur := "  "
		if i == sel {
			cur = "> "
		}
		row := "│ " + cur + c
		row += strings.Repeat(" ", boxW-2-len([]rune(row))-1) + "│"
		box = append(box, row)
	}
	box = append(box, "└"+strings.Repeat("─", boxW-2)+"┘")
	if len(lines) > rows-len(box) {
		lines = lines[:rows-len(box)]
	}
	for len(lines) < rows-len(box) {
		lines = append(lines, "")
	}
	off := (w - boxW) / 2
	if off < 0 {
		off = 0
	}
	for i, bl := range box {
		r := len(lines) - len(box) + i
		if r < 0 || r >= len(lines) {
			continue
		}
		pad := ""
		if off > 0 {
			pad = strings.Repeat(" ", off)
		}
		lines[r] = pad + bl
	}
	return lines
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
		b := k[i]
		if b == 27 { // ESC
			if i+2 < len(k) && (k[i+1] == '[' || k[i+1] == 'O') {
				c := k[i+2]
				switch c {
				case 'A', 'B', 'C', 'D':
					s.escape(string(c))
					i += 3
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

// keyByte dispatches one control/printable byte.
func (s *fsState) keyByte(b byte) {
	switch b {
	case 3: // Ctrl+C: stop the running agent turn; two-stage exit otherwise
		if s.turnCancel != nil {
			s.turnCancel()
			s.logf("· Ctrl+C — stopping the current agent turn…")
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
		s.logf("· press Ctrl+C again within %s to quit (or Ctrl+C during a run only stops the agent)", exitWindow)
		time.AfterFunc(exitWindow, func() {
			s.mu.Lock()
			s.exitArmed = false
			s.mu.Unlock()
		})
	case 2: // Ctrl+B sidebar
		s.sidebar = !s.sidebar
		if s.sidebar {
			s.focus = focusSidebar
			s.sel = 0
		} else {
			s.focus = focusInput
		}
	case 15: // Ctrl+O menu
		s.menuOpen = !s.menuOpen
		s.menuSel = 0
		s.sugOpen = false
	case 9: // Tab: accept suggestion, else toggle focus
		if s.sugOpen {
			s.acceptSuggestion()
			return
		}
		if s.sidebar {
			if s.focus == focusInput {
				s.focus = focusSidebar
			} else {
				s.focus = focusInput
			}
		}
	case 13, 10: // Enter
		s.enter()
	case 127, 8: // backspace
		if n := len(s.input); n > 0 {
			s.input = s.input[:n-1]
			s.recomputeSuggestions(false)
		}
	case 27: // Esc: close popup or menu
		if s.sugOpen {
			s.sugOpen = false
		} else if s.menuOpen {
			s.menuOpen = false
		}
	default:
		if b >= 32 {
			s.typeRune(rune(b))
		}
	}
}

// typeRune inserts a printable rune; typing always returns focus to input.
func (s *fsState) typeRune(r rune) {
	s.focus = focusInput
	s.input = append(s.input, r)
	s.recomputeSuggestions(false)
}

// escape handles CSI sequences: arrows for autocomplete, history, sidebar
// selection and the menu.
func (s *fsState) escape(seq string) {
	switch seq {
	case "A", "OA": // up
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
			if s.histIdx > 0 {
				s.histIdx--
			}
			s.input = []rune(s.history[s.histIdx])
			s.recomputeSuggestions(false)
		}
	case "B", "OB": // down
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
			s.histIdx = len(s.history)
			s.input = nil
		}
		s.recomputeSuggestions(false)
	case "C", "OC": // right: next panel / menu item
		if s.menuOpen {
			if s.menuSel < len(menuCategories)-1 {
				s.menuSel++
			}
			return
		}
		if s.sidebar && s.panel < len(panelNames)-1 {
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
		if s.sidebar && s.panel > 0 {
			s.panel--
			s.sel = 0
		}
	}
}

// panelMaxSel bounds the sidebar selection to the panel's item count.
func (s *fsState) panelMaxSel() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := len(s.panelBodyLines(s.panel, 512))
	if n <= 1 {
		return 0
	}
	return n - 1
}

// recomputeSuggestions rebuilds the popup for the current input.
func (s *fsState) recomputeSuggestions(force bool) {
	s.sugOpen = false
	text := string(s.input)
	if !strings.HasPrefix(text, "/") || s.menuOpen {
		return
	}
	if strings.ContainsAny(text, " \t") {
		return
	}
	if len(text) == 1 && !force {
		return
	}
	s.sugg = slashSuggestions(s.ui.allSlashCommands(), text, 0)
	s.sugOpen = len(s.sugg) > 0
	if s.sugSel >= len(s.sugg) {
		s.sugSel = 0
	}
}

// acceptSuggestion completes the highlighted suggestion into the input.
func (s *fsState) acceptSuggestion() {
	if s.sugSel >= len(s.sugg) {
		return
	}
	s.input = []rune("/" + s.sugg[s.sugSel].name)
	s.sugOpen = false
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
		word := firstWord(string(s.input))
		if word != "/"+s.sugg[minInt(s.sugSel, len(s.sugg)-1)].name {
			s.acceptSuggestion()
			return
		}
		s.sugOpen = false
	}
	text := strings.TrimSpace(string(s.input))
	if text == "" {
		return
	}
	s.input = nil
	s.sugOpen = false
	s.history = append(s.history, text)
	s.histIdx = len(s.history)
	kind := "message"
	if strings.HasPrefix(text, "/") || strings.HasPrefix(text, "!") {
		kind = "command"
	}
	_ = session.HistoryAppend(s.ui.a.Root, s.ui.sess.ID, kind, text)
	if strings.HasPrefix(text, "/") {
		s.logLine("⌘ " + text)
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
		outcome := s.runSlashCaptured(strings.TrimPrefix(text, "/"))
		if outcome == actionQuit {
			s.running = false
		} else if outcome == actionFullscreen {
			s.logLine("already in fullscreen")
		}
		return
	}
	if strings.HasPrefix(text, "!") {
		out := s.captureStdout(func() {
			cmd := exec.Command("sh", "-c", strings.TrimPrefix(text, "!"))
			outBytes, err := cmd.CombinedOutput()
			if err != nil {
				outBytes = append(outBytes, []byte("\n[exit] "+err.Error())...)
			}
			fmt.Fprint(os.Stdout, string(outBytes))
		})
		for _, l := range strings.Split(strings.TrimRight(out, "\n"), "\n") {
			s.logLine(l)
		}
		return
	}
	s.logLine("❯ " + text)
	go s.run(text)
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
	os.Stdout = w
	fn()
	w.Close()
	os.Stdout = old
	out, _ := io.ReadAll(r)
	r.Close()
	return string(out)
}

func firstWord(s string) string {
	if i := strings.IndexAny(s, " \t"); i >= 0 {
		return s[:i]
	}
	return s
}

// run executes a prompt with streaming into the chat log. The turn gets its
// own cancellable context so Ctrl+C stops the agent without touching the
// exit flow.
func (s *fsState) run(prompt string) {
	eng, err := s.ui.a.NewEngine(engineOptsFor(s.ui), s.ui.sess)
	if err != nil {
		s.logLine("engine: " + err.Error())
		return
	}
	s.ui.last = prompt
	ctx, cancel := context.WithCancel(newCtx())
	s.mu.Lock()
	s.turnCancel = cancel
	s.mu.Unlock()
	_, rerr := eng.Run(ctx, prompt)
	s.mu.Lock()
	s.turnCancel = nil
	s.mu.Unlock()
	wasCanceled := ctx.Err() != nil // read BEFORE cancel() below
	cancel()
	if interrupted(rerr) || wasCanceled {
		s.logLine("· turn interrupted — transcript kept; /retry or a new prompt continues")
		return
	}
	if rerr != nil {
		s.logLine("[error] " + rerr.Error())
		return
	}
	s.logLine("· turn complete, " + fmt.Sprint(s.ui.sess.Tokens) + " tokens")
}

// bindRender adapts UI.render for fullscreen log capture. Streaming tokens go
// through the shared streamFilter (no raw <tool> text) and the final answer is
// not logged twice by the result event.
func (s *fsState) bindRender() {
	u := s.ui
	u.render = func(ev engineEvent) {
		switch ev.Type {
		case "token":
			if tok := u.sf.feed(ev.Content); tok != "" {
				s.appendStream(tok)
			}
		case "tool_start":
			s.flushStream()
			s.logLine("→ " + ev.Tool)
		case "tool_end":
			s.flushStream()
			s.logLine("← " + ev.Tool + " [" + fmt.Sprint(ev.Data["status"]) + "]")
		case "phase":
			s.flushStream()
			s.logLine("◇ " + ev.Content)
		case "result":
			s.flushStream()
		case "status":
		case "step":
		case "info":
		}
	}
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
			go s.loadModels()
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
		files := workspaceFiles(s.ui.a.Root, 64)
		if sel < len(files) {
			s.input = append(s.input, []rune("@"+files[sel])...)
		}
	case "SKILLS":
		names := s.ui.a.Skills.Names()
		if sel < len(names) {
			s.input = append(s.input, []rune("use the "+names[sel]+" skill: ")...)
		}
	}
}

// menuActivate drives the Ctrl+O overlay (single-stage: Enter activates).
func (s *fsState) menuActivate() {
	cat := menuCategories[minInt(s.menuSel, len(menuCategories)-1)]
	switch cat {
	case "stats":
		s.logLine(s.ui.a.Stats(30).String())
	case "config":
		s.logLine("provider=" + s.ui.a.Cfg.Provider + " model=" + s.ui.a.Cfg.Model + " permission=" + s.ui.a.Cfg.Permission)
		s.logLine("config files: " + strings.Join(s.ui.a.Files, ", "))
	case "plugins":
		s.panel, s.sidebar, s.menuOpen, s.focus = 5, true, false, focusSidebar
		return
	case "sessions", "providers", "models", "agents", "skills":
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

func truncVisible(s string, w int) string {
	if w <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= w {
		return s
	}
	return string(r[:maxInt(w-1, 0)]) + "…"
}

func sideCell(lines []string, r, w int) string {
	if w <= 0 {
		return ""
	}
	c := ""
	if r < len(lines) {
		c = lines[r]
	}
	return truncVisible(c, w-1)
}

func chatCell(lines []string, r int) string {
	if r < len(lines) {
		return lines[r]
	}
	return ""
}

func wrap(s string, w int) string {
	if w <= 0 {
		return s
	}
	var out []string
	for _, para := range strings.Split(s, "\n") {
		r := []rune(para)
		if len(r) == 0 {
			out = append(out, "")
			continue
		}
		for i := 0; i < len(r); i += w {
			end := minInt(i+w, len(r))
			out = append(out, string(r[i:end]))
		}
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
