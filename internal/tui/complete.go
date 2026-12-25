package tui

// Shared completion engine (v1.7.5): the classic REPL editor and the
// fullscreen input both complete
//   - /commands            — from the first "/" of the line (a lone "/" is enough)
//   - /command arguments   — after the first space (agents, modes, providers,
//     models, session ids, config keys, /tui fullscreen, /memory add …),
//     filtered as you type, Tab/Enter accept
//   - @file references     — anywhere in the line: project files and folders,
//     folder entries keep listing when a selection ends with "/", and paths
//     containing spaces are completed as @"my file.txt"
//
// Every candidate is a slashCmd whose name is the exact replacement text for
// the current token.

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/SeedHosein/nexuscode/internal/config"
	"github.com/SeedHosein/nexuscode/internal/gitignore"
)

type compKind int

const (
	compNone compKind = iota
	compSlashCmd
	compSlashArg
	compFile
)

type compQuery struct {
	kind     compKind
	cmd      string // compSlashArg: the command name (no slash)
	word     string // the token text being completed (no quotes, no @)
	tokStart int    // rune index where the replaceable token begins
	quoted   bool   // an opening quote was consumed (paths with spaces)
}

// analyzeLine classifies the input and finds the token under the cursor.
// The cursor is always at the end of the line (left/right are ignored).
func analyzeLine(raw []rune) compQuery {
	text := string(raw)
	if strings.HasPrefix(text, "/") {
		if i := strings.IndexAny(text, " \t"); i < 0 {
			return compQuery{kind: compSlashCmd, word: text[1:], tokStart: 1}
		}
		// "/cmd rest..." — complete the trailing argument token
		firstEnd := strings.IndexAny(text, " \t")
		q := compQuery{kind: compSlashArg, cmd: strings.TrimPrefix(text[:firstEnd], "/")}
		rest := text[firstEnd+1:] // after the separating space
		if strings.Count(rest, "\"")%2 == 1 {
			// an open double quote: complete inside it
			j := strings.LastIndex(rest, "\"")
			q.word = rest[j+1:]
			q.tokStart = firstEnd + 1 + j + 1
			q.quoted = true
			return q
		}
		if strings.Count(rest, "'")%2 == 1 {
			j := strings.LastIndex(rest, "'")
			q.word = rest[j+1:]
			q.tokStart = firstEnd + 1 + j + 1
			q.quoted = true
			return q
		}
		j := strings.LastIndexAny(rest, " \t")
		q.word = rest[j+1:]
		q.tokStart = firstEnd + 1 + j + 1
		return q
	}
	// @file anywhere in the line: the "@" must start a token (start of line
	// or after whitespace) so emails never trigger completion
	for i := len(text) - 1; i >= 0; i-- {
		if text[i] != '@' {
			continue
		}
		if i > 0 && text[i-1] != ' ' && text[i-1] != '\t' {
			continue
		}
		rest := text[i+1:]
		q := compQuery{kind: compFile, tokStart: i + 1}
		switch {
		case rest == "":
			return q
		case strings.HasPrefix(rest, "\""), strings.HasPrefix(rest, "'"):
			quote := rest[0]
			q.tokStart = i + 2
			q.quoted = true
			// the span covers through a closing quote when present
			q.word = strings.TrimSuffix(rest[1:], string(quote))
			return q
		case !strings.ContainsAny(rest, " \t"):
			q.word = rest
			return q
		}
		return compQuery{kind: compNone}
	}
	return compQuery{kind: compNone}
}

// Keep the absolute cursor independent of the visible window.
func suggestionWindow(items []slashCmd, selected, size int) ([]slashCmd, int) {
	start := max(0, selected+1-size)
	return items[start:min(len(items), start+size)], selected - start
}

// filterCandidates ranks prefix matches before substring matches.
func filterCandidates(all []slashCmd, word string) []slashCmd {
	q := strings.ToLower(strings.TrimPrefix(word, "/"))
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
	return append(pre, sub...)
}

// completionsFor builds the candidate list for the current input.
func (u *UI) completionsFor(q compQuery) []slashCmd {
	switch q.kind {
	case compSlashCmd:
		return slashSuggestions(u.allSlashCommands(), q.word, 0)
	case compSlashArg:
		return filterCandidates(u.argCandidates(q.cmd), q.word)
	case compFile:
		return filterCandidates(u.fileCandidates(), q.word)
	}
	return nil
}

// tokenText is the text that replaces the token span for a chosen candidate
// (for /commands the leading slash stays in place, so the span gets the bare
// name). Enter uses it to detect "already complete — submit".
func tokenText(q compQuery, cand slashCmd) string {
	if q.kind == compSlashCmd {
		return cand.name
	}
	return replacementFor(q, cand)
}

// replacementFor builds the new token text for a chosen candidate. The span
// from tokStart to the end of the line is replaced by this text.
func replacementFor(q compQuery, cand slashCmd) string {
	name := cand.name
	switch q.kind {
	case compSlashCmd:
		return "/" + name
	case compSlashArg:
		if !q.quoted && strings.Contains(name, " ") {
			return "\"" + name + "\""
		}
		return name
	case compFile:
		isDir := strings.HasSuffix(name, "/")
		switch {
		case q.quoted && isDir:
			return name // stay inside the open quote, keep browsing
		case q.quoted:
			return name + "\"" // re-close the quote the span consumed
		case isDir:
			// open quote only: typed characters keep landing inside it
			return "\"" + name
		default:
			if strings.Contains(name, " ") {
				return "\"" + name + "\""
			}
			return name
		}
	}
	return name
}

// argCandidates lists the valid arguments for one slash command.
func (u *UI) argCandidates(cmd string) []slashCmd {
	switch cmd {
	case "tui":
		return []slashCmd{{"fullscreen", "fullscreen UI — Ctrl+B sidebar, Ctrl+O menu"}}
	case "agent":
		var out []slashCmd
		for _, a := range u.a.Agents.List() {
			out = append(out, slashCmd{a.Name, a.Mode + " — " + a.Description})
		}
		return out
	case "mode":
		return []slashCmd{
			{"planner", "read-only planning mode"},
			{"agent", "full agent mode"},
			{"architect", "design and structure mode"},
			{"coder", "default building mode"},
			{"ask", "quick read-only questions"},
		}
	case "provider":
		var out []slashCmd
		for _, n := range sortedProviderNames(u.a.Cfg.Providers) {
			out = append(out, slashCmd{n, u.a.Cfg.Providers[n].Type})
		}
		return out
	case "model":
		return u.modelCandidates()
	case "sessions":
		out := []slashCmd{{"--all", "span every project"}, {"-v", "verbose lines"}}
		return append(out, u.sessionIdCandidates()...)
	case "tag", "pin", "delete":
		return u.sessionIdCandidates()
	case "memory":
		return []slashCmd{{"add", "remember a fact: /memory add <fact>"}}
	case "config":
		return []slashCmd{{"sources", "show loaded files and source of each setting"}}
	case "set":
		var out []slashCmd
		keys := config.ValidKeys()
		sort.Strings(keys)
		for _, k := range keys {
			out = append(out, slashCmd{k + "=", "persist " + k + " to .nexuscode/config.json"})
		}
		return out
	case "export":
		return u.fileCandidates()
	}
	return nil
}

// modelCandidates lists the current model plus live discovery (FR-4.4),
// fetched once and cached.
func (u *UI) modelCandidates() []slashCmd {
	out := []slashCmd{}
	if u.model != "" {
		out = append(out, slashCmd{u.model, "current model"})
	}
	u.modelsOnce.Do(func() {
		cfg := u.a.Cfg.Providers[u.provider]
		ctx, cancel := contextWithTimeout()
		defer cancel()
		u.models, u.modelsErr = providerModels(ctx, cfg)
	})
	if u.modelsErr == nil {
		for _, m := range u.models {
			if m != u.model {
				out = append(out, slashCmd{m, ""})
			}
		}
	}
	return out
}

// sessionIdCandidates lists this project's session ids for /tag, /pin, /delete.
func (u *UI) sessionIdCandidates() []slashCmd {
	list, _ := u.store.List(false, u.a.Root)
	out := make([]slashCmd, 0, len(list))
	for _, s := range list {
		name := s.Name
		if name == "" {
			name = "(untitled)"
		}
		out = append(out, slashCmd{s.ID, name})
	}
	return out
}

// --- @file candidates ---------------------------------------------------------

const (
	fileIndexTTL   = 3 * time.Second
	fileIndexLimit = 4000
)

var fileSkipDirs = map[string]bool{
	".git": true, ".nexuscode": true, ".nexuscode.hiden": true,
	"node_modules": true, ".venv": true, "venv": true,
	"__pycache__": true, ".runtime": true, "dist": true, "target": true,
}

// fileCandidates returns relative paths (dirs with a trailing "/") for @refs
// and /export. The index is rebuilt at most once per TTL.
func (u *UI) fileCandidates() []slashCmd {
	u.fileMu.Lock()
	defer u.fileMu.Unlock()
	if time.Since(u.fileAt) > fileIndexTTL {
		u.fileIdx = buildFileIndex(u.a.Root)
		u.fileAt = time.Now()
	}
	out := make([]slashCmd, 0, len(u.fileIdx))
	for _, p := range u.fileIdx {
		out = append(out, slashCmd{name: p})
	}
	return out
}

// buildFileIndex walks the project once, skipping VCS/runtime dirs and
// respecting .gitignore files.
func buildFileIndex(root string) []string {
	ig := gitignore.New(root)
	ig.AddDefault()
	var out []string
	var walk func(dir, rel string, depth int)
	walk = func(dir, rel string, depth int) {
		if depth > 8 || len(out) >= fileIndexLimit {
			return
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		if _, err := os.Stat(filepath.Join(dir, ".gitignore")); err == nil {
			_ = ig.AddFile(dir, ".gitignore")
		}
		sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
		for _, e := range entries {
			name := e.Name()
			r := name
			if rel != "" {
				r = rel + "/" + name
			}
			if e.IsDir() {
				if fileSkipDirs[name] || ig.Match(r, true) {
					continue
				}
				out = append(out, r+"/")
				walk(filepath.Join(dir, name), r, depth+1)
				if len(out) >= fileIndexLimit {
					return
				}
				continue
			}
			if ig.Match(r, false) {
				continue
			}
			out = append(out, r)
			if len(out) >= fileIndexLimit {
				return
			}
		}
	}
	walk(root, "", 0)
	return out
}
