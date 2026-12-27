package tui

import (
	"fmt"
	"github.com/SeedHosein/nexuscode/internal/app"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// The terminal loop owns navigation and session identity. A tab stays at
// the same address for its lifetime, including while closed or hidden.
type fsWorkspace struct {
	diff         frameDiff
	tabs, closed []*fsState
	active       *fsState
	events       chan func()
	confirm      bool
	left, right  *fsState
	menuX        int
	hits         []fsHit
	panes        []fsPane
}

func newWorkspace(u *UI) *fsWorkspace {
	w := &fsWorkspace{events: make(chan func(), 64)}
	w.attach(u)
	return w
}
func (w *fsWorkspace) attach(u *UI) {
	s := &fsState{ws: w, ui: u, sidebar: true, running: true, panels: panelNames, pal: detectPalette()}
	s.logf("nexuscode %s fullscreen", appVersion())
	s.logf("session %s (%s)", u.sess.ID, u.sess.Name)
	s.loadTranscript()
	s.companyInit()
	s.bindRender()
	s.history = u.historyTexts()
	s.histIdx = len(s.history)
	w.tabs = append(w.tabs, s)
	w.selectTab(s)
	s.loadModels()
}
func (w *fsWorkspace) selectTab(t *fsState) {
	if old := w.active; old != nil {
		if w.left != nil && t != w.left && t != w.right {
			if old == w.left {
				w.left = t
			} else {
				w.right = t
			}
		}
		t.width, t.height, t.sidebar = old.width, old.height, old.sidebar
		old.menuOpen = false
	}
	w.active = t
	t.unseen = false
	t.focus = focusInput
}
func (w *fsWorkspace) cycle() { w.selectTab(w.tabs[(slices.Index(w.tabs, w.active)+1)%len(w.tabs)]) }
func (w *fsWorkspace) closeTab() {
	s := w.active
	if len(w.tabs) == 1 {
		w.open(s.ui.a.Root, "")
		if w.active == s {
			return
		}
	}
	other := w.left
	if s == other {
		other = w.right
	}
	w.left, w.right = nil, nil
	i := slices.Index(w.tabs, s)
	w.closed = append(w.closed, s)
	w.tabs = slices.Delete(w.tabs, i, i+1)
	if other != nil {
		w.selectTab(other)
	} else {
		w.selectTab(w.tabs[min(i, len(w.tabs)-1)])
	}
}
func (w *fsWorkspace) reopen() {
	if n := len(w.closed); n > 0 {
		w.open("", w.closed[n-1].ui.sess.ID)
	} else {
		w.active.logLine("No closed tabs")
	}
}
func (w *fsWorkspace) open(root, id string) {
	if err := w.load(root, id); err != nil {
		w.active.logf("[error] %v", err)
	}
}
func (w *fsWorkspace) load(root, id string) error {
	u := w.active.ui
	if id != "" {
		for _, t := range w.tabs {
			if t.ui.sess.ID == id {
				w.selectTab(t)
				return nil
			}
		}
		for i, t := range w.closed {
			if t.ui.sess.ID == id {
				w.closed = slices.Delete(w.closed, i, i+1)
				w.tabs = append(w.tabs, t)
				w.selectTab(t)
				return nil
			}
		}
		sess, err := u.store.Load(id)
		if err != nil {
			return err
		}
		root = sess.Root
	}
	if root == "" {
		root = u.a.Root
	} else if !filepath.IsAbs(root) {
		root = filepath.Join(u.a.Root, root)
	}
	info, err := os.Stat(root)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("not a directory: %s", root)
	}
	a, err := app.Load(root)
	if err != nil {
		return err
	}
	sess, store, err := a.NewSession(app.EngineOpts{}, id, false, id == "" && strings.HasPrefix(u.sess.ID, "adhoc-"))
	if err != nil {
		return err
	}
	v := &UI{a: a, sess: sess, store: store, reader: u.reader, maxSteps: u.maxSteps, color: u.color, agent: sess.Agent, mode: sess.Mode, provider: sess.Provider, model: sess.Model}
	if v.provider == "" {
		v.provider = a.Cfg.Provider
	}
	if v.model == "" {
		v.model = a.Cfg.Model
	}
	w.attach(v)
	return nil
}
func (s *fsState) workspaceKey(b byte) bool {
	w := s.ws
	switch b {
	case 17:
		w.quit()
	case 3:
		if s.turnCancel != nil {
			s.stop()
		} else if w.busy() > 0 {
			w.quit()
		} else {
			return false
		}
	case 20:
		w.open("", "")
	case 23:
		w.closeTab()
	case 18:
		w.reopen()
	case 6:
		w.focusOther()
	case 14:
		w.cycle()
	case 19:
		w.split()
	default:
		return false
	}
	return true
}
func (s *fsState) workspaceCommand(text string) bool {
	cmd := firstWord(text)
	args := strings.TrimSpace(text[len(cmd):])
	switch cmd {
	case "/quit", "/exit", "/q":
		s.ws.quit()
	case "/open":
		if args == "" {
			s.panel, s.sel, s.sidebar, s.focus = 0, 0, true, focusSidebar
		} else {
			s.ws.open("", args)
		}
	case "/new":
		s.ws.open(strings.Trim(args, `"`), "")
	case "/reopen":
		s.ws.reopen()
	case "/close":
		s.ws.closeTab()
	default:
		if s.turnCancel != nil {
			return false
		}
		switch cmd {
		case "/delete":
			for _, tab := range s.ws.allTabs() {
				if tab.ui.sess.ID == args {
					s.logLine("Refusing to delete an open session")
					return true
				}
			}
			return false
		case "/retry":
			if s.ui.last != "" {
				s.run(s.ui.last)
			} else {
				s.logLine("nothing to retry")
			}
		case "/fix", "/orchestrate":
			if args != "" {
				s.runAgent(cmd, args)
			} else {
				s.logLine("usage: " + cmd + " <task>")
			}
		case "/fork":
			cp, err := s.ui.store.Fork(s.ui.sess.ID, atoiOr0(args))
			if err != nil {
				s.logLine(err.Error())
			} else {
				s.ws.open("", cp.ID)
			}
		default:
			if strings.HasPrefix(cmd, "/") && (cmd == "/browse" || !slashKnown(builtinSlash, cmd[1:])) {
				if body, ok := s.ui.pluginSlash(cmd[1:]); ok {
					s.run(strings.ReplaceAll(body, "$ARGS", args))
					return true
				}
			}
			return false
		}
	}
	return true
}
func (s *fsState) sessionItems() []string {
	var lines []string
	seen := map[string]bool{}
	s.sessionIDs = nil
	add := func(id, name, root, mark string) {
		if seen[id] {
			return
		}
		seen[id] = true
		s.sessionIDs = append(s.sessionIDs, id)
		lines = append(lines, mark+" "+cleanLabel(filepath.Base(root)+"/"+name)+" "+id)
	}
	for i, t := range s.ws.tabs {
		sess := t.ui.sess
		add(sess.ID, sess.Name, t.ui.a.Root, t.signal(s.pal)+fmt.Sprintf("%d", i+1))
	}
	for i := len(s.ws.closed) - 1; i >= 0; i-- {
		t := s.ws.closed[i]
		add(t.ui.sess.ID, t.ui.sess.Name, t.ui.a.Root, t.signal(s.pal)+"↶")
	}
	list, _ := s.ui.store.List(true, "")
	for _, sess := range list {
		add(sess.ID, sess.Name, sess.Root, pinMark(sess.Pin))
	}
	return lines
}

// Relative destinations are relative to the tab, never the process cwd.
func (s *fsState) rootCommand(text string) string {
	if firstWord(text) != "/export" {
		return text
	}
	path := strings.Trim(strings.TrimSpace(text[len("/export"):]), `"'`)
	if path == "" {
		path = s.ui.sess.ID + ".md"
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(s.ui.a.Root, path)
	}
	return "/export " + path
}
