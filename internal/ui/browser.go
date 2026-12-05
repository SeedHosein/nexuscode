package ui

// Browser helpers shared by `nexuscode web` and the GUI launcher (FR-15.4
// surface + desktop GUI as a native app window via a Chromium-family
// --app= frame; graceful fallback to the default browser).

import (
	"os"
	"os/exec"
	"runtime"
	"strings"
)

// appBrowserCandidates lists Chromium-family binaries in probe order per GOOS.
var appBrowserCandidates = map[string][]string{
	"darwin":  {"Google Chrome", "Google Chrome.app/Contents/MacOS/Google Chrome", "Chromium", "Microsoft Edge", "Brave Browser", "Vivaldi"},
	"windows": {"chrome.exe", "msedge.exe", "chromium.exe", "brave.exe"},
	"linux":   {"google-chrome", "google-chrome-stable", "chromium", "chromium-browser", "microsoft-edge", "brave-browser", "vivaldi"},
}

// FindAppBrowser resolves a Chromium-family binary for --app windows.
func FindAppBrowser() string {
	for _, name := range appBrowserCandidates[runtime.GOOS] {
		if p, err := exec.LookPath(name); err == nil {
			return p
		}
	}
	if runtime.GOOS == "darwin" {
		// .app bundles resolve via mdfind-free fixed paths
		fixed := []string{
			"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
			"/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge",
			"/Applications/Chromium.app/Contents/MacOS/Chromium",
		}
		for _, p := range fixed {
			if _, err := os.Stat(p); err == nil {
				return p
			}
		}
	}
	return ""
}

// OpenURL opens url in the platform default browser.
func OpenURL(url string) error {
	switch runtime.GOOS {
	case "darwin":
		return exec.Command("open", url).Start()
	case "windows":
		return exec.Command("cmd", "/C", "start", "", url).Start()
	default:
		return exec.Command("xdg-open", url).Start()
	}
}

// LaunchAppWindow starts browser as a Chromium app window pointed at url with
// an isolated profile dir; returns the command so the caller can wait for it.
func LaunchAppWindow(browser, url, profileDir string) (*exec.Cmd, error) {
	args := []string{"--app=" + url, "--user-data-dir=" + profileDir, "--no-first-run", "--no-default-browser-check"}
	if runtime.GOOS == "windows" && !strings.HasSuffix(strings.ToLower(browser), ".exe") {
		browser += ".exe"
	}
	return exec.Command(browser, args...), nil
}
