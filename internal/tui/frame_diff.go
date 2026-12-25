package tui

import (
	"fmt"
	"strings"
)

// frameDiff belongs to one alternate-screen session, under its render lock.
type frameDiff struct {
	cols, rows int
	lines      []string
	cursor     string
}

// paint consumes the CRLF frames built by fsState and companyView. Both
// reserve the last column, so erase-to-end after the text cannot erase it.
func (d *frameDiff) paint(frame string, cols, rows int) string {
	const (
		el   = "\x1b[K"
		hide = "\x1b[?25l"
		show = "\x1b[?25h"
	)
	body := strings.TrimPrefix(frame, "\x1b[H\x1b[2J")
	// The fullscreen cursor trailer is independent of the hints row.
	var cursor string
	if strings.HasSuffix(body, show) || strings.HasSuffix(body, hide) {
		if i := strings.LastIndex(body, el); i >= 0 {
			body, cursor = body[:i], body[i+len(el):]
		}
	}
	// A short frame still owns the old tail. Cache empty rows too so an
	// unchanged short frame emits nothing on the next tick.
	lines := strings.Split(body, "\r\n")
	if rows > 0 {
		if len(lines) > rows {
			lines = lines[:rows]
		}
		for len(lines) < rows {
			lines = append(lines, "")
		}
	}
	if cols != d.cols || rows != d.rows {
		d.lines = nil
		d.cols, d.rows = cols, rows
	}
	var out strings.Builder
	for i, line := range lines {
		if i < len(d.lines) && line == d.lines[i] {
			continue
		}
		if out.Len() == 0 && strings.HasSuffix(d.cursor, show) {
			out.WriteString(hide)
		}
		if d.lines == nil {
			if i == 0 {
				out.WriteString("\x1b[H")
			} else {
				out.WriteString("\r\n")
			}
		} else {
			fmt.Fprintf(&out, "\x1b[%d;1H", i+1)
		}
		// Company starts the tab strip with EL. Move it after the text.
		line = strings.TrimPrefix(line, el)
		out.WriteString(line)
		if !strings.HasSuffix(line, el) {
			out.WriteString(el)
		}
	}
	if out.Len() != 0 || cursor != d.cursor {
		out.WriteString(cursor)
	}
	d.lines, d.cursor = lines, cursor
	return out.String()
}
