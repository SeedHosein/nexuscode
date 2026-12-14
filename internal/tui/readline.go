package tui

// The classic REPL line editor: raw-mode input with the slash-command
// autocomplete popup (↑/↓ navigate, Tab/Enter accept) and ↑/↓ history
// through the persisted session history when the popup is closed.
// Falls back to plain line reading when stdin is not a terminal.

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"unicode/utf8"

	"github.com/SeedHosein/nexuscode/internal/session"
)

// --- stream filter ----------------------------------------------------------

// streamFilter suppresses raw `<tool>{...}</tool>` spans from the streamed
// assistant text: tool invocations are already reported by the →/←
// tool_start/tool_end lines, so printing the raw protocol text too made every
// tool call appear twice. It also handles tags split across token boundaries.
type streamFilter struct {
	pending string
	inTool  bool
}

func (f *streamFilter) feed(tok string) string {
	s := f.pending + tok
	f.pending = ""
	var out strings.Builder
	for {
		if f.inTool {
			i := strings.Index(s, "</tool>")
			if i < 0 {
				// hold back a possible partial closing tag at the tail
				if j := strings.LastIndex(s, "<"); j >= 0 && isPrefixOf("</tool>", s[j:]) {
					f.pending = s[j:]
				}
				return out.String()
			}
			s = s[i+len("</tool>"):]
			f.inTool = false
			continue
		}
		i := strings.Index(s, "<")
		if i < 0 {
			out.WriteString(s)
			return out.String()
		}
		out.WriteString(s[:i])
		rest := s[i:]
		if strings.HasPrefix(rest, "<tool>") {
			f.inTool = true
			s = rest[len("<tool>"):]
			continue
		}
		if isPrefixOf("<tool>", rest) {
			f.pending = rest // partial "<too" — wait for more bytes
			return out.String()
		}
		out.WriteString("<")
		s = rest[1:]
	}
}

// flush emits anything still held; while inside a tool span the held text is
// protocol noise and is dropped.
func (f *streamFilter) flush() string {
	p := f.pending
	f.pending = ""
	if f.inTool {
		return ""
	}
	return p
}

func isPrefixOf(full, s string) bool {
	return len(s) < len(full) && strings.HasPrefix(full, s)
}

// --- classic line editor -----------------------------------------------------

var (
	errQuitNow   = errors.New("quit requested")
	errReadFatal = errors.New("stdin closed")
)

// editor renders one interactive input line for the classic REPL.
type editor struct {
	u           *UI
	prompt      string
	raw         []rune
	q           compQuery // what the cursor is completing right now
	sugg        []slashCmd
	sugSel      int
	sugOpen     bool
	hist        []string
	histIdx     int
	drawn       int    // popup lines currently on screen
	notice      string // transient Ctrl+C hint above the input line
	noticeDrawn bool
	cols        int
}

// readLine reads one input line with autocomplete and history. Non-TTY stdin
// (pipes, CI) keeps the plain buffered behavior.
func (u *UI) readLine() (string, error) {
	if !isTTY(os.Stdin) {
		line, err := u.reader.ReadString('\n')
		if err != nil {
			return "", errReadFatal
		}
		return strings.TrimRight(line, "\r\n"), nil
	}
	e := &editor{u: u, prompt: glyphs.prompt, histIdx: -1}
	if cols, ok := termCols(); ok {
		e.cols = cols
	} else {
		e.cols = 80
	}
	e.hist = u.historyTexts()
	e.histIdx = len(e.hist)
	st, err := rawOn(stdinFD())
	if err != nil {
		line, rerr := u.reader.ReadString('\n')
		if rerr != nil {
			return "", errReadFatal
		}
		return strings.TrimRight(line, "\r\n"), nil
	}
	defer rawOff(st)
	defer e.erasePopup()
	e.repaint() // show the prompt immediately — output above, empty input below
	for {
		b, err := readByte(os.Stdin)
		if err != nil {
			return "", errQuitNow
		}
		if b == 27 { // ESC: start of an arrow sequence, or plain Esc
			seq, ok := readEscape(os.Stdin)
			if ok {
				e.keySeq(seq)
			} else if e.sugOpen {
				e.sugOpen = false
				e.repaint()
			}
			continue
		}
		done, line, qerr := e.key(b)
		if done {
			return line, qerr
		}
	}
}

// readEscape consumes ESC [ X / ESC O X arrow sequences.
func readEscape(f *os.File) (string, bool) {
	b, err := readByte(f)
	if err != nil {
		return "", false
	}
	if b != '[' && b != 'O' {
		return "", false
	}
	c, err := readByte(f)
	if err != nil {
		return "", false
	}
	switch c {
	case 'A', 'B', 'C', 'D':
		if b == 'O' {
			return "O" + string(c), true
		}
		return string(c), true
	}
	return "", false
}

// historyTexts loads the persisted input history (prompts + commands),
// oldest first, for ↑/↓ navigation.
func (u *UI) historyTexts() []string {
	entries := session.HistoryList(u.a.Root, u.sess.ID, 200, "")
	out := make([]string, 0, len(entries))
	for _, h := range entries {
		if strings.TrimSpace(h.Text) != "" {
			out = append(out, h.Text)
		}
	}
	return out
}

// key processes one raw byte; returns (done, line, err).
func (e *editor) key(b byte) (bool, string, error) {
	if b != 3 { // Ctrl+C keeps the pending exit window; any other key cancels it
		e.u.exit.disarm()
		e.notice = ""
	}
	switch b {
	case 3: // Ctrl+C: two-stage exit on an empty line, cancel the line otherwise
		if len(e.raw) == 0 {
			if e.u.exit.armedNow() {
				fmt.Print("\r\n") // raw mode: a bare \n would not return to col 0
				return true, "", errQuitNow
			}
			e.u.exit.arm()
			e.notice = "press Ctrl+C again within " + fmt.Sprint(exitWindow) + " to exit — or keep typing to continue"
			e.repaint()
			return false, "", nil
		}
		e.raw = nil
		e.sugOpen = false
		e.histIdx = len(e.hist)
		e.repaint()
		return false, "", nil
	case 4: // Ctrl+D: EOF
		fmt.Print("\r\n")
		return true, "", errQuitNow
	case 13, 10: // Enter: accept the highlighted suggestion, else submit
		if e.sugOpen && e.sugSel < len(e.sugg) {
			if tok := tokenText(e.q, e.sugg[e.sugSel]); string(e.raw[e.q.tokStart:]) != tok {
				e.completeSelected()
				return false, "", nil
			}
		}
		e.sugOpen = false
		e.erasePopup()
		fmt.Print("\r\n")               // raw mode: bare \n moves down but keeps the column,
		return true, string(e.raw), nil // so the reply used to start indented
		// by the prompt's width
	case 9: // Tab: complete the highlighted suggestion
		if e.sugOpen {
			e.completeSelected()
		} else {
			e.recomputeSuggestions(true)
			e.repaint()
		}
		return false, "", nil
	case 127, 8: // backspace
		if n := len(e.raw); n > 0 {
			e.raw = e.raw[:n-1]
			e.afterInputChange()
		}
		return false, "", nil
	case 27: // Esc: close the popup (arrow sequences handled in keySeq)
		if e.sugOpen {
			e.sugOpen = false
			e.repaint()
		}
		return false, "", nil
	}
	if b < 32 {
		return false, "", nil
	}
	// multi-byte UTF-8: read continuation bytes
	r := rune(b)
	if b >= 0x80 {
		need := utf8SeqLen(b)
		buf := []byte{b}
		for i := 1; i < need; i++ {
			c, err := readByte(os.Stdin)
			if err != nil {
				return false, "", nil
			}
			buf = append(buf, c)
		}
		r, _ = utf8.DecodeRune(buf)
	}
	e.insert(r)
	return false, "", nil
}

func utf8SeqLen(b byte) int {
	switch {
	case b&0xE0 == 0xC0:
		return 2
	case b&0xF0 == 0xE0:
		return 3
	case b&0xF8 == 0xF0:
		return 4
	}
	return 1
}

// keySeq handles CSI arrow sequences read by the classic loop.
func (e *editor) keySeq(seq string) {
	switch seq {
	case "A", "OA": // up
		if e.sugOpen {
			if e.sugSel > 0 {
				e.sugSel--
				e.repaint()
			}
			return
		}
		if len(e.hist) > 0 && e.histIdx > 0 {
			e.histIdx--
			e.raw = []rune(e.hist[e.histIdx])
			e.afterInputChange()
		}
	case "B", "OB": // down
		if e.sugOpen {
			if e.sugSel < len(e.sugg)-1 {
				e.sugSel++
				e.repaint()
			}
			return
		}
		if e.histIdx < len(e.hist)-1 {
			e.histIdx++
			e.raw = []rune(e.hist[e.histIdx])
		} else {
			e.histIdx = len(e.hist)
			e.raw = nil
		}
		e.afterInputChange()
	case "C", "OC", "D", "OD": // left/right: ignored (cursor stays at end)
	}
}

func (e *editor) insert(r rune) {
	e.raw = append(e.raw, r)
	e.afterInputChange()
}

func (e *editor) afterInputChange() {
	e.recomputeSuggestions(false)
	e.repaint()
}

// recomputeSuggestions rebuilds the popup for the current input. A lone "/"
// opens the command list right away; after a space the arguments complete;
// an "@" anywhere completes project files.
func (e *editor) recomputeSuggestions(force bool) {
	text := string(e.raw)
	e.sugOpen = false
	e.q = analyzeLine(e.raw)
	if e.q.kind == compNone {
		if force && strings.HasPrefix(text, "/") {
			// Tab with no popup: list every command
			e.q = compQuery{kind: compSlashCmd, word: strings.TrimPrefix(text, "/"), tokStart: 1}
		} else {
			return
		}
	}
	e.sugg = e.u.completionsFor(e.q)
	e.sugOpen = len(e.sugg) > 0
	if e.sugSel >= len(e.sugg) {
		e.sugSel = 0
	}
}

// completeSelected replaces the current token with the highlighted candidate
// and recomputes — accepting a folder lists its entries, accepting a command
// keeps the popup ready for arguments.
func (e *editor) completeSelected() {
	if e.sugSel >= len(e.sugg) || e.q.tokStart > len(e.raw) {
		return
	}
	repl := []rune(tokenText(e.q, e.sugg[e.sugSel]))
	e.raw = append(e.raw[:e.q.tokStart], repl...)
	e.afterInputChange()
}

// erasePopup clears previously drawn suggestion lines.
func (e *editor) erasePopup() {
	if e.drawn > 0 {
		fmt.Print("\r\x1b[2K")
		fmt.Printf("\x1b[%dA", e.drawn)
		for i := 0; i < e.drawn; i++ {
			fmt.Print("\x1b[2K\r\n")
		}
		fmt.Printf("\x1b[%dA", e.drawn)
		e.drawn = 0
	}
}

// repaint redraws the popup above the input line and the input itself.
func (e *editor) repaint() {
	e.erasePopup()
	if e.noticeDrawn {
		// the notice line sits directly above the input row
		fmt.Print("\r\x1b[2K\x1b[1A\r\x1b[2K\r\n\r\x1b[2K")
		e.noticeDrawn = false
	}
	if e.notice != "" {
		fmt.Print("\x1b[2m" + glyphs.bullet + e.notice + "\x1b[0m\r\n")
		e.noticeDrawn = true
	}
	if e.sugOpen {
		if e.drawn == 0 {
			// popup opening: the cursor sits on the input line — clear its
			// leftover text so the first row never glues onto "❯ /"
			fmt.Print("\r\x1b[2K")
		}
		maxName := 0
		for _, c := range e.sugg {
			if l := len(c.name) + 1; l > maxName {
				maxName = l
			}
		}
		rows := e.sugg
		if e.cols > 0 && len(rows) > e.cols/8 && e.cols/8 > 3 {
			rows = rows[:e.cols/8] // keep the popup inside the terminal
		}
		if e.sugSel >= len(rows) {
			e.sugSel = len(rows) - 1
		}
		for i, c := range rows {
			name := c.name
			if e.q.kind == compSlashCmd {
				name = "/" + c.name
			}
			line := fmt.Sprintf("  %-*s  %s", maxName, name, c.desc)
			if i == e.sugSel {
				fmt.Print("\x1b[7m" + truncVisible(line, e.cols-1) + "\x1b[0m\r\n")
			} else {
				fmt.Print(truncVisible(line, e.cols-1) + "\r\n")
			}
		}
		e.drawn = len(rows)
	}
	fmt.Print("\r\x1b[2K" + e.u.paint(e.prompt) + string(e.raw))
}

// readByte reads exactly one byte from stdin.
func readByte(f *os.File) (byte, error) {
	var buf [1]byte
	for {
		n, err := f.Read(buf[:])
		if err != nil {
			return 0, err
		}
		if n == 1 {
			return buf[0], nil
		}
	}
}
