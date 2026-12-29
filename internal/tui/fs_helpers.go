package tui

// Helpers for the fullscreen UI (kept in one file for clarity).

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/SeedHosein/nexuscode/internal/app"
	"github.com/SeedHosein/nexuscode/internal/engine"
	"github.com/SeedHosein/nexuscode/internal/model"
)

const appVersionStr = app.Version

type engineEvent = engine.Event

// contextWithTimeout bounds background model discovery.
func contextWithTimeout() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 10*time.Second)
}

// providerModels performs live model discovery (FR-4.4).
func providerModels(ctx context.Context, cfg model.ProviderCfg) ([]string, error) {
	return model.Models(ctx, cfg, cfg.ModelsURL)
}

// engineOptsFor builds the interactive engine options for fullscreen and Company.
func engineOptsFor(u *UI) app.EngineOpts {
	return app.EngineOpts{
		Agent:           u.agent,
		MaxSteps:        u.maxSteps,
		Mode:            u.mode,
		Provider:        u.provider,
		Model:           u.model,
		ReasoningEffort: u.effort,
		Ask:             u.askFS,
		Events:          u.render,
	}
}

// askFS asks inside the fullscreen UI via the status line.
func (u *UI) askFS(op, target string) bool {
	// In fullscreen we cannot prompt inline safely; deny-with-log is the
	// non-interactive fallback and the user can re-run with allow rules.
	return false
}

// workspaceFiles lists top-level files for the FILES panel.
func workspaceFiles(root string, max int) []string {
	var out []string
	entries, _ := os.ReadDir(root)
	for _, e := range entries {
		if e.IsDir() {
			out = append(out, e.Name()+"/")
		} else {
			out = append(out, e.Name())
		}
		if len(out) >= max {
			break
		}
	}
	sort.Strings(out)
	return out
}

func sortedProviderNames(providers map[string]model.ProviderCfg) []string {
	names := make([]string, 0, len(providers))
	for n := range providers {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// sideLine / chatLine extract row r from the pre-rendered panes.
func sideLine(side string, r int) string {
	lines := strings.Split(side, "\n")
	if r < len(lines) {
		return lines[r]
	}
	return ""
}

func chatLine(chat string, r int) string {
	lines := strings.Split(chat, "\n")
	if r < len(lines) {
		return lines[r]
	}
	return ""
}

// filepath used by workspaceFiles for future recursive listings.
var _ = filepath.Join
