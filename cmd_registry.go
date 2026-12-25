package main

// Registry commands: agent, skill, mcp, auth, config, provider, model
// (FR-10.3, FR-11.4, FR-13.5, FR-13.6, FR-4.4).

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/SeedHosein/nexuscode/internal/app"
	"github.com/SeedHosein/nexuscode/internal/config"
	"github.com/SeedHosein/nexuscode/internal/model"
)

func cmdAgent(args []string) int {
	if len(args) == 0 {
		args = []string{"list"}
	}
	a, err := loadApp()
	if err != nil {
		return fail(err)
	}
	switch args[0] {
	case "list":
		for _, ag := range a.Agents.List() {
			fmt.Printf("%-12s %-9s %-8s %s\n", ag.Name, ag.Mode, ag.Source, ag.Description)
		}
		return 0
	case "show":
		if len(args) < 2 {
			return fail(fmt.Errorf("usage: agent show <name>"))
		}
		ag, ok := a.Agents.Get(args[1])
		if !ok {
			return fail(fmt.Errorf("unknown agent %s", args[1]))
		}
		b, _ := json.MarshalIndent(ag, "", "  ")
		fmt.Println(string(b))
		return 0
	case "add":
		desc := ""
		if len(args) > 2 {
			desc = strings.Join(args[2:], " ")
		}
		path, err := a.Agents.Add(args[1], desc)
		if err != nil {
			return fail(err)
		}
		fmt.Println("agent created at", path)
		return 0
	case "remove":
		if len(args) < 2 {
			return fail(fmt.Errorf("usage: agent remove <name>"))
		}
		path, err := a.Agents.Remove(args[1])
		if err != nil {
			return fail(err)
		}
		fmt.Println("removed", path)
		return 0
	case "edit":
		if len(args) < 2 {
			return fail(fmt.Errorf("usage: agent edit <name>"))
		}
		path := filepath.Join(a.Root, ".nexuscode", "agents", args[1]+".md")
		if _, err := os.Stat(path); err != nil {
			path = filepath.Join(a.Agents.GlobalDir, args[1]+".md")
		}
		fmt.Println("edit:", path)
		return 0
	}
	return fail(fmt.Errorf("unknown agent subcommand %q", args[0]))
}

func cmdSkill(args []string) int {
	if len(args) == 0 {
		args = []string{"list"}
	}
	a, err := loadApp()
	if err != nil {
		return fail(err)
	}
	switch args[0] {
	case "list":
		for _, s := range a.Skills.List() {
			fmt.Printf("%-16s %-8s %s\n", s.Name, s.Source, s.Description)
		}
		return 0
	case "show":
		if len(args) < 2 {
			return fail(fmt.Errorf("usage: skill show <name>"))
		}
		s, ok := a.Skills.Get(args[1])
		if !ok {
			return fail(fmt.Errorf("unknown skill %s", args[1]))
		}
		fmt.Println(s.Body)
		return 0
	case "add":
		desc := ""
		if len(args) > 2 {
			desc = strings.Join(args[2:], " ")
		}
		path, err := a.Skills.Add(args[1], desc)
		if err != nil {
			return fail(err)
		}
		fmt.Println("skill created at", path)
		return 0
	case "remove":
		if len(args) < 2 {
			return fail(fmt.Errorf("usage: skill remove <name>"))
		}
		for _, d := range []string{filepath.Join(a.Root, ".nexuscode", "skills"), a.Skills.GlobalDir} {
			p := filepath.Join(d, args[1]+".md")
			if _, err := os.Stat(p); err == nil {
				fmt.Println("removed", p)
				if err := os.Remove(p); err != nil {
					return fail(err)
				}
				return 0
			}
		}
		return fail(fmt.Errorf("no skill %s", args[1]))
	}
	return fail(fmt.Errorf("unknown skill subcommand %q", args[0]))
}

func cmdMCP(args []string) int {
	if len(args) == 0 {
		args = []string{"list"}
	}
	a, err := loadApp()
	if err != nil {
		return fail(err)
	}
	switch args[0] {
	case "add":
		fs := flag.NewFlagSet("mcp add", flag.ContinueOnError)
		command := fs.String("command", "", "stdio server command")
		url := fs.String("url", "", "remote server URL")
		scope := fs.String("scope", "project", "project|global")
		envFlag := fs.String("env", "", "k=v pairs, comma separated")
		if err := fs.Parse(args[1:]); err != nil {
			return fail(err)
		}
		if fs.NArg() < 1 {
			return fail(fmt.Errorf("usage: mcp add <name> --command cmd [--args a,b] | --url URL"))
		}
		name := fs.Arg(0)
		server := map[string]any{}
		if *command != "" {
			server["command"] = *command
			var cmdArgs []string
			if fs.NArg() > 1 {
				cmdArgs = fs.Args()[1:]
			}
			if len(cmdArgs) > 0 {
				server["args"] = cmdArgs
			}
		}
		if *url != "" {
			server["url"] = *url
		}
		if *envFlag != "" {
			env := map[string]string{}
			for _, kv := range strings.Split(*envFlag, ",") {
				parts := strings.SplitN(kv, "=", 2)
				if len(parts) == 2 {
					env[parts[0]] = parts[1]
				}
			}
			server["env"] = env
		}
		if *scope == "global" {
			if err := persistGlobalConfig("mcp", name, server); err != nil {
				return fail(err)
			}
			fmt.Printf("MCP server %s registered in the global config\n", name)
			return 0
		}
		if err := app.PersistProjectSection(a.Root, "mcp", name, server); err != nil {
			return fail(err)
		}
		fmt.Printf("MCP server %s registered in .nexuscode/config.json\n", name)
		return 0
	case "list":
		for _, name := range a.MCP.Names() {
			cfg, _ := a.MCP.Cfg(name)
			kind := "stdio"
			if cfg.URL != "" {
				kind = "remote"
			}
			scope := "project"
			if cfg.Scope == "global" {
				scope = "global"
			}
			fmt.Printf("%-16s %-7s %-7s %s\n", name, kind, scope, cfg.Command+cfg.URL)
		}
		return 0
	case "remove":
		if len(args) < 2 {
			return fail(fmt.Errorf("usage: mcp remove <name>"))
		}
		if err := app.PersistProjectSection(a.Root, "mcp", args[1], nil); err != nil {
			return fail(err)
		}
		fmt.Println("removed (project scope); global servers: edit the global config.json")
		return 0
	case "tools":
		name := ""
		if len(args) > 1 {
			name = args[1]
		}
		if name == "" {
			fmt.Println("configured:", strings.Join(a.MCP.Names(), ", "))
			return 0
		}
		tools, err := a.MCP.ToolsList(context.Background(), name)
		if err != nil {
			return fail(err)
		}
		for _, t := range tools {
			fmt.Printf("- %s: %s\n", t.Name, t.Description)
		}
		return 0
	case "call":
		if len(args) < 3 {
			return fail(fmt.Errorf("usage: mcp call <server> <tool> [json-args]"))
		}
		wargs := map[string]any{}
		if len(args) > 3 {
			if err := json.Unmarshal([]byte(args[3]), &wargs); err != nil {
				return fail(fmt.Errorf("args must be a JSON object: %v", err))
			}
		}
		out, err := a.MCP.Call(context.Background(), args[1], args[2], wargs)
		if err != nil {
			fmt.Fprintln(os.Stderr, out)
			return fail(err)
		}
		fmt.Println(out)
		return 0
	case "auth":
		if len(args) < 2 {
			return fail(fmt.Errorf("usage: mcp auth <name>"))
		}
		if err := a.MCP.Auth(args[1]); err != nil {
			return fail(err)
		}
		return 0
	}
	return fail(fmt.Errorf("unknown mcp subcommand %q", args[0]))
}

func cmdAuth(args []string) int {
	if len(args) == 0 {
		args = []string{"list"}
	}
	a, err := loadApp()
	if err != nil {
		return fail(err)
	}
	switch args[0] {
	case "login":
		if len(args) < 2 {
			return fail(fmt.Errorf("usage: auth login <API_KEY_ENV_NAME>"))
		}
		fmt.Printf("paste the key for %s (input is not echoed): ", args[1])
		line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
		key := strings.TrimSpace(line)
		if key == "" {
			return fail(fmt.Errorf("empty key"))
		}
		if err := a.AuthLogin(args[1], key); err != nil {
			return fail(err)
		}
		fmt.Printf("stored %s in the credential store (env var still takes precedence)\n", args[1])
		return 0
	case "list":
		for _, k := range a.AuthList() {
			fmt.Println(k)
		}
		return 0
	case "logout":
		name := ""
		if len(args) > 1 {
			name = args[1]
		}
		if err := a.AuthLogout(name); err != nil {
			return fail(err)
		}
		fmt.Println("credentials removed")
		return 0
	}
	return fail(fmt.Errorf("unknown auth subcommand %q", args[0]))
}

func cmdConfig(args []string) int {
	if len(args) == 0 {
		args = []string{"show"}
	}
	a, err := loadApp()
	if err != nil {
		return fail(err)
	}
	switch args[0] {
	case "sources":
		fmt.Print(a.Cfg.Sources())
		return 0
	case "show":
		b, _ := json.MarshalIndent(a.Cfg, "", "  ")
		fmt.Println(string(b))
		fmt.Println("\n# contributing files:")
		fmt.Println("  defaults (built-in)")
		for _, f := range a.Files {
			fmt.Println("  " + f)
		}
		return 0
	case "path":
		fmt.Println("global:", filepath.Join(config.GlobalDir(), "config.json"))
		fmt.Println("project:", filepath.Join(a.Root, ".nexuscode", "config.json"))
		if v := os.Getenv("NEXUSCODE_CONFIG"); v != "" {
			fmt.Println("NEXUSCODE_CONFIG:", v)
		}
		return 0
	case "set":
		if len(args) < 3 {
			return fail(fmt.Errorf("usage: config set <key> <value>"))
		}
		if err := a.SetConfigKey(args[1], strings.Join(args[2:], " "), true); err != nil {
			return fail(err)
		}
		fmt.Printf("set %s=%s (persisted to .nexuscode/config.json)\n", args[1], strings.Join(args[2:], " "))
		return 0
	case "init":
		if err := os.MkdirAll(filepath.Join(config.GlobalDir()), 0o755); err != nil {
			return fail(err)
		}
		fmt.Println("a full sample lives at examples/config.full.json in the repository")
		return 0
	}
	return fail(fmt.Errorf("unknown config subcommand %q", args[0]))
}

func cmdProvider(args []string) int {
	if len(args) == 0 {
		args = []string{"list"}
	}
	a, err := loadApp()
	if err != nil {
		return fail(err)
	}
	switch args[0] {
	case "list":
		for name, p := range a.Cfg.Providers {
			mark := " "
			if name == a.Cfg.Provider {
				mark = "*"
			}
			fmt.Printf("%s%-14s %-18s %-20s %s\n", mark, name, p.Type, p.Model, p.BaseURL)
		}
		return 0
	case "test":
		name := firstOr(args, 1, a.Cfg.Provider)
		p, ok := a.Cfg.Providers[name]
		if !ok {
			return fail(fmt.Errorf("unknown provider %s", name))
		}
		if _, err := a.Reg.Build(name); err != nil {
			return fail(err)
		}
		models, err := model.Models(context.Background(), p, p.ModelsURL)
		if err != nil {
			return fail(fmt.Errorf("connectivity test failed: %w", err))
		}
		fmt.Printf("%s reachable; %d model(s) discovered\n", name, len(models))
		return 0
	case "models":
		name := firstOr(args, 1, a.Cfg.Provider)
		p, ok := a.Cfg.Providers[name]
		if !ok {
			return fail(fmt.Errorf("unknown provider %s", name))
		}
		models, err := model.Models(context.Background(), p, p.ModelsURL)
		if err != nil {
			return fail(err)
		}
		for _, m := range models {
			fmt.Println(m)
		}
		return 0
	}
	return fail(fmt.Errorf("unknown provider subcommand %q", args[0]))
}

func cmdModel(args []string) int {
	if len(args) == 0 {
		args = []string{"list"}
	}
	return cmdProvider(append([]string{"models"}, args[1:]...))
}

func firstOr(args []string, i int, def string) string {
	if i < len(args) {
		return args[i]
	}
	return def
}

// persistGlobalConfig writes <section>.<key> into the global config file.
func persistGlobalConfig(section, key string, value any) error {
	dir := config.GlobalDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	path := filepath.Join(dir, "config.json")
	doc := map[string]any{}
	if b, err := os.ReadFile(path); err == nil {
		if json.Unmarshal(b, &doc) != nil {
			return fmt.Errorf("%s is malformed; fix it first", path)
		}
	}
	sec, _ := doc[section].(map[string]any)
	if sec == nil {
		sec = map[string]any{}
	}
	if value == nil {
		delete(sec, key)
	} else {
		sec[key] = value
	}
	doc[section] = sec
	b, _ := json.MarshalIndent(doc, "", "  ")
	return os.WriteFile(path, append(b, '\n'), 0o644)
}
