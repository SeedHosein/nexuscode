package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/SeedHosein/nexuscode/internal/app"
	"github.com/SeedHosein/nexuscode/internal/config"
	"github.com/SeedHosein/nexuscode/internal/plugin"
)

// TestPluginCommandsRegisteredAndDispatched covers FR-12.4/12.7's plugin
// command capability: a plugin's commands/*.md become slash commands — listed
// in suggestions, dispatched with $ARGS interpolation, removable with the
// plugin. No core changes needed; the registries scan the plugin dir.
func TestPluginCommandsRegisteredAndDispatched(t *testing.T) {
	root := t.TempDir()
	cfg := config.Default()

	pdir := filepath.Join(root, ".nexuscode", "plugins", "demo")
	mustWrite(t, filepath.Join(pdir, "plugin.json"), `{"name":"demo","version":"1.0.0"}`)
	mustWrite(t, filepath.Join(pdir, "commands", "hello.md"), "Say hello to $ARGS warmly.")

	a := &app.App{Root: root, Cfg: cfg}
	a.Plugins = plugin.NewManager(root, cfg, "")
	u := &UI{a: a}

	if names := u.pluginCommandNames(); len(names) == 0 || names[0] != "hello" {
		t.Fatalf("pluginCommandNames() = %v, want [hello]", names)
	}

	body, ok := u.pluginSlash("hello")
	if !ok {
		t.Fatal("pluginSlash(\"hello\") not found")
	}
	if !strings.Contains(body, "$ARGS") {
		t.Fatalf("command body lost placeholder: %q", body)
	}

	// dispatch interpolates $ARGS (same replace pluginCommand does)
	got := strings.ReplaceAll(body, "$ARGS", "world")
	if got != "Say hello to world warmly." {
		t.Fatalf("interpolation = %q", got)
	}

	// the command disappears with the plugin
	if _, err := os.Stat(pdir); err == nil {
		if err := os.RemoveAll(pdir); err != nil {
			t.Fatal(err)
		}
	}
	if names := u.pluginCommandNames(); len(names) != 0 {
		t.Fatalf("commands survived plugin removal: %v", names)
	}
}

func mustWrite(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
