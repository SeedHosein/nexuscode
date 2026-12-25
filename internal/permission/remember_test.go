package permission

import "testing"

func TestRememberExact(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	p := New("default")
	p.AskFn = Remember
	if Remember("bash", "pwd") {
		t.Fatal("not pending")
	}
	if !p.Prompt("bash", "pwd", "project A", true) || !Saved("project A") || Saved("project B") {
		t.Fatal("scope")
	}
	if CanRemember("bash", "pwd") || p.Prompt("bash", "pwd", "project B", false) {
		t.Fatal("not eligible")
	}
}
