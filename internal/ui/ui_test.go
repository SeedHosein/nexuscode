package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func testManager(t *testing.T) *Manager {
	t.Helper()
	root := t.TempDir()
	desktop := t.TempDir() // NEXUSCODE_DESKTOP_DIR override keeps launchers in the sandbox
	return &Manager{Root: root, Bin: "/usr/local/bin/nexuscode", DesktopDir: desktop, Version: "1.6.0"}
}

func TestInstallWebAndGUI(t *testing.T) {
	m := testManager(t)
	if _, ok := m.State(Web); ok {
		t.Fatal("web must start uninstalled")
	}
	in, err := m.Install(Web)
	if err != nil {
		t.Fatal(err)
	}
	if in.Entry != "/usr/local/bin/nexuscode web" || in.Kind != Web || in.Scope != "project" {
		t.Fatalf("install marker: %+v", in)
	}
	// SPA asset written and served by serve (FR-15.4 + installui web)
	asset := filepath.Join(m.Root, ".nexuscode", "ui", "web", "index.html")
	b, err := os.ReadFile(asset)
	if err != nil || !strings.Contains(string(b), "nexuscode dashboard") {
		t.Fatalf("web asset: %v", err)
	}
	if got := m.AssetsIndex(Web); got != asset {
		t.Fatalf("AssetsIndex: %q", got)
	}
	// launcher generated in the (overridden) desktop dir
	launcher := m.launcherPath(Web)
	if _, err := os.Stat(launcher); err != nil {
		t.Fatalf("launcher missing: %v", err)
	}

	if _, err := m.Install(GUI); err != nil {
		t.Fatal(err)
	}
	if _, ok := m.State(GUI); !ok {
		t.Fatal("gui marker missing")
	}
	// installing twice refreshes without error (idempotent upgrade)
	if _, err := m.Install(Web); err != nil {
		t.Fatalf("reinstall: %v", err)
	}
}

func TestUninstallLeavesNoTrace(t *testing.T) {
	m := testManager(t)
	m.Install(GUI)
	launcher := m.launcherPath(GUI)
	if err := m.Uninstall(GUI); err != nil {
		t.Fatal(err)
	}
	if _, ok := m.State(GUI); ok {
		t.Fatal("marker must be removed")
	}
	if _, err := os.Stat(filepath.Join(m.Root, ".nexuscode", "ui", "gui")); !os.IsNotExist(err) {
		t.Fatal("assets must be removed")
	}
	if _, err := os.Stat(launcher); !os.IsNotExist(err) {
		t.Fatal("desktop launcher must be removed (no trace left)")
	}
	if err := m.Uninstall(GUI); err == nil {
		t.Fatal("uninstalling an absent UI must error with the install hint")
	}
}

func TestKindValidation(t *testing.T) {
	if _, err := testManager(t).Install("gtk"); err == nil {
		t.Fatal("unknown kind must be rejected")
	}
	if !ValidKind("web") || !ValidKind("gui") || ValidKind("tui") {
		t.Fatal("tui/fullscreen are built-in defaults, not installable kinds")
	}
	kinds, err := KindList([]string{"web", "GUI"})
	if err != nil || len(kinds) != 2 || kinds[1] != GUI {
		t.Fatalf("KindList: %v %v", kinds, err)
	}
	if _, err := KindList(nil); err == nil {
		t.Fatal("empty kind list must error")
	}
	if _, err := KindList([]string{"emacs"}); err == nil || !strings.Contains(err.Error(), "built-in defaults") {
		t.Fatalf("error must point out the built-in defaults: %v", err)
	}
}

func TestStatusShowsFourSurfaces(t *testing.T) {
	m := testManager(t)
	s := m.Status()
	for _, want := range []string{"tui", "fullscreen", "web", "gui", "built-in default", "not installed", "installui"} {
		if !strings.Contains(s, want) {
			t.Fatalf("status missing %q:\n%s", want, s)
		}
	}
	m.Install(Web)
	if !strings.Contains(m.Status(), "installed  v1.6.0") {
		t.Fatalf("installed row missing:\n%s", m.Status())
	}
}

func TestWebIndexIsSelfContained(t *testing.T) {
	// the embedded dashboard must be usable as the installui web asset
	if !strings.Contains(WebIndex, "/api/run") || !strings.Contains(WebIndex, "viewport") {
		t.Fatal("embedded SPA missing the API wiring or responsive viewport")
	}
}
