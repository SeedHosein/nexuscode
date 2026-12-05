// Package pathmatch implements the glob dialect used across nexuscode:
// permission rules, protected paths, ignore files and tool filters.
// Syntax: '*' matches a run inside one path segment, '**' spans segments,
// '?' matches a single character, '[a-z]' / '[!a-z]' character classes and
// '{a,b}' alternation. Patterns are '/'-separated.
package pathmatch

import (
	"regexp"
	"strings"
	"sync"
)

var segCache sync.Map // segment -> *regexp.Regexp

// Match reports whether the slash-separated name matches the pattern.
func Match(pattern, name string) bool {
	if pattern == "" || name == "" {
		return pattern == name
	}
	return matchSegs(strings.Split(pattern, "/"), strings.Split(name, "/"))
}

func matchSegs(ps, ns []string) bool {
	for len(ps) > 0 {
		if ps[0] == "**" {
			rest := ps[1:]
			if len(rest) == 0 {
				return true
			}
			for i := 0; i <= len(ns); i++ {
				if matchSegs(rest, ns[i:]) {
					return true
				}
			}
			return false
		}
		if len(ns) == 0 || !segMatch(ps[0], ns[0]) {
			return false
		}
		ps, ns = ps[1:], ns[1:]
	}
	return len(ns) == 0
}

func segMatch(pat, seg string) bool {
	re := segRegexp(pat)
	return re != nil && re.MatchString(seg)
}

func segRegexp(seg string) *regexp.Regexp {
	if v, ok := segCache.Load(seg); ok {
		return v.(*regexp.Regexp)
	}
	var b strings.Builder
	b.WriteByte('^')
	for i := 0; i < len(seg); i++ {
		switch c := seg[i]; c {
		case '*':
			b.WriteString("[^/]*")
		case '?':
			b.WriteString("[^/]")
		case '[':
			if j := strings.IndexByte(seg[i+1:], ']'); j >= 0 {
				cls := seg[i+1 : i+1+j]
				if strings.HasPrefix(cls, "!") {
					b.WriteString("[^")
					b.WriteString(cls[1:])
				} else {
					b.WriteByte('[')
					b.WriteString(cls)
				}
				b.WriteByte(']')
				i += 1 + j
			} else {
				b.WriteString(regexp.QuoteMeta("["))
			}
		case '{':
			if j := strings.IndexByte(seg[i+1:], '}'); j >= 0 {
				alts := strings.Split(seg[i+1:i+1+j], ",")
				for k, a := range alts {
					if k > 0 {
						b.WriteByte('|')
					}
					b.WriteString(regexp.QuoteMeta(a))
				}
				i += 1 + j
			} else {
				b.WriteString(regexp.QuoteMeta("{"))
			}
		default:
			b.WriteString(regexp.QuoteMeta(string(c)))
		}
	}
	b.WriteByte('$')
	re := regexp.MustCompile(b.String())
	segCache.Store(seg, re)
	return re
}

// MatchAny reports whether name matches at least one of the patterns.
func MatchAny(patterns []string, name string) bool {
	for _, p := range patterns {
		if Match(p, name) {
			return true
		}
	}
	return false
}
