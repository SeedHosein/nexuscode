package tui

// Fullscreen v2 (FR-14.3): alternate-screen UI with status bar, scrollback,
// inline input, collapsible sidebar (Ctrl+B) with SESSIONS / PROVIDERS /
// MODELS / AGENTS / SKILLS / PLUGINS / FILES panels, and the two-level menu
// overlay (Ctrl+O). Model discovery loads in the background, never blocking
// the UI (FR-4.4, NFR-2).

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

type fsState struct {
	ui        *UI
	log       []string
	input     string
	history   []string
	histIdx   int
	sidebar   bool
	panel     int
	sel       int
	menuOpen  bool
	menuStage int
	menuSel   int
	running   bool
	mu        sync.Mutex
	panels    []string
	models    []string // async-loaded model list
	width     int
	height    int
}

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

	s := &fsState{ui: u, sidebar: true, running: true, panels: panelNames}
	s.resize()
	fmt.Print("\x1b[?1049h\x1b[?25l") // alt screen + hide cursor
	defer fmt.Print("\x1b[?25h\x1b[?1049l")
	s.logf("nexuscode %s fullscreen — Ctrl+B sidebar · Ctrl+O menu · type /help · Ctrl+C quit", appVersion())
	s.logf("session %s (%s)", u.sess.ID, u.sess.Name)
	s.bindRender()
	go s.loadModels() // non-blocking background model loading

	keys := make(chan []byte, 64)
	go func() {
		buf := make([]byte, 16)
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
}

func (s *fsState) logLine(line string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.log = append(s.log, line)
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

// render paints the whole frame: sidebar + chat + status bar + input.
func (s *fsState) render() {
	s.mu.Lock()
	defer s.mu.Unlock()
	var b strings.Builder
	b.WriteString("\x1b[H\x1b[2J") // home + clear
	rows, cols := s.height, s.width
	bodyRows := rows - 2 // status bar + input

	side := ""
	if s.sidebar {
		sideW := 28
		if sideW > cols/3 {
			sideW = cols / 3
		}
		side = s.renderSidebar(sideW, bodyRows)
	}
	chatW := cols - visibleWidth(side)
	chat := s.renderChat(chatW, bodyRows)

	for r := 0; r < bodyRows; r++ {
		l := sideLine(side, r)
		c := chatLine(chat, r)
		line := l + c
		b.WriteString("\x1b[K")
		b.WriteString(truncVisible(line, cols))
		b.WriteString("\r\n")
	}
	// status bar
	mode := s.ui.mode
	if mode == "" {
		mode = s.ui.sess.Mode
	}
	status := fmt.Sprintf(" %s · %s/%s · agent %s · tokens %d · Ctrl+B sidebar Ctrl+O menu",
		s.ui.sess.ID, s.ui.provider, s.ui.model, orDash(s.ui.agent), s.ui.sess.Tokens)
	b.WriteString("\x1b[7m" + truncVisible(pad(status, cols), cols) + "\x1b[0m\r\n")
	// input line
	prompt := "❯ "
	if s.menuOpen {
		prompt = "menu › "
	}
	b.WriteString("\x1b[K" + prompt + truncVisible(s.input, cols-2))
	fmt.Print(b.String())
}

func (s *fsState) renderSidebar(w, rows int) string {
	var b strings.Builder
	b.WriteString(pad(" PANELS (←/→ fold, Enter select) ", w) + "\n")
	for i, name := range panelNames {
		marker := "  "
		if i == s.panel {
			marker = "▸ "
		}
		b.WriteString(marker + name + "\n")
	}
	b.WriteString(strings.Repeat("─", minInt(w, 28)) + "\n")
	b.WriteString(s.panelBody(s.panel, s.sel, rows-11))
	// pad to w
	lines := strings.Split(b.String(), "\n")
	for i, l := range lines {
		lines[i] = truncVisible(l, w-1) + "\x1b[K"
	}
	return strings.Join(lines, "\n") + "\n"
}

func (s *fsState) panelBody(panel int, sel, max int) string {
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
		for name := range s.ui.a.Cfg.Providers {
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
		return "(empty)"
	}
	var b strings.Builder
	for i, it := range items {
		cur := "  "
		if i == sel {
			cur = "> "
		}
		b.WriteString(cur + it + "\n")
	}
	return b.String()
}

func (s *fsState) renderChat(w, rows int) string {
	s.ui.mu.Lock()
	lines := make([]string, 0, len(s.log))
	for _, l := range s.log {
		lines = append(lines, wrap(l, w))
	}
	s.ui.mu.Unlock()
	if len(lines) > rows {
		lines = lines[len(lines)-rows:]
	}
	return strings.Join(lines, "\n") + "\n"
}

// key handles one raw key sequence.
func (s *fsState) key(k []byte) {
	str := string(k)
	switch {
	case k[0] == 3: // Ctrl+C
		s.running = false
		return
	case k[0] == 2: // Ctrl+B sidebar
		s.sidebar = !s.sidebar
		return
	case k[0] == 15: // Ctrl+O menu
		s.menuOpen = !s.menuOpen
		s.menuStage = 0
		s.menuSel = 0
		return
	case strings.HasPrefix(str, "\x1b["):
		s.escape(strings.TrimPrefix(str, "\x1b["))
		return
	case k[0] == 13 || k[0] == 10: // Enter
		s.enter()
		return
	case k[0] == 127 || k[0] == 8: // backspace
		r := []rune(s.input)
		if len(r) > 0 {
			s.input = string(r[:len(r)-1])
		}
		return
	case k[0] < 32:
		return
	}
	s.input += str
}

// escape handles CSI sequences: arrows for panel fold/selection & history.
func (s *fsState) escape(seq string) {
	switch seq {
	case "A": // up: history when input focused, selection in sidebar
		if s.menuOpen {
			if s.menuSel > 0 {
				s.menuSel--
			}
			return
		}
		if len(s.history) > 0 {
			if s.histIdx > 0 {
				s.histIdx--
			}
			s.input = s.history[s.histIdx]
		}
	case "B": // down
		if s.menuOpen {
			s.menuSel++
			return
		}
		if s.histIdx < len(s.history)-1 {
			s.histIdx++
			s.input = s.history[s.histIdx]
		} else {
			s.histIdx = len(s.history)
			s.input = ""
		}
	case "C": // right: next panel / menu item
		if s.menuOpen {
			s.menuSel++
		} else if s.sidebar && s.panel < len(panelNames)-1 {
			s.panel++
			s.sel = 0
		}
	case "D": // left: previous panel / fold header
		if s.menuOpen {
			if s.menuSel > 0 {
				s.menuSel--
			}
		} else if s.sidebar && s.panel > 0 {
			s.panel--
			s.sel = 0
		}
	}
}

// enter submits input or activates the sidebar selection.
func (s *fsState) enter() {
	if s.menuOpen {
		s.menuActivate()
		return
	}
	if s.sidebar && s.input == "" {
		s.panelSelect()
		return
	}
	text := strings.TrimSpace(s.input)
	if text == "" {
		return
	}
	s.input = ""
	s.history = append(s.history, text)
	s.histIdx = len(s.history)
	if strings.HasPrefix(text, "/") {
		s.logLine("⌘ " + text)
		outcome := s.ui.slash(strings.TrimPrefix(text, "/"))
		if outcome == actionQuit {
			s.running = false
		} else if outcome == actionFullscreen {
			s.logLine("already in fullscreen")
		}
		return
	}
	if strings.HasPrefix(text, "!") {
		out, err := exec.Command("sh", "-c", strings.TrimPrefix(text, "!")).CombinedOutput()
		for _, l := range strings.Split(strings.TrimRight(string(out), "\n"), "\n") {
			s.logLine(l)
		}
		if err != nil {
			s.logLine("[exit] " + err.Error())
		}
		return
	}
	s.logLine("❯ " + text)
	go s.run(text)
}

// run executes a prompt with streaming into the chat log.
func (s *fsState) run(prompt string) {
	eng, err := s.ui.a.NewEngine(engineOptsFor(s.ui), s.ui.sess)
	if err != nil {
		s.logLine("engine: " + err.Error())
		return
	}
	s.ui.last = prompt
	_, rerr := eng.Run(newCtx(), prompt)
	if rerr != nil {
		s.logLine("[error] " + rerr.Error())
	}
	s.logLine("· turn complete, " + fmt.Sprint(s.ui.sess.Tokens) + " tokens")
}

// bindRender adapts UI.render for fullscreen log capture.
func (s *fsState) bindRender() {
	u := s.ui
	u.render = func(ev engineEvent) {
		switch ev.Type {
		case "token":
			s.appendStream(ev.Content)
		case "tool_start":
			s.logLine("→ " + ev.Tool)
		case "tool_end":
			s.logLine("← " + ev.Tool + " [" + fmt.Sprint(ev.Data["status"]) + "]")
		case "phase":
			s.logLine("◇ " + ev.Content)
		case "result":
			s.logLine(ev.Content)
		}
	}
}

func (s *fsState) appendStream(tok string) {
	// append streaming tokens to the last log line
	s.mu.Lock()
	defer s.mu.Unlock()
	if n := len(s.log); n > 0 {
		s.log[n-1] += tok
	} else {
		s.log = append(s.log, tok)
	}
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
			s.input += "@" + files[sel]
		}
	case "SKILLS":
		names := s.ui.a.Skills.Names()
		if sel < len(names) {
			s.input += "/skill? " + names[sel] + " — use the skill tool in a prompt"
		}
	}
}

// menuActivate drives the two-level Ctrl+O overlay.
func (s *fsState) menuActivate() {
	if s.menuStage == 0 {
		s.menuStage = 1
		s.menuSel = 0
		return
	}
	cat := menuCategories[minInt(s.menuSel, len(menuCategories)-1)]
	switch cat {
	case "stats":
		s.logLine(s.ui.a.Stats(30).String())
	case "config":
		s.logLine("provider=" + s.ui.a.Cfg.Provider + " model=" + s.ui.a.Cfg.Model + " permission=" + s.ui.a.Cfg.Permission)
		s.logLine("config files: " + strings.Join(s.ui.a.Files, ", "))
	case "plugins":
		s.panel, s.sidebar, s.menuOpen = 5, true, false
		return
	case "sessions", "providers", "models", "agents", "skills":
		for i, p := range panelNames {
			if strings.EqualFold(p, cat) {
				s.panel, s.sidebar, s.menuOpen = i, true, false
				return
			}
		}
	}
	s.menuOpen = false
}

// --- text helpers -----------------------------------------------------------

func truncVisible(s string, w int) string {
	r := []rune(s)
	if len(r) <= w {
		return s
	}
	return string(r[:maxInt(w-1, 0)]) + "…"
}

func visibleWidth(s string) int {
	lines := strings.Split(s, "\n")
	w := 0
	for _, l := range lines {
		if n := len([]rune(l)); n > w {
			w = n
		}
	}
	return w
}

func pad(s string, w int) string {
	if len(s) >= w {
		return s
	}
	return s + strings.Repeat(" ", w-len(s))
}

func wrap(s string, w int) string {
	if w <= 0 {
		return s
	}
	var out []string
	for _, para := range strings.Split(s, "\n") {
		r := []rune(para)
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
		return "build"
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
