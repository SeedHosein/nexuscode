package tui

import "testing"

func TestSlashEffort(t *testing.T) {
	u := &UI{}
	if got := u.slash("effort high"); got != actionNone || u.effort != "high" {
		t.Fatalf("set effort: action=%d effort=%q", got, u.effort)
	}
	if got := u.slash("effort"); got != actionNone || u.effort != "high" {
		t.Fatalf("show effort changed it: %d %q", got, u.effort)
	}
	if got := u.slash("effort default"); got != actionNone || u.effort != "" {
		t.Fatalf("reset effort: %d %q", got, u.effort)
	}
	if got := u.slash("effort turbo"); got != actionNone || u.effort != "" {
		t.Fatalf("invalid effort should be ignored: %d %q", got, u.effort)
	}
}
