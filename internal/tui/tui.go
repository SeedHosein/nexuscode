// Package tui implements the interactive surfaces (FR-14): the classic REPL
// with the full slash-command suite and the fullscreen v2 alternate-screen UI
// with sidebar panels and the two-level menu overlay.
package tui

import (
	"bufio"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/SeedHosein/nexuscode/internal/app"
	"github.com/SeedHosein/nexuscode/internal/engine"
	"github.com/SeedHosein/nexuscode/internal/model"
	"github.com/SeedHosein/nexuscode/internal/permission"
	"github.com/SeedHosein/nexuscode/internal/session"
)

// loop outcomes
const (
	actionNone = iota
	actionQuit
	actionFullscreen
	actionCompany
)

func newCtx() context.Context { return context.Background() }

// Options configure the interactive run.
type Options struct {
	Root       string
	Agent      string
	Mode       string
	Continue   bool
	SessionID  string
	Fullscreen bool
	NoSession  bool
	MaxSteps   int
	Effort     string
}

// UI holds one interactive session's state.
type UI struct {
	a         *app.App
	sess      *session.Session
	store     *session.Store
	reader    *bufio.Reader
	agent     string
	mode      string
	maxSteps  int
	provider  string
	model     string
	effort    string
	last      string
	color     bool
	sf        streamFilter // strips raw <tool> spans from streamed text
	sigMu     sync.Mutex   // guards busy/cancelRun for the SIGINT handler
	busy      bool         // an agent turn is running
	cancelRun context.CancelFunc
	exit      exitGuard  // two-stage Ctrl+C exit window
	mu        sync.Mutex // guards sess during concurrent renders
	render    func(engine.Event)
	// completion caches (shared by the classic editor and fullscreen)
	modelsOnce sync.Once
	models     []string
	modelsErr  error
	fileMu     sync.Mutex
	fileIdx    []string
	fileAt     time.Time
	// company mode (FR-21)
	companyLive   *engine.Company
	companyCancel context.CancelFunc
	companyDone   func()
	companyTask   string // pending /company request chained from fullscreen
	// live steering + expandable tool/subagent output
	steerMu      sync.Mutex
	steerStop    func()
	lastOutput   string
	lastOutTitle string
	classicTag   bool
}

// atFileRe carries @file references into the prompt: closed @"path" / @'path',
// an unclosed @"path at the end of the line (mid-completion), or a bare @path
// (paths with spaces must be quoted).
var atFileRe = regexp.MustCompile(`@"([^"]*)"|@'([^']*)'|@"([^"]*)$|@'([^']*)$|@([^\s@]+)`)

// Run starts the interactive loop.
func Run(o Options) error {
	initGlyphs()
	a, err := app.Load(o.Root)
	if err != nil {
		return err
	}
	tty := isTTY(os.Stdin)
	if err := app.EnsureWorkspace(o.Root, tty); err != nil {
		return err
	}
	sess, store, err := a.NewSession(app.EngineOpts{}, o.SessionID, o.Continue, o.NoSession)
	if err != nil {
		return err
	}
	u := &UI{
		a: a, sess: sess, store: store,
		reader:   bufio.NewReader(os.Stdin),
		agent:    o.Agent,
		mode:     o.Mode,
		maxSteps: o.MaxSteps,
		color:    os.Getenv("NO_COLOR") == "" && tty,
		provider: a.Cfg.Provider,
		model:    a.Cfg.Model,
		effort:   o.Effort,
	}
	u.render = u.renderClassic
	restoreConsole := consoleSetup()
	defer restoreConsole()
	var runErr error
	if o.Fullscreen {
		runErr = u.fullscreen()
		// /company inside fullscreen chains into the company surface
		if runErr == nil && u.companyTask != "" {
			if cerr := u.companyChain(); cerr != nil {
				runErr = cerr
			}
		}
	} else {
		runErr = u.classic()
	}
	if runErr == nil && !o.NoSession && isTTY(os.Stdin) {
		// resume hint (v1.7.5): picking the session back up must be one line
		fmt.Println()
		fmt.Println(u.paint("continue this session:  nexuscode session " + u.sess.ID))
		fmt.Println(u.paint("or open the most recent one:  nexuscode -c"))
	}
	return runErr
}

func isTTY(f *os.File) bool {
	st, err := f.Stat()
	if err != nil {
		return false
	}
	return st.Mode()&os.ModeCharDevice != 0
}

func (u *UI) paint(s string) string {
	if !u.color {
		return s
	}
	return "\x1b[36m" + s + "\x1b[0m"
}

func (u *UI) routeLabel() string {
	if u.a == nil || u.a.Cfg == nil {
		return orDash(u.model)
	}
	name, id := u.provider, u.model
	if id == "" {
		id = u.a.Cfg.Model
	}
	if prefix, rest, ok := strings.Cut(id, "/"); ok && !strings.ContainsAny(prefix, ".-_ ") {
		if _, exists := u.a.Cfg.Providers[prefix]; exists {
			name, id = prefix, rest
		}
	}
	p, ok := u.a.Cfg.Providers[name]
	if !ok {
		return "unknown provider"
	}
	if id == "" {
		id = p.Model
	}
	dest := p.Destination()
	if dest == "" {
		dest = "unavailable"
	}
	if p.Type == "mock" {
		dest = "local"
	}
	return dest + " · " + name + "/" + orDash(id)
}

func (u *UI) banner() {
	fmt.Println()
	fmt.Println(u.paint(" n  nexuscode") + "  " + app.Version)
	fmt.Printf("    Session  %s · %s\n", u.sess.Name, u.sess.ID)
	fmt.Printf("    Model    %s · %s\n", u.routeLabel(), orDash(u.mode))
	fmt.Println()
	fmt.Println(u.paint("    /help commands · / or Tab menu · @ files · ↑/↓ history"))
	fmt.Println(u.paint("    Plain text to chat · ! shell"))
	fmt.Println()
}

func (u *UI) classic() error {
	stopSig := u.watchSIGINT()
	defer stopSig()
	u.banner()
	for {
		line, err := u.readLine()
		if err != nil {
			if errors.Is(err, errQuitNow) {
				fmt.Println("bye")
				return nil
			}
			fmt.Println()
			return nil
		}
		u.exit.disarm() // submitted input cancels a pending exit window
		switch u.handle(line) {
		case actionQuit:
			fmt.Println("bye")
			return nil
		case actionFullscreen:
			return u.fullscreen()
		case actionCompany:
			if err := u.companyChain(); err != nil {
				return err
			}
			// back to the REPL — the company surface has returned
		}
	}
}

func (u *UI) handle(line string) int {
	if strings.TrimSpace(line) == "" {
		return actionNone
	}
	if strings.HasPrefix(line, "!") {
		u.handleShellPassthrough(line)
		return actionNone
	}
	if strings.HasPrefix(line, "/") {
		_ = session.HistoryAppend(u.a.Root, u.sess.ID, "command", line)
		return u.slash(strings.TrimSpace(line[1:]))
	}
	// prompts are recorded once, as "message", inside prompt()
	u.prompt(line)
	return actionNone
}

// prompt runs one agentic turn with streaming render.
func (u *UI) prompt(prompt string) {
	prompt = atFileRe.ReplaceAllStringFunc(prompt, func(m string) string {
		// @"quoted path", @'quoted path' or @plain-path (spaces need quotes)
		var p string
		for _, g := range atFileRe.FindStringSubmatch(m)[1:] {
			if g != "" {
				p = g
				break
			}
		}
		if p == "" {
			return m
		}
		if !filepath.IsAbs(p) {
			p = filepath.Join(u.a.Root, p)
		}
		return p
	})
	u.last = prompt
	eng, err := u.a.NewEngine(app.EngineOpts{
		Agent:           u.agent,
		MaxSteps:        u.maxSteps,
		Mode:            u.mode,
		Provider:        u.provider,
		Model:           u.model,
		ReasoningEffort: u.effort,
		Ask:             u.ask,
		Events:          u.render,
	}, u.sess)
	if err != nil {
		fmt.Println("engine error:", err)
		return
	}
	_ = session.HistoryAppend(u.a.Root, u.sess.ID, "message", prompt)
	ctx, done := u.turnContext() // Ctrl+C cancels the turn, never the session
	stopSteer := u.startClassicSteering(eng)
	fmt.Println(u.paint(glyphs.bullet + "live steering: type a message and press Enter while the agent works (Ctrl+C stops the turn)"))
	final, err := eng.Run(ctx, prompt)
	u.stopClassicSteering(stopSteer)
	done()
	if interrupted(err) {
		fmt.Println("\n" + glyphs.bullet + "agent turn interrupted — transcript kept; continue with /retry or a new prompt")
		return
	}
	if err != nil {
		fmt.Println("\n[error]", err)
		return
	}
	if final != "" {
		fmt.Println()
	}
}

// startClassicSteering reads complete lines while a classic turn is running
// and delivers them to the engine immediately. The duplicated nonblocking
// descriptor lets the reader be stopped without disturbing the next prompt.
func (u *UI) startClassicSteering(eng *engine.Engine) func() {
	if !isTTY(os.Stdin) {
		return func() {}
	}
	keys, stop := terminalInput(os.Stdin)
	done := make(chan struct{})
	var once sync.Once
	stopFn := func() {
		once.Do(func() {
			close(done)
			stop()
		})
	}
	u.steerMu.Lock()
	u.steerStop = stopFn
	u.steerMu.Unlock()
	go func() {
		var buf []byte
		for {
			select {
			case chunk, ok := <-keys:
				if !ok {
					return
				}
				for _, b := range chunk {
					switch b {
					case '\n', '\r':
						line := strings.TrimSpace(string(buf))
						buf = nil
						if line == "" {
							continue
						}
						if line == "/config sources" {
							fmt.Print(u.a.Cfg.Sources())
							continue
						}
						if !eng.Steer(line) {
							fmt.Print("\n" + glyphs.bullet + "steering was not accepted right now — wait for the next step\n")
						}
					case 127, 8:
						if len(buf) > 0 {
							buf = buf[:len(buf)-1]
						}
					default:
						if b >= 32 {
							buf = append(buf, b)
						}
					}
				}
			case <-done:
				return
			}
		}
	}()
	return stopFn
}

func (u *UI) stopClassicSteering(stop func()) {
	if stop != nil {
		stop()
	}
	u.steerMu.Lock()
	u.steerStop = nil
	u.steerMu.Unlock()
}

// pauseClassicSteering stops reading while a permission prompt owns stdin.
func (u *UI) pauseClassicSteering() {
	u.steerMu.Lock()
	stop := u.steerStop
	u.steerStop = nil
	u.steerMu.Unlock()
	if stop != nil {
		stop()
	}
}

func (u *UI) ask(op, target string) bool {
	u.pauseClassicSteering()
	return PromptPermission(u.reader, os.Stdout, op, target)
}

// PromptPermission handles line-oriented approvals in classic and CLI sessions.
func PromptPermission(in *bufio.Reader, out io.Writer, op, target string) bool {
	choices := "[y/N]"
	eligible := permission.CanRemember(op, target)
	if eligible {
		choices = "[y] Once / [a] Always Allow / [N] Deny"
	}
	if _, err := fmt.Fprintf(out, "\n[permission] allow %s %q? %s ", op, target, choices); err != nil {
		return false
	}
	line, err := in.ReadString('\n')
	if err != nil {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "y", "yes":
		return true
	case "a", "always", "always allow":
		return eligible && permission.Remember(op, target)
	}
	return false
}

// renderClassic streams engine events to the classic REPL (FR-1.6).
// Tokens stream through the streamFilter so raw `<tool>` protocol text is not
// printed (the →/← tool lines already report each call), and the final answer
// is not re-printed by the result event (it was already streamed).
func (u *UI) renderClassic(ev engine.Event) {
	src, _ := ev.Data["source"].(string)
	agent, _ := ev.Data["agent"].(string)
	parent, _ := ev.Data["parent_agent"].(string)
	switch ev.Type {
	case "token":
		if src == "subagent" || src == "parent" {
			fmt.Printf("\n[%s%s] ", src, agentSuffix(agent))
		} else if u.classicTag {
			fmt.Print("\n[agent] ")
			u.classicTag = false
		}
		fmt.Print(u.sf.feed(ev.Content))
	case "tool_start":
		fmt.Print(u.sf.flush())
		u.classicTag = true
		fmt.Printf("\n%s[tool] %s\n", glyphs.arrowR, ev.Tool)
	case "tool_end":
		u.classicTag = true
		u.lastOutput = ev.Content
		u.lastOutTitle = "tool " + ev.Tool
		fmt.Printf("%s[tool] %s [%s] · /output to view result\n", glyphs.arrowL, ev.Tool, ev.Data["status"])
	case "phase":
		fmt.Print(u.sf.flush())
		u.classicTag = true
		fmt.Printf("\n%s[system] %s\n", glyphs.phase, ev.Content)
	case "user_steer":
		fmt.Print(u.sf.flush())
		u.classicTag = true
		fmt.Printf("\n%s[you · steering] %s\n", glyphs.prompt, ev.Content)
	case "parent_guidance":
		fmt.Print(u.sf.flush())
		u.classicTag = true
		fmt.Printf("\n[parent%s] %s\n", agentSuffix(parent), ev.Content)
	case "steer_start":
		fmt.Print(u.sf.flush())
		u.classicTag = true
		fmt.Printf("\n[agent · steering] ")
	case "steer_token":
		fmt.Print(ev.Content)
	case "steer_result":
		fmt.Println()
		u.classicTag = true
	case "steer_error":
		fmt.Printf("\n[steering error] %s\n", ev.Content)
		u.classicTag = true
	case "subagent":
		fmt.Print(u.sf.flush())
		u.classicTag = true
		fmt.Printf("\n[subagent%s] %s\n", agentSuffix(agent), ev.Content)
	case "status":
		// transport status stays quiet in the REPL; visible in --stream-json
	case "step":
	case "result":
		fmt.Print(u.sf.flush())
		fmt.Println()
	case "info":
	}
}

func agentSuffix(agent string) string {
	if agent == "" {
		return ""
	}
	return " · " + agent
}

// slash handles the classic command set (FR-14.2).
func (u *UI) slash(rest string) int {
	fields := strings.Fields(rest)
	if len(fields) == 0 {
		fmt.Println("type /help for the command list — / opens the autocomplete menu")
		return actionNone
	}
	cmd := fields[0]
	args := strings.TrimSpace(strings.TrimPrefix(rest, cmd))
	switch cmd {
	case "help":
		fmt.Println(strings.TrimSpace(helpText))
	case "quit", "exit", "q":
		return actionQuit
	case "clear":
		fmt.Print("\x1b[2J\x1b[H")
	case "output", "details":
		if u.lastOutput == "" {
			fmt.Println("no tool or subagent output captured yet")
		} else {
			fmt.Printf("── %s output ──\n%s\n── end output ──\n", u.lastOutTitle, u.lastOutput)
		}
	case "agent":
		if args == "" {
			for _, a := range u.a.Agents.List() {
				fmt.Printf("%s (%s): %s\n", a.Name, a.Mode, a.Description)
			}
		} else if _, ok := u.a.Agents.Get(args); ok {
			u.agent = args
			fmt.Println("agent:", args)
		} else {
			fmt.Println("unknown agent:", args)
		}
	case "mode":
		if args == "" {
			fmt.Println("modes: planner agent architect coder ask (+custom)")
		} else {
			u.mode = args
			fmt.Println("mode:", engine.ResolveMode(args, u.a.Root))
		}
	case "provider":
		if args == "" {
			for name := range u.a.Cfg.Providers {
				fmt.Println("-", name)
			}
		} else {
			u.provider = args
			fmt.Println("provider:", args, u.routeLabel())
		}
	case "model":
		if args != "" {
			u.model = args
			fmt.Println("model:", args, u.routeLabel())
		} else {
			fmt.Println("current model:", u.model)
		}
	case "effort":
		if args == "" {
			if u.effort == "" {
				fmt.Println("current effort: default (provider)")
			} else {
				fmt.Println("current effort:", u.effort)
			}
		} else if v, err := model.NormalizeEffort(args); err != nil {
			fmt.Println("/effort:", err)
		} else {
			u.effort = v
			if v == "" {
				fmt.Println("reasoning effort: default (provider)")
			} else {
				fmt.Println("reasoning effort:", v)
			}
		}
	case "config":
		if args == "sources" {
			fmt.Print(u.a.Cfg.Sources())
		} else {
			fmt.Println("usage: /config sources")
		}
	case "set":
		kv := strings.SplitN(args, "=", 2)
		if len(kv) != 2 {
			fmt.Println("usage: /set key=value")
			return actionNone
		}
		if err := u.a.SetConfigKey(strings.TrimSpace(kv[0]), strings.TrimSpace(kv[1]), true); err != nil {
			fmt.Println("/set:", err)
		} else {
			fmt.Printf("set %s=%s (persisted to .nexuscode/config.json)\n", kv[0], kv[1])
		}
	case "cost":
		fmt.Print(u.a.CostBreakdown(u.sess.ID, atoiOr0(args)))
	case "stats":
		fmt.Print(u.a.Stats(30).String())
	case "export":
		path := strings.Trim(args, `"'`) // accept @"my file.md"-style quotes
		if path == "" {
			path = u.sess.ID + ".md"
		}
		f, err := os.Create(path)
		if err != nil {
			fmt.Println("export:", err)
			return actionNone
		}
		if err := u.store.Export(u.sess.ID, f); err != nil {
			fmt.Println("export:", err)
		} else {
			fmt.Println("exported to", path)
		}
		f.Close()
	case "fork":
		n := atoiOr0(args)
		cp, err := u.store.Fork(u.sess.ID, n)
		if err != nil {
			fmt.Println("fork:", err)
			return actionNone
		}
		u.sess = cp
		fmt.Printf("forked to %s (kept %d messages)\n", cp.ID, len(cp.Messages))
	case "sessions":
		all := strings.Contains(args, "--all")
		verbose := strings.Contains(args, "-v")
		list, _ := u.store.List(all, u.a.Root)
		for _, s := range list {
			mark := "  "
			if s.Pin {
				mark = glyphs.mark
			}
			if u.sess != nil && s.ID == u.sess.ID {
				mark = glyphs.phase
			}
			line := fmt.Sprintf("%s%s  %s", mark, s.ID, s.Name)
			if verbose {
				line += fmt.Sprintf("  %s/%s  [%s]  %d tok", s.Provider, s.Model, strings.Join(s.Tags, ","), s.Tokens)
			}
			fmt.Println(line)
		}
		if n := u.store.OthersCount(u.a.Root); n > 0 && !all {
			fmt.Printf("+ %d other project(s) — /sessions --all to see\n", n)
		}
	case "tag":
		u.tagCmd(args)
	case "pin":
		if err := u.store.TogglePin(firstOr(args, u.sess.ID)); err != nil {
			fmt.Println("pin:", err)
		} else {
			fmt.Println("pin toggled")
		}
	case "delete":
		id := firstOr(args, "")
		if id == u.sess.ID {
			fmt.Println("refusing to delete the active session")
			return actionNone
		}
		if err := u.store.Delete(id); err != nil {
			fmt.Println("delete:", err)
		} else {
			fmt.Println("deleted", id)
		}
	case "history":
		n := atoiOr0(args)
		if n <= 0 {
			n = 20
		}
		for _, e := range session.HistoryList(u.a.Root, u.sess.ID, n, "") {
			icon := glyphs.prompt
			if e.Kind == "command" {
				icon = glyphs.cmd + " "
			}
			fmt.Printf("%s %s\n", icon, e.Text)
		}
	case "rewind":
		n := atoiOr0(args)
		if n <= 0 {
			fmt.Println("usage: /rewind <n> — keep the first n messages")
			return actionNone
		}
		removed, err := u.store.Rewind(u.sess.ID, n)
		if err != nil {
			fmt.Println("rewind:", err)
		} else {
			fmt.Printf("rewound %d message(s); backup saved next to the session file\n", removed)
		}
	case "retry":
		if u.last == "" {
			fmt.Println("nothing to retry")
		} else {
			u.prompt(u.last)
		}
	case "copy":
		osc52(u.lastOrFinal())
		fmt.Println("copied last response to clipboard (OSC 52)")
	case "doctor":
		fmt.Print(u.a.Doctor())
	case "memory":
		u.memoryCmd(args)
	case "orchestrate":
		u.orchestrate(args)
	case "fix":
		if args == "" {
			fmt.Println("usage: fix <instruction>")
			return actionNone
		}
		eng, err := u.a.NewEngine(app.EngineOpts{Agent: u.agent, MaxSteps: u.maxSteps, Mode: u.mode, Provider: u.provider, Model: u.model, ReasoningEffort: u.effort, Ask: u.ask, Events: u.render}, u.sess)
		if err != nil {
			fmt.Println("engine:", err)
			return actionNone
		}
		ctx, done := u.turnContext() // Ctrl+C stops the fix round
		out, err := eng.FixRound(ctx, args, engine.OrchestratorOpts{})
		done()
		if interrupted(err) {
			fmt.Println(glyphs.bullet + "fix round stopped — applied changes stay in the working tree")
			return actionNone
		}
		if err != nil {
			fmt.Println("fix:", err)
		} else {
			fmt.Println(out)
		}
	case "sidebar":
		fmt.Println("the sidebar lives in fullscreen: /tui fullscreen (or Ctrl+B there)")
	case "menu":
		fmt.Println(strings.TrimSpace(helpText))
		fmt.Println("(in fullscreen, Ctrl+O opens the overlay menu on top of the chat)")
	case "tui":
		if strings.Contains(args, "fullscreen") {
			return actionFullscreen
		}
		if strings.Contains(args, "company") {
			u.companyTask = "open"
			return actionCompany
		}
		fmt.Println("usage: /tui fullscreen | /tui company")
	case "company":
		// FR-21: a task runs the company; open [id] browses history;
		// the surface launches by chaining through Run (both REPL & fullscreen)
		args = strings.TrimSpace(args)
		switch {
		case args == "":
			u.companyTask = "open"
			return actionCompany
		case args == "list":
			list := engine.ListCompanies(u.a.Root)
			if len(list) == 0 {
				fmt.Println("no company runs yet — /company \"task\" starts one")
				return actionNone
			}
			for _, st := range list {
				mark := " "
				if st.Done {
					mark = "✓"
				}
				fmt.Printf("%s %s  %s  agents=%d\n", mark, st.ID, firstLineStr(st.Task), len(st.Nodes))
			}
		case strings.HasPrefix(args, "open"):
			u.companyTask = "open " + strings.TrimSpace(strings.TrimPrefix(args, "open"))
			return actionCompany
		default:
			task := strings.Trim(args, `"`)
			if task == "" {
				fmt.Println("usage: /company \"task\" | /company open [id] | /company list")
				return actionNone
			}
			u.companyTask = "run " + task
			return actionCompany
		}
	case "browse":
		u.pluginCommand("browse", args)
	default:
		if body, ok := u.pluginSlash(cmd); ok {
			u.prompt(strings.ReplaceAll(body, "$ARGS", args))
			return actionNone
		}
		fmt.Printf("unknown command /%s — /help lists commands\n", cmd)
	}
	return actionNone
}

func (u *UI) tagCmd(args string) {
	fields := strings.Fields(args)
	if len(fields) == 0 {
		fmt.Println("usage: /tag <id> [+|-]tag")
		return
	}
	id := firstOr(fields[0], u.sess.ID)
	for _, t := range fields[1:] {
		var err error
		if strings.HasPrefix(t, "-") {
			err = u.store.TagRemove(id, strings.TrimPrefix(t, "-"))
		} else {
			err = u.store.TagAdd(id, strings.TrimPrefix(t, "+"))
		}
		if err != nil {
			fmt.Println("tag:", err)
			return
		}
	}
	fmt.Println("tags updated")
}

func (u *UI) orchestrate(args string) {
	task := args
	reviewer := "review"
	if m := regexp.MustCompile(`--reviewer\s+(\S+)`).FindStringSubmatch(args); m != nil {
		reviewer = m[1]
		task = strings.TrimSpace(regexp.MustCompile(`\s*--reviewer\s+\S+`).ReplaceAllString(args, ""))
	}
	task = strings.Trim(task, `"`)
	if task == "" {
		fmt.Println(`usage: /orchestrate "task"`)
		return
	}
	eng, err := u.a.NewEngine(app.EngineOpts{Agent: u.agent, MaxSteps: u.maxSteps, Provider: u.provider, Model: u.model, ReasoningEffort: u.effort, Ask: u.ask, Events: u.render}, u.sess)
	if err != nil {
		fmt.Println("engine:", err)
		return
	}
	ctx, done := u.turnContext() // Ctrl+C stops the review→fix loop, work is kept
	out, err := eng.Orchestrate(ctx, task, engine.OrchestratorOpts{Reviewer: reviewer})
	done()
	if interrupted(err) {
		fmt.Println(glyphs.bullet + "orchestration stopped — plan, subtask and fix results so far stay in the session")
		return
	}
	if err != nil {
		fmt.Println("orchestrate:", err)
		return
	}
	fmt.Println(out)
}

// memoryCmd lists long-term memory or appends a fact (FR-5.6).
func (u *UI) memoryCmd(args string) {
	memFile := filepath.Join(u.a.Root, "MEMORY.md")
	if rest, ok := strings.CutPrefix(args, "add "); ok && strings.TrimSpace(rest) != "" {
		fact := strings.TrimSpace(rest)
		line := fmt.Sprintf("- %s  (from session %s, %s)\n", fact, u.sess.ID, time.Now().UTC().Format("2006-01-02"))
		f, err := os.OpenFile(memFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if err != nil {
			fmt.Println("memory:", err)
			return
		}
		defer f.Close()
		if _, err := f.WriteString(line); err != nil {
			fmt.Println("memory:", err)
			return
		}
		fmt.Println("remembered:", fact)
		return
	}
	b, err := os.ReadFile(memFile)
	if err != nil || len(strings.TrimSpace(string(b))) == 0 {
		fmt.Println("memory is empty — /memory add <fact> records one (injected into every run)")
		return
	}
	fmt.Println(strings.TrimRight(string(b), "\n"))
}

// pluginCommand runs a plugin slash command body as a prompt.
func (u *UI) pluginCommand(name, args string) {
	if body, ok := u.pluginSlash(name); ok {
		u.prompt(strings.ReplaceAll(body, "$ARGS", args))
		return
	}
	fmt.Printf("no plugin command %q installed\n", name)
}

// pluginSlash scans installed plugins' commands/ dirs (FR-12.7's /browse).
func (u *UI) pluginSlash(name string) (string, bool) {
	for _, p := range u.a.Plugins.Installed() {
		if p.Disabled {
			continue
		}
		b, err := os.ReadFile(filepath.Join(p.Dir, "commands", name+".md"))
		if err == nil {
			return strings.TrimSpace(string(b)), true
		}
	}
	return "", false
}

// osc52 copies text via the terminal clipboard escape (no external tools).
func osc52(text string) {
	enc := base64.StdEncoding.EncodeToString([]byte(text))
	fmt.Printf("\x1b]52;c;%s\x07", enc)
}

func (u *UI) lastOrFinal() string {
	for i := len(u.sess.Messages) - 1; i >= 0; i-- {
		if u.sess.Messages[i].Role == "assistant" {
			return u.sess.Messages[i].Content
		}
	}
	return ""
}

const helpText = `
nexuscode commands — typing "/" opens this menu; Tab/↑/↓ pick, Enter accepts.
After a command, Space lists its arguments (filtered as you type); "@" anywhere
completes project files and folders (paths with spaces complete as @"my file.txt").

CHATTING
  plain text            chat with the agent (streamed; agent tools report →/←)
  @file                 insert a file/folder path into the prompt (Tab completes;
                        paths with spaces are quoted automatically)
  !cmd                  shell passthrough (output stays in the transcript;
                        afterwards you can attach it to the chat with one key)
  /retry                re-run the last prompt (also continues an interrupted turn)
  /copy                 copy the last response to the clipboard (OSC 52)

ORCHESTRATION
  /orchestrate "task"   plan → parallel subagents → review gate → fix loop,
                        repeating until the reviewer approves — Ctrl+C stops it
  /team                 fixed parallel team of agents + single review
  /company "task"       company mode (FR-21): a recursive org of agents — the
                        root director hires employees (each with its own
                        agent/provider/model), they hire teams of their own;
                        graph view, chat tabs + side-by-side panes, permission
                        sidebar (Ctrl+P), max-parallel cap; /company open
                        browses the saved run afterwards
  fix <instruction>     run another fix round against the reviewer feedback
  /agent <name>         switch the persona (Tab lists agents)
  /mode <name>          switch the work mode (Tab lists modes)
  /provider <name>      /model <name>  switch provider/model (Tab lists them)

SESSIONS & HISTORY
  /sessions [--all] [-v]  list sessions; --all spans every project, -v is verbose
  /fork [n]             branch the session after n messages
  /rewind n             trim the session back to its first n messages
  /tag <id> [+|-]tag    tag a session        /pin <id>   pin/unpin (sorts first)
  /delete <id>          delete a session     (ids complete with Tab)
  /history [n]          recent prompts (❯) and commands (⌘) — ↑/↓ pages it too
  /export [path]        export the transcript as Markdown
  /memory add <fact>    remember a fact; /memory lists them
  /cost [n]             session tokens + per-turn breakdown
  /stats                30-day usage report

CONFIG & DIAGNOSTICS
  /config sources       show configuration origins without values
  /set key=value        persist a config key (Tab lists keys)
  /provider             list providers (config plugin_hubs feed the plugin hub)
  /doctor               diagnostics: providers, permission, sandbox, plugins
  /menu                 this menu (fullscreen: Ctrl+O opens the overlay)
  /tui fullscreen       fullscreen UI — Ctrl+B sidebar, Ctrl+O menu, Tab focus

KEYS
  Tab                   complete /commands, their arguments and @files,
                        or toggle input ↔ sidebar focus (fs UI)
  ↑/↓                   navigate suggestions when the popup is open, else history
  Ctrl+C                stop a running agent turn (work is kept, no exit flow);
                        on an idle input the first press arms a 4s exit window
                        and a second press confirms the exit
  Ctrl+D                quit
  Ctrl+B / Ctrl+O       fullscreen: sidebar / menu

OUTSIDE THE CHAT
  nexuscode session <id>     reopen a saved session (printed when you exit)
  nexuscode -c               continue the most recent session
  nexuscode update [--check|--yes|--force]
                        self-update the binary from GitHub Releases (sha256
                        verified) and refresh installed web/GUI UI assets plus
                        outdated hub plugins in one step
  nexuscode plugin search|install|outdated|update|call
                        plugin lifecycle — one plugin can ship agents, skills,
                        commands and executable tools (JSON-stdio) together
  nexuscode installui web|gui   install the web dashboard / desktop GUI shell
`

func firstOr(s, def string) string {
	if s == "" {
		return def
	}
	return s
}

func atoiOr0(s string) int {
	n := 0
	for _, r := range s {
		if r < '0' || r > '9' {
			return 0
		}
		n = n*10 + int(r-'0')
	}
	return n
}
