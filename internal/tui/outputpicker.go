package tui

import (
	"fmt"
	"strings"

	"github.com/SeedHosein/nexuscode/internal/engine"
	"github.com/SeedHosein/nexuscode/internal/model"
)

// outputEntry is one selectable message or tool/subagent output shown by the
// terminal output picker. Body is always the complete text; only the viewport
// is windowed, so nothing is silently truncated away from the reader.
type outputEntry struct {
	Label string
	Body  string
}

// outputPicker is the keyboard/mouse message browser opened with Ctrl+E.
// It is rendered inside the owning tab (and inside its own split pane, never
// over the neighbouring pane).
type outputPicker struct {
	open    bool
	entries []outputEntry
	sel     int
	textOff int
}

func (p *outputPicker) show(entries []outputEntry) bool {
	if len(entries) == 0 {
		p.open = false
		return false
	}
	p.entries = entries
	p.sel = len(entries) - 1
	p.textOff = 0
	p.open = true
	return true
}

func (p *outputPicker) close() {
	p.open = false
	p.entries = nil
	p.sel = 0
	p.textOff = 0
}

func (p *outputPicker) move(delta int) {
	if !p.open || len(p.entries) == 0 {
		return
	}
	next := p.sel + delta
	if next < 0 {
		next = 0
	}
	if next >= len(p.entries) {
		next = len(p.entries) - 1
	}
	if next != p.sel {
		p.sel = next
		p.textOff = 0
	}
}

func (p *outputPicker) scrollText(delta int) {
	if !p.open {
		return
	}
	p.textOff += delta
	if p.textOff < 0 {
		p.textOff = 0
	}
}

// chatOutputEntries turns one agent's chat feed into picker entries. Tool and
// subagent lines use Detail as the full output; ordinary messages use Text.
func chatOutputEntries(feed []engine.ChatLine) []outputEntry {
	var out []outputEntry
	for _, l := range feed {
		text := strings.TrimSpace(l.Text)
		detail := strings.TrimSpace(l.Detail)
		body := text
		if detail != "" {
			if body != "" {
				body += "\n\n" + detail
			} else {
				body = detail
			}
		}
		if body == "" {
			continue
		}
		kind := l.Kind
		if kind == "" {
			kind = "message"
		}
		label := kind
		if l.Author != "" {
			label = l.Author + " · " + kind
		}
		if detail != "" && l.Detail != "" && text == "" {
			label += " output"
		}
		out = append(out, outputEntry{Label: label, Body: body})
	}
	return out
}

// messageOutputEntries builds entries from a persisted node transcript.
func messageOutputEntries(prefix string, msgs []model.Message) []outputEntry {
	var out []outputEntry
	for _, m := range msgs {
		body := strings.TrimSpace(m.Content)
		if m.Role == "assistant" {
			body = strings.TrimSpace(toolSpanRe.ReplaceAllString(m.Content, ""))
		}
		if body == "" {
			continue
		}
		label := m.Role
		if prefix != "" {
			label = prefix + " · " + label
		}
		out = append(out, outputEntry{Label: label, Body: body})
	}
	return out
}

// textOutputEntries turns log entries (each possibly multiline) into entries.
func textOutputEntries(lines []string) []outputEntry {
	var out []outputEntry
	for _, l := range lines {
		body := strings.TrimRight(l, "\n")
		if strings.TrimSpace(body) == "" {
			continue
		}
		first := strings.TrimSpace(strings.SplitN(body, "\n", 2)[0])
		if utf8Len := visibleLen(first); utf8Len > 64 {
			first = truncVisible(first, 64)
		}
		out = append(out, outputEntry{Label: first, Body: body})
	}
	return out
}

// lines renders the picker body. List rows stay fixed while the preview gets
// PageUp/PageDown-style scrolling with p.textOff.
func (p *outputPicker) lines(w, rows int, pal palette) []string {
	if rows <= 0 || w <= 0 {
		return nil
	}
	out := make([]string, 0, rows)
	head := "── outputs · select with ↑/↓ or wheel · PgUp/PgDn scroll text · Ctrl+E to close ──"
	if p.open && len(p.entries) > 0 {
		head = fmt.Sprintf("── outputs %d/%d · ↑/↓ or wheel pick · PgUp/PgDn scroll · Ctrl+E to close ──", p.sel+1, len(p.entries))
	}
	out = append(out, pal.dim(truncVisible(head, w)))
	if rows == 1 {
		return out
	}
	if len(p.entries) == 0 {
		out = append(out, pal.dim(truncVisible(" no messages or outputs in this tab yet", w)))
		for len(out) < rows {
			out = append(out, "")
		}
		return out
	}
	p.sel = maxInt(0, minInt(p.sel, len(p.entries)-1))
	listH := 5
	if rows < 14 {
		listH = 3
	}
	if rows < 8 {
		listH = 1
	}
	if listH > len(p.entries) {
		listH = len(p.entries)
	}
	start := maxInt(0, minInt(p.sel-listH/2, len(p.entries)-listH))
	for i := start; i < start+listH; i++ {
		mark := "  "
		if i == p.sel {
			mark = "› "
		}
		label := fmt.Sprintf("%s%02d · %s", mark, i+1, p.entries[i].Label)
		label = truncVisible(label, w)
		if i == p.sel {
			out = append(out, pal.rev(label))
		} else {
			out = append(out, label)
		}
	}
	out = append(out, pal.dim(strings.Repeat("─", maxInt(0, minInt(w, 40)))))
	bodyRows := rows - len(out)
	if bodyRows <= 0 {
		return out[:minInt(len(out), rows)]
	}
	var body []string
	for _, l := range strings.Split(p.entries[p.sel].Body, "\n") {
		body = append(body, strings.Split(wrapVisible(l, w), "\n")...)
	}
	maxOff := maxInt(0, len(body)-bodyRows)
	if p.textOff > maxOff {
		p.textOff = maxOff
	}
	if p.textOff < 0 {
		p.textOff = 0
	}
	end := minInt(len(body), p.textOff+bodyRows)
	out = append(out, body[p.textOff:end]...)
	for len(out) < rows {
		out = append(out, "")
	}
	return out[:rows]
}
