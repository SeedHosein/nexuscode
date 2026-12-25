package tools

// Extension tools (FR-3.1): planning, session, registry-extension, MCP and
// memory tools that the agent and the user both drive (FR-10.3, FR-11.4,
// FR-5.6), plus the `lsp` tool over any configured language server.

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/SeedHosein/nexuscode/internal/session"
	"github.com/SeedHosein/nexuscode/internal/skill"
)

// --- todo_write ------------------------------------------------------------

type todoTool struct{ env *Env }

func (t todoTool) Name() string { return "todo_write" }
func (t todoTool) Op() string   { return "todo" }
func (t todoTool) Schema() string {
	return `todo_write(action=add|list|done|clear, [text], [index]) — maintain the session checklist`
}
func (t todoTool) Exec(_ context.Context, args map[string]any, _ func(string)) (string, error) {
	if t.env.Active == nil {
		t.env.Active = &session.Session{}
	}
	sess := t.env.Active
	action := ArgsString(args, "action")
	switch action {
	case "add":
		text := ArgsString(args, "text")
		if text == "" {
			return "", fmt.Errorf("add needs text")
		}
		sess.Todos = append(sess.Todos, session.Todo{Text: text})
		return fmt.Sprintf("added %d todo(s), %d open", 1, openTodos(sess.Todos)), nil
	case "done":
		idx, ok := ArgsInt(args, "index")
		if !ok || idx < 1 || idx > len(sess.Todos) {
			return "", fmt.Errorf("done needs a valid index (1-%d)", len(sess.Todos))
		}
		sess.Todos[idx-1].Done = true
		return fmt.Sprintf("done: %s (%d open remaining)", sess.Todos[idx-1].Text, openTodos(sess.Todos)), nil
	case "clear":
		sess.Todos = nil
		return "cleared", nil
	default: // list
		if len(sess.Todos) == 0 {
			return "no todos", nil
		}
		var b strings.Builder
		for i, td := range sess.Todos {
			mark := "[ ]"
			if td.Done {
				mark = "[x]"
			}
			fmt.Fprintf(&b, "%d. %s %s\n", i+1, mark, td.Text)
		}
		return strings.TrimSpace(b.String()), nil
	}
}

func openTodos(ts []session.Todo) int {
	n := 0
	for _, t := range ts {
		if !t.Done {
			n++
		}
	}
	return n
}

// --- snapshot ---------------------------------------------------------------

type snapshotTool struct{ env *Env }

func (t snapshotTool) Name() string { return "snapshot" }
func (t snapshotTool) Op() string   { return "read" }
func (t snapshotTool) Schema() string {
	return `snapshot(paths=[...]) — store a manual restore point for the given files, restorable via undo`
}
func (t snapshotTool) Exec(_ context.Context, args map[string]any, _ func(string)) (string, error) {
	paths := ArgsList(args, "paths")
	if len(paths) == 0 {
		return "", fmt.Errorf("paths is required (list of files)")
	}
	entry, err := t.env.Snap.Mark(t.env.Root, "snapshot-tool", paths...)
	if err != nil {
		return "", err
	}
	return "snapshot stored: " + entry.ID, nil
}

// --- session_list -------------------------------------------------------------

type sessionListTool struct{ env *Env }

func (t sessionListTool) Name() string { return "session_list" }
func (t sessionListTool) Op() string   { return "session" }
func (t sessionListTool) Schema() string {
	return `session_list() — list recent sessions for this project (id, name, model, tokens)`
}
func (t sessionListTool) Exec(_ context.Context, args map[string]any, _ func(string)) (string, error) {
	all := ArgsBool(args, "all")
	list, err := t.env.Sessions.List(all, t.env.Root)
	if err != nil {
		return "", err
	}
	if len(list) == 0 {
		return "no sessions", nil
	}
	max := 20
	var b strings.Builder
	for i, sess := range list {
		if i >= max {
			break
		}
		mark := " "
		if sess.Pin {
			mark = "*"
		}
		fmt.Fprintf(&b, "%s%s  %s  %s/%s  %d tok\n", mark, sess.ID, sess.Name, sess.Provider, sess.Model, sess.Tokens)
	}
	return strings.TrimRight(b.String(), "\n"), nil
}

// --- skill / skill_add / agent_list / agent_add --------------------------------

type skillTool struct{ env *Env }

func (t skillTool) Name() string { return "skill" }
func (t skillTool) Op() string   { return "skill" }
func (t skillTool) Schema() string {
	return `skill(name, [args={key:value,...}]) — load a named skill's procedural instructions, {{placeholders}} filled`
}
func (t skillTool) Exec(_ context.Context, args map[string]any, _ func(string)) (string, error) {
	name := ArgsString(args, "name")
	s, ok := t.env.Skills.Get(name)
	if !ok {
		names := t.env.Skills.Names()
		return "", fmt.Errorf("unknown skill %q (available: %s)", name, strings.Join(names, ", "))
	}
	fill := map[string]string{}
	if raw, ok := args["args"].(map[string]any); ok {
		for k, v := range raw {
			fill[k] = fmt.Sprintf("%v", v)
		}
	}
	return skill.Fill(s.Body, fill), nil
}

type skillAddTool struct{ env *Env }

func (t skillAddTool) Name() string { return "skill_add" }
func (t skillAddTool) Op() string   { return "skill_add" }
func (t skillAddTool) Schema() string {
	return `skill_add(name, [description]) — persist a new project skill (markdown at .nexuscode/skills/<name>.md)`
}
func (t skillAddTool) Exec(_ context.Context, args map[string]any, _ func(string)) (string, error) {
	path, err := t.env.Skills.Add(ArgsString(args, "name"), ArgsString(args, "description"))
	if err != nil {
		return "", err
	}
	return "skill created at " + path + " — edit it with write/edit", nil
}

type agentListTool struct{ env *Env }

func (t agentListTool) Name() string { return "agent_list" }
func (t agentListTool) Op() string   { return "read" }
func (t agentListTool) Schema() string {
	return `agent_list() — list available agents with mode and description`
}
func (t agentListTool) Exec(_ context.Context, args map[string]any, _ func(string)) (string, error) {
	agents := t.env.Agents.List()
	sort.Slice(agents, func(i, j int) bool { return agents[i].Name < agents[j].Name })
	var b strings.Builder
	for _, a := range agents {
		fmt.Fprintf(&b, "%s (%s): %s\n", a.Name, a.Mode, a.Description)
	}
	return strings.TrimRight(b.String(), "\n"), nil
}

type agentAddTool struct{ env *Env }

func (t agentAddTool) Name() string { return "agent_add" }
func (t agentAddTool) Op() string   { return "agent_add" }
func (t agentAddTool) Schema() string {
	return `agent_add(name, [description]) — scaffold a new project agent (markdown at .nexuscode/agents/<name>.md)`
}
func (t agentAddTool) Exec(_ context.Context, args map[string]any, _ func(string)) (string, error) {
	path, err := t.env.Agents.Add(ArgsString(args, "name"), ArgsString(args, "description"))
	if err != nil {
		return "", err
	}
	return "agent created at " + path + " — edit it with write/edit", nil
}

// --- mcp_add / mcp_call ---------------------------------------------------------

type mcpAddTool struct{ env *Env }

func (t mcpAddTool) Name() string { return "mcp_add" }
func (t mcpAddTool) Op() string   { return "mcp_add" }
func (t mcpAddTool) Schema() string {
	return `mcp_add(name, [command], [args=[...]], [url]) — register an MCP server in the project config`
}
func (t mcpAddTool) Exec(_ context.Context, args map[string]any, _ func(string)) (string, error) {
	name := ArgsString(args, "name")
	if name == "" {
		return "", fmt.Errorf("name is required")
	}
	server := map[string]any{}
	if c := ArgsString(args, "command"); c != "" {
		server["command"] = c
	}
	if a := ArgsList(args, "args"); len(a) > 0 {
		server["args"] = a
	}
	if u := ArgsString(args, "url"); u != "" {
		server["url"] = u
	}
	if len(server) == 0 {
		return "", fmt.Errorf("command or url is required")
	}
	if err := updateProjectConfig(t.env.Root, "mcp", name, server); err != nil {
		return "", err
	}
	return fmt.Sprintf("MCP server %s registered in .nexuscode/config.json", name), nil
}

// updateProjectConfig sets <section>.<key> = value in .nexuscode/config.json.
func updateProjectConfig(root, section, key string, value any) error {
	dir := filepath.Join(root, ".nexuscode")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	path := filepath.Join(dir, "config.json")
	doc := map[string]any{}
	if b, err := os.ReadFile(path); err == nil {
		if json.Unmarshal(b, &doc) != nil {
			return fmt.Errorf("existing %s is malformed; fix it first", path)
		}
	}
	sec, _ := doc[section].(map[string]any)
	if sec == nil {
		sec = map[string]any{}
	}
	sec[key] = value
	doc[section] = sec
	b, _ := json.MarshalIndent(doc, "", "  ")
	return os.WriteFile(path, append(b, '\n'), 0o644)
}

type mcpCallTool struct{ env *Env }

func (t mcpCallTool) Name() string { return "mcp_call" }
func (t mcpCallTool) Op() string   { return "mcp" }
func (t mcpCallTool) Schema() string {
	return `mcp_call(server, tool, [args={...}]) — invoke a tool on a configured MCP server`
}
func (t mcpCallTool) Exec(ctx context.Context, args map[string]any, _ func(string)) (string, error) {
	server := ArgsString(args, "server")
	tool := ArgsString(args, "tool")
	if server == "" || tool == "" {
		return "", fmt.Errorf("server and tool are required")
	}
	margs := map[string]any{}
	if raw, ok := args["args"].(map[string]any); ok {
		margs = raw
	}
	out, err := t.env.MCP.Call(ctx, server, tool, margs)
	if err != nil {
		if out != "" {
			return out + "\n[error: " + err.Error() + "]", err
		}
		return "", err
	}
	return out, nil
}

// --- lsp ------------------------------------------------------------------------

type lspTool struct{ env *Env }

func (t lspTool) Name() string { return "lsp" }
func (t lspTool) Op() string   { return "lsp" }
func (t lspTool) Schema() string {
	return `lsp(operation=definition|references|hover|document_symbols|workspace_symbols, path, [line], [col], [query]) — language-server queries`
}
func (t lspTool) Exec(ctx context.Context, args map[string]any, _ func(string)) (string, error) {
	if t.env.LSP == nil || len(t.env.LSP.Servers) == 0 {
		return "", fmt.Errorf("no LSP servers configured (add an lsp section to config.json)")
	}
	_ = ctx
	op := ArgsString(args, "operation")
	path := ArgsString(args, "path")
	line := 1
	col := 1
	if n, ok := ArgsInt(args, "line"); ok {
		line = n
	}
	if n, ok := ArgsInt(args, "col"); ok {
		col = n
	}
	cctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	switch op {
	case "definition":
		return t.env.LSP.Definition(cctx, path, line, col)
	case "references":
		return t.env.LSP.References(cctx, path, line, col, ArgsBool(args, "include_declaration"))
	case "hover":
		return t.env.LSP.Hover(cctx, path, line, col)
	case "document_symbols":
		return t.env.LSP.DocumentSymbols(cctx, path)
	case "workspace_symbols":
		return t.env.LSP.WorkspaceSymbols(cctx, ArgsString(args, "query"))
	}
	return "", fmt.Errorf("unknown lsp operation %q", op)
}

// --- memory (FR-5.6) --------------------------------------------------------------

type memoryAddTool struct{ env *Env }

func (t memoryAddTool) Name() string { return "memory_add" }
func (t memoryAddTool) Op() string   { return "write" }
func (t memoryAddTool) Schema() string {
	return `memory_add(fact) — record a durable fact/preference in MEMORY.md with session provenance`
}
func (t memoryAddTool) Exec(_ context.Context, args map[string]any, _ func(string)) (string, error) {
	fact := strings.TrimSpace(ArgsString(args, "fact"))
	if fact == "" {
		return "", fmt.Errorf("fact is required")
	}
	line := fmt.Sprintf("- %s  (from session %s, %s)\n", fact, t.env.SessionID, time.Now().UTC().Format("2006-01-02"))
	f, err := os.OpenFile(t.env.MemoryFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return "", err
	}
	defer f.Close()
	if _, err := f.WriteString(line); err != nil {
		return "", err
	}
	return "remembered: " + fact, nil
}

type memoryListTool struct{ env *Env }

func (t memoryListTool) Name() string { return "memory_list" }
func (t memoryListTool) Op() string   { return "read" }
func (t memoryListTool) Schema() string {
	return `memory_list([query]) — list remembered facts, optionally filtered by a keyword`
}
func (t memoryListTool) Exec(_ context.Context, args map[string]any, _ func(string)) (string, error) {
	b, err := os.ReadFile(t.env.MemoryFile)
	if err != nil {
		return "memory is empty", nil
	}
	query := strings.ToLower(ArgsString(args, "query"))
	var out []string
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimRight(line, " \t")
		if line == "" || query == "" || strings.Contains(strings.ToLower(line), query) {
			out = append(out, line)
		}
	}
	if len(out) == 0 {
		return "no matching memories", nil
	}
	return strings.Join(out, "\n"), nil
}
