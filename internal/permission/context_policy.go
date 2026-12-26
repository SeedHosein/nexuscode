package permission

import (
	"github.com/SeedHosein/nexuscode/internal/pathmatch"
	"path/filepath"
)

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
	automatic := c.Safe && c.Kind == "host" && (e.Mode == Auto || e.Mode == Bypass)
	for _, path := range c.Paths {
		rel, err := filepath.Rel(root, path)
		external := err != nil || !filepath.IsLocal(rel)
		if external {
			rel = path
		}
		rel = filepath.ToSlash(rel)
		read := r.inspect(e, "read", rel)
		if !c.Safe {
			r.inspect(e, "write", rel)
		}
		if external && (!read || !c.Safe) {
			r.Needs = true
		}
	}
	r.Needs = r.Needs || !c.Stable || (!allowed && !automatic)
}
