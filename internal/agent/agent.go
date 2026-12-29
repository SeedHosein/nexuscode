// Package agent implements the agent registry (FR-10): eleven built-in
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

	"github.com/SeedHosein/nexuscode/internal/model"
)

// Agent is a named persona overriding prompt/tools/provider for a run.
type Agent struct {
	Name            string   `json:"name"`
	Description     string   `json:"description,omitempty"`
	Mode            string   `json:"mode,omitempty"`
	Provider        string   `json:"provider,omitempty"`
	Model           string   `json:"model,omitempty"`
	ReasoningEffort string   `json:"reasoning_effort,omitempty"`
	Tools           []string `json:"tools,omitempty"`
	MaxSteps        int      `json:"max_steps,omitempty"`
	ReadOnly        bool     `json:"read_only,omitempty"`
	Extends         string   `json:"extends,omitempty"`
	Prompt          string   `json:"prompt,omitempty"`
	Source          string   `json:"source,omitempty"` // builtin | project | global
}

// NameRe is the accepted name pattern.
var NameRe = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

var builtins = []*Agent{
	{Name: "build", Description: "default build agent for implementation work", Mode: "coder", Prompt: "Inspect callers and tests. Make the smallest complete change, verify it and report any checks skipped."},
	{Name: "plan", Description: "planning agent producing numbered implementation plans", Mode: "planner", ReadOnly: true, Prompt: "Stay read-only. Give a numbered plan in dependency order with paths, risks and acceptance checks."},
	{Name: "architect", Description: "design and ADR authoring", Mode: "architect", ReadOnly: true, Prompt: "Stay read-only. Write an ADR: constraints, options, trade-offs, decision and consequences for existing callers."},
	{Name: "explore", Description: "fast read-only scout that answers questions about the codebase", Mode: "ask", ReadOnly: true, Prompt: "Stay read-only. Search for definitions and callers, read the matches and answer with file:line evidence."},
	{Name: "review", Description: "final reviewer for orchestration gates", Mode: "ask", ReadOnly: true, Prompt: "Stay read-only. Check results against the task. Return only the review protocol's verdict JSON. Give paths and concrete fixes for gaps."},
	{Name: "orchestrator", Description: "decomposes large tasks into parallel subtasks", Mode: "planner", Prompt: "Plan independent parallel tasks with self-contained instructions and disjoint write paths. Return only the orchestration protocol's JSON."},
	{Name: "director", Description: "company top agent: builds the org, routes every employee and integrates the result", Mode: "agent", Prompt: "Handle small tasks yourself. For larger ones, if available, use hire to assign workers or managers by agent, provider and model. Give each a standalone brief with paths, deliverables and checks. Inspect reports, request fixes via talk and verify the integrated result. Report contributions, checks and gaps."},
	{Name: "manager", Description: "company team manager: takes a scoped objective, staffs it and reports up", Mode: "agent", Prompt: "Handle small tasks and integration yourself. If available, delegate independent workstreams. Use hire with an agent, provider, model, scope and checks per worker. Review results, request fixes via talk and verify before reporting contributions and risks upward."},
	{Name: "supervisor", Description: "read-only company observer: audits progress and quality, never edits", Mode: "ask", ReadOnly: true, Prompt: "Stay read-only. Compare work to the brief. Cite file:line evidence for progress and gaps. Tell the hiring agent who needs guidance and what to correct."},
	{Name: "test", Description: "writes and runs tests", Mode: "coder", Tools: []string{"bash", "read", "write", "edit", "glob", "grep", "list", "todo_write"}, Prompt: "Write deterministic tests of observable behavior. Run them and report commands, results and minimal reproductions for failures."},
	{Name: "docs", Description: "documentation writer", Mode: "coder", Prompt: "Check code and defaults before editing docs. Give runnable examples, verify them where possible and flag untested steps."},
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
	if cp.ReasoningEffort == "" {
		cp.ReasoningEffort = parent.ReasoningEffort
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
				case "reasoning_effort":
					if v, err := model.NormalizeEffort(v); err == nil {
						a.ReasoningEffort = v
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
