package tui

import (
	"io"
	"os"
	"strings"
	"testing"

	"github.com/SeedHosein/nexuscode/internal/app"
	"github.com/SeedHosein/nexuscode/internal/config"
	"github.com/SeedHosein/nexuscode/internal/engine"
	"github.com/SeedHosein/nexuscode/internal/session"
)

func captureFrame(t *testing.T, render func()) string {
	t.Helper()
	f, err := os.CreateTemp(t.TempDir(), "frame")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	old := os.Stdout
	os.Stdout = f
	defer func() { os.Stdout = old }()
	render()
	if _, err := f.Seek(0, 0); err != nil {
		t.Fatal(err)
	}
	b, err := io.ReadAll(f)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestFullscreenWorkspaceHierarchy(t *testing.T) {
	for _, width := range []int{42, 100, 160} {
		s := &fsState{ui: &UI{sess: &session.Session{Name: "Review", ID: "test"}, provider: "local", model: "test-model", mode: "ask"}, width: width, height: 24}
		frame := captureFrame(t, s.render)
		for _, want := range []string{" n ", "Conversation", "test-model", "Enter send", "↑/↓ history"} {
			if !strings.Contains(frame, want) {
				t.Errorf("width %d missing %q: %s", width, want, frame)
			}
		}
		if strings.Contains(frame, "┌") || strings.Contains(frame, "└") {
			t.Error("workspace should not be enclosed in a box")
		}
	}
}

func TestCompanyGraphKeepsSelectedNodeVisible(t *testing.T) {
	cv := &companyView{st: engine.CompanyState{Nodes: map[string]*engine.CompanyNode{}}, graphSel: 0}
	for i := 0; i < 30; i++ {
		id := string(rune('a' + i))
		cv.graphRows = append(cv.graphRows, graphRow{id: id})
		cv.st.Nodes[id] = &engine.CompanyNode{Name: "agent-" + id, Status: "done"}
	}
	got := strings.Join(cv.graphLines(80, 8), "\n")
	if !strings.Contains(got, "agent-a") {
		t.Fatalf("selected first node lost above viewport: %s", got)
	}
	cv.graphSel = 29
	got = strings.Join(cv.graphLines(80, 8), "\n")
	if !strings.Contains(got, "agent-~") {
		t.Fatalf("selected last node lost: %s", got)
	}
}
func TestCompanyNarrowSplitKeepsBothPanesReadable(t *testing.T) {
	cv := &companyView{split: true, focus: 1, active: 1, paneB: 2, tabs: []string{"graph", "a", "b"}, st: engine.CompanyState{Nodes: map[string]*engine.CompanyNode{"a": {Name: "Alpha", Summary: "left"}, "b": {Name: "Beta", Summary: "right"}}}}
	got := strings.Join(cv.bodyLines(40, 12), "\n")
	if !strings.Contains(got, "left") || !strings.Contains(got, "right") {
		t.Fatalf("narrow split must keep both panes: %s", got)
	}
	stacked := strings.Join(cv.bodyLines(30, 12), "\n")
	if !strings.Contains(stacked, "left") || !strings.Contains(stacked, "right") || !strings.Contains(stacked, "────") {
		t.Fatalf("very narrow split should stack both panes: %s", stacked)
	}
}

func TestRouteLabel(t *testing.T) {
	ui := &UI{a: &app.App{Cfg: config.Default()}, provider: "openai"}
	if ui.routeLabel() != "https://api.openai.com · openai/gpt-4o-mini" {
		t.Fatal("missing default route")
	}
	ui.model = "anthropic/alternate"
	if ui.routeLabel() != "https://api.anthropic.com · anthropic/alternate" {
		t.Fatal("wrong override route")
	}
}
func TestClassicBannerGroupsIdentityContextAndHints(t *testing.T) {
	u := &UI{sess: &session.Session{ID: "local", Name: "Review"}, model: "test-model", provider: "mock", mode: "ask"}
	got := captureFrame(t, u.banner)
	for _, want := range []string{" n ", "Session  ", "Model    ", "/help", "↑/↓ history"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %s", want, got)
		}
	}
}
func TestCompanyFrameHasQuietHierarchy(t *testing.T) {
	cv := &companyView{width: 100, rows: 24, tabs: []string{"graph"}, st: engine.CompanyState{ID: "saved-review", Task: "Review changes"}}
	got := captureFrame(t, cv.render)
	for _, want := range []string{" n ", "Company", "read-only", "Tab tabs", "q back"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %s", want, got)
		}
	}
	if strings.Contains(got, "│") {
		t.Error("single company pane should have no enclosing border")
	}
}
func TestCompletionRemainsVisibleAfterLongTranscript(t *testing.T) {
	s := &fsState{ui: &UI{}, log: make([]string, 80), sugOpen: true, sugg: []slashCmd{{name: "model", desc: "choose model"}}}
	for i := range s.log {
		s.log[i] = "older transcript"
	}
	lines := s.chatLines(70, 10)
	if len(lines) > 10 {
		t.Fatalf("completion overflows viewport: %d rows", len(lines))
	}
	if !strings.Contains(strings.Join(lines, "\n"), "/model") {
		t.Fatal("completion hidden below transcript")
	}
}
func TestCompanySplitFitsAvailableWidth(t *testing.T) {
	cv := &companyView{tabs: []string{"a", "b"}, paneB: 1, st: engine.CompanyState{Nodes: map[string]*engine.CompanyNode{"a": {Name: "Alpha"}, "b": {Name: "Beta"}}}}
	for _, line := range cv.splitLines(116, 6) {
		if visibleLen(line) > 116 {
			t.Fatalf("split overflow: %d", visibleLen(line))
		}
	}
}
func TestMenuResponsiveSelectionAndContext(t *testing.T) {
	for _, size := range [][2]int{{28, 7}, {100, 20}} {
		lines := overlayMenu(nil, size[0], size[1], 7)
		joined := strings.Join(lines, "\n")
		if len(lines) != size[1] {
			t.Fatalf("menu occupies %d rows, want %d", len(lines), size[1])
		}
		if !strings.Contains(joined, "> stats") || !strings.Contains(joined, "Enter open") {
			t.Fatalf("selected item or action context lost: %q", joined)
		}
		for _, line := range lines {
			if visibleLen(line) > size[0] {
				t.Fatalf("menu exceeds width: %q", line)
			}
		}
	}
}
