package engine

import (
	"context"
	"strings"

	"github.com/SeedHosein/nexuscode/internal/model"
)

// Steer delivers a user message to one company agent. A working agent gets
// it immediately while its tool/subagent is running. A finished (or failed/
// stopped) agent is resumed with the user's message as a fresh chat turn, so
// the company conversation stays live after the first run ends.
func (c *Company) Steer(nodeID, text string) bool {
	text = strings.TrimSpace(text)
	if text == "" {
		return false
	}
	c.mu.Lock()
	if c.closing || c.st == nil {
		c.mu.Unlock()
		return false
	}
	node := c.st.Nodes[nodeID]
	if node == nil {
		c.mu.Unlock()
		return false
	}
	if node.cancel != nil {
		defer c.mu.Unlock()
		return node.ctx.Err() == nil && node.eng != nil && node.eng.Steer(text)
	}
	ctx := c.reserveLocked(node)
	c.appendChat(node, ChatLine{Kind: "user", Text: text, Author: "user", Source: "user"})
	parentName := ""
	if p := c.st.Nodes[node.Parent]; p != nil {
		parentName = p.Name
	}
	c.appendMessage(node, model.Message{Role: "user", Content: text, Origin: "user", Agent: "user", Time: stamp()})
	c.mu.Unlock()
	c.save()
	c.emitNode(node, "user_steer", text, map[string]any{
		"source": "user", "agent": "user", "role": "user", "steer": true,
		"resumed": true, "parent_agent": parentName,
	})
	c.emitNode(node, "phase", "company: "+node.Name+" resumed by user", map[string]any{
		"source": "system", "agent": node.Name, "role": "system", "resumed": true,
	})
	go c.continueTurn(ctx, node, followUp)
	return true
}

func (c *Company) reserveLocked(node *CompanyNode) context.Context {
	ctx := c.ctx
	if ctx == nil {
		ctx = context.Background()
	} else {
		ctx = context.WithoutCancel(ctx)
	}
	c.active++
	c.st.Done = false
	if node.ID == c.st.Root {
		c.st.Final = ""
	}
	return c.startLocked(node, ctx)
}

func (c *Company) continueTurn(ctx context.Context, node *CompanyNode, prompt string) {
	defer c.finishTurn()
	_, _ = c.runNode(ctx, node, prompt)
}

// Broadcast steers every currently active company agent (root, managers and
// employees). Once a run is finished it continues every agent chat instead of
// only the root; while some agents are still working, only those are steered.
// It returns how many agents accepted the message.
func (c *Company) Broadcast(text string) int {
	text = strings.TrimSpace(text)
	if text == "" {
		return 0
	}
	c.mu.Lock()
	var ids []string
	if c.st != nil {
		for _, id := range c.st.Order {
			n := c.st.Nodes[id]
			if n != nil && n.cancel != nil && n.ctx.Err() == nil && n.eng != nil && n.eng.Running() {
				ids = append(ids, id)
			}
		}
		if len(ids) == 0 && c.active == 0 {
			// Finished or reopened company: every session can be continued.
			ids = append(ids, c.st.Order...)
		}
	}
	c.mu.Unlock()
	n := 0
	for _, id := range ids {
		if c.Steer(id, text) {
			n++
		}
	}
	return n
}

// ActiveNodeIDs lists agents that can receive a live steering message now,
// plus resumable chats when includeFinished is set.
func (c *Company) ActiveNodeIDs(includeFinished bool) []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.st == nil {
		return nil
	}
	var out []string
	for _, id := range c.st.Order {
		n := c.st.Nodes[id]
		if n == nil {
			continue
		}
		if n.cancel != nil && n.ctx.Err() == nil && n.eng != nil && n.eng.Running() {
			out = append(out, id)
		} else if includeFinished && n.cancel == nil {
			out = append(out, id)
		}
	}
	return out
}
