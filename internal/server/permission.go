package server

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/SeedHosein/nexuscode/internal/engine"
	"github.com/SeedHosein/nexuscode/internal/permission"
)

// permAsk is one interactive approval request from a running agent. The web UI
// answers it through POST /api/permission (regular runs) or
// POST /api/company/permission (company nodes).
type permAsk struct {
	id     string
	run    string
	op     string
	target string
	ch     chan string
}

type permBroker struct {
	mu     sync.Mutex
	asks   map[string]*permAsk
	always map[string]bool
	seq    int
	run    string
	emit   func(engine.Event)
	closed bool
}

func newPermBroker(run string, emit func(engine.Event)) *permBroker {
	return &permBroker{asks: map[string]*permAsk{}, always: map[string]bool{}, run: run, emit: emit}
}

func (s *Server) addPermBroker(b *permBroker) {
	s.permMu.Lock()
	s.perms[b.run] = b
	s.permMu.Unlock()
}

func (s *Server) removePermBroker(b *permBroker) {
	b.close()
	s.permMu.Lock()
	delete(s.perms, b.run)
	s.permMu.Unlock()
}

func (s *Server) answerPermission(id, decision string) bool {
	s.permMu.Lock()
	brokers := make([]*permBroker, 0, len(s.perms))
	for _, b := range s.perms {
		brokers = append(brokers, b)
	}
	s.permMu.Unlock()
	for _, b := range brokers {
		if b.decide(id, decision) {
			return true
		}
	}
	return false
}

// Ask blocks the engine goroutine until the browser approves or denies the
// request. A silent/closed UI resolves to deny instead of wedging the run.
func (b *permBroker) Ask(op, target string) bool {
	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		return false
	}
	if !permission.FreshConsent(op) && b.always[op+"\n"+target] {
		b.mu.Unlock()
		return true
	}
	b.seq++
	id := b.run + "-perm-" + itoa(b.seq)
	ch := make(chan string, 1)
	b.asks[id] = &permAsk{id: id, run: b.run, op: op, target: target, ch: ch}
	emit := b.emit
	b.mu.Unlock()
	if emit != nil {
		emit(engine.Event{Type: "permission", Content: op + " " + target, Data: map[string]any{
			"permission_id": id, "op": op, "target": target, "run": b.run, "status": "pending",
		}})
	}
	timer := time.NewTimer(10 * time.Minute)
	defer timer.Stop()
	select {
	case decision := <-ch:
		return decision == "allow" || decision == "always" || decision == "approved"
	case <-timer.C:
		b.forget(id)
		return false
	}
}

func (b *permBroker) decide(id, decision string) bool {
	d := strings.ToLower(strings.TrimSpace(decision))
	normalized := "deny"
	if d == "allow" || d == "always" || d == "approved" || d == "approve" || d == "a" {
		normalized = "allow"
	}
	b.mu.Lock()
	a := b.asks[id]
	if a == nil {
		b.mu.Unlock()
		return false
	}
	delete(b.asks, id)
	if d == "always" && !permission.FreshConsent(a.op) {
		b.always[a.op+"\n"+a.target] = true
	}
	emit := b.emit
	b.mu.Unlock()
	d = normalized
	select {
	case a.ch <- d:
	default:
	}
	if emit != nil {
		emit(engine.Event{Type: "permission_resolved", Content: d, Data: map[string]any{
			"permission_id": id, "op": a.op, "target": a.target, "decision": d, "run": b.run,
		}})
	}
	return true
}

func (b *permBroker) forget(id string) {
	b.mu.Lock()
	delete(b.asks, id)
	b.mu.Unlock()
}

// close denies every outstanding ask so a cancelled run cannot leave requests.
func (b *permBroker) close() {
	b.mu.Lock()
	b.closed = true
	asks := b.asks
	b.asks = map[string]*permAsk{}
	emit := b.emit
	b.mu.Unlock()
	for id, a := range asks {
		select {
		case a.ch <- "deny":
		default:
		}
		if emit != nil {
			emit(engine.Event{Type: "permission_resolved", Content: "deny", Data: map[string]any{
				"permission_id": id, "op": a.op, "target": a.target, "decision": "deny", "run": b.run,
			}})
		}
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

// handlePermission answers an approval request emitted by a regular /api/run.
func (s *Server) handlePermission(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID       string `json:"id"`
		Decision string `json:"decision"`
	}
	body, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err := json.Unmarshal(body, &req); err != nil || strings.TrimSpace(req.ID) == "" {
		http.Error(w, "id and decision are required", 400)
		return
	}
	if !s.answerPermission(req.ID, req.Decision) {
		http.Error(w, "permission request not found (already answered or expired)", 404)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "id": req.ID, "decision": req.Decision})
}

// handleCompanyPermission answers a pending company node approval request.
func (s *Server) handleCompanyPermission(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Company  string `json:"company"`
		Session  string `json:"session"`
		ID       string `json:"id"`
		Decision string `json:"decision"`
	}
	body, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err := json.Unmarshal(body, &req); err != nil || strings.TrimSpace(req.ID) == "" {
		http.Error(w, "company/session, id and decision are required", 400)
		return
	}
	ref := strings.TrimSpace(req.Company)
	if ref == "" {
		ref = strings.TrimSpace(req.Session)
	}
	lc := s.liveOrResume(ref)
	if lc == nil || lc.Company == nil {
		http.Error(w, "live company not found", 404)
		return
	}
	if !lc.Company.DecidePerm(strings.TrimSpace(req.ID), strings.TrimSpace(req.Decision)) {
		http.Error(w, "permission request not found (already answered or expired)", 404)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "id": req.ID, "decision": req.Decision})
}
