package tui

import (
	"strings"
	"testing"

	"github.com/SeedHosein/nexuscode/internal/engine"
)

func TestCompanyRecoveryDisplay(t *testing.T) {
	cv := companyFixture()
	cv.running = false
	cv.st.Done = true
	n := cv.st.Nodes["r"]
	n.Status = "paused"
	n.Err = "empty response; recovery paused"
	cv.chatFeed = map[string][]engine.ChatLine{"r": {{Kind: "note", Text: "recovery: retrying"}}}
	icon, label := cv.status("r")
	header := cv.headerStats()
	chat := strings.Join(cv.chatLinesFor("r", 100, 20, 0), " ")
	inspector := strings.Join(cv.graphInspector("r", 60, 20), " ")
	if icon != "⏸" || label != "paused" || !strings.Contains(header, "paused 1") || strings.Contains(header, "finished") || !strings.Contains(cv.runningStats(), "resume") || !strings.Contains(chat, "recovery: retrying") || strings.Contains(chat, "✗ error") || !strings.Contains(inspector, "RECOVERY") {
		t.Fatal(icon, label, header, cv.runningStats(), chat, inspector)
	}
}
