package ui

import (
	"os"
	"strings"
	"testing"
)

func TestGUILauncherUsesSupportedArguments(t *testing.T) {
	m := testManager(t)
	in, err := m.Install(GUI)
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(in.Launcher)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "--open") {
		t.Fatalf("GUI does not support --open: %s", b)
	}
}
