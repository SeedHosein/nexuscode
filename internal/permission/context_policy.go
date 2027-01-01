package permission

import (
	"github.com/SeedHosein/nexuscode/internal/pathmatch"
	"path/filepath"
	"strings"
)

func hasGlobSegment(s string) bool { return strings.ContainsAny(s, "*?[{") }

// ruleTargetsBelow reports whether a rule pattern may name a descendant of the
// directory target. Direct matches are handled by inspect; this guards
// recursive reads against a rule aimed at one file inside the scanned tree.
func ruleTargetsBelow(pattern, target string) bool {
	p := strings.TrimSuffix(filepath.ToSlash(pattern), "/")
	t := strings.TrimSuffix(filepath.ToSlash(target), "/")
	if p == "" || p == "." || p == t {
		return false
	}
	absP, absT := strings.HasPrefix(p, "/"), strings.HasPrefix(t, "/")
	if absP != absT {
		return false
	}
	split := func(s string) []string {
		s = strings.TrimPrefix(strings.TrimPrefix(s, "/"), "./")
		if s == "" || s == "." {
			return nil
		}
		return strings.Split(s, "/")
	}
	tSegs := split(t)
	pSegs := split(p)
	if len(pSegs) <= len(tSegs) {
		return false
	}
	for i, ts := range tSegs {
		ps := pSegs[i]
		if ps != ts && !hasGlobSegment(ps) {
			return false
		}
	}
	return true
}

func (r *Review) inspectDescendants(e *Engine, target string) {
	for _, rule := range e.Ask {
		kind, pat := splitRule(rule)
		if kind == "read" && ruleTargetsBelow(pat, target) {
			r.Forced = true
		}
	}
	for _, rule := range e.Deny {
		kind, pat := splitRule(rule)
		if kind == "read" && ruleTargetsBelow(pat, target) {
			r.Blocked = true
		}
	}
}

// Review combines the strictest applicable restriction across a request.
// Missing grants prompt; they are not explicit denials.
type Review struct{ Blocked, Forced, Needs, Opaque bool }

func (r *Review) inspect(e *Engine, op, target string) bool {
	if IsWriteOp(op) && (e.ReadOnly || e.Mode == Plan || pathmatch.MatchAny(e.Protect, target)) {
		r.Blocked = true
	}
	switch e.rules(op, target) {
	case Deny:
		r.Blocked = true
	case Ask:
		r.Forced = true
	}
	for _, rule := range e.Allow {
		kind, pat := splitRule(rule)
		if kind == op && pat != "" && pathmatch.Match(pat, target) {
			return true
		}
	}
	return false
}

// CompanyHire delegates work, not permission to use the employee's tools.
// Keep legacy empty-target rules alongside the explicit company:hire target.
func (r *Review) CompanyHire(e *Engine) {
	r.inspect(e, "company", "")
	r.inspect(e, "company", "hire")
}

func (r *Review) Target(e *Engine, op, target string, special bool) {
	allowed := r.inspect(e, op, target)
	if special || FreshConsent(op) {
		r.Needs = r.Needs || !allowed
		return
	}
	if e.rules(op, target) != Allow && e.modeDefault(op) != Allow {
		r.Needs = true
	}
}
func (r *Review) Shell(e *Engine, root, command string, c ShellContext) {
	allowed := r.inspect(e, "bash", command)
	if c.Kind == "docker" {
		allowed = r.inspect(e, "docker", command)
	}
	r.Opaque = !c.Stable
	automatic := c.Safe && c.Kind == "host" && (e.Mode == AcceptEdits || e.Mode == Auto || e.Mode == Bypass)
	for _, path := range c.Paths {
		rel, err := filepath.Rel(root, path)
		external := err != nil || !filepath.IsLocal(rel)
		if external {
			rel = path
		}
		rel = filepath.ToSlash(rel)
		if c.Recursive {
			r.inspectDescendants(e, rel)
		}
		read := r.inspect(e, "read", rel)
		if !c.Safe {
			r.inspect(e, "write", rel)
		}
		if external && (!read || !c.Safe) {
			r.Needs = true
		}
	}
	// An explicit allow rule that matches the whole command is the user's
	// decision to run it, so analyzer opacity alone must not turn it back into
	// a prompt. Deny and ask rules, protected paths and the external-scope
	// checks above still apply.
	r.Needs = r.Needs || (!allowed && (!c.Stable || !automatic))
}
