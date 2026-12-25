package tui

import (
	"github.com/SeedHosein/nexuscode/internal/engine"
	"strings"
	"testing"
)

func companyFixture() *companyView {
	cv := &companyView{width: 120, rows: 24, tabs: []string{"graph", "r", "a"}, active: 1, live: &engine.Company{}, running: true}
	cv.st = engine.CompanyState{Root: "r", Order: []string{"r", "a", "b", "c", "s"}, Nodes: map[string]*engine.CompanyNode{"r": {Name: "Director", Status: "waiting"}, "a": {Name: "Team", Parent: "r", Status: "working"}, "b": {Name: "Sub-team", Parent: "a", Status: "working"}, "c": {Name: "Pod", Parent: "b"}, "s": {Name: "Sibling", Parent: "r"}}}
	cv.graphRows = buildGraphRows(&cv.st)
	return cv
}
func TestCompanyUIFocus(t *testing.T) {
	cv := companyFixture()
	cv.key([]byte("\x13iONE\x06"))
	if !cv.split || cv.currentTarget() != "a" || len(cv.input) > 0 {
		t.Fatal("split focus/draft")
	}
	cv.key([]byte("iTWO\x06"))
	if string(cv.input) != "ONE" {
		t.Fatal("lost draft")
	}
	cv.keyByte(23)
	if cv.currentTarget() != "a" || string(cv.input) != "TWO" || !cv.running {
		t.Fatal("close changed sibling")
	}
	cv.key([]byte("\x1bg\x17\r"))
	if cv.tabs[0] != "graph" || cv.currentTarget() != "r" || string(cv.input) != "ONE" {
		t.Fatal("reopen", cv.tabs, string(cv.input))
	}
}
func TestCompanyUIQuit(t *testing.T) {
	cv := companyFixture()
	cv.keyByte('q')
	if cv.quit || !strings.Contains(captureFrame(t, cv.render), "Quit") {
		t.Fatal("missing confirmation")
	}
	cv.key([]byte("n\x11y"))
	if !cv.quit {
		t.Fatal("confirm")
	}
}
func TestCompanyUIActions(t *testing.T) {
	cv := companyFixture()
	cv.perms = []engine.PermRequest{{ID: "p", Node: "b", Agent: "Sub-team", Op: "write", Target: "test", CanRemember: true}}
	cv.tabs = append(cv.tabs, "b")
	cv.pal.on = true
	for _, view := range []string{cv.tabBar(110), strings.Join(cv.graphLines(100, 15), " ")} {
		for _, want := range []string{"\x1b[32m▶", "\x1b[33m◇", "\x1b[35m!"} {
			if !strings.Contains(view, want) {
				t.Errorf("missing %s in %q", want, view)
			}
		}
	}
	cv.pal.on = false
	cv.key([]byte("\x13\x06\x02"))
	frame := captureFrame(t, cv.render)
	for _, v := range []string{"A: Director", "B: Sub-team", "approve", "deny", "Always Allow"} {
		if strings.Count(frame, v) != 1 {
			t.Errorf("missing/duplicate %s", v)
		}
	}
	cv.keyByte(2)
	if cv.currentTarget() != "b" {
		t.Fatal("sidebar restore")
	}
	cv.keyByte('g')
	cv.key([]byte("\x1b[B\x1b[B\x1b[B"))
	if cv.currentTarget() != "c" {
		t.Fatal("B graph navigation")
	}
	cv.key([]byte("bhello\r"))
	if !strings.Contains(captureFrame(t, cv.render), "Broadcast") {
		t.Fatal("unconfirmed broadcast")
	}
}
func TestCompanyUIStableSelection(t *testing.T) {
	cv := companyFixture()
	cv.active = 0
	cv.graphSel = 4
	cv.st.Nodes["n"] = &engine.CompanyNode{Parent: "a"}
	cv.st.Order = append(cv.st.Order, "n")
	cv.refresh(cv.st)
	if cv.currentTarget() != "s" {
		t.Error("refresh retargeted graph")
	}
	cv.key([]byte("\x1b[200~bmessage\rqy\x1b[201~"))
	if cv.typing || cv.quit || cv.confirm != "" {
		t.Error("paste ran commands")
	}
}
func TestCompanyUIMouse(t *testing.T) {
	cv := companyFixture()
	cv.keyByte(19)
	cv.mouseClick(80, 4)
	if cv.currentTarget() != "a" {
		t.Fatal("B focus")
	}
	cv.keyByte(2)
	cv.perms = []engine.PermRequest{{Node: "r", Agent: "Director", Target: strings.Repeat("long", 25)}, {Node: "a", Agent: "Team", Target: "next"}}
	frame := strings.Split(captureFrame(t, cv.render), "\r\n")
	for i, l := range frame {
		if strings.Contains(l, "next") {
			cv.mouseClick(100, i+1)
		}
	}
	if cv.currentTarget() != "a" {
		t.Fatal("wrapped sidebar")
	}
	cv.mouse(true, 110, 5)
	if cv.currentTarget() != "r" {
		t.Fatal("wheel")
	}
	cv.keyByte(27)
	cv.keyByte(17)
	cv.keyByte('n')
	if cv.quit || cv.currentTarget() != "a" {
		t.Fatal("quit cancelled")
	}
}
func TestCompanyUIStartupAndDraftSafety(t *testing.T) {
	cv := companyFixture()
	cv.active = 0
	cv.tabs = cv.tabs[:1]
	cv.refresh(cv.st)
	if len(cv.tabs) != 2 {
		t.Error("late root not opened")
	}
	cv.key([]byte("\x06iunsent\r"))
	if string(cv.input) != "unsent" {
		t.Error("rejected message discarded")
	}
	cv.keyByte(27)
	cv.keyByte(3)
	if cv.quit || !cv.running || !strings.Contains(captureFrame(t, cv.render), "unknown company node") {
		t.Error("stop failure hidden or terminated company")
	}
}
func TestCompanyUIOutputHints(t *testing.T) {
	cv := companyFixture()
	cv.chatFeed = map[string][]engine.ChatLine{"r": {{Kind: "reply", Text: "result"}}}
	cv.keyByte(5)
	if strings.Count(captureFrame(t, cv.render), "Ctrl+E") != 1 {
		t.Error("duplicate output hints")
	}
}
func TestCompanyUIQuitPickerAndCompactActions(t *testing.T) {
	cv := companyFixture()
	cv.picker.show([]outputEntry{{Label: "x"}})
	cv.keyByte(17)
	if cv.confirm != "Quit" {
		t.Error("picker blocks quit")
	}
	cv.keyByte('n')
	if !cv.picker.open {
		t.Error("cancel lost picker")
	}
	cv.closePicker()
	cv.width = 38
	frame := captureFrame(t, cv.render)
	for _, label := range []string{"cast", "output", "split", "quit", "stop"} {
		if !strings.Contains(frame, label) {
			t.Error(label)
		}
	}
}

func TestCompanyUIRepairAfterLiveOutput(t *testing.T) {
	cv := companyFixture()
	cv.width, cv.rows, cv.active = 130, 32, 0
	captureFrame(t, cv.render)
	cv.st.Nodes["r"].Status = "failed"
	cv.st.Done = true
	cv.running = false
	// Classic event output can scroll the whole alternate screen, including
	// apparently unchanged blank rows and the shortcut strip.
	frame := captureFrame(t, cv.render)
	if !strings.Contains(frame, "Enter open") || strings.Contains(frame, "\x1b[2J") {
		t.Fatalf("missing in-place repair: %q", frame)
	}
	if got := captureFrame(t, cv.render); got != "" {
		t.Fatal("idle paint")
	}
	cv.keyByte(13)
	if got := captureFrame(t, cv.render); !strings.Contains(got, "Ctrl+W close") || strings.Contains(got, "Enter open") {
		t.Fatal("wrong shortcuts")
	}
}

func TestCompanyUIMultilineFields(t *testing.T) {
	cv := companyFixture()
	cv.st.Nodes["r"].Name = "A\r\nB	C"
	cv.log = []string{"err\nnext"}
	frame := captureFrame(t, cv.render)
	lines := strings.Split(frame, "\r\n")
	if len(lines) != cv.rows {
		t.Fatalf("%d physical rows", len(lines))
	}
	for _, line := range lines {
		if strings.ContainsAny(line, "\r\n	") || visibleLen(line) >= cv.width {
			t.Fatalf("bad row: %q", line)
		}
	}
}
