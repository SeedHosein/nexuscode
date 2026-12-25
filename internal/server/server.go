// Package server implements the headless HTTP API with SSE (FR-15.1/15.2),
// optional Basic auth, CORS control, a first-party single-page dashboard
// (FR-15.4) and the remote-runner job queue (FR-15.5). Every /api/run builds
// a fresh engine — no cross-request state.
package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/SeedHosein/nexuscode/internal/app"
	"github.com/SeedHosein/nexuscode/internal/engine"
	"github.com/SeedHosein/nexuscode/internal/session"
)

// Server is the HTTP surface.
type Server struct {
	app      *app.App
	port     int
	hostname string
	cors     bool
	runner   bool
	mux      *http.ServeMux
	jobs     map[string]*job
	jobsMu   sync.Mutex

	runsMu    sync.Mutex
	runs      map[string]*liveRun
	companyMu sync.Mutex
	companies map[string]*liveCompany
	permMu    sync.Mutex
	perms     map[string]*permBroker
}

type job struct {
	request  runReq    // immutable request retained for execution
	ID       string    `json:"id"`
	Prompt   string    `json:"prompt"`
	Status   string    `json:"status"` // queued|running|done|error
	Result   string    `json:"result,omitempty"`
	Webhook  string    `json:"webhook,omitempty"`
	Started  time.Time `json:"started,omitempty"`
	Finished time.Time `json:"finished,omitempty"`
}

// New builds the server (port/hostname defaults from config when zero).
func New(a *app.App, port int, hostname string, cors, runner bool) *Server {
	if port == 0 {
		port = a.Cfg.Serve.Port
	}
	if port == 0 {
		port = 8787
	}
	if hostname == "" {
		hostname = a.Cfg.Serve.Hostname
	}
	if hostname == "" {
		hostname = "127.0.0.1"
	}
	s := &Server{app: a, port: port, hostname: hostname, cors: cors || a.Cfg.Serve.CORS, runner: runner, mux: http.NewServeMux(), jobs: map[string]*job{}, runs: map[string]*liveRun{}, companies: map[string]*liveCompany{}, perms: map[string]*permBroker{}}
	s.routes()
	return s
}

func (s *Server) routes() {
	// Method-specific routes otherwise reject OPTIONS before guard can handle it.
	if s.cors {
		s.mux.HandleFunc("OPTIONS /", s.guard(func(http.ResponseWriter, *http.Request) {}))
	}
	s.mux.HandleFunc("GET /api/company/runs", s.guard(s.handleCompanyRuns))
	s.mux.HandleFunc("GET /api/company/runs/{id}", s.guard(s.handleCompanyRun))
	s.mux.HandleFunc("POST /api/company/start", s.guard(s.handleCompanyStart))
	s.mux.HandleFunc("GET /api/company/live", s.guard(s.handleCompanyLiveList))
	s.mux.HandleFunc("GET /api/company/live/{id}", s.guard(s.handleCompanyLiveGet))
	s.mux.HandleFunc("POST /api/company/steer", s.guard(s.handleCompanySteer))
	s.mux.HandleFunc("POST /api/company/permission", s.guard(s.handleCompanyPermission))
	s.mux.HandleFunc("POST /api/permission", s.guard(s.handlePermission))
	s.mux.HandleFunc("GET /api/workspace", s.guard(s.handleWorkspace))
	s.mux.HandleFunc("GET /api/config/sources", s.guard(s.handleConfigSources))
	s.mux.HandleFunc("GET /api/health", s.guard(s.handleHealth))
	s.mux.HandleFunc("GET /api/sessions", s.guard(s.handleSessions))
	s.mux.HandleFunc("GET /api/sessions/{id}", s.guard(s.handleSession))
	s.mux.HandleFunc("DELETE /api/sessions/{id}", s.guard(s.handleSessionDelete))
	s.mux.HandleFunc("GET /api/agents", s.guard(s.handleAgents))
	s.mux.HandleFunc("GET /api/skills", s.guard(s.handleSkills))
	s.mux.HandleFunc("GET /api/tools", s.guard(s.handleTools))
	s.mux.HandleFunc("POST /api/run", s.guard(s.handleRun))
	s.mux.HandleFunc("POST /api/steer", s.guard(s.handleSteer))
	s.mux.HandleFunc("POST /api/compact", s.guard(s.handleCompact))
	s.mux.HandleFunc("GET /api/mcp/tools", s.guard(s.handleMCPTools))
	s.mux.HandleFunc("POST /api/mcp/call", s.guard(s.handleMCPCall))
	s.mux.HandleFunc("POST /api/undo", s.guard(s.handleUndo))
	s.mux.HandleFunc("POST /api/jobs", s.guard(s.handleJobCreate))
	s.mux.HandleFunc("GET /api/jobs", s.guard(s.handleJobList))
	s.mux.HandleFunc("GET /", s.guard(s.handleDashboard))
}

func (s *Server) guard(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.cors {
			w.Header().Set("Access-Control-Allow-Origin", "*")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Webhook-URL")
			w.Header().Set("Access-Control-Allow-Methods", "GET, HEAD, POST, DELETE, OPTIONS")
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
		}
		if s.app.Cfg.Serve.User != "" {
			user, pass, ok := r.BasicAuth()
			if !ok || user != s.app.Cfg.Serve.User || pass != s.app.Cfg.Serve.Pass {
				w.Header().Set("WWW-Authenticate", `Basic realm="nexuscode"`)
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
		}
		h(w, r)
	}
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, 200, map[string]any{"ok": true, "service": "nexuscode", "version": app.Version, "root": s.app.Root})
}

func (s *Server) handleSessions(w http.ResponseWriter, r *http.Request) {
	if !lockSessionRequest(w, r) {
		return
	}
	defer runnerLifecycleMu.Unlock()
	list, _ := s.app.Store.List(false, s.app.Root)
	writeJSON(w, 200, list)
}

func (s *Server) handleSession(w http.ResponseWriter, r *http.Request) {
	if !lockSessionRequest(w, r) {
		return
	}
	defer runnerLifecycleMu.Unlock()
	sess, err := s.app.Store.Load(r.PathValue("id"))
	if err != nil {
		http.Error(w, err.Error(), 404)
		return
	}
	writeJSON(w, 200, sess)
}

func (s *Server) handleSessionDelete(w http.ResponseWriter, r *http.Request) {
	if !lockSessionRequest(w, r) {
		return
	}
	defer runnerLifecycleMu.Unlock()
	id := r.PathValue("id")
	if strings.HasPrefix(id, "adhoc") {
		http.Error(w, "cannot delete an ad-hoc session", 400)
		return
	}
	if err := s.app.Store.Delete(id); err != nil {
		http.Error(w, err.Error(), 404)
		return
	}
	writeJSON(w, 200, map[string]any{"deleted": id})
}

func (s *Server) handleAgents(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, 200, s.app.Agents.List())
}

func (s *Server) handleSkills(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, 200, s.app.Skills.List())
}

func (s *Server) handleTools(w http.ResponseWriter, _ *http.Request) {
	reg := s.app.BaseTools()
	var out []string
	for _, n := range reg.Names() {
		if t, ok := reg.Get(n); ok {
			out = append(out, t.Schema())
		}
	}
	writeJSON(w, 200, out)
}

type runReq struct {
	Prompt        string `json:"prompt"`
	Mode          string `json:"mode,omitempty"`
	Agent         string `json:"agent,omitempty"`
	Provider      string `json:"provider,omitempty"`
	Model         string `json:"model,omitempty"`
	Permission    string `json:"permission,omitempty"`
	MaxSteps      int    `json:"max_steps,omitempty"`
	AppendSystem  string `json:"append_system,omitempty"`
	ReplaceSystem string `json:"replace_system,omitempty"`
	JSONSchema    string `json:"json_schema,omitempty"`
	Session       string `json:"session,omitempty"`
	Continue      bool   `json:"continue,omitempty"`
}

// handleRun streams engine events over SSE; every request gets a fresh engine.
func (s *Server) handleRun(w http.ResponseWriter, r *http.Request) {
	var req runReq
	body, _ := io.ReadAll(io.LimitReader(r.Body, 4<<20))
	if err := json.Unmarshal(body, &req); err != nil {
		http.Error(w, "malformed JSON body: "+err.Error(), 400)
		return
	}
	if strings.TrimSpace(req.Prompt) == "" {
		http.Error(w, "prompt is required", 400)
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
	sess, store, err := s.app.NewSession(app.EngineOpts{}, req.Session, req.Continue, false)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	runID := "run-" + session.NewID()
	var writeMu sync.Mutex
	writeSSE := func(kind, content string, data map[string]any) {
		writeMu.Lock()
		defer writeMu.Unlock()
		sseWrite(w, flusher, kind, content, data)
	}
	broker := newPermBroker(runID, func(ev engine.Event) {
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
	s.addPermBroker(broker)
	defer s.removePermBroker(broker)
	eng, err := s.app.NewEngine(app.EngineOpts{
		Mode: req.Mode, Agent: req.Agent, Provider: req.Provider, Model: req.Model,
		Permission: req.Permission, MaxSteps: req.MaxSteps,
		AppendSystem: req.AppendSystem, ReplaceSystem: req.ReplaceSystem,
		JSONSchema: req.JSONSchema,
		Ask:        broker.Ask,
		Events: func(ev engine.Event) {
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
			ev.Data = data
			writeSSE(ev.Type, ev.Content, ev.Data)
		},
	}, sess)
	if err != nil {
		writeSSE("error", err.Error(), map[string]any{"run": runID, "session": sess.ID})
		return
	}
	live := &liveRun{ID: runID, SessionID: sess.ID, Engine: eng, Started: time.Now()}
	s.addLiveRun(live)
	defer s.removeLiveRun(runID)
	writeSSE("run", "", map[string]any{"run": runID, "session": sess.ID})
	_ = session.HistoryAppend(s.app.Root, sess.ID, "message", req.Prompt)
	final, err := eng.Run(r.Context(), req.Prompt)
	if err != nil {
		writeSSE("error", err.Error(), map[string]any{"session": sess.ID, "run": runID})
		return
	}
	_ = store.Save(sess)
	writeSSE("result", final, map[string]any{"session": sess.ID, "run": runID, "tokens": sess.Tokens})
}

func sseWrite(w http.ResponseWriter, f http.Flusher, kind, content string, data map[string]any) {
	ev := engine.Event{Type: kind, Content: content, Data: data}
	b, _ := json.Marshal(ev)
	fmt.Fprintf(w, "data: %s\n\n", b)
	f.Flush()
}

func (s *Server) handleCompact(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Session string `json:"session"`
	}
	body, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	_ = json.Unmarshal(body, &req)
	if !lockSessionRequest(w, r) {
		return
	}
	defer runnerLifecycleMu.Unlock()
	sess, err := s.app.Store.Load(req.Session)
	if err != nil {
		http.Error(w, err.Error(), 404)
		return
	}
	eng, err := s.app.NewEngine(app.EngineOpts{}, sess)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	n := eng.CompactNow()
	writeJSON(w, 200, map[string]any{"summarized": n, "session": sess.ID})
}

func (s *Server) handleMCPTools(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("server")
	if name == "" {
		writeJSON(w, 200, s.app.MCP.Names())
		return
	}
	tools, err := s.app.MCP.ToolsList(r.Context(), name)
	if err != nil {
		http.Error(w, err.Error(), 502)
		return
	}
	writeJSON(w, 200, tools)
}

func (s *Server) handleMCPCall(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Server string         `json:"server"`
		Tool   string         `json:"tool"`
		Args   map[string]any `json:"args"`
	}
	body, _ := io.ReadAll(io.LimitReader(r.Body, 4<<20))
	if json.Unmarshal(body, &req) != nil || req.Server == "" || req.Tool == "" {
		http.Error(w, "server and tool are required", 400)
		return
	}
	out, err := s.app.MCP.Call(r.Context(), req.Server, req.Tool, req.Args)
	if err != nil {
		writeJSON(w, 502, map[string]any{"error": err.Error(), "output": out})
		return
	}
	writeJSON(w, 200, map[string]any{"output": out})
}

func (s *Server) handleUndo(w http.ResponseWriter, _ *http.Request) {
	entry, restored, err := s.app.Snap.Undo(s.app.Root, "")
	if err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	writeJSON(w, 200, map[string]any{"snapshot": entry.ID, "restored": restored})
}

// --- remote runner (FR-15.5) -------------------------------------------------

func (s *Server) handleJobCreate(w http.ResponseWriter, r *http.Request) {
	if !s.runner {
		http.Error(w, "runner disabled; start with `nexuscode serve --runner`", 409)
		return
	}
	var req runReq
	body, _ := io.ReadAll(io.LimitReader(r.Body, 4<<20))
	if json.Unmarshal(body, &req) != nil || strings.TrimSpace(req.Prompt) == "" {
		http.Error(w, "prompt is required", 400)
		return
	}
	j := &job{request: req, ID: "job-" + session.NewID(), Prompt: req.Prompt, Status: "queued", Webhook: r.Header.Get("X-Webhook-URL")}
	s.jobsMu.Lock()
	s.jobs[j.ID] = j
	accepted := *j
	s.jobsMu.Unlock()
	go s.runJob(j)
	writeJSON(w, 202, accepted)
}

// runnerLifecycleMu protects durable session read/modify/write transactions,
// including engine-internal saves, across runner jobs and Server instances.
// This process-wide coordinator also serializes different sessions: Save
// updates a shared index, and Continue selects from that index. Never key it
// by a request ID: the loaded document is authoritative. executeJob must not
// acquire it again because runJob already owns the entire transaction.
var runnerLifecycleMu = lifecycleLock{token: make(chan struct{}, 1)}

type lifecycleLock struct{ token chan struct{} }

func (m *lifecycleLock) Lock()   { m.token <- struct{}{} }
func (m *lifecycleLock) Unlock() { <-m.token }
func (m *lifecycleLock) lockContext(ctx context.Context) error {
	select {
	case m.token <- struct{}{}:
		if err := ctx.Err(); err != nil {
			m.Unlock()
			return err
		}
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
func lockSessionRequest(w http.ResponseWriter, r *http.Request) bool {
	if err := runnerLifecycleMu.lockContext(r.Context()); err != nil {
		http.Error(w, err.Error(), http.StatusRequestTimeout)
		return false
	}
	return true
}

func (s *Server) runJob(j *job) {
	runnerLifecycleMu.Lock()
	defer runnerLifecycleMu.Unlock()

	s.jobsMu.Lock()
	j.Status = "running"
	j.Started = time.Now()
	s.jobsMu.Unlock()
	// workspace isolation: one linked worktree per job when git is present
	root := s.app.Root
	if out, err := exec.Command("git", "-C", root, "rev-parse", "--git-dir").CombinedOutput(); err == nil {
		_ = out
		name := "nexuscode-job-" + strings.TrimPrefix(j.ID, "job-")
		if err := exec.Command("git", "-C", root, "worktree", "add", filepath.Join(root, "..", name), "-b", name).Run(); err == nil {
			defer exec.Command("git", "-C", root, "worktree", "remove", filepath.Join(root, "..", name), "--force").Run()
			if wtApp, err := app.Load(filepath.Join(root, "..", name)); err == nil {
				s.executeJob(j, wtApp)
				return
			}
		}
	}
	s.executeJob(j, s.app)
}

func (s *Server) executeJob(j *job, a *app.App) {
	req := j.request
	opts := app.EngineOpts{
		Mode: req.Mode, Agent: req.Agent, Provider: req.Provider, Model: req.Model,
		Permission: req.Permission, MaxSteps: req.MaxSteps,
		AppendSystem: req.AppendSystem, ReplaceSystem: req.ReplaceSystem,
		JSONSchema: req.JSONSchema,
	}
	// Continue belongs to the original project, never the temporary worktree.
	// Resolve there first, then use the stable ID in the execution app. An
	// explicit session retains precedence over continue, as in NewSession.
	var err error
	if req.Continue && req.Session == "" {
		var original *session.Session
		original, _, err = s.app.NewSession(opts, "", true, false)
		if err == nil {
			req.Session = original.ID
		}
	}
	var sess *session.Session
	var store *session.Store
	if err == nil {
		sess, store, err = a.NewSession(opts, req.Session, false, false)
	}
	status, result := "error", ""
	if err == nil {
		var eng *engine.Engine
		eng, err = a.NewEngine(opts, sess)
		if err == nil {
			result, err = eng.Run(context.Background(), j.Prompt)
			if err == nil {
				err = store.Save(sess)
			}
		}
	}
	if err != nil {
		result = err.Error()
	} else {
		status = "done"
	}
	s.jobsMu.Lock()
	j.Status, j.Result, j.Finished = status, result, time.Now()
	completed := *j
	s.jobsMu.Unlock()
	if completed.Webhook != "" {
		payload, _ := json.Marshal(completed)
		req, err := http.NewRequest(http.MethodPost, completed.Webhook, strings.NewReader(string(payload)))
		if err != nil {
			return
		}
		req.Header.Set("Content-Type", "application/json")
		client := &http.Client{Timeout: 10 * time.Second}
		if resp, err := client.Do(req); err == nil {
			_ = resp.Body.Close()
		}
	}
}

func (s *Server) handleJobList(w http.ResponseWriter, _ *http.Request) {
	s.jobsMu.Lock()
	var out []job
	for _, j := range s.jobs {
		out = append(out, *j)
	}
	s.jobsMu.Unlock()
	writeJSON(w, 200, out)
}

// ListenAndServe starts the HTTP server.
func (s *Server) ListenAndServe() error {
	addr := fmt.Sprintf("%s:%d", s.hostname, s.port)
	fmt.Printf("nexuscode serve listening on http://%s (dashboard at /, api under /api)\n", addr)
	return http.ListenAndServe(addr, s.mux)
}

// Addr is the advertised listen address.
func (s *Server) Addr() string { return fmt.Sprintf("%s:%d", s.hostname, s.port) }
