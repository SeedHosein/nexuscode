package tui

// Slash-command registry shared by the classic REPL editor and the fullscreen
// input: powers the Tab/Enter autocomplete popup (FR-14.2).

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// slashCmd is one completable command (name without the leading slash).
type slashCmd struct {
	name string
	desc string
}

// builtinSlash mirrors the classic command set in tui.go's slash switch.
var builtinSlash = []slashCmd{
	{"help", "list every command"},
	{"orchestrate", "plan → parallel subagents → review gate → fix loop"},
	{"company", "run a company of agents: recursive delegation, graph, tabs (/company open [id] | list)"},
	{"fix", "run another fix round until the reviewer approves"},
	{"retry", "re-run the last prompt"},
	{"copy", "copy the last response (OSC 52)"},
	{"cost", "session tokens + per-turn breakdown"},
	{"stats", "30-day usage report"},
	{"export", "export the transcript as Markdown"},
	{"fork", "branch the session after n messages"},
	{"rewind", "trim the session to its first n messages"},
	{"sessions", "list sessions (--all, -v)"},
	{"tag", "tag a session"},
	{"pin", "pin/unpin a session"},
	{"delete", "delete a session"},
	{"history", "recent prompts and commands"},
	{"agent", "list or switch agents"},
	{"mode", "list or switch the work mode"},
	{"provider", "list or switch providers"},
	{"model", "show or switch the model"},
	{"effort", "set reasoning effort: low|medium|high|default"},
	{"config", "sources — show configuration origins"},
	{"set", "persist a config key (key=value)"},
	{"doctor", "diagnostics report"},
	{"memory", "list facts, or /memory add <fact>"},
	{"sidebar", "the sidebar lives in fullscreen (/tui fullscreen)"},
	{"menu", "the menu lives in fullscreen (/tui fullscreen)"},
	{"tui", "switch surface: /tui fullscreen | /tui company"},
	{"browse", "run an installed plugin's browse command"},
	{"clear", "clear the screen"},
	{"quit", "leave nexuscode (also: /exit, /q)"},
}

// pluginCommandNames scans installed plugins' commands/ dirs (FR-12.7).
func (u *UI) pluginCommandNames() []string {
	var names []string
	for _, p := range u.a.Plugins.Installed() {
		if p.Disabled {
			continue
		}
		entries, err := os.ReadDir(filepath.Join(p.Dir, "commands"))
		if err != nil {
			continue
		}
		for _, e := range entries {
			if !e.IsDir() && strings.HasSuffix(e.Name(), ".md") {
				names = append(names, strings.TrimSuffix(e.Name(), ".md"))
			}
		}
	}
	sort.Strings(names)
	return names
}

// allSlashCommands lists built-ins plus every installed plugin command.
func (u *UI) allSlashCommands() []slashCmd {
	out := append([]slashCmd(nil), builtinSlash...)
	for _, n := range u.pluginCommandNames() {
		if !slashKnown(out, n) {
			out = append(out, slashCmd{n, "plugin command"})
		}
	}
	return out
}

func slashKnown(list []slashCmd, name string) bool {
	for _, c := range list {
		if c.name == name {
			return true
		}
	}
	return false
}

// slashSuggestions filters commands for the typed query (text after '/').
// Prefix matches rank first (alphabetically), then substring matches.
func slashSuggestions(all []slashCmd, query string, limit int) []slashCmd {
	q := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(query), "/"))
	if q == "" {
		return all
	}
	var pre, sub []slashCmd
	for _, c := range all {
		name := strings.ToLower(c.name)
		switch {
		case strings.HasPrefix(name, q):
			pre = append(pre, c)
		case strings.Contains(name, q):
			sub = append(sub, c)
		}
	}
	sort.Slice(pre, func(i, j int) bool { return pre[i].name < pre[j].name })
	sort.Slice(sub, func(i, j int) bool { return sub[i].name < sub[j].name })
	out := append(pre, sub...)
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}
