package engine

// Live user steering. A user message can be delivered while a run is waiting
// on a tool, a subagent or a company employee. The message is recorded
// immediately and a short plain-text agent turn is made without waiting for
// the running operation to finish. The running operation's result still lands
// in the transcript when it completes, so the next normal step sees both.

import (
	"context"
	"strings"

	"github.com/SeedHosein/nexuscode/internal/model"
	"github.com/SeedHosein/nexuscode/internal/telemetry"
)

type steerSignal struct {
	ID     int64
	Text   string
	Source string // user (default) | parent
	Agent  string // parent agent name for parent guidance
}

// Steer delivers a user message to a running turn. It never blocks: the run
// loop picks the message up while it is waiting for a tool or subagent, or at
// the next safe checkpoint. It returns false when no turn is active.
func (e *Engine) Steer(text string) bool {
	return e.SteerFrom("user", "user", text)
}

// SteerFrom delivers an attributed message to a running turn. Used for live
// user steering (source "user") and immediate guidance from a manager agent
// to an employee (source "parent").
func (e *Engine) SteerFrom(source, agent, text string) bool {
	text = strings.TrimSpace(text)
	if text == "" || !e.active.Load() {
		return false
	}
	if source == "" {
		source = "user"
	}
	if agent == "" {
		agent = source
	}
	select {
	case e.steerCh <- steerSignal{ID: e.steerID.Add(1), Text: text, Source: source, Agent: agent}:
		return true
	default:
		return false
	}
}

// Running reports whether this engine currently owns an active turn.
func (e *Engine) Running() bool { return e.active.Load() }

func (e *Engine) beginSteer() {
	// discard stale messages from an earlier turn on a reused engine
	for {
		select {
		case <-e.steerCh:
			continue
		default:
		}
		break
	}
	e.active.Store(true)
}

func (e *Engine) endSteer() {
	e.active.Store(false)
}

func (e *Engine) setOp(id, label string) {
	e.opsMu.Lock()
	if label == "" {
		delete(e.ops, id)
	} else {
		e.ops[id] = label
	}
	e.opsMu.Unlock()
}

func (e *Engine) runningOps() string {
	e.opsMu.Lock()
	defer e.opsMu.Unlock()
	if len(e.ops) == 0 {
		return "the current turn is still in progress"
	}
	names := make([]string, 0, len(e.ops))
	for _, v := range e.ops {
		names = append(names, v)
	}
	return "still running: " + strings.Join(names, ", ")
}

// pendingSteer reports whether at least one steer message is queued.
func (e *Engine) pendingSteer() bool {
	return len(e.steerCh) > 0
}

// takeSteer removes the next queued steering message.
func (e *Engine) takeSteer() (steerSignal, bool) {
	select {
	case s := <-e.steerCh:
		return s, true
	default:
		return steerSignal{}, false
	}
}

// handleSteer records the user's message and performs a short immediate
// steering turn (plain text, no tools) while the original operation continues.
func (e *Engine) handleSteer(ctx context.Context, s steerSignal) {
	ops := e.runningOps()
	label := e.agentLabel()
	src := s.Source
	if src == "" {
		src = "user"
	}
	author := s.Agent
	if author == "" {
		author = src
	}
	evType := "user_steer"
	evData := map[string]any{
		"source": "user", "agent": "user", "steer": true, "steer_id": s.ID,
		"delivery": "immediate", "running": ops, "target_agent": label,
	}
	stored := s.Text
	origin := "steer"
	if src == "parent" {
		evType = "parent_guidance"
		evData = map[string]any{
			"source": "parent", "parent_agent": author, "agent": author,
			"steer": true, "steer_id": s.ID, "delivery": "immediate",
			"running": ops, "target_agent": label,
		}
		stored = "[guidance from " + author + "] " + s.Text
		origin = "parent"
	}
	e.emit(Event{Type: evType, Content: s.Text, Data: evData})
	now := stamp()
	e.opts.Session.Messages = append(e.opts.Session.Messages, model.Message{
		Role: "user", Content: stored, Origin: origin, Agent: author, Time: now,
	})
	_ = e.opts.Store.Save(e.opts.Session)

	e.emit(Event{Type: "steer_start", Content: ops, Data: map[string]any{
		"source": "assistant", "steer": true, "steer_id": s.ID,
		"agent": label, "running": ops,
	}})
	msgs := append([]model.Message(nil), e.opts.Session.Messages...)
	sys := e.system
	if sys == "" {
		sys = e.composeSystem()
		e.system = sys
	}
	who := "A user message"
	if src == "parent" {
		who = "Guidance from the manager agent " + author
	}
	note := "\n\n# Live steering\n" +
		who + " arrived while work is still in progress (" + ops + "). " +
		"Respond now in short plain text only — do not emit tool-call markup and do not claim the running operation is finished. " +
		"Acknowledge the new direction and state how you will adapt. The ongoing operation's result will arrive separately and will be handled on the next step."
	req := model.Request{System: sys + note, Messages: msgs, Stop: []string{"</tool>"}}
	streamID := map[string]any{"source": "assistant", "steer": true, "steer_id": s.ID, "agent": label}
	resp, err := e.providerCallFn(ctx, req, func(tok string) {
		e.emit(Event{Type: "steer_token", Content: tok, Data: streamID})
	})
	if err != nil {
		e.emit(Event{Type: "steer_error", Content: err.Error(), Data: map[string]any{
			"source": "system", "steer": true, "steer_id": s.ID, "agent": label,
		}})
		return
	}
	reply := strings.TrimSpace(resp.Content)
	if i := strings.Index(reply, "<tool>"); i >= 0 {
		reply = strings.TrimSpace(reply[:i])
	}
	e.requests++
	e.opts.Session.Tokens += resp.Usage.Prompt + resp.Usage.Completion
	e.spend += estimateCost(e.opts.Pricing, e.opts.ProviderName, e.Model, resp.Usage)
	if reply != "" {
		e.opts.Session.Messages = append(e.opts.Session.Messages, model.Message{
			Role: "assistant", Content: reply, Origin: "assistant", Agent: label,
			Tokens: resp.Usage.Completion, Time: stamp(),
		})
	}
	_ = e.opts.Store.Save(e.opts.Session)
	e.emit(Event{Type: "steer_result", Content: reply, Data: map[string]any{
		"source": "assistant", "steer": true, "steer_id": s.ID,
		"agent": label, "tokens": resp.Usage.Prompt + resp.Usage.Completion,
	}})
	telemetry.Event(e.opts.Telemetry, "user_steer", map[string]any{"ops": ops, "chars": len(s.Text)})
}
