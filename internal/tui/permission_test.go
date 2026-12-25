package tui

import (
	"bufio"
	"context"
	"strings"
	"testing"

	"github.com/SeedHosein/nexuscode/internal/engine"
	"github.com/SeedHosein/nexuscode/internal/permission"
)

func TestAlwaysAllowClassic(t *testing.T) {
	w := testWorkspace(t)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	u := w.active.ui
	p := permission.New("default")
	p.AskFn = u.ask
	for _, tc := range []struct {
		line                  string
		eligible, allow, save bool
	}{
		{"y\n", true, true, false},
		{"a\n", false, false, false},
		{"always", true, false, false},
		{"always\n", true, true, true},
	} {
		u.reader = bufio.NewReader(strings.NewReader(tc.line))
		if p.Prompt("bash", "pwd", tc.line, tc.eligible) != tc.allow || permission.Saved(tc.line) != tc.save {
			t.Errorf("unexpected decision: %+v", tc)
		}
	}
}

func TestAlwaysAllowFullscreen(t *testing.T) {
	w := testWorkspace(t)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	s := w.active
	p := permission.New("default")
	p.AskFn = func(op, target string) bool { return s.ask(context.Background(), op, target) }
	for _, eligible := range []bool{false, true} {
		done := make(chan bool, 1)
		go func() { done <- p.Prompt("bash", "pwd", "scope", eligible) }()
		pumpFS(t, w, func() bool { return s.pending != nil })
		if strings.Contains(captureFrame(t, s.render), "Always Allow") != eligible {
			t.Fatal("wrong choices")
		}
		s.keyByte('a')
		if !eligible {
			if s.pending == nil {
				t.Fatal("accepted hidden shortcut")
			}
			s.keyByte('n')
		}
		if s.pending != nil || <-done != eligible || permission.Saved("scope") != eligible {
			t.Fatal("incorrect decision")
		}
	}
}

func TestAlwaysAllowCompany(t *testing.T) {
	cv := companyView{focus: 2, perms: []engine.PermRequest{{}, {CanRemember: true}}}
	for i := range cv.perms {
		cv.sideSel = i
		found := false
		for _, a := range cv.actions() {
			if a.key == 'l' {
				found = true
			}
		}
		if found != (i == 1) {
			t.Fatal("wrong choices for request", i)
		}
	}
}
