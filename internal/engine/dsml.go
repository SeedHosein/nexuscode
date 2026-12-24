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
const dsmlOpen = "<｜｜DSML｜｜"
const dsmlCallsClose = "</｜｜DSML｜｜ calls>"
const dsmlInvokeClose = "</｜｜DSML｜｜ invoke>"

var (
	dsmlInvokeRe = regexp.MustCompile(`(?s)<｜｜DSML｜｜\s*invoke\b([^>]*)>(.*?)</｜｜DSML｜｜\s*invoke>`)
	dsmlParamRe  = regexp.MustCompile(`(?s)<｜｜DSML｜｜\s*parameter\b([^>]*)>(.*?)</｜｜DSML｜｜\s*parameter>`)
	dsmlNameRe   = regexp.MustCompile(`name="([^"]+)"`)
	dsmlStringRe = regexp.MustCompile(`string="(true|false)"`)
)

func parseDSMLCalls(content string) []toolCall {
	if !strings.Contains(content, dsmlOpen) {
		return nil
	}
	var calls []toolCall
	for _, m := range dsmlInvokeRe.FindAllStringSubmatch(content, -1) {
		nameMatch := dsmlNameRe.FindStringSubmatch(m[1])
		if len(nameMatch) < 2 {
			continue
		}
		args := map[string]any{}
		for _, pm := range dsmlParamRe.FindAllStringSubmatch(m[2], -1) {
			keyMatch := dsmlNameRe.FindStringSubmatch(pm[1])
			if len(keyMatch) < 2 {
				continue
			}
			val := pm[2]
			stringAttr := true
			if sm := dsmlStringRe.FindStringSubmatch(pm[1]); len(sm) == 2 && sm[1] == "false" {
				stringAttr = false
			}
			if stringAttr {
				args[keyMatch[1]] = val
			} else {
				var parsed any
				if json.Unmarshal([]byte(strings.TrimSpace(val)), &parsed) == nil {
					args[keyMatch[1]] = parsed
				} else {
					args[keyMatch[1]] = strings.TrimSpace(val)
				}
			}
		}
		raw := m[0]
		calls = append(calls, toolCall{Name: nameMatch[1], Args: args, Raw: raw})
	}
	return calls
}

// stripDSMLSpans removes raw native DSML tool blocks so they never leak into
// chat transcripts or final reports.
func stripDSMLSpans(s string) string {
	for {
		i := strings.Index(s, dsmlOpen)
		if i < 0 {
			return s
		}
		rest := s[i:]
		end := strings.Index(rest, dsmlCallsClose)
		marker := len(dsmlCallsClose)
		if end < 0 {
			end = strings.Index(rest, dsmlInvokeClose)
			marker = len(dsmlInvokeClose)
		}
		if end < 0 {
			s = strings.TrimSpace(s[:i])
			continue
		}
		s = s[:i] + rest[end+marker:]
	}
}
