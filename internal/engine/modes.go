package engine

// Interaction modes & personas (FR-2.1/2.2) and system-prompt composition,
// including custom markdown modes that shadow built-ins (FR-2.5).

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/SeedHosein/nexuscode/internal/gitignore"
)

// builtinModePrompts are the five built-in personas.
var builtinModePrompts = map[string]string{
	"planner":   "You are in PLANNER mode. Produce a numbered implementation plan: steps, files to touch, risks and acceptance checks. You must not modify files; planning only.",
	"agent":     "You are in AGENT mode. Work autonomously toward the goal; choose tools freely, verify results, and keep the user informed of what you did.",
	"architect": "You are in ARCHITECT mode. Produce design documents, architecture decisions and trade-off analyses (ADR style). You must not modify files.",
	"coder":     "You are in CODER mode, the default implementation persona. Make minimal, correct, working changes; verify them; prefer small diffs.",
	"ask":       "You are in ASK mode. Answer questions about the workspace read-only. You must not modify files.",
}

// customModes loads .nexuscode/modes/*.md; filename (without .md) shadows
// the built-in mode prompt of the same name.
func customModes(root string) map[string]string {
	out := map[string]string{}
	matches, _ := filepath.Glob(filepath.Join(root, ".nexuscode", "modes", "*.md"))
	for _, m := range matches {
		name := strings.TrimSuffix(filepath.Base(m), ".md")
		if b, err := os.ReadFile(m); err == nil {
			out[name] = strings.TrimSpace(string(b))
		}
	}
	return out
}

func customModeExists(name, root string) bool {
	_, ok := customModes(root)[name]
	return ok
}

func customModeOr(mode, root string) string {
	if mode == "" {
		return ""
	}
	if p, ok := customModes(root)[mode]; ok && p != "" {
		return mode
	}
	return mode
}

// ResolveMode validates a mode: custom markdown modes shadow by name (FR-2.5),
// invalid modes fall back to coder (FR-2.1).
func ResolveMode(mode, root string) string {
	if mode == "" {
		return "coder"
	}
	if _, ok := builtinModePrompts[mode]; ok {
		return mode
	}
	if customModeExists(mode, root) {
		return mode
	}
	return "coder"
}

// composeSystem builds the byte-stable system prompt once per run (FR-2.2,
// FR-1.11): base rules + persona + agent + extras + read-only guard +
// workspace + skills + tool catalog + protocol.
func (e *Engine) composeSystem() string {
	if e.opts.SystemReplace != "" {
		return e.opts.SystemReplace
	}
	var b strings.Builder

	b.WriteString("# Safety rules\n")
	b.WriteString("- Never destroy data, delete user files, or run destructive commands.\n")
	b.WriteString("- Never read, print or modify .env files, credentials, keys or tokens.\n")
	b.WriteString("- Prefer minimal diffs; after every edit, verify by reading the file back.\n")
	b.WriteString("- Prefer tools over guessing; report failures honestly instead of inventing results.\n\n")

	b.WriteString("# Mode\n")
	mode := e.Mode
	if p, ok := customModes(e.opts.Root)[mode]; ok {
		b.WriteString(p + "\n\n")
	} else {
		b.WriteString(builtinModePrompts[mode] + "\n\n")
	}

	if e.agent != nil && e.agent.Prompt != "" {
		b.WriteString("# Persona\n" + e.agent.Prompt + "\n\n")
	}
	if e.opts.SystemExtra != "" {
		b.WriteString("# Extra instructions\n" + e.opts.SystemExtra + "\n\n")
	}
	if e.opts.ReadOnly {
		b.WriteString("# Read-only guard\nThis run is read-only: any write, edit or shell mutation will be denied by the permission engine.\n\n")
	}

	b.WriteString(e.workspaceSection())

	if skills := e.opts.Env.Skills.Names(); len(skills) > 0 {
		b.WriteString("# Skills — use the skill tool to load:\n")
		for _, s := range skills {
			b.WriteString("- " + s + "\n")
		}
		b.WriteString("\n")
	}

	b.WriteString("# Available tools\n")
	b.WriteString(e.opts.Tools.Catalog())
	b.WriteString("\n")

	b.WriteString(toolProtocol)
	return strings.TrimSpace(b.String())
}

func (e *Engine) workspaceSection() string {
	var b strings.Builder
	b.WriteString("# Workspace\n")
	b.WriteString("Root: " + e.opts.Root + "\n")
	if agents := e.opts.Env.Agents.List(); len(agents) > 0 {
		names := make([]string, 0, len(agents))
		for _, a := range agents {
			names = append(names, a.Name)
		}
		b.WriteString("Agents: " + strings.Join(names, ", ") + " (agent_list shows details)\n")
	}
	if p, err := os.ReadFile(filepath.Join(e.opts.Root, "AGENTS.md")); err == nil && len(p) > 0 {
		if len(p) > 6000 {
			p = p[:6000]
		}
		b.WriteString("\n## AGENTS.md\n" + string(p) + "\n")
	}
	if e.opts.Env.MemoryFile != "" && memoryOn(e) {
		if p, err := os.ReadFile(e.opts.Env.MemoryFile); err == nil && len(p) > 0 {
			lines := strings.Split(strings.TrimSpace(string(p)), "\n")
			if len(lines) > 20 {
				lines = lines[:20]
			}
			b.WriteString("\n## Memory (memory_list shows more)\n" + strings.Join(lines, "\n") + "\n")
		}
	}
	b.WriteString("\n## Project tree (depth 2)\n")
	b.WriteString(shallowTree(e.opts.Root, e.opts.Env.HiddenDir))
	b.WriteString("\n")
	return b.String()
}

func memoryOn(e *Engine) bool {
	// memory injection is on when the memory tools are registered
	for _, n := range e.opts.Tools.Names() {
		if n == "memory_list" {
			return true
		}
	}
	return false
}

// shallowTree renders a depth-2 tree capped at 120 entries, gitignore-aware.
func shallowTree(root, hidden string) string {
	ig := gitignore.New(root)
	ig.AddDefault()
	var b strings.Builder
	count := 0
	_ = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(root, path)
		rel = filepath.ToSlash(rel)
		if rel == "." {
			return nil
		}
		if ig.Match(rel, d.IsDir()) || rel == ".git" || strings.HasPrefix(rel, ".git/") ||
			(hidden != "" && (rel == hidden || strings.HasPrefix(rel, hidden+"/"))) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		depth := strings.Count(rel, "/")
		if depth > 2 {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if count >= 120 {
			return filepath.SkipAll
		}
		fmt.Fprintf(&b, "%s%s%s\n", strings.Repeat("  ", depth), d.Name(), map[bool]string{true: "/", false: ""}[d.IsDir()])
		count++
		return nil
	})
	return b.String()
}

const toolProtocol = `# Tool protocol
When you need to act, emit ONE tool call per line in exactly this form:
<tool>{"name":"TOOL_NAME","args":{...}}</tool>
Rules:
- The JSON must be single-line escaped; never place tool calls inside code fences.
- After emitting a call, STOP and wait for the TOOL RESULTS message.
- Results arrive as "TOOL RESULTS for <name>:" messages; statuses include ok, error, INVALID ARGS, DENIED, BLOCKED.
- When no tool call is needed, answer the user directly in plain text.`

// OrchestrationProtocol instructs the planner to emit a JSON plan (FR-7.3).
const OrchestrationProtocol = `
# Orchestration protocol
Decompose the task into 1–8 PARALLEL subtasks and respond with ONLY this JSON object (no prose, no fences):
{"subtasks":[{"name":"short-slug","agent":"build|plan|architect|explore|review|test|docs","mode":"coder","instruction":"self-contained instructions with all needed context and exact file paths","paths":["scope/for/writes"],"provider":"optional-provider-name","model":"optional-model"}]}
Constraints:
- instruction MUST be self-contained: subagents cannot see this conversation.
- paths scopes where the subtask may write; omit for read-only work.
- use distinct file scopes for subtasks that both write.`

// ReviewProtocol instructs the reviewer to emit a verdict (FR-7.3).
const ReviewProtocol = `
# Review protocol
You are the mandatory final reviewer. Audit the aggregated subtask results against the original task.
Respond with ONLY this JSON object (no prose, no fences):
{"verdict":"approved"|"changes_requested","summary":"what was reviewed and found","feedback":[{"id":"f1","instruction":"concrete fix instructions with file paths"}]}
- approved: the work satisfies the task; feedback may still list optional notes.
- changes_requested: every feedback item is dispatched as a fix subtask; keep items small and actionable.`
