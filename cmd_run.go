package main

// run / ask / orchestrate / team (FR-13.2/13.3, FR-7).

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"github.com/SeedHosein/nexuscode/internal/app"
	"github.com/SeedHosein/nexuscode/internal/engine"
	"github.com/SeedHosein/nexuscode/internal/permission"
	"github.com/SeedHosein/nexuscode/internal/session"
	"github.com/SeedHosein/nexuscode/internal/tui"
)

type runFlags struct {
	mode, agent, provider, model, permission   string
	effort                                     string
	jsonOut, streamJSON, autoYes, cont, noSess bool
	maxSteps, maxTurns                         int
	sessionID                                  string
	sysPrompt, sysPromptFile                   string
	appendSys, appendSysFile                   string
	jsonSchema                                 string
	worktree                                   string
	maxCost                                    float64
	maxRequests                                int
	attach                                     string
}

func parseRunFlags(fs *flag.FlagSet, r *runFlags) {
	fs.StringVar(&r.mode, "mode", "", "interaction mode: planner|agent|architect|coder|ask")
	fs.StringVar(&r.agent, "agent", "", "agent persona name")
	fs.StringVar(&r.provider, "provider", "", "provider name")
	fs.StringVar(&r.model, "model", "", "model name, or provider/model shorthand")
	fs.StringVar(&r.effort, "effort", "", "reasoning effort: low|medium|high (default: provider/config)")
	fs.StringVar(&r.effort, "reasoning-effort", "", "alias of --effort")
	fs.StringVar(&r.permission, "permission", "", "permission mode")
	fs.BoolVar(&r.jsonOut, "json", false, "emit one structured JSON result")
	fs.BoolVar(&r.streamJSON, "stream-json", false, "emit typed JSON events")
	fs.BoolVar(&r.autoYes, "y", false, "auto-approve permission asks (headless)")
	fs.BoolVar(&r.cont, "continue", false, "resume the most recent session in this project")
	fs.BoolVar(&r.cont, "c", false, "resume the most recent session (short)")
	fs.BoolVar(&r.noSess, "no-session", false, "do not persist a session")
	fs.IntVar(&r.maxSteps, "max-steps", 0, "max agent loop steps")
	fs.IntVar(&r.maxTurns, "max-turns", 0, "alias of --max-steps")
	fs.StringVar(&r.sessionID, "session", "", "resume a specific session id")
	fs.StringVar(&r.sysPrompt, "system-prompt", "", "replace the composed system prompt")
	fs.StringVar(&r.sysPromptFile, "system-prompt-file", "", "replace the system prompt from a file")
	fs.StringVar(&r.appendSys, "append-system-prompt", "", "append extra instructions")
	fs.StringVar(&r.appendSysFile, "append-system-prompt-file", "", "append extra instructions from a file")
	fs.StringVar(&r.jsonSchema, "json-schema", "", "validate the final output against a draft-07 subset schema (inline JSON or @file)")
	fs.StringVar(&r.worktree, "worktree", "", "run inside a linked git worktree")
	fs.StringVar(&r.worktree, "w", "", "run inside a linked git worktree (short)")
	fs.Float64Var(&r.maxCost, "max-cost", 0, "abort the run when estimated spend crosses this USD limit")
	fs.IntVar(&r.maxRequests, "max-requests", 0, "abort the run after this many requests")
	fs.StringVar(&r.attach, "attach", "", "comma-separated files to attach to the prompt (FR-3.8: images noted as path references, text inlined capped)")
}

// attachmentsBlock renders attached files as prompt material (FR-3.8).
// Text files are inlined (8 KB cap each, 48 KB total); images and oversized
// files become absolute-path references the model can read with `read`.
func attachmentsBlock(paths []string) (string, error) {
	var b strings.Builder
	total := 0
	for _, p := range paths {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		abs := p
		if !filepath.IsAbs(abs) {
			wd, _ := os.Getwd()
			abs = filepath.Join(wd, abs)
		}
		data, err := os.ReadFile(abs)
		if err != nil {
			return "", fmt.Errorf("attach %s: %w", p, err)
		}
		ext := strings.ToLower(filepath.Ext(abs))
		isImage := ext == ".png" || ext == ".jpg" || ext == ".jpeg" || ext == ".gif" || ext == ".webp"
		switch {
		case isImage:
			fmt.Fprintf(&b, "[attachment: %s — image, %d bytes; provider-native image blocks are planned, read it from %s]\n", p, len(data), abs)
		case len(data) > 8*1024 || total > 48*1024:
			fmt.Fprintf(&b, "[attachment: %s — %d bytes too large to inline; read it from %s]\n", p, len(data), abs)
		default:
			fmt.Fprintf(&b, "[attachment: %s]\n%s\n", p, string(data))
			total += len(data)
		}
	}
	return strings.TrimSpace(b.String()), nil
}

// Parallel agents share the terminal. Keep each question and answer together.
var cliPromptMu sync.Mutex

func (r *runFlags) permissionAsk(tty bool, in *bufio.Reader, out io.Writer) func(string, string) bool {
	return func(op, target string) bool {
		if r.autoYes {
			return !permission.FreshConsent(op)
		}
		if !tty || r.jsonOut || r.streamJSON {
			return false
		}
		cliPromptMu.Lock()
		defer cliPromptMu.Unlock()
		return tui.PromptPermission(in, out, op, target)
	}
}

func (r *runFlags) engineOpts(events func(engine.Event)) app.EngineOpts {
	stdin, err := os.Stdin.Stat()
	tty := err == nil && stdin.Mode()&os.ModeCharDevice != 0
	return app.EngineOpts{
		Mode: r.mode, Agent: r.agent, Provider: r.provider, Model: r.model, ReasoningEffort: r.effort,
		Permission: r.permission, MaxSteps: maxInt(r.maxSteps, r.maxTurns),
		AppendSystem:  firstNonEmpty(r.appendSys, readIfSet(r.appendSysFile)),
		ReplaceSystem: firstNonEmpty(r.sysPrompt, readIfSet(r.sysPromptFile)),
		JSONSchema:    schemaText(r.jsonSchema),
		MaxCost:       r.maxCost, MaxRequests: r.maxRequests,
		ReadOnly: r.mode == "ask" || r.mode == "planner" || r.mode == "architect",
		Ask:      r.permissionAsk(tty, bufio.NewReader(os.Stdin), os.Stderr),
		Events:   events,
	}
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func readIfSet(path string) string {
	if path == "" {
		return ""
	}
	b, err := os.ReadFile(path)
	if err != nil {
		fmt.Fprintln(os.Stderr, "warning:", err)
		return ""
	}
	return string(b)
}

// schemaText accepts an inline JSON schema or @file reference (FR-13.2).
func schemaText(v string) string {
	v = strings.TrimSpace(v)
	if strings.HasPrefix(v, "@") {
		return readIfSet(strings.TrimPrefix(v, "@"))
	}
	return v
}

// resolveRoot honors --worktree by mapping to the linked worktree path (FR-9.3).
func resolveRoot(root, worktree string) (string, error) {
	if worktree == "" {
		return root, nil
	}
	candidates := []string{
		root,
		root + "-" + worktree,
		root + "/../nexuscode-wt-" + worktree,
	}
	for _, c := range candidates {
		if st, err := os.Stat(c); err == nil && st.IsDir() {
			if isWorktree(c) {
				return c, nil
			}
		}
	}
	return "", fmt.Errorf("worktree %q not found — run `nexuscode worktree add %s` first", worktree, worktree)
}

func isWorktree(dir string) bool {
	st, err := os.Stat(dir + "/.git")
	return err == nil && !st.IsDir()
}

func cmdRun(args []string, readOnly bool) int {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	var r runFlags
	parseRunFlags(fs, &r)
	if err := fs.Parse(args); err != nil {
		return fail(err)
	}
	prompt := joinPrompt(fs.Args())
	if prompt == "" {
		fmt.Fprintln(os.Stderr, "usage: nexuscode run [flags] \"prompt\"")
		return 2
	}
	if r.attach != "" {
		block, aerr := attachmentsBlock(strings.Split(r.attach, ","))
		if aerr != nil {
			return fail(aerr)
		}
		if block != "" {
			prompt = block + "\n\n" + prompt
		}
	}
	root, err := os.Getwd()
	if err != nil {
		return fail(err)
	}
	root, err = resolveRoot(root, r.worktree)
	if err != nil {
		return fail(err)
	}
	if readOnly && r.mode == "" {
		r.mode = "ask"
	}
	if readOnly {
		r.permission = firstNonEmpty(r.permission, "plan")
	}
	a, err := app.Load(root)
	if err != nil {
		return fail(err)
	}
	_ = app.EnsureWorkspace(root, false)
	sess, _, err := a.NewSession(r.engineOpts(nil), r.sessionID, r.cont, r.noSess)
	if err != nil {
		return fail(err)
	}

	events := func(ev engine.Event) {}
	if r.streamJSON && !r.jsonOut {
		events = func(ev engine.Event) {
			b, _ := json.Marshal(ev)
			fmt.Println(string(b))
		}
	}
	eng, err := a.NewEngine(r.engineOpts(events), sess)
	if err != nil {
		return fail(err)
	}
	if !r.jsonOut && !r.streamJSON {
		if target := a.Cfg.Providers[sess.Provider].Destination(); target != "" {
			fmt.Fprintln(os.Stderr, "Selected destination:", target)
		}
	}
	_ = session.HistoryAppend(root, sess.ID, "message", prompt)
	ctx, cancel := interruptibleRun() // Ctrl+C stops the agent, not the process
	final, err := eng.Run(ctx, prompt)
	interrupted := ctx.Err() != nil // measure BEFORE cancel() — any later error would masquerade as an interruption
	cancel()
	if err != nil && interrupted {
		if r.jsonOut || r.streamJSON {
			b, _ := json.Marshal(map[string]any{"error": "interrupted", "session": sess.ID})
			fmt.Println(string(b))
			return 130
		}
		fmt.Println("\n· agent turn interrupted — session " + sess.ID + " kept; resume with -c or --session " + sess.ID)
		return 130
	}
	if err != nil {
		if r.jsonOut || r.streamJSON {
			b, _ := json.Marshal(map[string]any{"error": err.Error(), "session": sess.ID})
			fmt.Println(string(b))
			return 1
		}
		return fail(err)
	}
	if r.jsonOut {
		b, _ := json.MarshalIndent(map[string]any{
			"session": sess.ID, "result": final, "tokens": sess.Tokens,
			"provider": sess.Provider, "model": sess.Model, "mode": sess.Mode,
		}, "", "  ")
		fmt.Println(string(b))
	} else {
		fmt.Println(final)
	}
	return 0
}

func cmdOrchestrate(args []string) int {
	fs := flag.NewFlagSet("orchestrate", flag.ContinueOnError)
	var r runFlags
	parseRunFlags(fs, &r)
	reviewer := fs.String("reviewer", "review", "final reviewer agent name")
	maxIters := fs.Int("max-iters", 0, "review→fix rounds: 0 (default) repeats until the reviewer approves; N caps the loop")
	maxSubtasks := fs.Int("max-subtasks", 6, "max parallel subtasks (1-8)")
	noReplan := fs.Bool("no-replan", false, "disable the dynamic replan round")
	if err := fs.Parse(args); err != nil {
		return fail(err)
	}
	task := strings.Trim(joinPrompt(fs.Args()), `"`)
	if task == "" {
		fmt.Fprintln(os.Stderr, "usage: nexuscode orchestrate \"task\"")
		return 2
	}
	root, err := os.Getwd()
	if err != nil {
		return fail(err)
	}
	a, err := app.Load(root)
	if err != nil {
		return fail(err)
	}
	_ = app.EnsureWorkspace(root, false)
	r.autoYes = true // subagents must not stall on asks in headless runs
	sess, _, err := a.NewSession(r.engineOpts(nil), r.sessionID, r.cont, r.noSess)
	if err != nil {
		return fail(err)
	}
	events := func(ev engine.Event) {}
	if r.streamJSON && !r.jsonOut {
		events = func(ev engine.Event) {
			b, _ := json.Marshal(ev)
			fmt.Println(string(b))
		}
	}
	eng, err := a.NewEngine(r.engineOpts(events), sess)
	if err != nil {
		return fail(err)
	}
	out, err := eng.Orchestrate(context.Background(), task, engine.OrchestratorOpts{
		Reviewer: *reviewer, MaxIters: *maxIters, MaxSubtasks: *maxSubtasks, NoReplan: *noReplan,
	})
	if err != nil {
		return fail(err)
	}
	if r.jsonOut {
		b, _ := json.MarshalIndent(map[string]any{"session": sess.ID, "result": out, "tokens": sess.Tokens}, "", "  ")
		fmt.Println(string(b))
	} else {
		fmt.Println(out)
	}
	return 0
}

func cmdTeam(args []string) int {
	fs := flag.NewFlagSet("team", flag.ContinueOnError)
	var r runFlags
	parseRunFlags(fs, &r)
	reviewer := fs.String("reviewer", "architect", "review agent")
	agentsFlag := fs.String("agents", "plan,build,review", "comma list of team agents")
	if err := fs.Parse(args); err != nil {
		return fail(err)
	}
	task := strings.Trim(joinPrompt(fs.Args()), `"`)
	if task == "" {
		fmt.Fprintln(os.Stderr, "usage: nexuscode team --agents plan,build,review \"task\"")
		return 2
	}
	root, err := os.Getwd()
	if err != nil {
		return fail(err)
	}
	a, err := app.Load(root)
	if err != nil {
		return fail(err)
	}
	_ = app.EnsureWorkspace(root, false)
	r.autoYes = true
	sess, _, err := a.NewSession(r.engineOpts(nil), "", r.cont, r.noSess)
	if err != nil {
		return fail(err)
	}
	eng, err := a.NewEngine(r.engineOpts(func(ev engine.Event) {}), sess)
	if err != nil {
		return fail(err)
	}
	var names []string
	for _, n := range strings.Split(*agentsFlag, ",") {
		if n = strings.TrimSpace(n); n != "" {
			names = append(names, n)
		}
	}
	out, err := eng.Team(context.Background(), task, names, *reviewer, engine.OrchestratorOpts{})
	if err != nil {
		return fail(err)
	}
	if r.jsonOut {
		b, _ := json.MarshalIndent(map[string]any{"session": sess.ID, "result": out, "tokens": sess.Tokens}, "", "  ")
		fmt.Println(string(b))
	} else {
		fmt.Println(out)
	}
	return 0
}

// interruptibleRun returns a context cancelled on the first SIGINT so a
// one-shot run stops the agent gracefully instead of dying mid-request
// (FR-14.5: Ctrl+C during agent work only stops the agent).
func interruptibleRun() (context.Context, func()) {
	ctx, cancel := context.WithCancel(context.Background())
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt)
	go func() {
		select {
		case <-sig:
			fmt.Fprintln(os.Stderr, "\n· interrupting the agent turn…")
			cancel()
		case <-ctx.Done():
		}
		signal.Stop(sig)
	}()
	return ctx, func() { cancel(); signal.Stop(sig) }
}

// cmdCompany runs the recursive company hierarchy headlessly (FR-21):
// nexuscode company "task" --max-parallel 4 --allow-provider mock,openai
func cmdCompany(args []string) int {
	fs := flag.NewFlagSet("company", flag.ContinueOnError)
	var r runFlags
	parseRunFlags(fs, &r)
	maxParallel := fs.Int("max-parallel", 0, "concurrent working agents; 0 = unlimited")
	allowProviders := fs.String("allow-provider", "", "comma list: providers employees may use")
	allowModels := fs.String("allow-model", "", "comma list: models employees may use")
	maxDepth := fs.Int("max-depth", 0, "delegation depth cap; 0 = unlimited")
	maxAgents := fs.Int("max-agents", 0, "total agent cap (default 64)")
	autoYes := fs.Bool("yes", false, "auto-approve permission asks (headless)")
	if err := fs.Parse(args); err != nil {
		return fail(err)
	}
	task := strings.Trim(joinPrompt(fs.Args()), `"`)
	if task == "" {
		fmt.Fprintln(os.Stderr, `usage: nexuscode company [flags] "task"`)
		return 2
	}
	root, err := os.Getwd()
	if err != nil {
		return fail(err)
	}
	a, err := app.Load(root)
	if err != nil {
		return fail(err)
	}
	_ = app.EnsureWorkspace(root, false)
	r.autoYes = r.autoYes || *autoYes
	sess, _, err := a.NewSession(r.engineOpts(nil), r.sessionID, r.cont, r.noSess)
	if err != nil {
		return fail(err)
	}
	eng, err := a.NewEngine(r.engineOpts(func(ev engine.Event) {
		if ev.Type == "phase" {
			fmt.Println(ev.Content)
		}
	}), sess)
	if err != nil {
		return fail(err)
	}
	var providers, models []string
	for _, p := range strings.Split(*allowProviders, ",") {
		if strings.TrimSpace(p) != "" {
			providers = append(providers, strings.TrimSpace(p))
		}
	}
	for _, m := range strings.Split(*allowModels, ",") {
		if strings.TrimSpace(m) != "" {
			models = append(models, strings.TrimSpace(m))
		}
	}
	rootPersona := r.agent
	if strings.TrimSpace(rootPersona) == "" {
		rootPersona = "director"
	}
	comp := engine.NewCompany(eng.OptionsCopy(), engine.CompanyOpts{
		Task:             task,
		RootAgent:        rootPersona,
		MaxParallel:      *maxParallel,
		AllowedProviders: providers,
		AllowedModels:    models,
		MaxDepth:         *maxDepth,
		MaxAgents:        *maxAgents,
		AutoApprove:      r.autoYes,
	})
	// Company on the CLI uses the same prompt and headless policy as run.
	ask := r.engineOpts(nil).Ask
	comp.AskHook = func(_ *engine.CompanyNode, op, target string) bool {
		return ask(op, target)
	}
	fmt.Printf("company starting — root %s · max parallel %s · providers %s · models %s\n",
		rootPersona, parallelLabel(*maxParallel), listOrAny(providers), listOrAny(models))
	ctx, cancel := interruptibleRun()
	defer cancel()
	final, err := comp.Run(ctx)
	interrupted := ctx.Err() != nil
	st := comp.State()
	fmt.Println()
	fmt.Println(engine.RenderTree(&st))
	fmt.Println()
	if interrupted {
		fmt.Println("company interrupted — history saved:", st.ID)
		return 130
	}
	if err != nil && st.Final == "" {
		return fail(err)
	}
	fmt.Println(final)
	fmt.Println()
	fmt.Println("company history saved:", st.ID)
	return 0
}

func parallelLabel(n int) string {
	if n <= 0 {
		return "unlimited"
	}
	return strconv.Itoa(n)
}

func listOrAny(list []string) string {
	if len(list) == 0 {
		return "any"
	}
	return strings.Join(list, ",")
}
