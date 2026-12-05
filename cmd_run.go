package main

// run / ask / orchestrate / team (FR-13.2/13.3, FR-7).

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/SeedHosein/nexuscode/internal/app"
	"github.com/SeedHosein/nexuscode/internal/engine"
	"github.com/SeedHosein/nexuscode/internal/session"
)

type runFlags struct {
	mode, agent, provider, model, permission   string
	jsonOut, streamJSON, autoYes, cont, noSess bool
	maxSteps, maxTurns                         int
	sessionID                                  string
	sysPrompt, sysPromptFile                   string
	appendSys, appendSysFile                   string
	jsonSchema                                 string
	worktree                                   string
	maxCost                                    float64
	maxRequests                                int
}

func parseRunFlags(fs *flag.FlagSet, r *runFlags) {
	fs.StringVar(&r.mode, "mode", "", "interaction mode: planner|agent|architect|coder|ask")
	fs.StringVar(&r.agent, "agent", "", "agent persona name")
	fs.StringVar(&r.provider, "provider", "", "provider name")
	fs.StringVar(&r.model, "model", "", "model name, or provider/model shorthand")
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
}

func (r *runFlags) engineOpts(events func(engine.Event)) app.EngineOpts {
	return app.EngineOpts{
		Mode: r.mode, Agent: r.agent, Provider: r.provider, Model: r.model,
		Permission: r.permission, MaxSteps: maxInt(r.maxSteps, r.maxTurns),
		AppendSystem:  firstNonEmpty(r.appendSys, readIfSet(r.appendSysFile)),
		ReplaceSystem: firstNonEmpty(r.sysPrompt, readIfSet(r.sysPromptFile)),
		JSONSchema:    schemaText(r.jsonSchema),
		MaxCost:       r.maxCost, MaxRequests: r.maxRequests,
		ReadOnly: r.mode == "ask" || r.mode == "planner" || r.mode == "architect",
		Ask: func(op, target string) bool {
			return r.autoYes // non-interactive: -y allows, otherwise ask→deny (FR-8.2)
		},
		Events: events,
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
	_ = session.HistoryAppend(root, sess.ID, "message", prompt)
	final, err := eng.Run(context.Background(), prompt)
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
	maxIters := fs.Int("max-iters", 2, "max review→fix rounds")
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
	agentsFlag := fs.String("agents", "planner,coder,review", "comma list of team agents")
	if err := fs.Parse(args); err != nil {
		return fail(err)
	}
	task := strings.Trim(joinPrompt(fs.Args()), `"`)
	if task == "" {
		fmt.Fprintln(os.Stderr, "usage: nexuscode team --agents planner,coder,review \"task\"")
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
	fmt.Println(out)
	return 0
}
