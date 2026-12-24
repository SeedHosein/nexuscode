package server

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/SeedHosein/nexuscode/internal/engine"
)

// liveRun is a currently streaming /api/run engine. Entries are removed when
// the run ends; steering only ever reaches an engine that is still active.
type liveRun struct {
	ID        string
	SessionID string
	Engine    *engine.Engine
	Started   time.Time
}

func (s *Server) addLiveRun(run *liveRun) {
	s.runsMu.Lock()
	s.runs[run.ID] = run
	s.runsMu.Unlock()
}

func (s *Server) removeLiveRun(id string) {
	s.runsMu.Lock()
	delete(s.runs, id)
	s.runsMu.Unlock()
}

// findLiveRun resolves by exact run id first, otherwise by session id. An
// empty run/session pair never matches: callers cannot steer an arbitrary run.
func (s *Server) findLiveRun(runID, sessionID string) *liveRun {
	runID = strings.TrimSpace(runID)
	sessionID = strings.TrimSpace(sessionID)
	s.runsMu.Lock()
	defer s.runsMu.Unlock()
	if runID != "" {
		return s.runs[runID]
	}
	if sessionID == "" {
		return nil
	}
	var found *liveRun
	for _, run := range s.runs {
		if run.SessionID != sessionID {
			continue
		}
		if found == nil || run.Started.After(found.Started) {
			found = run
		}
	}
	return found
}

func (s *Server) handleSteer(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Run     string `json:"run"`
		Session string `json:"session"`
		Text    string `json:"text"`
	}
	body, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err := json.Unmarshal(body, &req); err != nil {
		http.Error(w, "malformed JSON body", 400)
		return
	}
	text := strings.TrimSpace(req.Text)
	if text == "" {
		http.Error(w, "text is required", 400)
		return
	}
	if strings.TrimSpace(req.Run) == "" && strings.TrimSpace(req.Session) == "" {
		http.Error(w, "run or session is required", 400)
		return
	}
	entry := s.findLiveRun(req.Run, req.Session)
	if entry == nil || entry.Engine == nil {
		http.Error(w, "no active run", http.StatusNotFound)
		return
	}
	if !entry.Engine.Running() || !entry.Engine.Steer(text) {
		http.Error(w, "run is not accepting steering right now", http.StatusConflict)
		return
	}
	writeJSON(w, 200, map[string]any{
		"ok": true, "accepted": true,
		"run": entry.ID, "session": entry.SessionID,
	})
}
