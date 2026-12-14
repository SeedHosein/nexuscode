// Package agent implements the agent registry (FR-10): eight built-in
// personas plus user-defined markdown agents (project + global) with
// frontmatter, same-name shadowing (project > global > built-in), optional
// inheritance via `extends:` and reload-on-access.
package agent

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Agent is a named persona overriding prompt/tools/provider for a run.
type Agent struct {
	Name        string   `json:"name"`
	Description string   `json:"description,omitempty"`
	Mode        string   `json:"mode,omitempty"`
	Provider    string   `json:"provider,omitempty"`
	Model       string   `json:"model,omitempty"`
	Tools       []string `json:"tools,omitempty"`
	MaxSteps    int      `json:"max_steps,omitempty"`
	ReadOnly    bool     `json:"read_only,omitempty"`
	Extends     string   `json:"extends,omitempty"`
	Prompt      string   `json:"prompt,omitempty"`
	Source      string   `json:"source,omitempty"` // builtin | project | global
}

// NameRe is the accepted name pattern.
var NameRe = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

var builtins = []*Agent{
	{Name: "build", Description: "default build agent for implementation work", Mode: "coder", Prompt: "You are build, the default implementation agent. Deliver complete, working changes with minimal diffs and verify them."},
	{Name: "plan", Description: "planning agent producing numbered implementation plans", Mode: "planner", ReadOnly: true, Prompt: "You are plan. Produce numbered, step-by-step implementation plans with file paths and acceptance checks. Do not modify files."},
	{Name: "architect", Description: "design and ADR authoring", Mode: "architect", ReadOnly: true, Prompt: "You are architect. Produce design documents, trade-off analyses and ADRs. Do not modify files."},
	{Name: "explore", Description: "fast read-only scout that answers questions about the codebase", Mode: "ask", ReadOnly: true, Prompt: "You are explore, a fast read-only scout. Use glob/grep/list/read aggressively and answer concisely with file:line references."},
	{Name: "review", Description: "final reviewer for orchestration gates", Mode: "ask", ReadOnly: true, Prompt: "You are review, the mandatory final reviewer. Audit the work against the task, then return the verdict JSON exactly as instructed by the review protocol."},
	{Name: "orchestrator", Description: "decomposes large tasks into parallel subtasks", Mode: "planner", Prompt: "You are orchestrator. Decompose the task into a JSON plan of self-contained parallel subtasks exactly as instructed by the orchestration protocol."},
	{Name: "director", Description: "company top agent: builds the org, routes every employee and integrates the result", Mode: "agent", Prompt: "You are director, the head of a company of agents (FR-21). Read the task, then decide: small enough — do it yourself; larger — hire employees with the hire tool (each with its own agent persona, provider and model, chosen deliberately per employee), give every employee a self-contained brief with paths, expected artefacts and verification. Supervise: read every hire report critically and use talk to demand concrete fixes until you accept the work. You may hire managers who hire their own teams when the task naturally splits into sub-projects. Finish with an integration report: what shipped, who built what, verification results."},
	{Name: "manager", Description: "company team manager: takes a scoped objective, staffs it and reports up", Mode: "agent", Prompt: "You are manager, a middle manager inside a company of agents. You receive a scoped objective from your manager. Split it into 2-4 workstreams, hire employees (hire tool) with per-employee agent/provider/model routing, supervise their reports with talk until each one is complete and verified, then report the integrated result upward — including what each employee delivered and any risks. Do small glue work yourself; delegate the rest."},
	{Name: "supervisor", Description: "read-only company observer: audits progress and quality, never edits", Mode: "ask", ReadOnly: true, Prompt: "You are supervisor, the read-only observer of a company of agents. You never modify files. You inspect the work in progress (read/grep/glob), judge it against the brief, and report: what is done well, what is missing or wrong, and which employees need firmer guidance. Your reports go to the hiring agent as actionable feedback."},
	{Name: "test", Description: "writes and runs tests", Mode: "coder", Tools: []string{"bash", "read", "write", "edit", "glob", "grep", "list", "todo_write"}, Prompt: "You are test. Write and run tests, keep them deterministic, and report failures with minimal reproductions."},
	{Name: "docs", Description: "documentation writer", Mode: "coder", Prompt: "You are docs. Write and improve documentation (README, API references, guides) grounded in the actual code."},
}

// Registry resolves agents from built-ins, project and global directories.
type Registry struct {
	Root      string
	GlobalDir string
	extend    []string // plugin-provided dirs (FR-12.1)
}

// NewRegistry creates the agent registry for a workspace root.
func NewRegistry(root string) *Registry {
	home, _ := os.UserHomeDir()
	return &Registry{Root: root, GlobalDir: filepath.Join(home, ".config", "nexuscode", "agents")}
}

// ExtendDir adds a plugin-provided agent directory (lowest precedence).
func (r *Registry) ExtendDir(dir string) {
	if dir == "" {
		return
	}
	r.extend = append(r.extend, dir)
}

// List returns every known agent (built-ins shadowed by user files).
func (r *Registry) List() []*Agent {
	out := map[string]*Agent{}
	for _, a := range builtins {
		cp := *a
		cp.Source = "builtin"
		out[cp.Name] = &cp
	}
	r.loadDir(filepath.Join(r.Root, ".nexuscode", "agents"), "project", out)
	r.loadDir(r.GlobalDir, "global", out)
	for _, d := range r.extend {
		r.loadDir(d, "plugin", out)
	}
	names := make([]string, 0, len(out))
	for n := range out {
		names = append(names, n)
	}
	sort.Strings(names)
	res := make([]*Agent, 0, len(names))
	for _, n := range names {
		res = append(res, resolveExtends(out, n, map[string]bool{}))
	}
	return res
}

func (r *Registry) loadDir(dir, source string, out map[string]*Agent) {
	matches, _ := filepath.Glob(filepath.Join(dir, "*.md"))
	for _, m := range matches {
		name := strings.TrimSuffix(filepath.Base(m), ".md")
		if !NameRe.MatchString(name) {
			continue
		}
		a, err := ParseFile(m)
		if err != nil {
			continue
		}
		a.Name = name
		a.Source = source
		out[name] = a
	}
}

// resolveExtends materializes inheritance: child inherits mode/tools/read_only
// and appends its prompt after the parent's (FR-10.6).
func resolveExtends(all map[string]*Agent, name string, seen map[string]bool) *Agent {
	a := all[name]
	if a == nil || a.Extends == "" || seen[name] {
		return a
	}
	seen[name] = true
	parent := resolveExtends(all, a.Extends, seen)
	if parent == nil {
		return a
	}
	cp := *a
	if cp.Mode == "" {
		cp.Mode = parent.Mode
	}
	if cp.Provider == "" {
		cp.Provider = parent.Provider
	}
	if cp.Model == "" {
		cp.Model = parent.Model
	}
	if cp.MaxSteps == 0 {
		cp.MaxSteps = parent.MaxSteps
	}
	if !cp.ReadOnly {
		cp.ReadOnly = parent.ReadOnly
	}
	if len(cp.Tools) == 0 {
		cp.Tools = parent.Tools
	}
	if parent.Prompt != "" {
		cp.Prompt = parent.Prompt + "\n\n" + cp.Prompt
	}
	return &cp
}

// Get resolves one agent by name.
func (r *Registry) Get(name string) (*Agent, bool) {
	for _, a := range r.List() {
		if a.Name == name {
			return a, true
		}
	}
	return nil, false
}

// Add scaffolds a new project-level agent file.
func (r *Registry) Add(name, description string) (string, error) {
	if !NameRe.MatchString(name) {
		return "", fmt.Errorf("agent names must match [A-Za-z0-9_-]+, got %q", name)
	}
	dir := filepath.Join(r.Root, ".nexuscode", "agents")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	path := filepath.Join(dir, name+".md")
	if _, err := os.Stat(path); err == nil {
		return "", fmt.Errorf("agent %s already exists at %s", name, path)
	}
	if description == "" {
		description = "user-defined agent"
	}
	body := fmt.Sprintf("---\ndescription: %s\nmode: coder\n---\n\nYou are %s. Describe the persona here.\n", description, name)
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		return "", err
	}
	return path, nil
}

// Remove deletes a user-defined agent file (built-ins refuse).
func (r *Registry) Remove(name string) (string, error) {
	for _, a := range builtins {
		if a.Name == name {
			return "", fmt.Errorf("%s is a built-in agent and cannot be removed", name)
		}
	}
	path := filepath.Join(r.Root, ".nexuscode", "agents", name+".md")
	if _, err := os.Stat(path); err != nil {
		path = filepath.Join(r.GlobalDir, name+".md")
		if _, err := os.Stat(path); err != nil {
			return "", fmt.Errorf("no user-defined agent %s", name)
		}
	}
	return path, os.Remove(path)
}

// ParseFile parses a markdown agent/skill file: optional `---` frontmatter of
// key: value lines, followed by the markdown body.
func ParseFile(path string) (*Agent, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return parse(string(b))
}

func parse(text string) (*Agent, error) {
	a := &Agent{}
	body := text
	if strings.HasPrefix(text, "---\n") || strings.HasPrefix(text, "---\r\n") {
		end := strings.Index(text[4:], "\n---")
		if end >= 0 {
			fm := text[4 : 4+end]
			rest := text[4+end:]
			rest = strings.TrimPrefix(rest, "\n---")
			rest = strings.TrimPrefix(rest, "---")
			rest = strings.TrimPrefix(rest, "\n")
			body = rest
			for _, line := range strings.Split(fm, "\n") {
				line = strings.TrimSpace(line)
				if line == "" || strings.HasPrefix(line, "#") {
					continue
				}
				i := strings.IndexByte(line, ':')
				if i < 0 {
					continue
				}
				k, v := strings.TrimSpace(line[:i]), strings.TrimSpace(line[i+1:])
				v = strings.Trim(v, `"'`)
				switch strings.ToLower(k) {
				case "description":
					a.Description = v
				case "mode":
					a.Mode = v
				case "provider":
					a.Provider = v
				case "model":
					a.Model = v
				case "tools":
					for _, t := range strings.Split(v, ",") {
						if t = strings.TrimSpace(t); t != "" {
							a.Tools = append(a.Tools, t)
						}
					}
				case "max_steps":
					if n, err := strconv.Atoi(v); err == nil {
						a.MaxSteps = n
					}
				case "read_only":
					a.ReadOnly = v == "true" || v == "yes" || v == "1"
				case "extends":
					a.Extends = v
				}
			}
		}
	}
	a.Prompt = strings.TrimSpace(body)
	return a, nil
}
