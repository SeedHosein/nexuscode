// Package permission implements the six-mode permission engine that gates
// every tool side effect (FR-8). Modes select a default policy; glob rules
// keyed by "<op>:<pattern>" use last-match-wins; protected paths hard-deny
// mutations even under auto/bypassPermissions.
package permission

import "github.com/SeedHosein/nexuscode/internal/pathmatch"

// Mode is one of the six permission modes.
type Mode string

const (
	Default     Mode = "default"
	AcceptEdits Mode = "acceptEdits"
	Plan        Mode = "plan"
	Auto        Mode = "auto"
	DontAsk     Mode = "dontAsk"
	Bypass      Mode = "bypassPermissions"
)

// Decision is the outcome of a permission check.
type Decision int

const (
	// Allow runs the tool without prompting.
	Allow Decision = iota
	// Deny blocks the tool; a compact message goes back to the model.
	Deny
	// Ask consults the interactive approval callback (nil callback = Deny).
	Ask
)

// ValidModes enumerates the accepted mode names (used by hints and doctor).
var ValidModes = []string{string(Default), string(AcceptEdits), string(Plan), string(Auto), string(DontAsk), string(Bypass)}

// Engine evaluates tool operations against mode + rules + protected paths.
type Engine struct {
	DisableAlways bool // Ignore stored grants and offer only one-time approvals.
	Mode          Mode
	Allow         []string // "<op>:<glob>" entries
	Ask           []string
	Deny          []string
	Protect       []string                     // glob list hard-denying write/edit even under auto/bypass
	ReadOnly      bool                         // additional read-only guard (plan mode, read-only agents)
	AskFn         func(op, target string) bool // interactive y/N callback; nil => deny
}

// New normalizes mode (invalid falls back to default, mirroring FR-2.1).
func New(mode string) *Engine {
	m := Mode(mode)
	switch m {
	case Default, AcceptEdits, Plan, Auto, DontAsk, Bypass:
	default:
		m = Default
	}
	return &Engine{Mode: m}
}

// FreshConsent marks prompts that must never be answered by headless -y.
func FreshConsent(op string) bool {
	switch op {
	case "rule_ask", "file_once", "bash", "plugin", "mcp", "lsp", "agent_add", "skill_add", "mcp_add":
		return true
	}
	return false
}

// IsWriteOp reports whether the operation mutates the workspace or runs code.
func IsWriteOp(op string) bool {
	switch op {
	case "write", "edit", "apply_patch":
		return true
	}
	return FreshConsent(op)
}

// Check resolves the decision for op on target (path or shell command).
func (e *Engine) Check(op, target string) Decision {
	if IsWriteOp(op) && len(e.Protect) > 0 && pathmatch.MatchAny(e.Protect, target) {
		return Deny // FR-8.7: protected paths cannot be overridden
	}
	if IsWriteOp(op) && (e.ReadOnly || e.Mode == Plan) {
		return Deny
	}
	d := e.rules(op, target)
	if FreshConsent(op) && d != Deny {
		return e.askOrDeny(op)
	}
	if d < 0 {
		d = e.modeDefault(op)
	}
	return d
}

// rules applies allow→ask→deny rule lists with last-match-wins.
func (e *Engine) rules(op, target string) Decision {
	res := -1
	match := func(rules []string, d Decision) {
		for _, r := range rules {
			rOp, pat := splitRule(r)
			if rOp != "" && rOp != op {
				continue
			}
			if pathmatch.Match(pat, target) {
				res = int(d)
			}
		}
	}
	match(e.Allow, Allow)
	match(e.Ask, Ask)
	match(e.Deny, Deny)
	return Decision(res)
}

func splitRule(r string) (op, pat string) {
	for i := 0; i < len(r); i++ {
		if r[i] == ':' {
			return r[:i], r[i+1:]
		}
		if r[i] == '/' || r[i] == '*' {
			return "", r
		}
	}
	return "", r
}

func (e *Engine) modeDefault(op string) Decision {
	switch e.Mode {
	case Plan:
		if IsWriteOp(op) {
			return Deny
		}
		return Allow
	case AcceptEdits:
		switch op {
		case "write", "edit", "apply_patch":
			return Allow
		case "read", "glob", "grep", "list", "fetch", "lsp", "todo", "session", "skill":
			return Allow
		default: // bash, plugin, mcp, net
			return e.askOrDeny(op)
		}
	case Auto, Bypass:
		if IsWriteOp(op) || op == "fetch" || op == "mcp" {
			return Allow
		}
		return Allow
	case DontAsk:
		if !IsWriteOp(op) && op != "fetch" && op != "mcp" {
			return Allow
		}
		return Deny
	default: // default
		if !IsWriteOp(op) {
			return Allow
		}
		return e.askOrDeny(op)
	}
}

func (e *Engine) askOrDeny(op string) Decision {
	if e.Mode == DontAsk {
		return Deny
	}
	if e.AskFn == nil {
		return Deny // non-interactive ask resolves to deny (FR-8.2)
	}
	return Ask // the caller runs Approve after the on_approval hook
}

// Approve asks the user and reports the verdict (used by the engine after Check==Ask).
func (e *Engine) Approve(op, target string) bool {
	if e.AskFn == nil {
		return false
	}
	return e.AskFn(op, target)
}

// ValidMode reports whether s names a known mode.
func ValidMode(s string) bool {
	for _, m := range ValidModes {
		if s == m {
			return true
		}
	}
	return false
}
