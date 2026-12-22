package tui

import (
	"github.com/SeedHosein/nexuscode/internal/session"
	"os"
	"strings"
	"testing"
)

func TestFitLeftRightRequiresGap(t *testing.T) {
	if got := fitLeftRight("tokens 0", "plain", 13); strings.Contains(got, "0plain") {
		t.Fatalf("footer fragments collided: %q", got)
	}
}

func TestNarrowRenderCollapsesSidebarAndRestoresOnWiden(t *testing.T) {
	f, err := os.CreateTemp(t.TempDir(), "frame")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	old := os.Stdout
	os.Stdout = f
	defer func() { os.Stdout = old }()
	s := &fsState{ui: &UI{sess: &session.Session{}}, sidebar: true, panel: 2, width: 55, height: 20}
	s.render()
	if s.lastSideW != 0 {
		t.Fatalf("narrow sidebar consumes %d columns", s.lastSideW)
	}
	s.width = 110
	s.render()
	if s.lastSideW == 0 {
		t.Fatal("sidebar preference lost after widening")
	}
}

func TestWrapIndentedWideTokenMakesProgress(t *testing.T) {
	if got := wrap(" 界界", 2); got != "界\n界" {
		t.Fatalf("wrap = %q", got)
	}
}

func TestWrapKeepsHelpWordsAndIndent(t *testing.T) {
	got := wrap("  Tab focus and history", 20)
	want := "  Tab focus and\n  history"
	if got != want {
		t.Fatalf("wrap = %q, want %q", got, want)
	}
	for _, line := range strings.Split(wrap("界界界 history", 6), "\n") {
		if visibleLen(line) > 6 {
			t.Fatalf("wide row overflow: %q", line)
		}
	}
}
