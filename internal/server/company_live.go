package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/SeedHosein/nexuscode/internal/app"
	"github.com/SeedHosein/nexuscode/internal/engine"
	"github.com/SeedHosein/nexuscode/internal/session"
)

// liveCompany is a company run kept alive after its initial SSE stream ends so
// the web UI can inspect it and continue any node's chat via Company.Steer.
type liveCompany struct {
	entryID   string
	RunID     string
	SessionID string
	Started   time.Time
	Company   *engine.Company

	mu        sync.Mutex
	companyID string
	running   bool
	stream    func(engine.Event)
}

func (lc *liveCompany) publish(ev engine.Event) {
	lc.mu.Lock()
	if id, _ := ev.Data["company"].(string); id != "" {
		lc.companyID = id
	}
	stream := lc.stream
	lc.mu.Unlock()
	if stream != nil {
		stream(ev)
	}
}

func (lc *liveCompany) setStream(fn func(engine.Event)) {
	lc.mu.Lock()
	lc.stream = fn
	lc.mu.Unlock()
}

func (lc *liveCompany) setRunning(running bool) {
	lc.mu.Lock()
	lc.running = running
	lc.mu.Unlock()
}

func (lc *liveCompany) setCompanyID(id string) {
	if id == "" {
		return
	}
	lc.mu.Lock()
	lc.companyID = id
	lc.mu.Unlock()
}

func (lc *liveCompany) stateID() string {
	lc.mu.Lock()
	id := lc.companyID
	lc.mu.Unlock()
	if id == "" && lc.Company != nil {
		id = lc.Company.State().ID
	}
	return id
}

func (lc *liveCompany) isRunning() bool {
	lc.mu.Lock()
	defer lc.mu.Unlock()
	return lc.running
}

func (s *Server) addLiveCompany(lc *liveCompany) {
	s.companyMu.Lock()
	s.companies[lc.entryID] = lc
	s.companyMu.Unlock()
}

// findLiveCompany resolves by company id, session id or entry/run id. Memory
// only; nothing here touches the filesystem.
func (s *Server) findLiveCompany(ref string) *liveCompany {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return nil
	}
	s.companyMu.Lock()
	defer s.companyMu.Unlock()
	var found *liveCompany
	for _, lc := range s.companies {
		match := lc.entryID == ref || lc.RunID == ref || lc.SessionID == ref
		if !match {
			lc.mu.Lock()
			match = lc.companyID == ref
			lc.mu.Unlock()
		}
		if !match {
			continue
		}
		if found == nil || lc.Started.After(found.Started) {
			found = lc
		}
	}
	return found
}

type companyReq struct {
	Task             string   `json:"task"`
	Prompt           string   `json:"prompt"`
	Session          string   `json:"session,omitempty"`
	Mode             string   `json:"mode,omitempty"`
	Agent            string   `json:"agent,omitempty"`
	Provider         string   `json:"provider,omitempty"`
	Model            string   `json:"model,omitempty"`
	Permission       string   `json:"permission,omitempty"`
	MaxSteps         int      `json:"max_steps,omitempty"`
	AppendSystem     string   `json:"append_system,omitempty"`
	ReplaceSystem    string   `json:"replace_system,omitempty"`
	RootAgent        string   `json:"root_agent,omitempty"`
	MaxParallel      int      `json:"max_parallel,omitempty"`
	MaxDepth         int      `json:"max_depth,omitempty"`
	MaxAgents        int      `json:"max_agents,omitempty"`
	AllowedProviders []string `json:"allowed_providers,omitempty"`
	AllowedModels    []string `json:"allowed_models,omitempty"`
}

// handleCompanyStart launches a live company run using the same engine option
// construction, workspace root and auth guard as /api/run. Permissions follow
// the headless server's default: unapproved asks are denied (AskHook false).
// The live company object stays registered after the run completes so the UI
// can continue individual node chats.
func (s *Server) handleCompanyStart(w http.ResponseWriter, r *http.Request) {
	var req companyReq
	body, _ := io.ReadAll(io.LimitReader(r.Body, 4<<20))
	if err := json.Unmarshal(body, &req); err != nil {
		http.Error(w, "malformed JSON body", 400)
		return
	}
	task := strings.TrimSpace(req.Task)
	if task == "" {
		task = strings.TrimSpace(req.Prompt)
	}
	if task == "" {
		http.Error(w, "task is required", 400)
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", 500)
		return
	}
	if !lockSessionRequest(w, r) {
		return
	}
	defer runnerLifecycleMu.Unlock()
	sess, store, err := s.app.NewSession(app.EngineOpts{}, req.Session, false, false)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	mode := req.Mode
	if mode == "company" {
		mode = ""
	}
	rootAgent := strings.TrimSpace(req.RootAgent)
	if rootAgent == "" {
		rootAgent = strings.TrimSpace(req.Agent)
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	runID := "company-run-" + session.NewID()
	lc := &liveCompany{entryID: runID, RunID: runID, SessionID: sess.ID, Started: time.Now(), running: true}
	var writeMu sync.Mutex
	writeSSE := func(kind, content string, data map[string]any) {
		writeMu.Lock()
		defer writeMu.Unlock()
		sseWrite(w, flusher, kind, content, data)
	}
	lc.setStream(func(ev engine.Event) {
		data := make(map[string]any, len(ev.Data)+2)
		for k, v := range ev.Data {
			data[k] = v
		}
		if _, ok := data["run"]; !ok {
			data["run"] = runID
		}
		if _, ok := data["session"]; !ok {
			data["session"] = sess.ID
		}
		writeSSE(ev.Type, ev.Content, data)
	})
	eng, err := s.app.NewEngine(app.EngineOpts{
		Mode: mode, Agent: req.Agent, Provider: req.Provider, Model: req.Model,
		Permission: req.Permission, MaxSteps: req.MaxSteps,
		AppendSystem: req.AppendSystem, ReplaceSystem: req.ReplaceSystem,
		Events: lc.publish,
	}, sess)
	if err != nil {
		lc.setStream(nil)
		lc.setRunning(false)
		writeSSE("error", err.Error(), map[string]any{"run": runID, "session": sess.ID})
		return
	}
	comp := engine.NewCompany(eng.OptionsCopy(), engine.CompanyOpts{
		Task: task, RootAgent: rootAgent, MaxParallel: req.MaxParallel,
		AllowedProviders: req.AllowedProviders, AllowedModels: req.AllowedModels,
		MaxDepth: req.MaxDepth, MaxAgents: req.MaxAgents, AutoApprove: false,
	})
	// Approval asks wait in the company permission log and surface in the web
	// UI as a modal; unanswered asks expire to deny instead of hanging a run.
	lc.Company = comp
	s.addLiveCompany(lc)
	writeSSE("company_open", "", map[string]any{"run": runID, "session": sess.ID, "company_run": runID})
	final, err := comp.Run(r.Context())
	lc.setStream(nil)
	lc.setRunning(false)
	if st := comp.State(); st.ID != "" {
		lc.setCompanyID(st.ID)
	}
	_ = store.Save(sess)
	companyID := lc.stateID()
	if err != nil && !errors.Is(err, context.Canceled) {
		writeSSE("error", err.Error(), map[string]any{"company": companyID, "run": runID, "session": sess.ID})
		return
	}
	writeSSE("company_done", final, map[string]any{
		"company": companyID, "run": runID, "session": sess.ID, "done": true, "final": final,
	})
}

type liveCompanySummary struct {
	ID        string `json:"id"` // company id once created, else entry id
	Run       string `json:"run"`
	Session   string `json:"session"`
	Task      string `json:"task"`
	Created   string `json:"created"`
	RootAgent string `json:"root_agent"`
	Root      string `json:"root"`
	Done      bool   `json:"done"`
	Running   bool   `json:"running"`
	NodeCount int    `json:"node_count"`
}

type liveCompanySnapshot struct {
	companyRunDetail
	Session     string                       `json:"session"`
	Running     bool                         `json:"running"`
	ActiveNodes []string                     `json:"active_nodes"`
	Chats       map[string][]engine.ChatLine `json:"chats"`
	Perms       []engine.PermRequest         `json:"perms,omitempty"`
}

func liveCompanyState(lc *liveCompany) (engine.CompanyState, bool, []string, map[string][]engine.ChatLine) {
	st := lc.Company.State()
	active := lc.Company.ActiveNodeIDs(false)
	busy := lc.isRunning() || len(active) > 0
	if !busy {
		for _, id := range st.Order {
			n := st.Nodes[id]
			if n != nil && (n.Status == "working" || n.Status == "waiting" || n.Status == "pending") {
				busy = true
				break
			}
		}
	}
	if !busy && !st.Done {
		busy = true
	}
	chats := lc.Company.Chats()
	if chats == nil {
		chats = map[string][]engine.ChatLine{}
	}
	return st, busy, active, chats
}

func liveCompanySummaryOf(lc *liveCompany) liveCompanySummary {
	st, busy, _, _ := liveCompanyState(lc)
	id := st.ID
	if id == "" {
		id = lc.entryID
	}
	return liveCompanySummary{
		ID: id, Run: lc.RunID, Session: lc.SessionID, Task: st.Task, Created: st.Created,
		RootAgent: st.RootAgent, Root: st.Root, Done: st.Done, Running: busy, NodeCount: len(st.Nodes),
	}
}

func (s *Server) handleCompanyLiveList(w http.ResponseWriter, _ *http.Request) {
	s.companyMu.Lock()
	entries := make([]*liveCompany, 0, len(s.companies))
	for _, lc := range s.companies {
		entries = append(entries, lc)
	}
	s.companyMu.Unlock()
	out := make([]liveCompanySummary, 0, len(entries))
	for _, lc := range entries {
		out = append(out, liveCompanySummaryOf(lc))
	}
	writeJSON(w, 200, out)
}

// liveOrResume returns the in-memory live company or reopens a saved run as a
// live, continuable company backed by ResumeCompany. This is what lets every
// saved company session be continued from history instead of staying read-only.
func (s *Server) liveOrResume(ref string) *liveCompany {
	if lc := s.findLiveCompany(ref); lc != nil {
		return lc
	}
	ref = strings.TrimSpace(ref)
	if ref == "" || !validCompanyRunID(ref) {
		return nil
	}
	st, err := engine.LoadCompany(s.app.Root, ref)
	if err != nil || st == nil {
		return nil
	}
	sess, _, err := s.app.NewSession(app.EngineOpts{}, "", false, false)
	if err != nil {
		return nil
	}
	id := "company-resume-" + session.NewID()
	lc := &liveCompany{entryID: id, RunID: id, SessionID: sess.ID, Started: time.Now(), companyID: st.ID}
	eng, err := s.app.NewEngine(app.EngineOpts{Events: lc.publish}, sess)
	if err != nil {
		return nil
	}
	comp := engine.ResumeCompany(eng.OptionsCopy(), *st, engine.CompanyOpts{
		Task: st.Task, RootAgent: st.RootAgent,
	})
	comp.Open(context.Background())
	lc.Company = comp
	lc.setRunning(false)
	s.addLiveCompany(lc)
	return lc
}

func (s *Server) handleCompanyLiveGet(w http.ResponseWriter, r *http.Request) {
	lc := s.liveOrResume(r.PathValue("id"))
	if lc == nil || lc.Company == nil {
		http.Error(w, "live company not found", 404)
		return
	}
	st, busy, active, chats := liveCompanyState(lc)
	if active == nil {
		active = []string{}
	}
	snap := liveCompanySnapshot{
		companyRunDetail: buildCompanyDetail(&st),
		Session:          lc.SessionID,
		Running:          busy,
		ActiveNodes:      active,
		Chats:            chats,
		Perms:            st.PermLog,
	}
	writeJSON(w, 200, snap)
}

func (s *Server) handleCompanySteer(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Company string `json:"company"`
		Session string `json:"session"`
		Node    string `json:"node"`
		All     bool   `json:"all"`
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
	ref := strings.TrimSpace(req.Company)
	if ref == "" {
		ref = strings.TrimSpace(req.Session)
	}
	if ref == "" {
		http.Error(w, "company or session is required", 400)
		return
	}
	lc := s.liveOrResume(ref)
	if lc == nil || lc.Company == nil {
		http.Error(w, "live company not found", 404)
		return
	}
	st := lc.Company.State()
	if st.ID == "" {
		http.Error(w, "company is still starting", http.StatusConflict)
		return
	}
	node := strings.TrimSpace(req.Node)
	if req.All {
		node = "all"
	}
	if node == "" {
		node = "all"
	}
	if node == "all" {
		targets := lc.Company.ActiveNodeIDs(false)
		if len(targets) == 0 {
			// After completion a broadcast continues every node session, not
			// just the root: no company session stays read-only.
			targets = lc.Company.ActiveNodeIDs(true)
			if len(targets) == 0 && st.Root != "" && st.Nodes[st.Root] != nil {
				targets = []string{st.Root}
			}
		}
		if len(targets) == 0 {
			http.Error(w, "no company node available", http.StatusConflict)
			return
		}
		accepted := make([]string, 0, len(targets))
		for _, id := range targets {
			if lc.Company.Steer(id, text) {
				accepted = append(accepted, id)
			}
		}
		if len(accepted) == 0 {
			http.Error(w, "no company node is accepting steering right now", http.StatusConflict)
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "accepted": len(accepted), "nodes": accepted, "company": st.ID, "all": true})
		return
	}
	if st.Nodes[node] == nil {
		http.Error(w, "company node not found", 404)
		return
	}
	if !lc.Company.Steer(node, text) {
		http.Error(w, "company node is not accepting steering right now", http.StatusConflict)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "accepted": 1, "nodes": []string{node}, "company": st.ID})
}
