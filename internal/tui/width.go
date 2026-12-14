package tui

// ANSI-aware width helpers (v1.8.1): every rendered row contains colour
// escapes, so rune counts cannot be used for padding or truncation — they
// over-measure, rows overflow the terminal width, the terminal wraps them and
// every following box border lands on the wrong column (the fragmented
// separators reported on Windows conhost). These helpers measure and wrap by
// *visible* width, never splitting an escape sequence, and treat wide glyphs
// (CJK, emoji, fullwidth forms) as two columns.

import "strings"

// runeWidth reports the terminal cell width of r (wide glyphs = 2).
func runeWidth(r rune) int {
	if r == 0 {
		return 0
	}
	switch {
	case r >= 0x1100 && r <= 0x115F, // Hangul Jamo
		r >= 0x2E80 && r <= 0x303E, // CJK radicals, punctuation
		r >= 0x3041 && r <= 0x33FF, // Kana, CJK symbols
		r >= 0x3400 && r <= 0x4DBF, // CJK ext A
		r >= 0x4E00 && r <= 0x9FFF, // CJK unified
		r >= 0xA000 && r <= 0xA4CF, // Yi
		r >= 0xAC00 && r <= 0xD7A3, // Hangul syllables
		r >= 0xF900 && r <= 0xFAFF, // CJK compat ideographs
		r >= 0xFE30 && r <= 0xFE6F, // CJK compat forms
		r >= 0xFF00 && r <= 0xFF60, // fullwidth forms
		r >= 0xFFE0 && r <= 0xFFE6,
		r >= 0x1F300 && r <= 0x1F64F, // emoji pictographs
		r >= 0x1F680 && r <= 0x1F6FF, // transport emoji
		r >= 0x1F900 && r <= 0x1F9FF: // supplemental emoji
		return 2
	}
	return 1
}

// escTerminator reports whether r ends an escape sequence.
func escTerminator(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')
}

// visibleLen counts the terminal cells s occupies with escapes stripped.
func visibleLen(s string) int {
	n := 0
	inEsc := false
	for _, r := range s {
		if inEsc {
			if escTerminator(r) {
				inEsc = false
			}
			continue
		}
		if r == 0x1b {
			inEsc = true
			continue
		}
		n += runeWidth(r)
	}
	return n
}

// truncVisible cuts s to at most w visible cells, keeping whole escape
// sequences and appending an ellipsis when truncation happened.
func truncVisible(s string, w int) string {
	if w <= 0 {
		return ""
	}
	if visibleLen(s) <= w {
		return s
	}
	var b strings.Builder
	n := 0
	inEsc := false
	var esc strings.Builder
	for _, r := range s {
		if inEsc {
			esc.WriteRune(r)
			if escTerminator(r) {
				inEsc = false
				b.WriteString(esc.String())
				esc.Reset()
			}
			continue
		}
		if r == 0x1b {
			inEsc = true
			esc.Reset()
			esc.WriteRune(r)
			continue
		}
		rw := runeWidth(r)
		if n+rw > w-1 { // reserve one cell for the ellipsis
			break
		}
		n += rw
		b.WriteRune(r)
	}
	b.WriteString("…")
	return b.String()
}

// wrapVisible hard-wraps s to w visible cells per row without ever splitting
// an escape sequence (styles stay on the row they belong to).
func wrapVisible(s string, w int) string {
	if w <= 0 {
		return s
	}
	var out []string
	for _, para := range strings.Split(s, "\n") {
		if para == "" {
			out = append(out, "")
			continue
		}
		line := ""
		n := 0
		inEsc := false
		var esc strings.Builder
		for _, r := range para {
			if inEsc {
				esc.WriteRune(r)
				if escTerminator(r) {
					inEsc = false
					line += esc.String()
					esc.Reset()
				}
				continue
			}
			if r == 0x1b {
				inEsc = true
				esc.Reset()
				esc.WriteRune(r)
				continue
			}
			rw := runeWidth(r)
			if n+rw > w {
				out = append(out, line)
				line = ""
				n = 0
			}
			line += string(r)
			n += rw
		}
		if line != "" || len(out) == 0 {
			out = append(out, line)
		}
	}
	return strings.Join(out, "\n")
}
