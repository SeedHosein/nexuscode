package tui

// Glyph fallbacks (v1.7.5): the classic REPL decorates its prompt and output
// with box-drawing-adjacent Unicode (❯ · ◇ → ← ⌘ ▸ ◆). Legacy Windows conhost
// with a raster font has no glyphs for them, so every one rendered as a box or
// a question mark. The set below degrades to plain ASCII on such terminals
// (Windows without Windows Terminal/VT announce) and keeps the pretty glyphs
// everywhere else. NEXUSCODE_ASCII=1 forces ASCII, NEXUSCODE_UNICODE=1 forces
// the Unicode set.

import (
	"os"
	"runtime"
)

type glyphSet struct {
	prompt string // input prompt            ❯ /
	bullet string // notices, hints           ·
	phase  string // engine phase events      ◇
	arrowR string // tool call                →
	arrowL string // tool result              ←
	cmd    string // /history command rows    ⌘
	mark   string // selection / "current"    ▸
	dot    string // focused marker           ◆
}

var glyphs = glyphSet{
	prompt: "❯ ",
	bullet: "· ",
	phase:  "◇ ",
	arrowR: "→ ",
	arrowL: "← ",
	cmd:    "⌘",
	mark:   "▸ ",
	dot:    "◆ ",
}

// asciiGlyphs reports whether the terminal needs the plain-ASCII set.
func asciiGlyphs() bool {
	if os.Getenv("NEXUSCODE_UNICODE") == "1" {
		return false
	}
	if os.Getenv("NEXUSCODE_ASCII") == "1" {
		return true
	}
	if runtime.GOOS != "windows" {
		return false
	}
	// Windows Terminal, VS Code and modern conhost clients announce
	// themselves; bare conhost with a raster font does not.
	for _, v := range []string{"WT_SESSION", "WT_PROFILE_ID", "TERM_PROGRAM", "ANSICON", "NUKE_TERMINAL"} {
		if os.Getenv(v) != "" {
			return false
		}
	}
	return true
}

func initGlyphs() {
	if !asciiGlyphs() {
		return
	}
	glyphs = glyphSet{
		prompt: "> ",
		bullet: "- ",
		phase:  "* ",
		arrowR: "-> ",
		arrowL: "<- ",
		cmd:    "#",
		mark:   "* ",
		dot:    "* ",
	}
}
