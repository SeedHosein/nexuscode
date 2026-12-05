// Package ui implements the four-UI model: the classic TUI and the
// fullscreen TUI are built-in defaults, while the web UI and the desktop GUI
// are optional surfaces managed by `nexuscode installui|uninstallui web|gui`.
// Installation state lives in the portable .nexuscode/ui/ directory as plain
// JSON markers (C-6), alongside generated assets and platform launchers.
package ui

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// Kind identifies an installable UI surface.
type Kind string

// The two installable kinds; the two TUIs are built-in and always present.
const (
	Web Kind = "web"
	GUI Kind = "gui"
)

// ValidKind reports whether s names an installable UI kind.
func ValidKind(s string) bool {
	return Kind(s) == Web || Kind(s) == GUI
}

// Install is the persisted state marker for one UI.
type Install struct {
	Kind      Kind      `json:"kind"`
	Version   string    `json:"version"`
	Installed time.Time `json:"installed_at"`
	Entry     string    `json:"entry"`    // canonical launch command
	Launcher  string    `json:"launcher"` // generated desktop launcher path ("" if none)
	Scope     string    `json:"scope"`    // "project"
}

// Manager owns install/uninstall state under <root>/.nexuscode/ui.
type Manager struct {
	Root       string
	Bin        string // absolute path of the running binary
	DesktopDir string // override for the OS launcher directory (tests, NEXUSCODE_DESKTOP_DIR)
	Version    string
}

// NewManager builds the manager for a workspace.
func NewManager(root, bin, version string) *Manager {
	return &Manager{Root: root, Bin: bin, Version: version, DesktopDir: os.Getenv("NEXUSCODE_DESKTOP_DIR")}
}

func (m *Manager) stateDir() string { return filepath.Join(m.Root, ".nexuscode", "ui") }

func (m *Manager) statePath(kind Kind) string {
	return filepath.Join(m.stateDir(), string(kind)+".json")
}

func (m *Manager) assetsDir(kind Kind) string { return filepath.Join(m.stateDir(), string(kind)) }

// State reads the install marker for a kind.
func (m *Manager) State(kind Kind) (Install, bool) {
	b, err := os.ReadFile(m.statePath(kind))
	if err != nil {
		return Install{}, false
	}
	var in Install
	if json.Unmarshal(b, &in) != nil || in.Kind != kind {
		return Install{}, false
	}
	return in, true
}

// launcherName is the generated launcher file inside the desktop dir.
func (m *Manager) launcherName(kind Kind) string {
	switch runtime.GOOS {
	case "windows":
		return fmt.Sprintf("nexuscode-%s.bat", kind)
	case "darwin":
		return fmt.Sprintf("nexuscode-%s.command", kind)
	default:
		return fmt.Sprintf("nexuscode-%s.desktop", kind)
	}
}

// launcherPath resolves where the OS launcher lives (DesktopDir override first).
func (m *Manager) launcherPath(kind Kind) string {
	if m.DesktopDir != "" {
		return filepath.Join(m.DesktopDir, m.launcherName(kind))
	}
	switch runtime.GOOS {
	case "linux":
		home, _ := os.UserHomeDir()
		return filepath.Join(home, ".local", "share", "applications", m.launcherName(kind))
	case "darwin":
		home, _ := os.UserHomeDir()
		return filepath.Join(home, "Desktop", m.launcherName(kind))
	default: // windows: desktop
		home, _ := os.UserHomeDir()
		return filepath.Join(home, "Desktop", m.launcherName(kind))
	}
}

// Install sets up a UI: assets under .nexuscode/ui/<kind>/, a platform
// launcher, and the state marker. Installing twice refreshes the assets.
func (m *Manager) Install(kind Kind) (Install, error) {
	if !ValidKind(string(kind)) {
		return Install{}, fmt.Errorf("unknown UI kind %q (installable: web, gui)", kind)
	}
	if err := os.MkdirAll(m.assetsDir(kind), 0o755); err != nil {
		return Install{}, err
	}
	if kind == Web {
		// the editable SPA copy; serve prefers it over the embedded page
		if err := os.WriteFile(filepath.Join(m.assetsDir(Web), "index.html"), []byte(WebIndex), 0o644); err != nil {
			return Install{}, err
		}
	} else {
		hint := "# nexuscode GUI\n\nLaunch with: nexuscode gui\n\nRequires a Chromium-family browser (Chrome/Edge/Chromium/Brave/Vivaldi) for the native app window; falls back to the default browser. The backend is a local nexuscode serve instance with an isolated profile under .nexuscode.hiden/ui/gui-profile.\n"
		if err := os.WriteFile(filepath.Join(m.assetsDir(GUI), "README.md"), []byte(hint), 0o644); err != nil {
			return Install{}, err
		}
	}
	entry := "nexuscode " + string(kind)
	if m.Bin != "" {
		entry = m.Bin + " " + string(kind)
	}
	launcher := m.writeLauncher(kind)
	in := Install{Kind: kind, Version: m.Version, Installed: time.Now().UTC(), Entry: entry, Launcher: launcher, Scope: "project"}
	b, _ := json.MarshalIndent(in, "", "  ")
	if err := os.WriteFile(m.statePath(kind), b, 0o644); err != nil {
		return Install{}, err
	}
	return in, nil
}

// writeLauncher generates the platform launcher and returns its path ("" on skip).
func (m *Manager) writeLauncher(kind Kind) string {
	bin := m.Bin
	if bin == "" {
		bin = "nexuscode"
	}
	var body string
	switch runtime.GOOS {
	case "windows":
		body = fmt.Sprintf("@echo off\r\nstart \"\" \"%s\" %s --open\r\n", bin, kind)
	case "darwin":
		body = fmt.Sprintf("#!/bin/sh\nexec \"%s\" %s --open\n", bin, kind)
	default:
		body = fmt.Sprintf("[Desktop Entry]\nType=Application\nName=nexuscode %s\nExec=%s %s --open\nTerminal=false\nCategories=Development;\n", kind, bin, kind)
	}
	path := m.launcherPath(kind)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return ""
	}
	perm := os.FileMode(0o644)
	if runtime.GOOS != "linux" {
		perm = 0o755 // scripts need +x
	}
	if err := os.WriteFile(path, []byte(body), perm); err != nil {
		return ""
	}
	return path
}

// Uninstall removes the marker, generated assets and the desktop launcher.
func (m *Manager) Uninstall(kind Kind) error {
	if !ValidKind(string(kind)) {
		return fmt.Errorf("unknown UI kind %q (installable: web, gui)", kind)
	}
	if _, ok := m.State(kind); !ok {
		return fmt.Errorf("UI %q is not installed (nexuscode installui %s)", kind, kind)
	}
	if lp := m.launcherPath(kind); lp != "" {
		_ = os.Remove(lp)
	}
	_ = os.RemoveAll(m.assetsDir(kind))
	_ = os.Remove(m.statePath(kind))
	return nil
}

// AssetsIndex returns the web SPA path when the web UI is installed; the
// server prefers it over the compiled-in page.
func (m *Manager) AssetsIndex(kind Kind) string {
	if kind == Web {
		if _, ok := m.State(Web); ok {
			return filepath.Join(m.assetsDir(Web), "index.html")
		}
	}
	return ""
}

// Status renders the four-UI overview.
func (m *Manager) Status() string {
	var b strings.Builder
	b.WriteString("nexuscode UI surfaces\n=====================\n\n")
	b.WriteString("  tui         built-in default  — nexuscode tui\n")
	b.WriteString("  fullscreen  built-in default  — nexuscode tui --fullscreen  (or /tui fullscreen)\n\n")
	for _, kind := range []Kind{Web, GUI} {
		if in, ok := m.State(kind); ok {
			fmt.Fprintf(&b, "  %-10s  installed  v%s  (%s)  launch: %s\n", kind, in.Version, in.Installed.Format("2006-01-02"), in.Entry)
			if in.Launcher != "" {
				fmt.Fprintf(&b, "              launcher: %s\n", in.Launcher)
			}
		} else {
			fmt.Fprintf(&b, "  %-10s  not installed — run: nexuscode installui %s\n", kind, kind)
		}
	}
	return b.String()
}

// KindList parses "web gui" style args into kinds with a helpful error.
func KindList(args []string) ([]Kind, error) {
	if len(args) == 0 {
		return nil, fmt.Errorf("specify a UI kind: web | gui")
	}
	var out []Kind
	for _, a := range args {
		k := Kind(strings.ToLower(strings.TrimSpace(a)))
		if !ValidKind(string(k)) {
			return nil, fmt.Errorf("unknown UI kind %q — installable kinds: web, gui (tui and fullscreen are built-in defaults)", a)
		}
		out = append(out, k)
	}
	return out, nil
}
