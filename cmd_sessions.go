package main

// Session suite, undo/redo/snapshot, stats, worktree (FR-6.3, FR-9, FR-19.2).

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/SeedHosein/nexuscode/internal/app"
	"github.com/SeedHosein/nexuscode/internal/gitsnap"
)

func loadApp() (*app.App, error) {
	root, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	a, err := app.Load(root)
	if err != nil {
		return nil, err
	}
	return a, nil
}

func cmdSession(args []string) int {
	if len(args) == 0 {
		args = []string{"list"}
	}
	a, err := loadApp()
	if err != nil {
		return fail(err)
	}
	switch args[0] {
	case "list":
		fs := flag.NewFlagSet("list", flag.ContinueOnError)
		all := fs.Bool("all", false, "list all projects")
		verbose := fs.Bool("v", false, "detail lines")
		if err := fs.Parse(args[1:]); err != nil {
			return fail(err)
		}
		list, _ := a.Store.List(*all, a.Root)
		for _, s := range list {
			mark := " "
			if s.Pin {
				mark = "*"
			}
			line := fmt.Sprintf("%s%s  %s", mark, s.ID, s.Name)
			if *verbose {
				line += fmt.Sprintf("  updated %s  %s/%s  tags[%s]  %d tok",
					s.Updated.Format("2006-01-02 15:04"), s.Provider, s.Model, strings.Join(s.Tags, ","), s.Tokens)
			}
			fmt.Println(line)
		}
		if n := a.Store.OthersCount(a.Root); n > 0 && !*all {
			fmt.Printf("+ %d other project(s) — session list --all\n", n)
		}
		return 0
	case "show":
		if len(args) < 2 {
			return fail(fmt.Errorf("usage: session show <id>"))
		}
		s, err := a.Store.Load(args[1])
		if err != nil {
			return fail(err)
		}
		b, _ := json.MarshalIndent(s, "", "  ")
		fmt.Println(string(b))
		return 0
	case "continue":
		s, err := a.Store.Continue(a.Root)
		if err != nil {
			return fail(err)
		}
		fmt.Println(s.ID)
		return 0
	case "fork":
		if len(args) < 2 {
			return fail(fmt.Errorf("usage: session fork <id> [n]"))
		}
		keep := -1
		if len(args) > 2 {
			keep, _ = strconv.Atoi(args[2])
		}
		cp, err := a.Store.Fork(args[1], keep)
		if err != nil {
			return fail(err)
		}
		fmt.Println("forked to", cp.ID)
		return 0
	case "rename":
		if len(args) < 3 {
			return fail(fmt.Errorf("usage: session rename <id> <name>"))
		}
		if err := a.Store.Rename(args[1], strings.Join(args[2:], " ")); err != nil {
			return fail(err)
		}
		return 0
	case "tag":
		if len(args) < 3 {
			return fail(fmt.Errorf("usage: session tag <id> [+|-]tag …"))
		}
		for _, t := range args[2:] {
			var err error
			if strings.HasPrefix(t, "-") {
				err = a.Store.TagRemove(args[1], strings.TrimPrefix(t, "-"))
			} else {
				err = a.Store.TagAdd(args[1], strings.TrimPrefix(t, "+"))
			}
			if err != nil {
				return fail(err)
			}
		}
		return 0
	case "pin":
		if len(args) < 2 {
			return fail(fmt.Errorf("usage: session pin <id>"))
		}
		if err := a.Store.TogglePin(args[1]); err != nil {
			return fail(err)
		}
		return 0
	case "delete":
		if len(args) < 2 {
			return fail(fmt.Errorf("usage: session delete <id>"))
		}
		if err := a.Store.Delete(args[1]); err != nil {
			return fail(err)
		}
		fmt.Println("deleted", args[1])
		return 0
	case "export":
		if len(args) < 2 {
			return fail(fmt.Errorf("usage: session export <id> [file]"))
		}
		out := args[1] + ".md"
		if len(args) > 2 {
			out = args[2]
		}
		f, err := os.Create(out)
		if err != nil {
			return fail(err)
		}
		defer f.Close()
		if err := a.Store.Export(args[1], f); err != nil {
			return fail(err)
		}
		fmt.Println("exported to", out)
		return 0
	case "search":
		if len(args) < 2 {
			return fail(fmt.Errorf("usage: session search <query>"))
		}
		hits, err := a.Store.Search(strings.Join(args[1:], " "), a.Root)
		if err != nil {
			return fail(err)
		}
		for _, h := range hits {
			fmt.Printf("%s  %s  [%s]  %s\n", h.SessionID, h.Name, h.Role, strings.ReplaceAll(h.Snippet, "\n", " "))
		}
		return 0
	case "import":
		dir := ".nexuscode/sessions"
		if len(args) > 1 {
			dir = args[1]
		}
		n, err := a.Store.Import(dir)
		if err != nil {
			return fail(err)
		}
		fmt.Printf("imported %d session(s) from %s (existing ids never overwritten)\n", n, dir)
		return 0
	case "reindex":
		n, err := a.Store.Reindex()
		if err != nil {
			return fail(err)
		}
		fmt.Printf("reindexed %d session(s)\n", n)
		return 0
	case "resume", "open":
		if len(args) < 2 {
			return fail(fmt.Errorf("usage: session resume <id>"))
		}
		return resumeSession(a, args[1])
	}
	// bare `nexuscode session <id>` — not a subcommand but a session id:
	// reopen that session interactively (the exit hint prints this form)
	if _, err := a.Store.Load(args[0]); err == nil {
		return resumeSession(a, args[0])
	}
	return fail(fmt.Errorf("unknown session subcommand %q", args[0]))
}

// resumeSession drops into the interactive TUI with the given session loaded.
func resumeSession(a *app.App, id string) int {
	if _, err := a.Store.Load(id); err != nil {
		return fail(err)
	}
	return runTUI([]string{"--session", id})
}

func cmdUndo(args []string) int {
	a, err := loadApp()
	if err != nil {
		return fail(err)
	}
	id := ""
	if len(args) > 0 {
		if args[0] == "list" {
			list, _ := a.Snap.List()
			for _, e := range list {
				fmt.Println(e.Report())
			}
			return 0
		}
		id = args[0]
	}
	entry, restored, err := a.Snap.Undo(a.Root, id)
	if err != nil {
		return fail(err)
	}
	fmt.Printf("undid snapshot %s (%s): restored %s\n", entry.ID, entry.Tool, strings.Join(restored, ", "))
	return 0
}

func cmdRedo(args []string) int {
	a, err := loadApp()
	if err != nil {
		return fail(err)
	}
	entry, restored, err := a.Snap.Redo(a.Root)
	if err != nil {
		return fail(err)
	}
	fmt.Printf("redid snapshot %s: restored %s\n", entry.ID, strings.Join(restored, ", "))
	return 0
}

func cmdSnapshot(args []string) int {
	a, err := loadApp()
	if err != nil {
		return fail(err)
	}
	if len(args) == 0 {
		return fail(fmt.Errorf("usage: nexuscode snapshot <files…> | snapshot timeline"))
	}
	if args[0] == "timeline" {
		if err := snapshotTimeline(a.Root); err != nil {
			return fail(err)
		}
		return 0
	}
	entry, err := a.Snap.Mark(a.Root, "snapshot-cli", args...)
	if err != nil {
		return fail(err)
	}
	fmt.Println("snapshot stored:", entry.ID)
	return 0
}

func cmdStats(args []string) int {
	a, err := loadApp()
	if err != nil {
		return fail(err)
	}
	fmt.Print(a.Stats(30).String())
	return 0
}

// --- worktree (FR-9.3) --------------------------------------------------------

func cmdWorktree(args []string) int {
	if len(args) == 0 {
		args = []string{"list"}
	}
	root, _ := os.Getwd()
	switch args[0] {
	case "add":
		if len(args) < 2 {
			return fail(fmt.Errorf("usage: worktree add <name>"))
		}
		name := args[1]
		path := filepath.Join(root, "..", "nexuscode-wt-"+name)
		cmd := exec.Command("git", "-C", root, "worktree", "add", path, "-b", "nexuscode-wt-"+name)
		if out, err := cmd.CombinedOutput(); err != nil {
			return fail(fmt.Errorf("%v: %s", err, strings.TrimSpace(string(out))))
		}
		fmt.Println("worktree at", path)
		return 0
	case "list":
		out, err := exec.Command("git", "-C", root, "worktree", "list").CombinedOutput()
		if err != nil {
			return fail(err)
		}
		fmt.Print(string(out))
		return 0
	case "remove":
		if len(args) < 2 {
			return fail(fmt.Errorf("usage: worktree remove <name>"))
		}
		path := filepath.Join(root, "..", "nexuscode-wt-"+args[1])
		cmd := exec.Command("git", "-C", root, "worktree", "remove", path)
		if out, err := cmd.CombinedOutput(); err != nil {
			return fail(fmt.Errorf("%v: %s", err, strings.TrimSpace(string(out))))
		}
		fmt.Println("removed", path)
		return 0
	}
	return fail(fmt.Errorf("unknown worktree subcommand %q", args[0]))
}

// snapshot timeline (FR-9.4) lives under `snapshot timeline` via main dispatch;
// it lists portable + git-native auto-snapshots.
func snapshotTimeline(root string) error {
	fmt.Println("git-native snapshots (refs/nexuscode/auto):")
	tl, err := gitsnap.Timeline(root)
	if err != nil {
		fmt.Println("  (unavailable:", err.Error()+")")
	} else if len(tl) == 0 {
		fmt.Println("  (none yet)")
	}
	for _, c := range tl {
		fmt.Printf("  %s  %s  %s\n", c.SHA[:minStr(8, len(c.SHA))], c.Time.Format("2006-01-02 15:04:05"), c.Message)
	}
	fmt.Println("portable snapshots:")
	a, err := app.Load(root)
	if err != nil {
		return err
	}
	list, _ := a.Snap.List()
	if len(list) == 0 {
		fmt.Println("  (none yet)")
	}
	for _, e := range list {
		fmt.Println("  " + e.Report())
	}
	return nil
}

func minStr(a, b int) int {
	if a < b {
		return a
	}
	return b
}
