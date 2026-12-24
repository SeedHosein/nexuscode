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
	if c.st == nil {
		c.mu.Unlock()
		return false
	}
	node := c.st.Nodes[nodeID]
	if node == nil {
		c.mu.Unlock()
		return false
	}
	eng := node.eng
	if eng != nil && eng.Running() {
		c.mu.Unlock()
		return eng.Steer(text)
	}
	if (node.Status == nodeWorking || node.Status == nodeWaiting) && eng != nil {
		// between turns: let the caller retry once the next turn is active
		c.mu.Unlock()
		return false
	}
	// finished/failed/stopped — or a node left interrupted by a restart with
	// no engine yet: append the user's message and resume the chat.
	if c.st.Done {
		c.st.Done = false
		c.st.Final = ""
	}
	c.appendChat(node, ChatLine{Kind: "user", Text: text, Author: "user", Source: "user"})
	parentName := ""
	if p := c.st.Nodes[node.Parent]; p != nil {
		parentName = p.Name
	}
	c.mu.Unlock()
	c.appendMessage(node, model.Message{Role: "user", Content: text, Origin: "user", Agent: "user", Time: stamp()})
	c.save()
	_ = parentName
	c.emitNode(node, "user_steer", text, map[string]any{
		"source": "user", "agent": "user", "role": "user", "steer": true,
		"resumed": true, "parent_agent": parentName,
	})
	c.emitNode(node, "phase", "company: "+node.Name+" resumed by user", map[string]any{
		"source": "system", "agent": node.Name, "role": "system", "resumed": true,
	})
	go func() {
		ctx := c.ctx
		if ctx == nil {
			ctx = context.Background()
		} else {
			ctx = context.WithoutCancel(ctx)
		}
		final, err := c.resumeNode(ctx, node)
		if err != nil {
			c.emitNode(node, "phase", "company: "+node.Name+" resume failed — "+firstLine(err.Error()), map[string]any{
				"source": "system", "agent": node.Name, "role": "system",
			})
		}
		c.mu.Lock()
		if c.st != nil {
			c.st.Done = true
			if final != "" {
				c.st.Final = final
			}
		}
		c.mu.Unlock()
		c.save()
	}()
	return true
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
			if n != nil && n.eng != nil && n.eng.Running() {
				ids = append(ids, id)
			}
		}
		if len(ids) == 0 {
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
		if n.eng != nil && n.eng.Running() {
			out = append(out, id)
		} else if includeFinished && (n.eng == nil || (n.Status != nodeWorking && n.Status != nodeWaiting)) {
			out = append(out, id)
		}
	}
	return out
}
