// Package tools implements the tool subsystem (FR-3): builtin tools with
// one-line catalog schemas, JSON-Schema (draft-07 subset) argument validation
// before execution, operation classes for the permission engine and a
// streaming Exec. Registries are filtered per-run by agent tool allowlists.
package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/SeedHosein/nexuscode/internal/agent"
	"github.com/SeedHosein/nexuscode/internal/lsp"
	"github.com/SeedHosein/nexuscode/internal/mcp"
	"github.com/SeedHosein/nexuscode/internal/session"
	"github.com/SeedHosein/nexuscode/internal/skill"
	"github.com/SeedHosein/nexuscode/internal/undo"
)

// OutCap bounds tool output entering the transcript (FR-1.4).
const OutCap = 24000

// SandboxCfg selects an OS sandbox profile for bash (FR-8.5).
type SandboxCfg struct {
	Enabled bool
	Profile string
}

// SearchCfg carries the web_search backend allowlist (FR-3.7).
type SearchCfg struct {
	Backend string
	Headers map[string]string
}

// Tool is one executable capability exposed to the model.
type Tool interface {
	Name() string
	Schema() string // one-line catalog entry rendered into the system prompt
	Op() string     // operation class: read|write|edit|bash|apply_patch|fetch|net|mcp|plugin|todo|session|skill
	Exec(ctx context.Context, args map[string]any, out func(string)) (string, error)
}

// Env carries the workspace context a tool needs.
type Env struct {
	Root         string
	HiddenDir    string // <root>/.nexuscode.hiden
	Sessions     *session.Store
	Skills       *skill.Registry
	Agents       *agent.Registry
	MCP          *mcp.Manager
	LSP          *lsp.Manager
	Snap         *undo.Store
	MemoryFile   string
	SessionID    string
	Active       *session.Session // live session (todos mutate in place)
	Sandbox      SandboxCfg
	Search       SearchCfg
	GitSnapshot  bool
	PostSnapshot func(tool string, paths ...string) // git-native snapshot trigger (FR-1.8), set by engine wiring
	Redactor     func(string) string                // output redaction hook (FR-3.9), may be nil
}

// Registry holds tools, their JSON schemas and catalog order.
type Registry struct {
	tools   map[string]Tool
	schemas map[string]map[string]any
	order   []string
}

// New creates an empty registry.
func New() *Registry {
	return &Registry{tools: map[string]Tool{}, schemas: map[string]map[string]any{}}
}

// Register adds a tool and its JSON Schema (validated args, FR-3.2).
func (r *Registry) Register(t Tool, schema map[string]any) {
	if _, ok := r.tools[t.Name()]; ok {
		return
	}
	r.tools[t.Name()] = t
	r.schemas[t.Name()] = schema
	r.order = append(r.order, t.Name())
}

// Get resolves a tool by name.
func (r *Registry) Get(name string) (Tool, bool) {
	t, ok := r.tools[name]
	return t, ok
}

// Names returns tool names in registration order.
func (r *Registry) Names() []string {
	return append([]string(nil), r.order...)
}

// Filter returns a registry restricted to the allowlist (nil = all).
func (r *Registry) Filter(allow []string) *Registry {
	if len(allow) == 0 {
		return r
	}
	set := map[string]bool{}
	for _, a := range allow {
		set[a] = true
	}
	n := New()
	for _, name := range r.order {
		if set[name] {
			if t, ok := r.tools[name]; ok {
				n.Register(t, r.schemas[name])
			}
		}
	}
	return n
}

// Catalog renders one-line schemas for the system prompt (`# Available tools`).
func (r *Registry) Catalog() string {
	var b strings.Builder
	for _, name := range r.order {
		fmt.Fprintf(&b, "- %s\n", r.tools[name].Schema())
	}
	return b.String()
}

// SchemaOf returns the raw JSON schema of a tool.
func (r *Registry) SchemaOf(name string) (map[string]any, bool) {
	s, ok := r.schemas[name]
	return s, ok
}

// Validate checks args against the tool's JSON Schema (draft-07 subset:
// type, properties, required, items, enum, additionalProperties, min/maxItems,
// minimum/maximum). Invalid args produce a compact error, never execution.
func (r *Registry) Validate(name string, args map[string]any) []string {
	schema, ok := r.schemas[name]
	if !ok {
		return nil
	}
	var errs []string
	validateValue(schema, args, name, &errs)
	return errs
}

func validateValue(schema map[string]any, v any, path string, errs *[]string) {
	if t, ok := schema["type"].(string); ok && !typeMatches(t, v) {
		*errs = append(*errs, fmt.Sprintf("%s: expected %s, got %s", path, t, jsonKind(v)))
		return
	}
	if en, ok := schema["enum"].([]any); ok && len(en) > 0 {
		found := false
		for _, e := range en {
			if fmt.Sprintf("%v", e) == fmt.Sprintf("%v", v) {
				found = true
				break
			}
		}
		if !found {
			*errs = append(*errs, fmt.Sprintf("%s: must be one of %v", path, en))
		}
	}
	switch t := v.(type) {
	case string:
		if min, ok := schema["minLength"].(float64); ok && len(t) < int(min) {
			*errs = append(*errs, fmt.Sprintf("%s: shorter than minLength", path))
		}
	case float64:
		if min, ok := schema["minimum"].(float64); ok && t < min {
			*errs = append(*errs, fmt.Sprintf("%s: below minimum %v", path, min))
		}
		if max, ok := schema["maximum"].(float64); ok && t > max {
			*errs = append(*errs, fmt.Sprintf("%s: above maximum %v", path, max))
		}
	case []any:
		if min, ok := schema["minItems"].(float64); ok && len(t) < int(min) {
			*errs = append(*errs, fmt.Sprintf("%s: fewer than %v items", path, min))
		}
		if max, ok := schema["maxItems"].(float64); ok && len(t) > int(max) {
			*errs = append(*errs, fmt.Sprintf("%s: more than %v items", path, max))
		}
		if items, ok := schema["items"].(map[string]any); ok {
			for i, item := range t {
				validateValue(items, item, fmt.Sprintf("%s[%d]", path, i), errs)
			}
		}
	case map[string]any:
		props, _ := schema["properties"].(map[string]any)
		for key, sub := range props {
			if val, ok := t[key]; ok {
				if subMap, ok := sub.(map[string]any); ok {
					validateValue(subMap, val, path+"."+key, errs)
				}
			}
		}
		if req, ok := schema["required"].([]any); ok {
			for _, rq := range req {
				key := fmt.Sprintf("%v", rq)
				if _, ok := t[key]; !ok {
					*errs = append(*errs, fmt.Sprintf("%s: missing required %q", path, key))
				}
			}
		}
		addl, hasAddl := schema["additionalProperties"].(bool)
		if hasAddl && !addl && props != nil {
			for key := range t {
				if _, ok := props[key]; !ok {
					*errs = append(*errs, fmt.Sprintf("%s: unknown field %q", path, key))
				}
			}
		}
	}
}

// TypeMatches reports whether v satisfies a schema type name (exported for
// the engine's structured-output validator).
func TypeMatches(t string, v any) bool {
	return typeMatches(t, v)
}

func typeMatches(t string, v any) bool {
	switch t {
	case "string":
		_, ok := v.(string)
		return ok
	case "number":
		_, ok := v.(float64)
		return ok
	case "integer":
		f, ok := v.(float64)
		return ok && f == float64(int64(f))
	case "boolean":
		_, ok := v.(bool)
		return ok
	case "array":
		_, ok := v.([]any)
		return ok
	case "object":
		_, ok := v.(map[string]any)
		return ok
	case "null":
		return v == nil
	}
	return true
}

func jsonKind(v any) string {
	switch t := v.(type) {
	case nil:
		return "null"
	case string:
		return "string"
	case bool:
		return "boolean"
	case float64:
		if t == float64(int64(t)) {
			return "integer"
		}
		return "number"
	case []any:
		return "array"
	case map[string]any:
		return "object"
	}
	return "unknown"
}

// ArgsString/ArgsInt/ArgsBool extract typed args tolerantly.
func ArgsString(args map[string]any, key string) string {
	switch v := args[key].(type) {
	case string:
		return v
	case float64:
		return strings.TrimSuffix(fmt.Sprintf("%v", v), ".0")
	case nil:
		return ""
	default:
		b, _ := json.Marshal(v)
		return string(b)
	}
}

func ArgsInt(args map[string]any, key string) (int, bool) {
	switch v := args[key].(type) {
	case float64:
		return int(v), true
	case string:
		var n int
		if _, err := fmt.Sscanf(v, "%d", &n); err == nil {
			return n, true
		}
	}
	return 0, false
}

func ArgsBool(args map[string]any, key string) bool {
	switch v := args[key].(type) {
	case bool:
		return v
	case string:
		return v == "true" || v == "1" || v == "yes"
	}
	return false
}

func ArgsList(args map[string]any, key string) []string {
	switch v := args[key].(type) {
	case []any:
		out := make([]string, 0, len(v))
		for _, e := range v {
			out = append(out, fmt.Sprintf("%v", e))
		}
		return out
	case []string:
		return v
	case string:
		if strings.TrimSpace(v) == "" {
			return nil
		}
		return strings.Fields(v)
	}
	return nil
}

// SortKeys helps deterministic error output.
func SortKeys(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// Redact applies the env redaction hook when configured.
func (e *Env) Redact(out string) string {
	if e.Redactor != nil {
		return e.Redactor(out)
	}
	return out
}
