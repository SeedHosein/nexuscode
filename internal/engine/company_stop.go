package engine

import "fmt"

// Shutdown permanently closes admission, cancels the tree and waits for
// all independent turns, including detached supervisor reactions, to save.
// Call from outside turn callbacks.
func (c *Company) Shutdown() {
	c.mu.Lock()
	c.closing = true
	if c.active == 0 {
		c.mu.Unlock()
		return
	}
	if c.drained == nil {
		c.drained = make(chan struct{})
	}
	drained, root := c.drained, c.st.Root
	c.mu.Unlock()
	_ = c.StopNode(root)
	<-drained
}

// StopNode requests cancellation of an employee and its entire subtree.
// Status and permission decisions change immediately; cancellation is
// cooperative. Wait for Done before restarting a stopped root with Steer.
func (c *Company) StopNode(id string) error {
	c.mu.Lock()
	if c.st == nil || c.st.Nodes[id] == nil {
		c.mu.Unlock()
		return fmt.Errorf("unknown company node %q", id)
	}
	target := c.st.Nodes[id]
	stopped := map[string]bool{}
	for _, n := range c.st.Nodes {
		if n == nil {
			continue
		}
		for cur, depth := n, 0; cur != nil && depth < len(c.st.Nodes); cur, depth = c.st.Nodes[cur.Parent], depth+1 {
			if cur == target {
				if n.cancel != nil && n.ctx.Err() == nil {
					stopped[n.ID] = true
				}
				break
			}
		}
	}
	if len(stopped) == 0 {
		c.mu.Unlock()
		return fmt.Errorf("company node %s has no running work", id)
	}
	// Collect first: canceling a supervisor also cancels nested contexts.
	for id := range stopped {
		n := c.st.Nodes[id]
		n.cancel()
		n.Status = nodeStopped
		n.Err = "stopped by user"
	}
	// Resolve before releasing mu so a late Always cannot grant a rule.
	for i := range c.st.PermLog {
		p := &c.st.PermLog[i]
		if stopped[p.Node] && p.Answer == "" {
			p.Answer = "denied"
			c.permChan(p.ID)
		}
	}
	if target.cancel == nil {
		target.Status = nodeStopped
		target.Err = "stopped by user"
		target.EndedAt = stamp()
	}
	if id == c.st.Root {
		c.st.Final = ""
	}
	if parent := c.st.Nodes[target.Parent]; !c.closing && parent != nil && parent.Status != nodeStopped {
		notice := stopReport(target)
		c.appendChat(parent, ChatLine{Kind: "note", Text: notice, Source: "system", Author: "company"})
		if parent.Status == nodePaused {
			c.recordNotice(parent, notice)
		} else if parent.cancel == nil {
			ctx := c.reserveLocked(parent)
			go c.continueTurn(ctx, parent, notice)
		} else if parent.waitingFor != id && parent.ctx.Err() == nil {
			parent.notices = append(parent.notices, notice)
		}
	}
	c.mu.Unlock()
	c.save()
	return nil
}

func stopReport(n *CompanyNode) string {
	return fmt.Sprintf("[employee %s (%s) and subtree stopped by user] Assignment: %s. Partial report: %s. Review partial work; reassign unfinished tasks or complete them yourself. Do not restart the stopped agents.", n.ID, n.Name, truncate(n.Instruction, 800), truncate(firstNonEmpty(n.Summary, "no final report; check the subtree chat and workspace"), 1200))
}
