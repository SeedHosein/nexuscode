package main

// serve / acp / tui / init / doctor / eval (FR-15, FR-18, FR-20.2).

import (
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/SeedHosein/nexuscode/internal/acp"
	"github.com/SeedHosein/nexuscode/internal/app"
	"github.com/SeedHosein/nexuscode/internal/eval"
	"github.com/SeedHosein/nexuscode/internal/model"
	"github.com/SeedHosein/nexuscode/internal/server"
	"github.com/SeedHosein/nexuscode/internal/tui"
)

func cmdServe(args []string) int {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	port := fs.Int("port", 0, "listen port (default 8787)")
	host := fs.String("hostname", "", "bind hostname")
	cors := fs.Bool("cors", false, "enable CORS headers")
	runner := fs.Bool("runner", false, "enable the remote runner job queue (worktree per job, webhooks on completion)")
	if err := fs.Parse(args); err != nil {
		return fail(err)
	}
	a, err := loadApp()
	if err != nil {
		return fail(err)
	}
	if err := app.EnsureWorkspace(a.Root, false); err != nil {
		return fail(err)
	}
	s := server.New(a, *port, *host, *cors, *runner)
	if err := s.ListenAndServe(); err != nil {
		return fail(err)
	}
	return 0
}

func cmdACP(args []string) int {
	a, err := loadApp()
	if err != nil {
		return fail(err)
	}
	if err := acp.Serve(a); err != nil {
		return fail(err)
	}
	return 0
}

func runTUI(args []string) int {
	fs := flag.NewFlagSet("tui", flag.ContinueOnError)
	opts := tui.Options{}
	fs.StringVar(&opts.Agent, "agent", "", "agent persona")
	fs.StringVar(&opts.Mode, "mode", "", "interaction mode")
	fs.BoolVar(&opts.Continue, "c", false, "continue the latest session")
	fs.BoolVar(&opts.Continue, "continue", false, "continue the latest session")
	fs.StringVar(&opts.SessionID, "session", "", "resume a session id")
	fs.BoolVar(&opts.Fullscreen, "fullscreen", false, "start in fullscreen v2")
	fs.BoolVar(&opts.NoSession, "no-session", false, "ephemeral session")
	fs.IntVar(&opts.MaxSteps, "max-steps", 0, "max steps per turn")
	fs.StringVar(&opts.Effort, "effort", "", "reasoning effort: low|medium|high")
	if err := fs.Parse(args); err != nil {
		return fail(err)
	}
	if v, err := model.NormalizeEffort(opts.Effort); err != nil {
		return fail(err)
	} else {
		opts.Effort = v
	}
	root, err := os.Getwd()
	if err != nil {
		return fail(err)
	}
	opts.Root = root
	if err := tui.Run(opts); err != nil {
		return fail(err)
	}
	return 0
}

func cmdInit(args []string) int {
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	template := fs.String("template", "", "scaffold a curated pack (hub plugin named template:<name>)")
	if err := fs.Parse(args); err != nil {
		return fail(err)
	}
	root, err := os.Getwd()
	if err != nil {
		return fail(err)
	}
	a, err := app.Load(root)
	if err != nil {
		return fail(err)
	}
	if err := app.EnsureWorkspace(root, true); err != nil {
		return fail(err)
	}
	if err := app.ScaffoldAGENTS(root); err != nil {
		return fail(err)
	}
	if *template != "" {
		if _, err := a.Plugins.Install("template:"+*template, "project"); err != nil {
			return fail(fmt.Errorf("template %s: %w", *template, err))
		}
		fmt.Printf("scaffolded template %s (agents/skills/permission rules installed)\n", *template)
	}
	fmt.Println("workspace ready:")
	fmt.Println("  .nexuscode/         portable (config, agents, skills, plugins) — commit this")
	fmt.Println("  .nexuscode.hiden/   machine-local (snapshots, history) — gitignored")
	fmt.Println("run `nexuscode doctor` to verify provider connectivity")
	return 0
}

func cmdDoctor(args []string) int {
	a, err := loadApp()
	if err != nil {
		return fail(err)
	}
	fmt.Print(a.Doctor())
	return 0
}

func cmdEval(args []string) int {
	if len(args) == 0 {
		args = []string{"run", "evals"}
	}
	a, err := loadApp()
	if err != nil {
		return fail(err)
	}
	switch args[0] {
	case "run":
		path := "evals"
		if len(args) > 1 {
			path = args[1]
		}
		reports, err := eval.RunDir(a, path)
		if err != nil {
			fmt.Print(eval.Render(reports))
			return fail(err)
		}
		fmt.Print(eval.Render(reports))
		if reports == nil {
			return 1
		}
		for _, r := range reports {
			if !r.Passed {
				return 1
			}
		}
		return 0
	case "report":
		path := "evals"
		if len(args) > 1 {
			path = args[1]
		}
		reports, err := eval.RunDir(a, path)
		if err != nil {
			fmt.Print(eval.Render(reports))
			return fail(err)
		}
		fmt.Print(eval.Render(reports))
		return 0
	}
	return fail(fmt.Errorf("unknown eval subcommand %q (use: run|report)", args[0]))
}

// ensure strings import is used (kept for future doctor flag text)
var _ = strings.TrimSpace
