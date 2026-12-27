package engine

// Company mode (FR-21, v1.8.0): a recursive, self-organising hierarchy of
// agents. Unlike the orchestrator — one planner, one fixed parallel wave, one
// reviewer gate — every company agent may hire its own employees (2..∞), each
// with its own persona/provider/model chosen per employee, supervise their
// output in a persistent chat (talk), and delegate further until the task is
// fully divided and executed. The user watches the whole thing as a graph,
// opens any agent's chat in tabs or side-by-side panes, answers permission
// requests in a right-hand sidebar, and caps how many agents run at once.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/SeedHosein/nexuscode/internal/model"
	"github.com/SeedHosein/nexuscode/internal/permission"
	"github.com/SeedHosein/nexuscode/internal/session"
)

// CompanyOpts configure one company run.
type CompanyOpts struct {
	Task             string   // the company objective
	RootAgent        string   // persona of the top agent (default "director")
	MaxParallel      int      // concurrent working agents; 0 = unlimited
	AllowedProviders []string // user filter: providers employees may use (empty = all)
	AllowedModels    []string // user filter: models employees may use (empty = all)
	MaxDepth         int      // delegation depth cap; 0 = unlimited
	MaxAgents        int      // total employee cap; 0 = default 64
	AutoApprove      bool     // headless runs: auto-approve every permission ask
}

// node status values
const (
	nodePending = "pending"
	nodeWorking = "working" // holding/queueing for a work slot
	nodeWaiting = "waiting" // blocked in hire/talk waiting for employees
	nodeDone    = "done"
	nodeFailed  = "failed"
	nodePaused  = "paused"
	nodeStopped = "stopped" // user interrupt
)

// CompanyNode is one agent in the company tree.
type CompanyNode struct {
	ID          string          `json:"id"`
	Parent      string          `json:"parent,omitempty"`
	Name        string          `json:"name"`
	Agent       string          `json:"agent"`
	Provider    string          `json:"provider"`
	Model       string          `json:"model"`
	Mode        string          `json:"mode,omitempty"`
	Instruction string          `json:"instruction"`
	Depth       int             `json:"depth"`
	Status      string          `json:"status"`
	Summary     string          `json:"summary,omitempty"`
	Err         string          `json:"err,omitempty"`
	Tokens      int             `json:"tokens"`
	StartedAt   string          `json:"started_at,omitempty"`
	EndedAt     string          `json:"ended_at,omitempty"`
	Messages    []model.Message `json:"messages,omitempty"`

	mu         sync.Mutex `json:"-"`
	ctx        context.Context
	cancel     context.CancelFunc
	waitingFor string
	childPause error
	notices    []string
	eng        *Engine `json:"-"`
}

// running reports whether the node occupies a work slot right now (working),
// or is merely waiting for employees (waiting).
func (n *CompanyNode) running() bool { return n.Status == nodeWorking }

// PermRequest is one pending permission ask shown in the right sidebar.
type PermRequest struct {
	ID          string `json:"id"`
	Node        string `json:"node"`
	Agent       string `json:"agent"`
	Op          string `json:"op"`
	Target      string `json:"target"`
	CanRemember bool   `json:"can_remember"`
	Answer      string `json:"answer,omitempty"` // approved | always | denied (once resolved)
}

// CompanyState is the persisted company: graph, chats, routing, history.
type CompanyState struct {
	ID               string                  `json:"id"`
	Task             string                  `json:"task"`
	Created          string                  `json:"created"`
	RootAgent        string                  `json:"root_agent"`
	MaxParallel      int                     `json:"max_parallel"`
	MaxDepth         int                     `json:"max_depth,omitempty"`
	MaxAgents        int                     `json:"max_agents,omitempty"`
	AllowedProviders []string                `json:"allowed_providers,omitempty"`
	AllowedModels    []string                `json:"allowed_models,omitempty"`
	Root             string                  `json:"root"`
	Nodes            map[string]*CompanyNode `json:"nodes"`
	Order            []string                `json:"order"`
	Done             bool                    `json:"done"`
	Final            string                  `json:"final,omitempty"`
	PermLog          []PermRequest           `json:"perm_log,omitempty"`
	AlwaysAllowed    []string                `json:"always_allowed,omitempty"` // Legacy snapshots only; never grants permission.
}

// Paused reports unresolved recovery even when Done (all turns drained).
func (s *CompanyState) Paused() bool {
	for _, n := range s.Nodes {
		if n != nil && n.Status == nodePaused {
			return true
		}
	}
	return false
}

// Company runs the hierarchy. Build one per run via NewCompany.
type Company struct {
	mu      sync.Mutex
	active  int // independent turns (Run, Steer and supervisor reactions)
	closing bool
	drained chan struct{} // closed after the last turn persists during shutdown
	saveMu  sync.Mutex    // serialize snapshots and atomic replacement of the state file
	opts    CompanyOpts
	base    Options // template engine options (root workspace, registry, pricing…)
	st      *CompanyState
	slots   *Slots
	store   *session.Store
	root    string
	ctx     context.Context
	chats   map[string][]ChatLine // event-driven per-node chat rendering (race-free)
	seq     int
	askSeq  int
	pending map[string]chan string // live permission ask → decision channel
	// AskHook (tests / embedded UIs): intercepts permission asks; true approves
	AskHook func(node *CompanyNode, op, target string) bool
}

// ChatLine is one rendered row of a node's chat view.
type ChatLine struct {
	Kind   string `json:"kind"` // brief | reply | tool | note | user | steer | parent
	Text   string `json:"text"`
	Detail string `json:"detail,omitempty"` // full tool/subagent output for expandable rows
	Author string `json:"author,omitempty"`
	Source string `json:"source,omitempty"` // user|assistant|subagent|tool|parent|system
}

// ChatLine clone helper keeps Detail intact in snapshots
func cloneChatLine(l ChatLine) ChatLine { return l }

// NewCompany wires a company run on top of an existing engine's options.
func NewCompany(base Options, opts CompanyOpts) *Company {
	if opts.RootAgent == "" {
		opts.RootAgent = "director"
	}
	if opts.MaxAgents <= 0 {
		opts.MaxAgents = 64
	}
	if base.MaxSteps <= 0 {
		base.MaxSteps = 25
	}
	return &Company{
		opts:  opts,
		base:  base,
		slots: NewSlots(opts.MaxParallel),
		store: base.Store,
		root:  base.Root,
		chats: map[string][]ChatLine{},
	}
}

// ResumeCompany reopens a saved (or interrupted) company as a live company.
// Every node stays resumable: done/failed/stopped nodes continue their chat,
// and nodes left working/waiting by an interrupted process restart cleanly.
// Chats are hydrated from the persisted transcripts so both the TUI and web UI
// keep the whole conversation visible while continuing it.
func ResumeCompany(base Options, st CompanyState, opts CompanyOpts) *Company {
	if opts.Task == "" {
		opts.Task = st.Task
	}
	if opts.RootAgent == "" {
		opts.RootAgent = st.RootAgent
	}
	if opts.MaxParallel == 0 {
		opts.MaxParallel = st.MaxParallel
	}
	if opts.MaxDepth == 0 {
		opts.MaxDepth = st.MaxDepth
	}
	if opts.MaxAgents == 0 {
		opts.MaxAgents = st.MaxAgents
	}
	if len(opts.AllowedProviders) == 0 {
		opts.AllowedProviders = append([]string(nil), st.AllowedProviders...)
	}
	if len(opts.AllowedModels) == 0 {
		opts.AllowedModels = append([]string(nil), st.AllowedModels...)
	}
	c := NewCompany(base, opts)
	if st.Nodes == nil {
		st.Nodes = map[string]*CompanyNode{}
	}
	// Stale permission asks from a previous process have no waiter anymore.
	for i := range st.PermLog {
		if st.PermLog[i].Answer == "" {
			st.PermLog[i].Answer = "denied"
		}
	}
	maxSeq := 0
	for id, n := range st.Nodes {
		if n == nil {
			continue
		}
		n.eng = nil
		n.cancel = nil
		n.ctx = nil
		n.waitingFor = ""
		n.notices = nil
		var num int
		if _, err := fmt.Sscanf(id, "n%d", &num); err == nil && num > maxSeq {
			maxSeq = num
		}
	}
	c.st = &st
	c.chats = map[string][]ChatLine{}
	for _, id := range st.Order {
		if n := st.Nodes[id]; n != nil {
			c.chats[id] = hydrateChat(n)
		}
	}
	c.seq = maxSeq
	c.askSeq = len(st.PermLog)
	return c
}

// Open attaches a context to a resumed company (Steer/resume runs use it).
func (c *Company) Open(ctx context.Context) {
	if ctx == nil {
		ctx = context.Background()
	}
	c.mu.Lock()
	c.ctx = ctx
	c.mu.Unlock()
}

// hydrateChat turns a persisted transcript back into browseable chat rows.
func hydrateChat(n *CompanyNode) []ChatLine {
	var out []ChatLine
	for _, m := range n.Messages {
		switch m.Role {
		case "user":
			kind, author := "user", "user"
			switch m.Origin {
			case "parent":
				kind, author = "parent", m.Agent
				if author == "" {
					author = "parent"
				}
			case "steer", "user":
				kind = "user"
			}
			out = append(out, ChatLine{Kind: kind, Text: m.Content, Author: author, Source: m.Origin})
		case "assistant":
			text := stripToolSpans(m.Content)
			if strings.TrimSpace(text) != "" {
				out = append(out, ChatLine{Kind: "reply", Text: text, Author: n.Name, Source: "assistant"})
			}
		case "tool":
			text := strings.TrimSpace(strings.TrimPrefix(m.Content, "TOOL RESULTS for "))
			if i := strings.IndexByte(text, ':'); i > 0 && i < 40 {
				text = strings.TrimSpace(text[:i])
			}
			if text == "" {
				continue
			}
			out = append(out, ChatLine{Kind: "tool", Text: "← " + firstLine(text), Detail: m.Content, Author: "tool", Source: "tool"})
		}
	}
	return out
}

// stripToolSpans removes raw <tool>…</tool> protocol blocks (and native DSML
// tool markup some routable models emit instead) from text.
func stripToolSpans(s string) string {
	for {
		i := strings.Index(s, "<tool")
		if i < 0 {
			break
		}
		j := strings.Index(s[i:], "</tool>")
		if j < 0 {
			s = s[:i]
			break
		}
		s = s[:i] + s[i+j+len("</tool>"):]
	}
	return strings.TrimSpace(stripDSMLSpans(s))
}

// State returns an independent snapshot for renderers and persistence.
func (c *Company) State() CompanyState {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.st == nil {
		return CompanyState{Nodes: map[string]*CompanyNode{}}
	}
	snap := *c.st
	snap.AllowedProviders = append([]string(nil), c.st.AllowedProviders...)
	snap.AllowedModels = append([]string(nil), c.st.AllowedModels...)
	snap.Order = append([]string(nil), c.st.Order...)
	snap.PermLog = append([]PermRequest(nil), c.st.PermLog...)
	snap.AlwaysAllowed = append([]string(nil), c.st.AlwaysAllowed...)
	snap.Nodes = map[string]*CompanyNode{}
	for id, n := range c.st.Nodes {
		n.mu.Lock()
		cp := &CompanyNode{
			ID: n.ID, Parent: n.Parent, Name: n.Name, Agent: n.Agent,
			Provider: n.Provider, Model: n.Model, Mode: n.Mode,
			Instruction: n.Instruction, Depth: n.Depth, Status: n.Status,
			Summary: n.Summary, Err: n.Err, Tokens: n.Tokens,
			StartedAt: n.StartedAt, EndedAt: n.EndedAt,
			Messages: append([]model.Message(nil), n.Messages...),
		}
		n.mu.Unlock()
		snap.Nodes[id] = cp
	}
	return snap
}

// Chats returns the per-node rendered chat rows (event-driven snapshots).
func (c *Company) Chats() map[string][]ChatLine {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make(map[string][]ChatLine, len(c.chats))
	for k, v := range c.chats {
		rows := make([]ChatLine, 0, len(v))
		for _, line := range v {
			if strings.Contains(line.Text, "<tool") || strings.Contains(line.Text, "<｜｜DSML｜｜") {
				line.Text = stripToolSpans(line.Text)
				if strings.TrimSpace(line.Text) == "" {
					continue
				}
			}
			rows = append(rows, line)
		}
		out[k] = rows
	}
	return out
}

// appendChat appends a rendered row to one node's chat view (mu held).
// Streaming token rows merge into the last reply row so the live chat stays
// readable instead of one row per token.
func (c *Company) appendChat(n *CompanyNode, line ChatLine) {
	rows := c.chats[n.ID]
	if (line.Kind == "reply" || line.Kind == "steer") && len(rows) > 0 && rows[len(rows)-1].Kind == line.Kind && rows[len(rows)-1].Source == line.Source && rows[len(rows)-1].Author == line.Author {
		rows[len(rows)-1].Text += line.Text
		c.chats[n.ID] = rows
		return
	}
	c.chats[n.ID] = append(rows, line)
}

// Slots exposes the parallel limiter for status bars.
func (c *Company) Slots() *Slots { return c.slots }

// PendingPerms lists unresolved permission requests (sidebar rows).
func (c *Company) PendingPerms() []PermRequest {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.st == nil {
		return nil
	}
	var out []PermRequest
	for _, p := range c.st.PermLog {
		if p.Answer == "" {
			out = append(out, p)
		}
	}
	return out
}

// DecidePerm resolves a pending permission request: "a"/approve, "l"/always,
// "d"/deny.
func (c *Company) DecidePerm(id, decision string) bool {
	decision = strings.ToLower(strings.TrimSpace(decision))
	switch decision {
	case "allow", "approve", "approved", "a":
		decision = "approved"
	case "l", "always", "all":
		decision = "always"
	case "deny", "denied", "d", "":
		decision = "denied"
	}
	c.mu.Lock()
	var ch chan string
	for i := range c.st.PermLog {
		p := &c.st.PermLog[i]
		if p.ID == id && p.Answer == "" {
			ch = c.permChan(id)
			if ch == nil {
				break
			}
			if decision == "always" && !permission.Remember(p.Op, p.Target) {
				decision = "denied"
			}
			p.Answer = decision
			p.CanRemember = false
			break
		}
	}
	c.mu.Unlock()
	c.save()
	if ch != nil {
		ch <- decision
		close(ch)
		return true
	}
	return false
}

// permChan returns (and forgets) the decision channel of a pending ask.
func (c *Company) permChan(id string) chan string {
	if c.pending == nil {
		return nil
	}
	ch := c.pending[id]
	delete(c.pending, id)
	return ch
}

func containsStr(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// --- persistence --------------------------------------------------------------

func (c *Company) dir() string { return filepath.Join(c.root, ".nexuscode", "company") }

func (c *Company) path() string { return filepath.Join(c.dir(), c.st.ID+".json") }

func (c *Company) save() {
	// Take the snapshot after acquiring saveMu so an older concurrent save
	// cannot replace a newer one, or share its temporary file.
	c.saveMu.Lock()
	defer c.saveMu.Unlock()
	c.writeSnapshot(c.State())
}
func (c *Company) writeSnapshot(st CompanyState) {
	if st.ID == "" {
		return
	}
	b, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return
	}
	_ = os.MkdirAll(c.dir(), 0o755)
	path := filepath.Join(c.dir(), st.ID+".json")
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return
	}
	_ = os.Rename(tmp, path)
}

// ListCompanies returns the persisted company runs, newest first.
func ListCompanies(root string) []CompanyState {
	entries, err := os.ReadDir(filepath.Join(root, ".nexuscode", "company"))
	if err != nil {
		return nil
	}
	var out []CompanyState
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(root, ".nexuscode", "company", e.Name()))
		if err != nil {
			continue
		}
		var st CompanyState
		if json.Unmarshal(b, &st) == nil {
			out = append(out, st)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Created > out[j].Created })
	return out
}

// LoadCompany loads one persisted run by id (or "" = newest).
func LoadCompany(root, id string) (*CompanyState, error) {
	if id == "" {
		list := ListCompanies(root)
		if len(list) == 0 {
			return nil, errors.New("no company runs saved yet — run /company \"task\" first")
		}
		return &list[0], nil
	}
	b, err := os.ReadFile(filepath.Join(root, ".nexuscode", "company", id+".json"))
	if err != nil {
		return nil, fmt.Errorf("company run %q not found", id)
	}
	var st CompanyState
	if err := json.Unmarshal(b, &st); err != nil {
		return nil, err
	}
	return &st, nil
}

// RenderTree renders the company graph as plain text (CLI / REPL / docs).
func RenderTree(st *CompanyState) string {
	var b strings.Builder
	icon := map[string]string{
		nodePending: "◌", nodeWorking: "▶", nodeWaiting: "⏳",
		nodeDone: "✓", nodeFailed: "✗", nodePaused: "⏸", nodeStopped: "⏹",
	}
	var walk func(id string, prefix string, last bool)
	walk = func(id, prefix string, last bool) {
		n := st.Nodes[id]
		if n == nil {
			return
		}
		branch := "├─ "
		if last {
			branch = "└─ "
		}
		line := fmt.Sprintf("%s%s%s %s [%s/%s] %s", prefix, branch, icon[n.Status], n.Name, n.Provider, n.Model, n.Status)
		if n.Tokens > 0 {
			line += fmt.Sprintf(" · %d tok", n.Tokens)
		}
		if n.Err != "" {
			line += " · " + firstLine(n.Err)
		}
		b.WriteString(line + "\n")
		kids := children(st, id)
		for i, kid := range kids {
			childPrefix := prefix + "│  "
			if last {
				childPrefix = prefix + "   "
			}
			walk(kid, childPrefix, i == len(kids)-1)
		}
	}
	kids := []string{}
	if root := st.Nodes[st.Root]; root != nil {
		kids = children(st, st.Root)
		b.WriteString(fmt.Sprintf("%s %s [%s/%s] %s", icon[root.Status], root.Name,
			root.Provider, root.Model, root.Status) + "\n")
		for i, kid := range kids {
			walk(kid, "", i == len(kids)-1)
		}
	}
	return strings.TrimRight(b.String(), "\n")
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

func children(st *CompanyState, id string) []string {
	var out []string
	for _, k := range st.Order {
		if st.Nodes[k].Parent == id {
			out = append(out, k)
		}
	}
	return out
}
