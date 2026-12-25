package engine

// Company runtime (part 2): the recursive run loop, the hire/talk tools,
// the per-node permission queue and the deny→parent escalation flow.

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/SeedHosein/nexuscode/internal/agent"
	"github.com/SeedHosein/nexuscode/internal/model"
	"github.com/SeedHosein/nexuscode/internal/tools"
)

// CompanyProtocol is appended to every company node's system prompt: it
// teaches hiring, per-employee routing and supervision.
func CompanyProtocol(n *CompanyNode, allowedProviders, allowedModels []string) string {
	var b strings.Builder
	b.WriteString(`
# Company protocol
You operate inside a company: a recursive hierarchy of agents. You are "` + n.Name + `".
- Work small jobs yourself with your tools. Anything that splits naturally into two or more
  independent pieces of work should be DELEGATED: hire employees with the hire tool.
- Hire as many employees as the work needs (2 or more when delegating); each employee gets its
  own persona (agent), provider and model — choose them deliberately per employee:
  planner/architect-style work to a read-only persona on a strong model, mechanical work to a
  coder persona on a fast model. You are accountable for their results.
- Team size is yours to decide and it is not fixed up front: hire more employees whenever new
  work appears, at the start or halfway through, and stop hiring when you have enough. You are
  never expected to pre-plan the whole org chart.
- Employees can hire employees of their own, as many as their piece of work needs — the same
  freedom applies at every level. Give each one a precise, self-contained brief:
  the goal, the files/paths involved, the expected artefact and how you will verify it.
- SUPERVISE: hire returns each employee's final report. Read it critically — if the work is
  wrong, incomplete or unverified, continue the employee's chat with the talk tool and ask for
  concrete fixes (they keep their full context). Repeat until you accept the result.
- If the user denies an employee a permission, you will be notified with what the employee has
  done so far and what it asked for; send it guidance with talk so it can continue another way.
- Waiting for employees does not consume run capacity; their actual work does.
- Finish with a clear final report: what was built, by whom (employee names), verification
  results and any follow-ups. Do not stop while any employee's report is unresolved.
`)
	if len(allowedProviders) > 0 {
		b.WriteString("- The user RESTRICTS employee providers to: " + strings.Join(allowedProviders, ", ") +
			" (hire requests with other providers are rejected).\n")
	}
	if len(allowedModels) > 0 {
		b.WriteString("- The user RESTRICTS employee models to: " + strings.Join(allowedModels, ", ") +
			" (hire requests with other models are rejected).\n")
	}
	return b.String()
}

// hireSchema / talkSchema — JSON schemas for the two company tools.
func hireSchema() map[string]any {
	return map[string]any{
		"type":     "object",
		"required": []string{"name", "task", "agent", "provider", "model"},
		"properties": map[string]any{
			"name":     map[string]any{"type": "string", "description": "short display name for the employee, e.g. api-builder"},
			"task":     map[string]any{"type": "string", "description": "precise, self-contained brief: goal, paths, expected artefact, verification"},
			"agent":    map[string]any{"type": "string", "description": "employee persona (agent name), e.g. build, plan, architect, test, docs, manager"},
			"provider": map[string]any{"type": "string", "description": "provider name for THIS employee (you choose per employee)"},
			"model":    map[string]any{"type": "string", "description": "model name for THIS employee"},
		},
	}
}

func talkSchema() map[string]any {
	return map[string]any{
		"type":     "object",
		"required": []string{"id", "message"},
		"properties": map[string]any{
			"id":      map[string]any{"type": "string", "description": "employee id returned by hire"},
			"message": map[string]any{"type": "string", "description": "guidance, fix requests or questions for the employee"},
		},
	}
}

// hireTool spawns one employee and blocks until its subtree finishes.
type hireTool struct {
	c    *Company
	node *CompanyNode
}

func (h *hireTool) Name() string   { return "hire" }
func (h *hireTool) Op() string     { return "company" }
func (h *hireTool) SkipSlot() bool { return true } // waiting for employees ≠ running

func (h *hireTool) Schema() string {
	return "hire — spawn an employee agent (name, task, agent, provider, model) and wait for its report"
}

func (h *hireTool) Exec(ctx context.Context, args map[string]any, _ func(string)) (string, error) {
	get := func(k string) string { return strings.TrimSpace(tools.ArgsString(args, k)) }
	name, task := get("name"), get("task")
	agName, prov, mdl := get("agent"), get("provider"), get("model")
	if name == "" || task == "" || agName == "" {
		return "[hire] name, task and agent are required", nil
	}
	if prov == "" || mdl == "" {
		return "[hire] provider and model are required — route every employee deliberately", nil
	}
	c := h.c
	c.mu.Lock()
	if ctx.Err() != nil {
		c.mu.Unlock()
		return "", ctx.Err()
	}
	if c.opts.MaxDepth > 0 && h.node.Depth >= c.opts.MaxDepth {
		c.mu.Unlock()
		return fmt.Sprintf("[hire] delegation depth cap (%d) reached — do this work yourself with your tools", c.opts.MaxDepth), nil
	}
	if len(c.st.Nodes) >= c.opts.MaxAgents {
		c.mu.Unlock()
		return fmt.Sprintf("[hire] company agent cap (%d) reached — do the remaining work yourself", c.opts.MaxAgents), nil
	}
	if !providerAllowed(c.opts.AllowedProviders, prov) {
		allowed := "(any)"
		if len(c.opts.AllowedProviders) > 0 {
			allowed = strings.Join(c.opts.AllowedProviders, ", ")
		}
		c.mu.Unlock()
		return fmt.Sprintf("[hire] provider %q is not allowed by the user; allowed: %s", prov, allowed), nil
	}
	if !providerAllowed(c.opts.AllowedModels, mdl) {
		allowed := "(any)"
		if len(c.opts.AllowedModels) > 0 {
			allowed = strings.Join(c.opts.AllowedModels, ", ")
		}
		c.mu.Unlock()
		return fmt.Sprintf("[hire] model %q is not allowed by the user; allowed: %s", mdl, allowed), nil
	}
	c.seq++
	ag, agOK := c.base.Env.Agents.Get(agName)
	// employee routing fallback: agent defaults → parent's routing
	node := &CompanyNode{
		ID:          fmt.Sprintf("n%d", c.seq),
		Parent:      h.node.ID,
		Name:        name,
		Agent:       agName,
		Provider:    firstNonEmpty(prov, agentProvider(ag), h.node.Provider),
		Model:       firstNonEmpty(mdl, agentModel(ag), h.node.Model),
		Instruction: task,
		Depth:       h.node.Depth + 1,
		Status:      nodePending,
		StartedAt:   stamp(),
	}
	if !agOK || ag == nil {
		node.Agent = "build"
		node.Messages = []model.Message{{Role: "user", Content: "[company] unknown agent \"" + agName + "\" — running as build instead", Time: stamp()}}
	}
	c.st.Nodes[node.ID] = node
	c.st.Order = append(c.st.Order, node.ID)
	childCtx := c.startLocked(node, ctx)
	h.node.Status = nodeWaiting
	h.node.waitingFor = node.ID
	c.mu.Unlock()
	c.emitNode(node, "phase", "company: "+h.node.Name+" hired "+node.Name+" ("+node.Agent+" on "+node.Provider+"/"+node.Model+")", nil)
	// The tool already runs in a slot-free goroutine. Join here rather than
	// detaching another worker that could outlive its supervising turn.
	summary, err := c.runNode(childCtx, node, task)
	c.mu.Lock()
	defer c.mu.Unlock()
	if ctx.Err() == nil {
		h.node.Status = nodeWorking
	}
	h.node.waitingFor = ""
	if errors.Is(err, context.Canceled) {
		return stopReport(node), nil
	}
	if err != nil {
		return fmt.Sprintf("[employee %s (%s) failed] error: %s", node.ID, node.Name, firstLine(err.Error())), nil
	}
	return fmt.Sprintf("[employee %s (%s) finished] final report:\n%s\n\nReview this report critically; if fixes are needed, continue the employee's chat with the talk tool (id=%s).", node.ID, node.Name, strings.TrimSpace(summary), node.ID), nil
}

// Queue escalations on the owning turn, never re-enter a running Engine.
func (c *Company) notifyParentOfDeny(node *CompanyNode, op, target string) {
	esc := fmt.Sprintf("[company] permission DENIED by the user for your employee %s (%s): %s on %q. Progress: %s. Review and send guidance via talk (id=%s).", node.ID, node.Name, op, target, c.progressOf(node), node.ID)
	c.mu.Lock()
	defer c.mu.Unlock()
	parent := c.st.Nodes[node.Parent]
	if c.closing || parent == nil || parent.Status == nodeStopped || node.ctx == nil || node.ctx.Err() != nil {
		return
	}
	if parent.cancel != nil {
		if parent.ctx.Err() != nil || (parent.eng != nil && parent.eng.SteerFrom("company", "company", esc)) {
			return
		}
		parent.notices = append(parent.notices, esc)
		return
	}
	ctx := c.reserveLocked(parent)
	go c.continueTurn(ctx, parent, esc)
}

// progressOf summarises what an employee has done so far (for escalations).
func (c *Company) progressOf(n *CompanyNode) string {
	c.mu.Lock()
	msgs := append([]model.Message(nil), n.Messages...)
	c.mu.Unlock()
	var b strings.Builder
	count := 0
	for i := len(msgs) - 1; i >= 0 && count < 8; i-- {
		m := msgs[i]
		if m.Role != "tool" {
			continue
		}
		line := firstLine(strings.TrimPrefix(m.Content, "TOOL RESULTS for "))
		if strings.TrimSpace(line) == "" {
			continue
		}
		b.WriteString("· " + truncate(line, 120) + "\n")
		count++
	}
	if b.Len() == 0 {
		return "(just started, no tool results yet)"
	}
	return "\n" + strings.TrimRight(b.String(), "\n")
}

// talkTool continues an employee's chat: guidance while it works, fix
// requests when it is done.
type talkTool struct {
	c    *Company
	node *CompanyNode
}

func (t *talkTool) Name() string   { return "talk" }
func (t *talkTool) Op() string     { return "company" }
func (t *talkTool) SkipSlot() bool { return true }

func (t *talkTool) Schema() string {
	return "talk — continue one of your employees' chats (id, message): supervision, fix requests, guidance"
}

func (t *talkTool) Exec(ctx context.Context, args map[string]any, _ func(string)) (string, error) {
	id := strings.TrimSpace(tools.ArgsString(args, "id"))
	msg := strings.TrimSpace(tools.ArgsString(args, "message"))
	if id == "" || msg == "" {
		return "[talk] id and message are required", nil
	}
	c := t.c
	c.mu.Lock()
	child := c.st.Nodes[id]
	if child == nil || child.Parent != t.node.ID {
		c.mu.Unlock()
		return fmt.Sprintf("[talk] %q is not one of your employees (check the id from hire)", id), nil
	}
	if ctx.Err() != nil {
		c.mu.Unlock()
		return "", ctx.Err()
	}
	if child.cancel != nil {
		ok := child.ctx.Err() == nil && child.eng != nil && child.eng.SteerFrom("parent", t.node.Name, msg)
		c.mu.Unlock()
		if ok {
			return "[employee still working; guidance delivered]", nil
		}
		return "[employee busy or stopping; guidance not delivered]", nil
	}
	if child.Status == nodeStopped {
		report := stopReport(child)
		c.mu.Unlock()
		return report, nil
	}
	childCtx := c.startLocked(child, ctx)
	t.node.waitingFor = id
	t.node.Status = nodeWaiting
	c.appendMessage(child, model.Message{Role: "user", Content: "[guidance from " + t.node.Name + "] " + msg, Origin: "parent", Agent: t.node.Name, Time: stamp()})
	c.mu.Unlock()
	c.emitNode(child, "parent_guidance", msg, map[string]any{"parent_agent": t.node.Name, "source": "parent"})
	final, err := c.runNode(childCtx, child, followUp)
	c.mu.Lock()
	defer c.mu.Unlock()
	t.node.waitingFor = ""
	if ctx.Err() == nil {
		t.node.Status = nodeWorking
	}
	if errors.Is(err, context.Canceled) {
		return stopReport(child), nil
	}
	if err != nil {
		return fmt.Sprintf("[employee %s failed on the follow-up: %v]", child.ID, err), nil
	}
	return fmt.Sprintf("[employee %s (%s) replied]\n%s\n\nKeep reviewing; talk again for more fixes.", child.ID, child.Name, strings.TrimSpace(final)), nil
}

// providerAllowed reports whether v passes the user filter (empty = any).
func providerAllowed(allowed []string, v string) bool {
	if len(allowed) == 0 {
		return true
	}
	return containsStr(allowed, v)
}

func agentProvider(a *agent.Agent) string {
	if a == nil {
		return ""
	}
	return a.Provider
}

func agentModel(a *agent.Agent) string {
	if a == nil {
		return ""
	}
	return a.Model
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}
