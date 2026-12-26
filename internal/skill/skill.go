// Package skill implements the procedural-instruction registry (FR-10):
// markdown + frontmatter skills loaded on demand via the `skill` tool, with
// {{placeholder}} argument substitution (FR-10.7).
package skill

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// Skill is one named procedural instruction.
type Skill struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Body        string `json:"body"`
	Source      string `json:"source,omitempty"`
}

var NameRe = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// Registry resolves skills from project (.nexuscode/skills) and global dirs.
type Registry struct {
	Root      string
	GlobalDir string
	extend    []string // plugin-provided dirs (FR-12.1)
}

// NewRegistry creates the skill registry for a workspace root.
func NewRegistry(root string) *Registry {
	home, _ := os.UserHomeDir()
	return &Registry{Root: root, GlobalDir: filepath.Join(home, ".config", "nexuscode", "skills")}
}

// ExtendDir adds a plugin-provided skill directory (lowest precedence).
func (r *Registry) ExtendDir(dir string) {
	if dir == "" {
		return
	}
	r.extend = append(r.extend, dir)
}

// List returns all skills, project shadowing global.
func (r *Registry) List() []Skill {
	out := map[string]Skill{}
	r.loadDir(r.GlobalDir, "global", out)
	r.loadDir(filepath.Join(r.Root, ".nexuscode", "skills"), "project", out)
	for _, d := range r.extend {
		r.loadDir(d, "plugin", out)
	}
	names := make([]string, 0, len(out))
	for n := range out {
		names = append(names, n)
	}
	sort.Strings(names)
	res := make([]Skill, 0, len(names))
	for _, n := range names {
		res = append(res, out[n])
	}
	return res
}

func (r *Registry) loadDir(dir, source string, out map[string]Skill) {
	matches, _ := filepath.Glob(filepath.Join(dir, "*.md"))
	for _, m := range matches {
		name := strings.TrimSuffix(filepath.Base(m), ".md")
		if !NameRe.MatchString(name) {
			continue
		}
		b, err := os.ReadFile(m)
		if err != nil {
			continue
		}
		s := Parse(string(b))
		s.Name = name
		s.Source = source
		out[name] = s
	}
}

// Get loads one skill by name.
func (r *Registry) Get(name string) (Skill, bool) {
	for _, s := range r.List() {
		if s.Name == name {
			return s, true
		}
	}
	return Skill{}, false
}

// Names returns the sorted skill names for prompt injection.
func (r *Registry) Names() []string {
	var out []string
	for _, s := range r.List() {
		out = append(out, s.Name)
	}
	return out
}

// Add writes a project-level skill file.
func (r *Registry) Add(name, description string) (string, error) {
	if !NameRe.MatchString(name) {
		return "", fmt.Errorf("skill names must match [A-Za-z0-9_-]+, got %q", name)
	}
	dir := filepath.Join(r.Root, ".nexuscode", "skills")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	path := filepath.Join(dir, name+".md")
	if _, err := os.Stat(path); err == nil {
		return "", fmt.Errorf("skill %s already exists at %s", name, path)
	}
	if description == "" {
		description = "user-defined skill"
	}
	body := fmt.Sprintf("---\ndescription: %s\n---\n\nDo not run %s yet. Replace this draft with prerequisites, steps and a success check.\n", description, name)
	return path, os.WriteFile(path, []byte(body), 0o644)
}

// Parse extracts frontmatter description and body from skill markdown.
func Parse(text string) Skill {
	var s Skill
	body := text
	if strings.HasPrefix(text, "---\n") {
		end := strings.Index(text[4:], "\n---")
		if end >= 0 {
			fm := text[4 : 4+end]
			rest := strings.TrimPrefix(text[4+end:], "\n---")
			rest = strings.TrimPrefix(rest, "---")
			body = strings.TrimPrefix(rest, "\n")
			for _, line := range strings.Split(fm, "\n") {
				i := strings.IndexByte(line, ':')
				if i < 0 {
					continue
				}
				if strings.TrimSpace(line[:i]) == "description" {
					s.Description = strings.Trim(strings.TrimSpace(line[i+1:]), `"'`)
				}
			}
		}
	}
	s.Body = strings.TrimSpace(body)
	return s
}

var placeholderRe = regexp.MustCompile(`\{\{\s*([A-Za-z0-9_-]+)\s*\}\}`)

// Fill substitutes {{key}} placeholders with args (FR-10.7).
func Fill(body string, args map[string]string) string {
	return placeholderRe.ReplaceAllStringFunc(body, func(m string) string {
		key := placeholderRe.FindStringSubmatch(m)[1]
		if v, ok := args[key]; ok {
			return v
		}
		return m
	})
}
