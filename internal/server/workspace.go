package server

import (
	"net/http"
	"sort"
)

func (s *Server) handleConfigSources(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	w.Write([]byte(s.app.Cfg.Sources()))
}

type workspaceProvider struct {
	Name        string `json:"name"`
	Model       string `json:"model"`
	Destination string `json:"destination,omitempty"`
}

// handleWorkspace deliberately projects metadata instead of serializing config.
func (s *Server) handleWorkspace(w http.ResponseWriter, _ *http.Request) {
	cfg := s.app.Cfg
	providers := make([]workspaceProvider, 0, len(cfg.Providers))
	for name, p := range cfg.Providers {
		providers = append(providers, workspaceProvider{Name: name, Model: p.Model, Destination: p.Destination()})
	}
	sort.Slice(providers, func(i, j int) bool { return providers[i].Name < providers[j].Name })
	model := cfg.Model
	if model == "" {
		model = cfg.Providers[cfg.Provider].Model
	}
	writeJSON(w, http.StatusOK, struct {
		Provider   string              `json:"provider"`
		Model      string              `json:"model"`
		Permission string              `json:"permission"`
		Providers  []workspaceProvider `json:"providers"`
	}{cfg.Provider, model, cfg.Permission, providers})
}
