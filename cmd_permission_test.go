package main

import (
	"bufio"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/SeedHosein/nexuscode/internal/permission"
)

func TestCLIPermissionPrompt(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	for _, tc := range []struct {
		name       string
		flags      runFlags
		tty, allow bool
	}{
		{"terminal", runFlags{}, true, true},
		{"pipe", runFlags{}, false, false},
		{"json", runFlags{jsonOut: true}, true, false},
		{"stream", runFlags{streamJSON: true}, true, false},
		{"yes", runFlags{autoYes: true}, true, false},
	} {
		var out bytes.Buffer
		p := permission.New("default")
		p.AskFn = tc.flags.permissionAsk(tc.tty, bufio.NewReader(strings.NewReader("a\n")), &out)
		if p.Prompt("bash", "pwd", tc.name, true) != tc.allow || permission.Saved(tc.name) != tc.allow || strings.Contains(out.String(), "Always Allow") != tc.allow {
			t.Error(tc.name)
		}
	}
}

func TestCLIAlwaysAllowSaveFailure(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("AppData", dir)
	config, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(config, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(config, "nexuscode"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	p := permission.New("default")
	p.AskFn = (&runFlags{}).permissionAsk(true, bufio.NewReader(strings.NewReader("always\n")), &out)
	if p.Prompt("bash", "pwd", "blocked", true) || !strings.Contains(out.String(), "Always Allow") {
		t.Fatal("save failure must deny an eligible request")
	}
}
