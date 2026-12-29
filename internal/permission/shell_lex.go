package permission

import "strings"

// shellToken is one literal shell word or one supported command separator.
// Quoted text is unescaped into text; an unquoted glob metacharacter sets glob
// so callers can fail closed rather than guess what the shell will expand.
type shellToken struct {
	text, op string
	glob     bool
	quoted   bool
}

// lexShell accepts literal words plus the pipeline/chain separators |, && and
// ;. It rejects expansions, redirections, subshells, comments and escapes;
// every token must be statically known before authorization.
func lexShell(command string) ([]shellToken, bool) {
	var toks []shellToken
	for i := 0; i < len(command); {
		c := command[i]
		if c == ' ' || c == '\t' {
			i++
			continue
		}
		if c == '\n' || c == '\r' || c < 0x20 {
			return nil, false
		}
		if c == '|' {
			if i+1 < len(command) && command[i+1] == '|' {
				return nil, false
			}
			toks = append(toks, shellToken{op: "|"})
			i++
			continue
		}
		if c == '&' {
			if i+1 >= len(command) || command[i+1] != '&' {
				return nil, false
			}
			toks = append(toks, shellToken{op: "&&"})
			i += 2
			continue
		}
		if c == ';' {
			toks = append(toks, shellToken{op: ";"})
			i++
			continue
		}
		if strings.ContainsRune("<>()`$", rune(c)) || c == '\\' {
			return nil, false
		}
		var b strings.Builder
		start := i
		tok := shellToken{}
		for i < len(command) {
			c = command[i]
			if c == ' ' || c == '\t' || c == '\n' || c == '\r' ||
				c == '|' || c == '&' || c == ';' || c == '<' || c == '>' || c == '(' || c == ')' {
				break
			}
			if c == '\'' {
				tok.quoted = true
				end := strings.IndexByte(command[i+1:], '\'')
				if end < 0 {
					return nil, false
				}
				seg := command[i+1 : i+1+end]
				if strings.ContainsAny(seg, "\n\r") {
					return nil, false
				}
				b.WriteString(seg)
				i += end + 2
				continue
			}
			if c == '"' {
				tok.quoted = true
				end := strings.IndexByte(command[i+1:], '"')
				if end < 0 {
					return nil, false
				}
				seg := command[i+1 : i+1+end]
				if strings.ContainsAny(seg, "\n\r`$\\") {
					return nil, false
				}
				b.WriteString(seg)
				i += end + 2
				continue
			}
			if c == '\'' || c == '"' || c == '$' || c == '`' || c == '\\' {
				return nil, false
			}
			if c == '*' || c == '?' || c == '[' || c == ']' || c == '{' || c == '}' {
				tok.glob = true
			}
			if (c == '#' || c == '~') && i == start {
				return nil, false
			}
			if c < 0x20 || c == 0x7f {
				return nil, false
			}
			b.WriteByte(c)
			i++
		}
		if i == start {
			return nil, false
		}
		tok.text = b.String()
		toks = append(toks, tok)
	}
	if len(toks) == 0 {
		return nil, false
	}
	return toks, true
}

// splitShell groups words into &&/; chains of | pipelines. Empty segments and
// unsupported separators fail closed.
func splitShell(toks []shellToken) ([][][]shellToken, bool) {
	var groups [][][]shellToken
	var stages [][]shellToken
	var words []shellToken
	for _, t := range toks {
		if t.op == "" {
			words = append(words, t)
			continue
		}
		if len(words) == 0 {
			return nil, false
		}
		stages = append(stages, words)
		words = nil
		switch t.op {
		case "|":
		case "&&", ";":
			groups = append(groups, stages)
			stages = nil
		default:
			return nil, false
		}
	}
	if len(words) == 0 {
		return nil, false
	}
	stages = append(stages, words)
	groups = append(groups, stages)
	return groups, true
}

func tokenTexts(words []shellToken) []string {
	out := make([]string, len(words))
	for i, w := range words {
		out[i] = w.text
	}
	return out
}
