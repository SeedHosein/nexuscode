package tui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/SeedHosein/nexuscode/internal/engine"
	"github.com/SeedHosein/nexuscode/internal/session"
)

func TestFullscreenShortFrameFitsWithCursorOnInput(t *testing.T) {
	for _, height := range []int{5, 6, 7, 8, 24} {
		for _, width := range []int{20, 80} {
			t.Run(fmt.Sprintf("%dx%d", width, height), func(t *testing.T) {
				s := &fsState{ui: &UI{sess: &session.Session{Name: "Short"}}, width: width, height: height, input: []rune("editing"), log: []string{"transcript"}}
				frame := captureFrame(t, s.render)
				lines := strings.Split(frame, "\r\n")
				if len(lines) != height {
					t.Fatalf("frame emits %d rows into height %d", len(lines), height)
				}
				if !strings.Contains(lines[height-2], "› editing") {
					t.Fatalf("cursor row %d is not input: %q", height-1, lines[height-2])
				}
				cursor := fmt.Sprintf("\x1b[%d;%dH\x1b[?25h", height-1, visibleLen(" › editing")+1)
				if !strings.HasSuffix(frame, cursor) {
					t.Fatalf("missing valid input cursor %q", cursor)
				}
				for _, line := range lines {
					if visibleLen(line) >= width {
						t.Fatalf("line wraps at width %d: %q", width, line)
					}
				}
				if !strings.Contains(frame, "transcript") {
					t.Fatal("short layout lost transcript")
				}
			})
		}
	}
}

func TestCompanyClickUsesRenderedGraphRow(t *testing.T) {
	for _, selected := range []int{0, 15, 29} {
		t.Run(fmt.Sprint(selected), func(t *testing.T) {
			cv := &companyView{width: 100, rows: 24, tabs: []string{companyGraphTab}, graphSel: selected, log: []string{"history notice", "second notice"}, st: engine.CompanyState{Nodes: map[string]*engine.CompanyNode{}}}
			for i := 0; i < 30; i++ {
				id := fmt.Sprintf("node-%02d", i)
				cv.graphRows = append(cv.graphRows, graphRow{id: id})
				cv.st.Nodes[id] = &engine.CompanyNode{Name: id, Status: "done"}
			}
			frame := strings.Split(captureFrame(t, cv.render), "\r\n")
			for row, line := range frame {
				if !strings.Contains(strings.SplitN(line, "│", 2)[0], fmt.Sprintf("node-%02d", selected)) {
					continue
				}
				cv.key([]byte(fmt.Sprintf("\x1b[<0;5;%dM", row+1)))
				if cv.activeTab() != fmt.Sprintf("node-%02d", selected) {
					t.Fatalf("displayed node %d on screen row %d opened %s", selected, row+1, cv.activeTab())
				}
				return
			}
			t.Fatal("selected node not rendered")
		})
	}
}

func TestCompanyClickIgnoresNonNodeRows(t *testing.T) {
	cv := &companyView{width: 100, rows: 24, tabs: []string{companyGraphTab}, log: []string{"first notice", "second notice"}, st: engine.CompanyState{Nodes: map[string]*engine.CompanyNode{"a": {Name: "agent-a"}, "b": {Name: "agent-b"}}}, graphRows: []graphRow{{id: "a"}, {id: "b"}}}
	frame := strings.Split(captureFrame(t, cv.render), "\r\n")
	for row := 2; row < len(frame); row++ {
		if strings.Contains(frame[row], "agent-") {
			continue
		}
		cv.mouseClick(5, row+1)
		if cv.activeTab() != companyGraphTab {
			t.Fatalf("non-node row %d opened %s", row+1, cv.activeTab())
		}
	}
}
