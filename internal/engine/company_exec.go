package engine

// Company runtime (part 3): node execution, per-node engines, the
// permission queue and the top-level Run.

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/SeedHosein/nexuscode/internal/agent"
	"github.com/SeedHosein/nexuscode/internal/model"
	"github.com/SeedHosein/nexuscode/internal/permission"
	"github.com/SeedHosein/nexuscode/internal/session"
	"github.com/SeedHosein/nexuscode/internal/tools"
)

// ErrRecoveryPaused signals a resumable turn, not a successful report.
var ErrRecoveryPaused = errors.New("empty response; recovery paused")

// Run executes the whole company: a root agent over the task, recursively
// delegating through hire/talk, until it reports the final result.
func (c *Company) Run(ctx context.Context) (string, error) {
	c.mu.Lock()
	if c.closing {
		c.mu.Unlock()
		return "", context.Canceled
	}
	if c.st != nil {
		c.mu.Unlock()
		return "", errors.New("company already initialized; use Steer")
	}
	c.ctx = ctx
	c.active++
	_, agOK := c.base.Env.Agents.Get(c.opts.RootAgent)
	rootName := c.opts.RootAgent
	if !agOK {
		rootName = "build"
		c.opts.RootAgent = "build"
	}
	id := "c" + time.Now().UTC().Format("20060102-150405") + fmt.Sprintf("-%04d", time.Now().UTC().Nanosecond()%10000)
	c.st = &CompanyState{
		ID:               id,
		Task:             c.opts.Task,
		Created:          stamp(),
		RootAgent:        rootName,
		MaxParallel:      c.opts.MaxParallel,
		MaxDepth:         c.opts.MaxDepth,
		MaxAgents:        c.opts.MaxAgents,
		AllowedProviders: c.opts.AllowedProviders,
		AllowedModels:    c.opts.AllowedModels,
		Nodes:            map[string]*CompanyNode{},
	}
	root := &CompanyNode{
		ID:          "n0",
		Name:        rootName,
		Agent:       rootName,
		Provider:    c.base.ProviderName,
		Model:       c.base.ModelName,
		Instruction: c.opts.Task,
		Status:      nodePending,
		StartedAt:   stamp(),
	}
	ctx = c.startLocked(root, ctx)
	c.st.Root = root.ID
	c.st.Nodes[root.ID] = root
	c.st.Order = []string{root.ID}
	c.mu.Unlock()
	c.emitNode(root, "phase", fmt.Sprintf("company %s: %s starts the task (max parallel: %s)", id, root.Name, maxParallelLabel(c.opts.MaxParallel)), nil)
	c.save()

	final, err := c.runNode(ctx, root, root.Instruction)
	if errors.Is(err, ErrRecoveryPaused) {
		c.emitNode(root, "phase", "company: paused — resume with /company open "+id, nil)
	} else if err != nil && !errors.Is(err, context.Canceled) {
		c.emitNode(root, "phase", "company: failed — "+err.Error(), nil)
	} else if errors.Is(err, context.Canceled) {
		c.emitNode(root, "phase", "company: stopped by user — partial reports stay in the graph (/company open "+id+")", nil)
	} else {
		c.emitNode(root, "phase", "company: complete — open the graph with /company open (id "+id+")", nil)
	}
	_ = session.HistoryAppend(c.root, c.base.Session.ID, "company", "/company "+c.opts.Task+" → "+id)
	c.finishTurn()
	return final, err
}

func maxParallelLabel(n int) string {
	if n <= 0 {
		return "unlimited"
	}
	return fmt.Sprint(n)
}

// finishTurn publishes Done only after the last independent turn and all
// its nested tools, reports and callbacks have drained and been saved.
func (c *Company) finishTurn() {
	c.saveMu.Lock()
	defer c.saveMu.Unlock()
	c.mu.Lock()
	defer c.mu.Unlock()
	c.active--
	c.st.Done = c.active == 0
	c.writeSnapshot(*c.st)
	if c.st.Done && c.drained != nil {
		close(c.drained)
	}
}

// startLocked reserves exclusive engine ownership before exposing a turn.
func (c *Company) startLocked(n *CompanyNode, ctx context.Context) context.Context {
	n.ctx, n.cancel = context.WithCancel(ctx)
	n.Status = nodeWorking
	n.childPause = nil
	n.Err = ""
	n.EndedAt = ""
	return n.ctx
}

const followUp = "Address the message above and update your report."

func (c *Company) runNode(ctx context.Context, node *CompanyNode, prompt string) (string, error) {
	c.save()
	c.mu.Lock()
	eng := node.eng
	initial := eng == nil
	c.mu.Unlock()
	var err error
	if eng == nil && ctx.Err() == nil {
		ag, _ := c.base.Env.Agents.Get(node.Agent)
		eng, err = c.buildNodeEngine(node, ag)
		c.mu.Lock()
		node.eng = eng
		c.mu.Unlock()
	}
	var final string
	for {
		if err == nil && ctx.Err() == nil {
			final, err = eng.Run(ctx, prompt)
		}
		c.mu.Lock()
		if node.childPause != nil && node.Status != nodeStopped {
			err = node.childPause
			final = ""
		} else if ctx.Err() != nil {
			err = ctx.Err()
		}
		if eng != nil {
			node.Tokens = eng.opts.Session.Tokens
			node.Messages = append([]model.Message(nil), eng.opts.Session.Messages...)
		}
		if errors.Is(err, ErrRecoveryPaused) {
			for _, notice := range node.notices {
				c.recordNotice(node, notice)
			}
			// A resumed node rebuilds a fresh engine so budget counters and
			// provider state do not carry over from the paused attempt.
			node.eng = nil
			break
		}
		if len(node.notices) > 0 && ctx.Err() == nil && eng != nil {
			prompt = strings.Join(node.notices, "\n")
			node.notices = nil
			err = nil
			c.mu.Unlock()
			continue
		}
		break
	}
	node.cancel()
	node.cancel = nil
	node.notices = nil
	node.Summary = stripToolSpans(final)
	final = node.Summary
	node.EndedAt = stamp()
	tokens := node.Tokens
	switch {
	case errors.Is(err, ErrRecoveryPaused):
		node.Status = nodePaused
		node.Err = err.Error()
		final = ""
	case err == nil:
		node.Status = nodeDone
	case errors.Is(err, context.Canceled):
		node.Status = nodeStopped
		node.Err = "stopped by user"
		final = ""
	default:
		node.Status = nodeFailed
		node.Err = err.Error()
	}
	if node.ID == c.st.Root {
		c.st.Final = final
	}
	c.mu.Unlock()
	c.save()
	if err == nil && !initial {
		return final, nil
	}
	if err == nil {
		c.emitNode(node, "phase", fmt.Sprintf("company: %s finished (%d tok)", node.Name, tokens), nil)
	} else if errors.Is(err, ErrRecoveryPaused) {
		c.emitNode(node, "phase", "company: "+node.Name+" paused — "+firstLine(err.Error()), nil)
	} else if errors.Is(err, context.Canceled) {
		c.emitNode(node, "phase", "company: "+node.Name+" stopped by user", nil)
	} else {
		c.emitNode(node, "phase", "company: "+node.Name+" failed — "+firstLine(err.Error()), nil)
	}
	return final, err
}

// buildNodeEngine assembles one node's engine: persona + per-employee
// routing + company tools + the shared permission queue and slot limiter.
func (c *Company) buildNodeEngine(node *CompanyNode, ag *agent.Agent) (*Engine, error) {
	agCopy := &agent.Agent{Name: node.Agent, Description: "company node"}
	if ag != nil {
		*agCopy = *ag
	}
	// routing priority: explicit hire choice → agent defaults (already baked
	// into node.Provider/Model by hire) → parent's routing
	agCopy.Provider = ""
	agCopy.Model = ""

	opts := c.base
	opts.Agent = agCopy
	opts.ProviderName = node.Provider
	opts.ModelName = node.Model
	opts.Slots = c.slots
	// Both failover and compaction build fallback routes directly from the
	// registry, without the employee's explicit model override.
	if len(c.opts.AllowedProviders) > 0 || len(c.opts.AllowedModels) > 0 {
		opts.Fallbacks = nil
		for _, name := range c.base.Fallbacks {
			cfg, ok := opts.Reg.Cfg[name]
			if !ok || name == "" || !providerAllowed(c.opts.AllowedProviders, name) {
				continue
			}
			mdl := cfg.Model
			if name == opts.Reg.Active && opts.Reg.Model != "" {
				mdl = opts.Reg.Model
			}
			if providerAllowed(c.opts.AllowedModels, mdl) {
				opts.Fallbacks = append(opts.Fallbacks, name)
			}
		}
	}

	// per-node isolated transcript, persisted with the company state
	ephemeral := *c.base.Session
	ephemeral.ID = c.st.ID + "-" + node.ID
	ephemeral.Name = node.Name
	ephemeral.Messages = append([]model.Message(nil), node.Messages...)
	ephemeral.Todos = nil
	ephemeral.Tokens = node.Tokens
	opts.Session = &ephemeral
	opts.Store = c.store
	opts.Events = c.nodeEvents(node)
	opts.Ask = c.askFor(node)
	opts.Perms = permission.New("default")
	if c.base.Perms != nil {
		// Keep configured rules and guards, but isolate node callbacks and
		// persona read-only changes from the base and sibling engines.
		policy := *c.base.Perms
		opts.Perms = &policy
	}
	opts.MaxSteps = nodeMaxSteps(agCopy, c.base.MaxSteps)
	opts.Tools = c.registryFor(node)

	eng, err := New(opts)
	if err != nil {
		return nil, err
	}
	eng.joinTools = true
	eng.system = eng.composeSystem() + CompanyProtocol(node, c.opts.AllowedProviders, c.opts.AllowedModels)
	return eng, nil
}

// A company node often needs dozens of read/edit/test cycles. The global
// max_steps setting is tuned for short interactive turns (and may be as low as
// 8), and the engine fallback is 25; inheriting either cut employees off around
// 10–27 steps. Company nodes therefore get a generous floor while a persona's
// own positive step limit still takes precedence.
const companyMinMaxSteps = 100

func nodeMaxSteps(ag *agent.Agent, def int) int {
	if ag != nil && ag.MaxSteps > 0 {
		return ag.MaxSteps
	}
	if def < companyMinMaxSteps {
		return companyMinMaxSteps
	}
	return def
}

// registryFor clones the base registry and adds the company tools bound to
// this node (hire spawns employees, talk continues their chats).
func (c *Company) registryFor(node *CompanyNode) *tools.Registry {
	reg := c.base.Tools.Filter(c.base.Tools.Names())
	reg.Register(&hireTool{c: c, node: node}, hireSchema())
	reg.Register(&talkTool{c: c, node: node}, talkSchema())
	return reg
}

// nodeEvents routes engine events into the per-node chat view + global feed.
// Every forwarded event carries explicit source attribution: the user,
// assistant, tool, a subagent, or the parent/manager agent.
func (c *Company) nodeEvents(node *CompanyNode) func(Event) {
	return func(ev Event) {
		c.mu.Lock()
		src := "assistant"
		if node.Parent != "" {
			src = "subagent"
		}
		parentName := ""
		if p := c.st.Nodes[node.Parent]; p != nil {
			parentName = p.Name
		}
		if tevSrc, _ := ev.Data["source"].(string); tevSrc == "subagent" && ev.Data["agent"] != nil {
			src = "subagent"
		}
		author := node.Name
		switch ev.Type {
		case "tool_start", "tool_end", "tool_token":
			src = "tool"
			author = ev.Tool
		case "user_steer":
			src = "user"
			author = "user"
		case "parent_guidance":
			src = "parent"
			if pa, _ := ev.Data["parent_agent"].(string); pa != "" {
				author = pa
			}
		case "steer_token", "steer_start", "steer_result":
			src = "assistant"
		}
		switch ev.Type {
		case "token":
			c.appendChat(node, ChatLine{Kind: "reply", Text: ev.Content, Author: node.Name, Source: src})
		case "tool_start":
			c.appendChat(node, ChatLine{Kind: "tool", Text: "→ " + ev.Tool + " " + truncate(argsPreview(ev.Data), 160), Detail: argsPreview(ev.Data), Author: ev.Tool, Source: "tool"})
		case "tool_end":
			// The engine records the tool result before this event. Interrupting
			// inside hire/talk instead would race the append and lose the report.
			if node.childPause != nil && (ev.Tool == "hire" || ev.Tool == "talk") {
				node.cancel()
			}
			c.appendChat(node, ChatLine{Kind: "tool", Text: "← " + ev.Tool + " [" + fmt.Sprint(ev.Data["status"]) + "]", Detail: ev.Content, Author: ev.Tool, Source: "tool"})
		case "tool_token":
			// live tool output is previewed in the expandable tool row; tokens
			// are not appended as separate chat rows
		case "user_steer":
			c.appendChat(node, ChatLine{Kind: "user", Text: ev.Content, Author: "user", Source: "user"})
		case "steer_token":
			c.appendChat(node, ChatLine{Kind: "steer", Text: ev.Content, Author: node.Name, Source: "assistant"})
		case "steer_result":
			if rows := c.chats[node.ID]; len(rows) == 0 || rows[len(rows)-1].Kind != "steer" {
				if ev.Content != "" {
					c.appendChat(node, ChatLine{Kind: "steer", Text: ev.Content, Author: node.Name, Source: "assistant"})
				}
			}
		case "parent_guidance":
			c.appendChat(node, ChatLine{Kind: "parent", Text: ev.Content, Author: fmt.Sprint(ev.Data["parent_agent"]), Source: "parent"})
		case "phase":
			if strings.HasPrefix(ev.Content, "recovery:") {
				c.appendChat(node, ChatLine{Kind: "note", Text: ev.Content, Author: node.Name, Source: "system"})
			}
		case "info":
			if ev.Content != "" && !strings.HasPrefix(ev.Content, "step ") {
				c.appendChat(node, ChatLine{Kind: "note", Text: ev.Content, Author: node.Name, Source: "system"})
			}
		}
		c.mu.Unlock()
		if c.base.Events != nil {
			ev2 := ev
			ev2.Data = map[string]any{}
			for k, v := range ev.Data {
				ev2.Data[k] = v
			}
			ev2.Data["company"] = c.st.ID
			ev2.Data["node"] = node.ID
			ev2.Data["node_name"] = node.Name
			ev2.Data["source"] = src
			ev2.Data["agent"] = author
			ev2.Data["role"] = src
			if parentName != "" {
				ev2.Data["parent_agent"] = parentName
			}
			c.base.Events(ev2)
		}
	}
}

func argsPreview(data map[string]any) string {
	if data == nil {
		return ""
	}
	if a, ok := data["args"]; ok {
		return truncate(fmt.Sprint(a), 160)
	}
	return ""
}

// emitNode publishes a company-level phase event.
func (c *Company) emitNode(node *CompanyNode, typ, content string, data map[string]any) {
	if c.base.Events == nil {
		return
	}
	d := map[string]any{"company": c.st.ID, "node": node.ID, "node_name": node.Name}
	for k, v := range data {
		d[k] = v
	}
	c.base.Events(Event{Type: typ, Content: content, Data: d})
}

// recordNotice retains supervisor context without restarting paused work.
func (c *Company) recordNotice(node *CompanyNode, notice string) {
	c.appendMessage(node, model.Message{Role: "user", Origin: "parent", Agent: "company", Content: notice, Time: stamp()})
}

// appendMessage adds a message to a node's transcript (parent-side writes:
// guidance queues; the node's engine owns its own appends).
func (c *Company) appendMessage(n *CompanyNode, m model.Message) {
	n.mu.Lock()
	n.Messages = append(n.Messages, m)
	if n.eng != nil {
		n.eng.opts.Session.Messages = append([]model.Message(nil), n.Messages...)
	}
	n.mu.Unlock()
}

// askFor is the per-node permission callback: live runs queue the request
// into the sidebar and block; headless runs auto-approve.
func (c *Company) askFor(node *CompanyNode) func(op, target string) bool {
	return func(op, target string) bool {
		c.mu.Lock()
		waitCtx := node.ctx
		if waitCtx == nil {
			waitCtx = c.ctx
		}
		if waitCtx == nil {
			waitCtx = context.Background()
		}
		if waitCtx.Err() != nil {
			c.mu.Unlock()
			return false
		}
		if c.opts.AutoApprove {
			c.mu.Unlock()
			return !permission.FreshConsent(op)
		}
		if c.AskHook != nil {
			c.mu.Unlock()
			if c.AskHook(node, op, target) {
				return true
			}
			c.notifyParentOfDeny(node, op, target)
			return false
		}
		c.askSeq++
		id := fmt.Sprintf("p%d", c.askSeq)
		for hasPermID(c.st.PermLog, id) {
			c.askSeq++
			id = fmt.Sprintf("p%d", c.askSeq)
		}
		req := PermRequest{ID: id, Node: node.ID, Agent: node.Name, Op: op, Target: target, CanRemember: permission.CanRemember(op, target)}
		c.st.PermLog = append(c.st.PermLog, req)
		ch := make(chan string, 1)
		if c.pending == nil {
			c.pending = map[string]chan string{}
		}
		c.pending[id] = ch
		c.mu.Unlock()
		c.emitNode(node, "phase", fmt.Sprintf("company: %s needs permission — %s %s", node.Name, op, target), nil)
		// Give the user (TUI sidebar / web modal) a bounded window to answer.
		// An unanswered request is denied so a closed UI cannot wedge a run.
		timeout := time.NewTimer(10 * time.Minute)
		defer timeout.Stop()

		select {
		case d := <-ch:
			if d == "approved" || d == "always" {
				return true
			}
			c.notifyParentOfDeny(node, op, target)
			return false
		case <-timeout.C:
			c.mu.Lock()
			for i := range c.st.PermLog {
				if c.st.PermLog[i].ID == id && c.st.PermLog[i].Answer == "" {
					c.st.PermLog[i].Answer = "denied"
				}
			}
			c.permChan(id)
			c.mu.Unlock()
			c.notifyParentOfDeny(node, op, target)
			return false
		case <-waitCtx.Done():
			c.DecidePerm(id, "denied")
			return false
		}
	}
}

func hasPermID(log []PermRequest, id string) bool {
	for _, p := range log {
		if p.ID == id {
			return true
		}
	}
	return false
}
