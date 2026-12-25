// nexuscode — portable Go AI coding agent (see docs/architecture.md).
// This file dispatches the CLI command set (FR-13.1).
package main

import (
	"fmt"
	"os"
	"runtime"
	"strings"

	"github.com/SeedHosein/nexuscode/internal/app"
	"github.com/SeedHosein/nexuscode/internal/telemetry"
)

func main() {
	defer telemetry.FlushDefault() // FR-19.1: flush on every exit path
	args := os.Args[1:]
	if len(args) == 0 {
		os.Exit(runTUI([]string{}))
	}
	switch args[0] {
	case "tui":
		os.Exit(runTUI(args[1:]))
	case "run":
		os.Exit(cmdRun(args[1:], false))
	case "ask":
		os.Exit(cmdRun(args[1:], true))
	case "orchestrate":
		os.Exit(cmdOrchestrate(args[1:]))
	case "company":
		os.Exit(cmdCompany(args[1:]))
	case "team":
		os.Exit(cmdTeam(args[1:]))
	case "agent", "agents":
		os.Exit(cmdAgent(args[1:]))
	case "skill", "skills":
		os.Exit(cmdSkill(args[1:]))
	case "mcp":
		os.Exit(cmdMCP(args[1:]))
	case "serve":
		os.Exit(cmdServe(args[1:]))
	case "acp":
		os.Exit(cmdACP(args[1:]))
	case "plugin":
		os.Exit(cmdPlugin(args[1:]))
	case "market":
		os.Exit(cmdMarket(args[1:]))
	case "auth":
		os.Exit(cmdAuth(args[1:]))
	case "stats":
		os.Exit(cmdStats(args[1:]))
	case "worktree":
		os.Exit(cmdWorktree(args[1:]))
	case "session", "sessions":
		os.Exit(cmdSession(args[1:]))
	case "config":
		os.Exit(cmdConfig(args[1:]))
	case "provider", "providers":
		os.Exit(cmdProvider(args[1:]))
	case "model", "models":
		os.Exit(cmdModel(args[1:]))
	case "undo":
		os.Exit(cmdUndo(args[1:]))
	case "redo":
		os.Exit(cmdRedo(args[1:]))
	case "snapshot":
		os.Exit(cmdSnapshot(args[1:]))
	case "init":
		os.Exit(cmdInit(args[1:]))
	case "doctor":
		os.Exit(cmdDoctor(args[1:]))
	case "eval":
		os.Exit(cmdEval(args[1:]))
	case "installui":
		os.Exit(cmdInstallUI(args[1:]))
	case "uninstallui":
		os.Exit(cmdUninstallUI(args[1:]))
	case "ui":
		os.Exit(cmdUIStatus(args[1:]))
	case "web":
		os.Exit(cmdWeb(args[1:]))
	case "gui":
		os.Exit(cmdGUI(args[1:]))
	case "update":
		os.Exit(cmdUpdate(args[1:]))
	case "version", "--version", "-v":
		fmt.Printf("nexuscode %s (%s/%s, %s)\n", app.Version, runtime.GOOS, runtime.GOARCH, runtime.Version())
	case "?", "help", "--help", "-h":
		printUsage()
	case "-c", "--continue":
		// continue the most recent session in the interactive TUI (the exit
		// hint prints `nexuscode -c`); runTUI owns the -c/--continue flags
		os.Exit(runTUI(args))
	default:
		// bare prompt without subcommand falls through to run (FR-13.1)
		os.Exit(cmdRun(args, false))
	}
}

func printUsage() {
	fmt.Print(usageText)
}

const usageText = `nexuscode — portable Go AI coding agent

Usage:
  nexuscode [tui]                     interactive TUI (built-in default)
  nexuscode tui --fullscreen          fullscreen TUI (built-in default)
  nexuscode installui web|gui         install an optional UI surface
  nexuscode uninstallui web|gui       uninstall it (no trace left)
  nexuscode ui                        show the four-UI status
  nexuscode web                       launch the installed web UI (browser)
  nexuscode gui                       launch the installed GUI (app window)
  nexuscode run [flags] "prompt"      one-shot agentic run
  nexuscode ask "question"            read-only run
  nexuscode orchestrate [flags] "task"   plan → parallel agents → review → fix loop
  nexuscode company [flags] "task"       recursive agent org: hire/supervise employees,
                                         graph + chat tabs + permission sidebar
                                         (--max-parallel, --allow-provider/--allow-model,
                                         --agent director|--manager, --yes)
  nexuscode team [flags] "task"       fixed parallel team + single review
  nexuscode agent list|add|show|remove|edit
  nexuscode skill list|add|show|remove
  nexuscode mcp add|list|remove|tools|call|auth
  nexuscode plugin search|info|install|enable|disable|remove|outdated|update|call
  nexuscode market list|install
  nexuscode session list|show|continue|fork|rename|tag|pin|delete|export|search|import|reindex
  nexuscode snapshot <files…> | snapshot timeline | undo [id|list] | redo
  nexuscode serve | acp | stats | worktree add|list|remove | config show|sources|path|set|init
  nexuscode provider list|test|models [name] | model list | auth login|list|logout
  nexuscode update [--check] [--yes] [--force] [--binary-only]
  nexuscode init [--template name] | doctor | eval run <fixture> | version | help | ?
`

func fail(err error) int {
	fmt.Fprintln(os.Stderr, "error:", err)
	return 1
}

func joinPrompt(args []string) string {
	return strings.TrimSpace(strings.Join(args, " "))
}
