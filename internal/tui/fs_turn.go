package tui

import (
	"context"
	"fmt"
	"github.com/SeedHosein/nexuscode/internal/engine"
	"github.com/SeedHosein/nexuscode/internal/permission"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

// Only log/output and model discovery use locks. Workers send lifecycle
// changes to the terminal loop; never consult the current tab for routing.
type fsPermission struct {
	canRemember, always bool
	offset              int
	question            string
	reply               chan bool
}

func (s *fsState) ask(ctx context.Context, op, target string) bool {
	s.askMu.Lock()
	defer s.askMu.Unlock()
	req := &fsPermission{canRemember: permission.CanRemember(op, target), question: fmt.Sprintf("Allow %s %q?", op, target), reply: make(chan bool, 1)}
	select {
	case <-ctx.Done():
		return false
	case s.ws.events <- func() {
		if ctx.Err() == nil {
			s.pending = req
		}
	}:
	}
	select {
	case <-ctx.Done():
		return false
	case yes := <-req.reply:
		return yes && ctx.Err() == nil && (!req.always || permission.Remember(op, target))
	}
}
func (s *fsState) answer(yes bool) {
	if s.pending != nil {
		s.pending.reply <- yes
		s.pending = nil
	}
}
func (s *fsState) stop() {
	if s.turnCancel != nil {
		s.turnCancel()
		s.answer(false)
		s.logLine("Stopping this task…")
	}
}
func (w *fsWorkspace) allTabs() []*fsState {
	return append(w.tabs[:len(w.tabs):len(w.tabs)], w.closed...)
}
func (w *fsWorkspace) busy() int {
	n := 0
	for _, t := range w.allTabs() {
		if t.turnCancel != nil {
			n++
		}
	}
	return n
}
func (w *fsWorkspace) quit() {
	if w.busy() > 0 {
		w.confirm = true
		return
	}
	w.active.running = false
}
func (w *fsWorkspace) shutdown() {
	for _, s := range w.allTabs() {
		s.stop()
	}
	for w.busy() > 0 {
		(<-w.events)()
	}
}
func (s *fsState) start(work func(context.Context) error) {
	ctx, cancel := context.WithCancel(newCtx())
	s.turnCancel = cancel
	s.unseen = false
	go func() {
		err := work(ctx)
		s.ws.events <- func() {
			if ctx.Err() != nil || interrupted(err) {
				s.logLine(glyphs.bullet + "turn interrupted — transcript kept; /retry or a new prompt continues")
			} else if err != nil {
				s.logLine("[error] " + err.Error())
			}
			cancel()
			s.turnCancel = nil
			s.turnEng = nil
			s.pending = nil
			s.unseen = s.ws.active != s
		}
	}()
}
func (s *fsState) run(prompt string) { s.runAgent("", prompt) }
func (s *fsState) runAgent(kind, prompt string) {
	u := s.ui
	opts := engineOptsFor(u)
	sess := *u.sess
	if kind == "" {
		u.last = prompt
	}
	s.start(func(ctx context.Context) error {
		opts.Ask = func(op, target string) bool { return s.ask(ctx, op, target) }
		eng, err := u.a.NewEngine(opts, &sess)
		if err != nil {
			return err
		}
		eng.JoinToolsOnCancel()
		s.ws.events <- func() { s.turnEng = eng }
		var out string
		switch kind {
		case "/fix":
			out, err = eng.FixRound(ctx, prompt, engine.OrchestratorOpts{})
		case "/orchestrate":
			re := regexp.MustCompile(`\s*--reviewer\s+(\S+)`)
			reviewer := "review"
			if m := re.FindStringSubmatch(prompt); m != nil {
				reviewer = m[1]
				prompt = re.ReplaceAllString(prompt, "")
			}
			out, err = eng.Orchestrate(ctx, strings.Trim(strings.TrimSpace(prompt), `"`), engine.OrchestratorOpts{Reviewer: reviewer})
		default:
			_, err = eng.Run(ctx, prompt)
		}
		s.ws.events <- func() { u.sess = &sess }
		if out != "" {
			s.logLine(out)
		}
		if err == nil {
			s.logf("%sturn complete, %d tokens", glyphs.bullet, sess.Tokens)
		}
		return err
	})
}
func (s *fsState) shell(text string) {
	s.start(func(ctx context.Context) error {
		sh, args := shellInvocation(strings.TrimSpace(text[1:]))
		cmd := exec.CommandContext(ctx, sh, args...)
		cmd.Dir = s.ui.a.Root
		cmd.WaitDelay = time.Second
		out, err := cmd.CombinedOutput()
		s.logLine(strings.TrimRight(ansiRe.ReplaceAllString(string(out), ""), "\n"))
		return err
	})
}
