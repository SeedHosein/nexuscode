package tui

import (
	"fmt"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/SeedHosein/nexuscode/internal/engine"
)

func captureStdoutTUI(t *testing.T, fn func()) string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stdout
	os.Stdout = w
	fn()
	w.Close()
	os.Stdout = old
	out, _ := io.ReadAll(r)
	r.Close()
	return string(out)
}

func TestClassicAttributionAndExpandableOutput(t *testing.T) {
	u := &UI{}
	got := captureStdoutTUI(t, func() {
		u.renderClassic(engine.Event{Type: "tool_start", Tool: "echo"})
		u.renderClassic(engine.Event{Type: "tool_end", Tool: "echo", Content: "FULL TOOL OUTPUT", Data: map[string]any{"status": "ok"}})
		u.renderClassic(engine.Event{Type: "user_steer", Content: "change direction", Data: map[string]any{"source": "user"}})
		u.renderClassic(engine.Event{Type: "parent_guidance", Content: "do it this way", Data: map[string]any{"source": "parent", "parent_agent": "manager"}})
		u.renderClassic(engine.Event{Type: "token", Content: "hello", Data: map[string]any{"source": "assistant"}})
	})
	for _, want := range []string{"[tool] echo", "[you · steering] change direction", "[parent · manager] do it this way", "[agent] hello"} {
		if !strings.Contains(got, want) {
			t.Fatalf("classic output missing %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "FULL TOOL OUTPUT") {
		t.Fatalf("full tool output must stay collapsed until requested:\n%s", got)
	}
	if u.lastOutput != "FULL TOOL OUTPUT" || u.lastOutTitle != "tool echo" {
		t.Fatalf("captured output = %q title=%q", u.lastOutput, u.lastOutTitle)
	}
	shown := captureStdoutTUI(t, func() { u.slash("output") })
	if !strings.Contains(shown, "FULL TOOL OUTPUT") || !strings.Contains(shown, "end output") {
		t.Fatalf("/output did not expand the stored output:\n%s", shown)
	}
}

func TestFullscreenDetailShortcutAndSteerEvents(t *testing.T) {
	u := &UI{}
	s := &fsState{ui: u, log: []string{"chat line"}}
	u.render = func(engine.Event) {}
	s.bindRender()
	u.render(engine.Event{Type: "tool_end", Tool: "grep", Content: "match one\nmatch two", Data: map[string]any{"status": "ok"}})
	u.render(engine.Event{Type: "user_steer", Content: "steer me", Data: map[string]any{"source": "user"}})
	u.render(engine.Event{Type: "parent_guidance", Content: "guidance", Data: map[string]any{"source": "parent", "parent_agent": "boss"}})
	joined := strings.Join(s.log, "\n")
	for _, want := range []string{"[tool] grep", "[you · steering] steer me", "[parent · boss] guidance"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("fullscreen log missing %q:\n%s", want, joined)
		}
	}
	if strings.Contains(joined, "Ctrl+E output") {
		t.Fatal("tool rows must not repeat the footer shortcut")
	}
	s.keyByte(5)
	if !s.detailOpen {
		t.Fatal("Ctrl+E did not open the output overlay")
	}
	frame := strings.Join(s.chatLines(80, 10), "\n")
	if !strings.Contains(frame, "match two") || !strings.Contains(frame, "Ctrl+E to close") {
		t.Fatalf("overlay missing tool output:\n%s", frame)
	}
	s.keyByte(5)
	if s.detailOpen {
		t.Fatal("second Ctrl+E did not close the output overlay")
	}
	if frame := strings.Join(s.chatLines(80, 10), "\n"); !strings.Contains(frame, "chat line") || strings.Contains(frame, "match two") {
		t.Fatalf("normal chat did not return:\n%s", frame)
	}
}

func TestCompanyAttributionInlineTypingAndDetail(t *testing.T) {
	n := &engine.CompanyNode{Name: "Analyst", Provider: "p", Model: "m", Status: "done"}
	st := engine.CompanyState{ID: "co", Task: "research", Root: "root", Nodes: map[string]*engine.CompanyNode{"root": n}}
	feed := map[string][]engine.ChatLine{
		"root": {
			{Kind: "user", Text: "original brief", Author: "user", Source: "user"},
			{Kind: "reply", Text: "agent reply", Author: "Analyst", Source: "assistant"},
			{Kind: "tool", Text: "→ tool output", Author: "grep", Source: "tool", Detail: "FULL DETAIL TEXT"},
			{Kind: "parent", Text: "manager guidance", Author: "CEO", Source: "parent"},
			{Kind: "steer", Text: "live correction", Author: "Analyst", Source: "assistant"},
		},
	}
	cv := &companyView{live: &engine.Company{}, st: st, chatFeed: feed, tabs: []string{"root"}, width: 100, rows: 24}
	lines := strings.Join(cv.chatLinesFor("root", 90, 20, 0), "\n")
	for _, want := range []string{"[user · steering] original brief", "[agent · Analyst] agent reply", "[tool · grep]", "[parent · CEO] manager guidance", "[agent · steering · Analyst] live correction"} {
		if !strings.Contains(lines, want) {
			t.Fatalf("company chat missing %q:\n%s", want, lines)
		}
	}
	cv.toggleDetail()
	if !cv.detailOpen || !cv.picker.open {
		t.Fatalf("output picker did not open: open=%v picker=%v", cv.detailOpen, cv.picker.open)
	}
	picked := strings.Join(cv.picker.lines(90, 20, cv.pal), "\n")
	if !strings.Contains(picked, "live correction") || !strings.Contains(picked, "5/5") {
		t.Fatalf("picker missing newest message or position:\n%s", picked)
	}
	cv.escape("A")
	// newest is steer (5/5); parent is 4/5; the tool output detail is 3/5
	cv.escape("A")
	picked = strings.Join(cv.picker.lines(90, 20, cv.pal), "\n")
	if !strings.Contains(picked, "FULL DETAIL TEXT") || !strings.Contains(picked, "3/5") {
		t.Fatalf("picker up did not reveal tool output:\n%s", picked)
	}
	cv.keyByte(5)
	if cv.detailOpen || cv.picker.open {
		t.Fatalf("Ctrl+E did not close the picker: open=%v picker=%v", cv.detailOpen, cv.picker.open)
	}

	output := make([]string, 12)
	for i := range output {
		output[i] = fmt.Sprintf("output line %02d", i+1)
	}
	cv.chatFeed["root"] = append(cv.chatFeed["root"], engine.ChatLine{Kind: "tool", Text: "→ long output", Author: "build", Detail: strings.Join(output, "\n")})
	cv.toggleDetail()
	frame := strings.Join(cv.picker.lines(90, 12, cv.pal), "\n")
	if !strings.Contains(frame, "output line 01") || strings.Contains(frame, "output line 12") {
		t.Fatalf("picker should window long output at the top:\n%s", frame)
	}
	cv.escape("6~")
	frame = strings.Join(cv.picker.lines(90, 12, cv.pal), "\n")
	if !strings.Contains(frame, "output line 12") {
		t.Fatalf("PageDown did not scroll the full output:\n%s", frame)
	}
	cv.keyByte(3)
	if cv.picker.open {
		t.Fatal("Ctrl+C did not leave the picker")
	}

	// The picker must stay inside the focused half of a split, not cover the
	// neighbouring pane, and a narrow terminal keeps both split panes usable.
	cv.chatFeed["b"] = []engine.ChatLine{{Kind: "reply", Text: "SECOND PANE TEXT", Author: "Beta"}}
	cv.st.Nodes["b"] = &engine.CompanyNode{Name: "Beta", Status: "done"}
	cv.tabs = []string{"graph", "root", "b"}
	cv.active, cv.paneB, cv.split, cv.focus = 1, 2, true, 0
	cv.toggleDetail()
	body := strings.Join(cv.bodyLines(88, 18), "\n")
	if !strings.Contains(body, "outputs") || !strings.Contains(body, "SECOND PANE TEXT") {
		t.Fatalf("split picker leaked outside its pane:\n%s", body)
	}
	narrow := strings.Join(cv.splitLines(30, 12), "\n")
	if !strings.Contains(narrow, "outputs") || !strings.Contains(narrow, "SECOND PANE") || !strings.Contains(narrow, "────") {
		t.Fatalf("narrow split did not keep both panes:\n%s", narrow)
	}
	cv.picker.close()
	cv.split = false
	cv.width, cv.rows = 24, 7
	if got := cv.renderMini(23); !strings.Contains(got, "nexuscode") || !strings.Contains(got, "live correction") {
		t.Fatalf("narrow terminal render is empty or unreadable: %q", got)
	}

	cv.beginTyping("root")
	cv.keyByte('h')
	cv.keyByte('i')
	cv.keyByte(127)
	if got := string(cv.input); got != "h" {
		t.Fatalf("typing input = %q", got)
	}
	cv.keyByte(27)
	if cv.typing || len(cv.input) != 0 {
		t.Fatalf("Esc did not cancel typing: typing=%v input=%q", cv.typing, string(cv.input))
	}
	cv.beginTyping("all")
	cv.typing = false
	if cv.typingTo != "all" {
		t.Fatalf("broadcast target = %q", cv.typingTo)
	}
}
