package engine

import (
	"encoding/json"
	"regexp"
	"strings"
)

// Some OpenAI-compatible routers expose models that ignore the text `<tool>`
// protocol and emit their native DSML tool markup instead (DeepSeek-family
// models behind OmniRoute, for example). Parse that markup into the same
// toolCall shape so those providers can execute tools without a special case
// in the agent loop.
//
// Long/high-context sessions corrupt the markup in several ways: single-bar
// markers (<｜DSML｜), mixed-width markers, inline JSON invoke/parameter
// attributes, attributes on closing tags and missing closing invoke tags.
// The parser below tokenises DSML tags instead of relying on one exact shape,
// and reports a parse_error tool call when markup is present but unreadable so
// raw DSML can never silently become the final assistant answer.
const dsmlCanon = "§DSML§"

var (
	dsmlMarkerRe    = regexp.MustCompile(`<(/?)[｜|]*DSML[｜|]+`)
	dsmlAttrRe      = regexp.MustCompile(`name\s*=\s*["']([^"']+)["']`)
	dsmlStrRe       = regexp.MustCompile(`string\s*=\s*["'](true|false)["']`)
	dsmlCloseCallRe = regexp.MustCompile(`</[｜|]*DSML[｜|]+\s*(?:calls|tool_calls|tool_requests)\b[^>]*>`)
	dsmlCloseInvRe  = regexp.MustCompile(`</[｜|]*DSML[｜|]+\s*invoke\b[^>]*>`)
)

type dsmlTag struct {
	start, end int
	close      bool
	kind       string
	attrs      string
}

func hasDSML(s string) bool { return dsmlMarkerRe.MatchString(s) }

func parseDSMLCalls(content string) []toolCall {
	if !hasDSML(content) {
		return nil
	}
	s := dsmlMarkerRe.ReplaceAllString(content, "<$1§DSML§")
	tags := scanDSMLTags(s)
	var calls []toolCall
	attempted := false
	for i := 0; i < len(tags); i++ {
		t := tags[i]
		if t.kind != "invoke" || t.close {
			continue
		}
		attempted = true
		name := dsmlAttr(t.attrs, "name")
		if name == "" {
			continue
		}
		args := map[string]any{}
		if inline, ok := dsmlInlineObject(t.attrs); ok {
			for k, v := range inline {
				args[k] = v
			}
		}
		// Find the end of this invoke: the matching close, the next invoke, or
		// the closing calls wrapper. Missing close tags are tolerated.
		endIdx := len(tags)
		spanEnd := len(s)
		for j := i + 1; j < len(tags); j++ {
			n := tags[j]
			if n.kind == "invoke" && n.close {
				endIdx, spanEnd = j, n.start
				break
			}
			if n.kind == "invoke" && !n.close {
				endIdx, spanEnd = j, n.start
				break
			}
			if n.kind == "calls" && n.close {
				endIdx, spanEnd = j, n.start
				break
			}
			if (n.kind == "tool_calls" || n.kind == "tool_requests") && n.close {
				endIdx, spanEnd = j, n.start
				break
			}
		}
		for j := i + 1; j < endIdx; j++ {
			p := tags[j]
			if p.kind != "parameter" {
				continue
			}
			// Standard closing tags carry no name. Some corrupted replies put
			// the attributes on a closing tag; treat that as the next opener.
			if p.close && !dsmlAttrRe.MatchString(p.attrs) {
				continue
			}
			key := dsmlAttr(p.attrs, "name")
			if key == "" {
				continue
			}
			// Inline JSON in the tag itself (parameter name="args":{...}).
			if inline, ok := dsmlInlineObject(p.attrs); ok {
				assignDSMLArg(args, key, inline, false)
				continue
			}
			nextParam := spanEnd
			for k := j + 1; k < endIdx; k++ {
				if tags[k].kind == "parameter" {
					nextParam = tags[k].start
					break
				}
			}
			val := s[p.end:nextParam]
			stringAttr := true
			if sm := dsmlStrRe.FindStringSubmatch(p.attrs); len(sm) == 2 && sm[1] == "false" {
				stringAttr = false
			}
			assignDSMLArg(args, key, val, stringAttr)
		}
		raw := s[t.start:spanEnd]
		calls = append(calls, toolCall{Name: name, Args: args, Raw: raw})
		if endIdx < len(tags) && tags[endIdx].kind == "invoke" && !tags[endIdx].close {
			i = endIdx - 1
		} else {
			i = endIdx
		}
	}
	if len(calls) == 0 {
		low := strings.ToLower(content)
		if !attempted {
			attempted = strings.Contains(low, "invoke") || strings.Contains(low, "parameter") ||
				strings.Contains(low, "tool_calls") || strings.Contains(low, "tool_requests") || strings.Contains(low, " calls")
		}
		if attempted {
			return []toolCall{{Name: "parse_error", Raw: truncate(content, 400)}}
		}
	}
	return calls
}

func assignDSMLArg(args map[string]any, key string, val any, stringAttr bool) {
	if s, ok := val.(string); ok {
		if stringAttr {
			val = s
		} else {
			var parsed any
			if json.Unmarshal([]byte(strings.TrimSpace(s)), &parsed) == nil {
				val = parsed
			} else {
				val = s
			}
		}
	}
	if key == "args" || key == "arguments" {
		if m, ok := val.(map[string]any); ok {
			for k, v := range m {
				args[k] = v
			}
			return
		}
		if stringAttr {
			b, _ := json.Marshal(val)
			args[key] = string(b)
			return
		}
	}
	args[key] = val
}

func dsmlAttr(attrs, want string) string {
	re := regexp.MustCompile(`(?i)\b` + want + `\s*=\s*["']([^"']+)["']`)
	if m := re.FindStringSubmatch(attrs); len(m) == 2 {
		return m[1]
	}
	return ""
}

// dsmlInlineObject extracts a JSON object embedded in a tag's attribute area,
// e.g. name="read","args":{...} or name="args":{...}.
func dsmlInlineObject(attrs string) (map[string]any, bool) {
	loc := dsmlAttrRe.FindStringIndex(attrs)
	search := attrs
	if loc != nil {
		search = attrs[loc[1]:]
	}
	brace := strings.Index(search, "{")
	if brace < 0 {
		return nil, false
	}
	prefix := strings.TrimSpace(search[:brace])
	if prefix != "" && prefix != ":" && !strings.Contains(strings.ToLower(prefix), "args") && !strings.Contains(strings.ToLower(prefix), "arguments") {
		return nil, false
	}
	obj, ok := balancedJSON(search[brace:])
	if !ok {
		return nil, false
	}
	var m map[string]any
	if json.Unmarshal([]byte(obj), &m) != nil {
		return nil, false
	}
	return m, true
}

func scanDSMLTags(s string) []dsmlTag {
	var out []dsmlTag
	pos := 0
	for {
		rel := strings.Index(s[pos:], dsmlCanon)
		if rel < 0 {
			break
		}
		start := pos + rel
		closeTag := start > 0 && s[start-1] == '/'
		tagStart := start - 1
		if closeTag {
			tagStart = start - 2
		}
		if tagStart < 0 {
			pos = start + len(dsmlCanon)
			continue
		}
		i := start + len(dsmlCanon)
		for i < len(s) && (s[i] == ' ' || s[i] == '	' || s[i] == '\n' || s[i] == '\r') {
			i++
		}
		k := i
		for k < len(s) && ((s[k] >= 'a' && s[k] <= 'z') || (s[k] >= 'A' && s[k] <= 'Z') || s[k] == '_') {
			k++
		}
		kind := strings.ToLower(s[i:k])
		end := dsmlTagEnd(s, k)
		if end < 0 {
			// A high-context reply can truncate the tag before ">" (often
			// right after inline JSON arguments). Treat the rest of that line
			// or the text up to the next DSML marker as the final tag.
			cut := len(s)
			if nl := strings.IndexByte(s[k:], '\n'); nl >= 0 {
				cut = k + nl
			}
			if nx := strings.Index(s[k:], dsmlCanon); nx >= 0 && k+nx < cut {
				cut = k + nx
			}
			attrs := strings.TrimRight(s[k:cut], " 	\r")
			if strings.HasSuffix(attrs, "</") {
				attrs = strings.TrimSuffix(attrs, "</")
				cut -= 2
			}
			out = append(out, dsmlTag{start: tagStart, end: cut, close: closeTag, kind: kind, attrs: attrs})
			pos = cut
			if pos <= start {
				break
			}
			continue
		}
		out = append(out, dsmlTag{start: tagStart, end: end + 1, close: closeTag, kind: kind, attrs: s[k:end]})
		pos = end + 1
	}
	return out
}

func dsmlTagEnd(s string, from int) int {
	var quote byte
	depth := 0
	esc := false
	for i := from; i < len(s); i++ {
		c := s[i]
		if quote != 0 {
			if esc {
				esc = false
			} else if c == '\\' {
				esc = true
			} else if c == quote {
				quote = 0
			}
			continue
		}
		switch c {
		case '"', '\'':
			quote = c
		case '{', '[':
			depth++
		case '}', ']':
			if depth > 0 {
				depth--
			}
		case '>':
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

// stripDSMLSpans removes raw native DSML tool blocks so they never leak into
// chat transcripts or final reports.
func stripDSMLSpans(s string) string {
	for {
		loc := dsmlMarkerRe.FindStringIndex(s)
		if loc == nil {
			return s
		}
		rest := s[loc[0]:]
		if m := dsmlCloseCallRe.FindStringIndex(rest); m != nil {
			s = s[:loc[0]] + rest[m[1]:]
			continue
		}
		if m := dsmlCloseInvRe.FindStringIndex(rest); m != nil {
			s = s[:loc[0]] + rest[m[1]:]
			continue
		}
		return strings.TrimSpace(s[:loc[0]])
	}
}
