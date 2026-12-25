package tools

import (
	"context"
	"runtime"
	"strings"
	"testing"
)

func TestUnavailableSandbox(t *testing.T) {
	env := &Env{Root: t.TempDir(), Sandbox: SandboxCfg{Enabled: true, Profile: "unknown"}}
	if _, err := (bashTool{env}).Exec(context.Background(), map[string]any{"command": "echo test"}, nil); err == nil {
		t.Fatal("expected unavailable sandbox error")
	}
}
func TestCommandEnvironment(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX syntax")
	}
	t.Setenv("NEXUS_TEST_PRIVATE", "synthetic")
	out, err := (bashTool{&Env{Root: t.TempDir()}}).Exec(context.Background(), map[string]any{"command": `printf '%s' "${NEXUS_TEST_PRIVATE:-absent}"`}, nil)
	if err != nil || strings.TrimSpace(out) != "absent" {
		t.Fatal("unexpected inherited variable")
	}
}
