package main

// Plugin & marketplace commands (FR-12.4/12.5/12.6).

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/SeedHosein/nexuscode/internal/plugin"
)

func cmdPlugin(args []string) int {
	if len(args) == 0 {
		args = []string{"search", ""}
	}
	a, err := loadApp()
	if err != nil {
		return fail(err)
	}
	switch args[0] {
	case "search":
		query := ""
		if len(args) > 1 {
			query = args[1]
		}
		entries, _ := a.Plugins.Search(query, "", false)
		if len(entries) == 0 {
			fmt.Println("no matching hub plugins")
			return 0
		}
		for _, e := range entries {
			v := "✔ verified"
			if !e.Verified {
				v = e.Category
			}
			fmt.Printf("%-18s %-8s %s (%s)\n", e.Name, e.Version, e.Description, v)
		}
		return 0
	case "info":
		if len(args) < 2 {
			return fail(fmt.Errorf("usage: plugin info <name>"))
		}
		entry, hub, err := a.Plugins.Locate(args[1])
		if err != nil {
			return fail(err)
		}
		b, _ := json.MarshalIndent(map[string]any{"hub": hub, "entry": entry}, "", "  ")
		fmt.Println(string(b))
		if p, ok := a.Plugins.Get(args[1]); ok {
			fmt.Println("installed at:", p.Dir, "version:", p.Manifest.Version, "scope:", p.Scope)
		}
		return 0
	case "list":
		installed := a.Plugins.Installed()
		if len(installed) == 0 {
			fmt.Println("no plugins installed (search the hub with: plugin search <query>)")
			return 0
		}
		for _, p := range installed {
			status := ""
			if p.Disabled {
				status = " (disabled)"
			}
			v := ""
			if p.Manifest.Version != "" {
				v = " " + p.Manifest.Version
			}
			fmt.Printf("%-18s %-8s %s%s\n", p.Manifest.Name, p.Scope+v, p.Manifest.Description, status)
		}
		return 0
	case "install":
		if len(args) < 2 {
			return fail(fmt.Errorf("usage: plugin install <name[@version]> [--global]"))
		}
		scope := "project"
		for _, f := range args[2:] {
			if f == "--global" {
				scope = "global"
			}
		}
		path, err := a.Plugins.Install(args[1], scope)
		if err != nil {
			return fail(err)
		}
		fmt.Println("installed", args[1], "at", path, "(agents/skills/tools extend the registries immediately)")
		return 0
	case "enable":
		if len(args) < 2 {
			return fail(fmt.Errorf("usage: plugin enable <name>"))
		}
		if err := a.Plugins.SetEnabled(args[1], true); err != nil {
			return fail(err)
		}
		fmt.Println("enabled", args[1])
		return 0
	case "disable":
		if len(args) < 2 {
			return fail(fmt.Errorf("usage: plugin disable <name>"))
		}
		if err := a.Plugins.SetEnabled(args[1], false); err != nil {
			return fail(err)
		}
		fmt.Println("disabled", args[1])
		return 0
	case "remove":
		if len(args) < 2 {
			return fail(fmt.Errorf("usage: plugin remove <name>"))
		}
		dir, err := a.Plugins.Remove(args[1])
		if err != nil {
			return fail(err)
		}
		fmt.Println("removed", dir, "(cleanup hook ran; no trace left)")
		return 0
	case "outdated":
		rows := a.Plugins.Outdated()
		if len(rows) == 0 {
			fmt.Println("all plugins up to date")
			return 0
		}
		for _, r := range rows {
			fmt.Println(r)
		}
		return 0
	case "update":
		name := ""
		if len(args) > 1 {
			name = args[1]
		}
		updated, err := a.Plugins.Update(name)
		if err != nil {
			return fail(err)
		}
		fmt.Println("updated:", strings.Join(updated, ", "))
		return 0
	case "call":
		if len(args) < 3 {
			return fail(fmt.Errorf("usage: plugin call <plugin> <tool> [tokens…]"))
		}
		out, err := a.Plugins.Call(args[1], args[2], args[3:])
		if err != nil {
			fmt.Fprintln(os.Stderr, out)
			return fail(err)
		}
		fmt.Println(out)
		return 0
	}
	return fail(fmt.Errorf("unknown plugin subcommand %q", args[0]))
}

func cmdMarket(args []string) int {
	if len(args) == 0 {
		args = []string{"list"}
	}
	a, err := loadApp()
	if err != nil {
		return fail(err)
	}
	switch args[0] {
	case "list":
		src := "market.json"
		if len(args) > 1 {
			src = args[1]
		}
		entries, err := plugin.MarketList(src)
		if err != nil {
			return fail(err)
		}
		for _, e := range entries {
			fmt.Printf("%-18s %s\n", e.Name, e.Description)
		}
		return 0
	case "install":
		if len(args) < 2 {
			return fail(fmt.Errorf("usage: market install <dir|.tar.gz|git-url>"))
		}
		path, err := a.Plugins.InstallSource(args[1])
		if err != nil {
			return fail(err)
		}
		fmt.Println("installed from marketplace source at", path)
		return 0
	}
	return fail(fmt.Errorf("unknown market subcommand %q", args[0]))
}
