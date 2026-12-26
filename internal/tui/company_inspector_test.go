package tui

import (
	"strings"
	"testing"
)

func TestCompanyInspector(t *testing.T) {
	cv := companyFixture()
	cv.active = 0
	cv.graphSel = 3
	cv.live = nil
	n := cv.st.Nodes["c"]
	n.Status = "failed"
	n.Err = "connection refused"
	n.Instruction = strings.Repeat("worker task ", 100)
	n.Tokens = 2100
	cv.st.Nodes["s"].Status = "stopped"
	cv.st.Nodes["a"].Status = "done"
	for _, want := range []string{"done 1", "failed 1", "stopped 1", "2.1k tok"} {
		if !strings.Contains(cv.headerStats(), want) {
			t.Error(want)
		}
	}
	tree := strings.Join(cv.graphLines(119, 16), "\n")
	for _, want := range []string{"└─", "├─", "connection refused"} {
		if !strings.Contains(tree, want) {
			t.Error(want)
		}
	}
	cv.key([]byte("\x1b[<0;105;3M"))
	if cv.activeTab() != companyGraphTab || cv.graphSel != 3 {
		t.Error("inspector opened another agent")
	}
	for _, off := range []int{0, 3} {
		chat := cv.chatLinesFor("c", 42, 4, off)
		if !strings.Contains(chat[0], "Pod") || off == 0 && !strings.Contains(strings.Join(chat, " "), n.Err) {
			t.Error(chat)
		}
	}
	n.Name = strings.Repeat("X", 60)
	if !strings.Contains(strings.Join(cv.graphLines(45, 12), " "), "failed") {
		t.Error("lost status")
	}
	if !strings.Contains(strings.Join(cv.chatLinesFor("s", 45, 6, 0), " "), "No activity") {
		t.Error("empty brief")
	}
}
func TestCompanyCompactHeaderAndWords(t *testing.T) {
	cv := companyFixture()
	cv.active = 0
	cv.width = 75
	cv.st.Nodes["r"].Tokens = 9876
	cv.st.Nodes["b"].Status = "failed"
	cv.st.Nodes["c"].Status = "done"
	cv.st.Nodes["s"].Status = "stopped"
	if !strings.Contains(strings.Split(captureFrame(t, cv.render), "\r\n")[0], "Company") {
		t.Error("lost title")
	}
	cv.st.Nodes["r"].Instruction = "this description should wrap cleanly"
	if !strings.Contains(strings.Join(cv.graphInspector("r", 20, 12), "\n"), "this description\nshould wrap cleanly") {
		t.Error("word split")
	}
}
