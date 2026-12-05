package server

// First-party single-page dashboard (FR-15.4): static assets compiled in,
// the copy installed by `installui web` (if present) takes precedence so
// users can customize it, stdlib-only asset serving, guarded by the same
// Basic auth as /api/*.

import (
	"net/http"
	"os"

	"github.com/SeedHosein/nexuscode/internal/ui"
)

func (s *Server) handleDashboard(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	page := ui.WebIndex
	mgr := ui.NewManager(s.app.Root, "", "")
	if installed := mgr.AssetsIndex(ui.Web); installed != "" {
		if b, err := os.ReadFile(installed); err == nil {
			page = string(b)
		}
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(page))
}
