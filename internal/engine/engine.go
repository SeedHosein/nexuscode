// Package engine implements the agentic core loop (FR-1): system-prompt
// composition per mode/agent persona, provider-neutral tool-call protocol,
// schema-validated + permission-gated + hook-chained tool execution, token
// accounting, auto-compaction (FR-5), failover (FR-4.6), request budgets
// (FR-1.12) and structured-output retry (FR-13.4).
package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/SeedHosein/nexuscode/internal/agent"
	"github.com/SeedHosein/nexuscode/internal/config"
	"github.com/SeedHosein/nexuscode/internal/hooks"
	"github.com/SeedHosein/nexuscode/internal/model"
	"github.com/SeedHosein/nexuscode/internal/permission"
	"github.com/SeedHosein/nexuscode/internal/session"
	"github.com/SeedHosein/nexuscode/internal/telemetry"
	"github.com/SeedHosein/nexuscode/internal/tools"
)

// Event is one typed stream event shared by TUI, serve SSE and --stream-json.
type Event struct {
	Type    string         `json:"type"` // token|tool_start|tool_end|step|info|phase|status|error|result
	Content string         `json:"content,omitempty"`
	Tool    string         `json:"tool,omitempty"`
	Data    map[string]any `json:"data,omitempty"`
}

// Options configures one engine instance.
type Options struct {
	Root              string
	Reg               *model.Registry
	ProviderName      string
	ModelName         string
	Mode              string
	Agent             *agent.Agent
	SystemExtra       string // --append-system-prompt
	SystemReplace     string // --system-prompt(-file)
	MaxSteps          int
	JSONSchema        string // draft-07 subset schema for the final structured output
	StructuredRetries int
	MaxCostUSD        float64
	MaxRequests       int
	Ask               func(op, target string) bool // interactive permission approval
	Pricing           map[string]config.PriceCfg
	Perms             *permission.Engine
	Tools             *tools.Registry
	Hooks             hooks.Hooks
	Session           *session.Session
	Store             *session.Store
	Env               *tools.Env
	Compaction        config.CompactionCfg
	GitSnapshots      bool
	Fallbacks         []string
	ReadOnly          bool
	Events            func(Event)
	Telemetry         *telemetry.Recorder
	Slots             *Slots // shared parallel-work limiter (company mode, FR-21.5)
}

// Engine is one run context: provider + tools + permissions + session.
type Engine struct {
	joinTools       bool // wait for in-flight tools on cancellation
	Provider        model.Provider
	Model           string
	Mode            string
	opts            Options
	agent           *agent.Agent
	sysOnce         string
	system          string
	spend           float64
	requests        int
	pathsScope      []string // orchestration write scope
	compactionCache *compactionState

	// Live steering: user messages delivered while this run is waiting on
	// tools or subagents. The run loop owns the transcript; tool goroutines
	// return outcomes instead of mutating the session.
	steerCh chan steerSignal
	active  atomic.Bool
	steerID atomic.Int64
	opsMu   sync.Mutex
	ops     map[string]string
	emitMu  sync.Mutex
}

// New resolves agent/mode/provider overrides and builds the engine.
func New(opts Options) (*Engine, error) {
	if opts.MaxSteps <= 0 {
		opts.MaxSteps = 25
	}
	if opts.StructuredRetries <= 0 {
		opts.StructuredRetries = 2
	}
	e := &Engine{opts: opts, Mode: modeOr(opts.Mode, opts.Root), steerCh: make(chan steerSignal, 32), ops: map[string]string{}}
	// agent persona overrides (FR-10.2)
	if opts.Agent != nil {
		a := *opts.Agent
		e.agent = &a
		if a.Mode != "" {
			e.Mode = modeOr(a.Mode, opts.Root)
		}
		if a.Provider != "" {
			opts.ProviderName = a.Provider
		}
		if a.Model != "" {
			opts.ModelName = a.Model
		}
		if a.MaxSteps > 0 {
			opts.MaxSteps = a.MaxSteps
		}
		if a.ReadOnly {
			opts.ReadOnly = true
		}
		if len(a.Tools) > 0 {
			opts.Tools = opts.Tools.Filter(a.Tools)
		}
	}
	if opts.Perms == nil {
		opts.Perms = permission.New("default")
	}
	policy := *opts.Perms
	opts.Perms = &policy
	if opts.ReadOnly {
		opts.Perms.ReadOnly = true
	}
	if opts.Env == nil {
		return nil, errors.New("engine options need a tools.Env")
	}
	if opts.Tools == nil {
		opts.Tools = tools.New()
	}
	prov, err := opts.Reg.Build(opts.ProviderName)
	if err != nil {
		return nil, err
	}
	e.Provider = prov
	if opts.ModelName != "" {
		if mp, ok := prov.(interface{ SetModel(string) }); ok {
			mp.SetModel(opts.ModelName)
		}
	}
	e.Model = opts.ModelName
	e.opts = opts
	e.opts.Perms.AskFn = opts.Ask
	e.opts.Compaction.Normalize()
	return e, nil
}

// JoinToolsOnCancel makes canceled turns wait for tool cleanup. Call before running the engine.
func (e *Engine) JoinToolsOnCancel() { e.joinTools = true }

// ToolCatalog exposes the (possibly agent-filtered) tool registry.
func (e *Engine) Tools() *tools.Registry { return e.opts.Tools }

// emit dispatches an event when a listener is attached. Events carry a
// consistent source label so transcripts can distinguish the user, the agent,
// tool output, subagents and parent-agent guidance. Dispatch is serialized:
// steering turns can emit while a tool or subagent is still streaming.
func (e *Engine) emit(ev Event) {
	if e.opts.Events == nil {
		return
	}
	if ev.Data != nil {
		cp := make(map[string]any, len(ev.Data)+3)
		for k, v := range ev.Data {
			cp[k] = v
		}
		ev.Data = cp
	} else {
		ev.Data = map[string]any{}
	}
	source, _ := ev.Data["source"].(string)
	if source == "" {
		switch ev.Type {
		case "token", "result":
			source = "assistant"
		case "tool_start", "tool_end", "tool_token":
			source = "tool"
		case "user_steer", "steer_user":
			source = "user"
		case "steer_token", "steer_result", "steer_start":
			source = "assistant"
		case "phase", "info", "status", "step":
			source = "system"
		default:
			source = "assistant"
		}
	}
	ev.Data["source"] = source
	if _, ok := ev.Data["agent"]; !ok && (source == "assistant" || source == "subagent") {
		if label := e.agentLabel(); label != "" {
			ev.Data["agent"] = label
		}
	}
	e.emitMu.Lock()
	defer e.emitMu.Unlock()
	e.opts.Events(ev)
}

func (e *Engine) agentLabel() string {
	if e.opts.Agent != nil && strings.TrimSpace(e.opts.Agent.Name) != "" {
		return e.opts.Agent.Name
	}
	if e.opts.Session != nil && strings.TrimSpace(e.opts.Session.Agent) != "" {
		return e.opts.Session.Agent
	}
	return "main"
}

// Run executes one agent turn until a final answer or max_steps (FR-1.1).
func (e *Engine) Run(ctx context.Context, prompt string) (string, error) {
	if strings.TrimSpace(prompt) == "" {
		return "", errors.New("empty prompt rejected: provide a non-empty prompt (FR-1.5)")
	}
	e.beginSteer()
	defer e.endSteer()
	now := time.Now().UTC().Format(time.RFC3339)
	e.opts.Session.Messages = append(e.opts.Session.Messages, model.Message{Role: "user", Content: prompt, Origin: "user", Agent: "user", Time: now})
	if e.opts.Session.Name == "Untitled" {
		e.opts.Session.Name = session.AutoTitle(prompt)
	}
	_ = e.opts.Store.Save(e.opts.Session)
	telemetry.Event(e.opts.Telemetry, "run_started", map[string]any{"provider": e.opts.ProviderName, "mode": e.Mode})
	injected, blocked, _ := e.opts.Hooks.Fire(ctx, "session_start", map[string]any{"session": e.opts.Session.ID, "root": e.opts.Root})
	if blocked {
		return "", fmt.Errorf("session_start hook blocked the run: %s", injected)
	}
	injected, blocked, _ = e.opts.Hooks.Fire(ctx, "user_prompt", map[string]any{"prompt": prompt})
	if blocked {
		return "", fmt.Errorf("user_prompt hook blocked the run: %s", injected)
	}

	final, err := e.loop(ctx, prompt)
	status := "ok"
	if err != nil {
		status = "error"
	}
	telemetry.Event(e.opts.Telemetry, "run_finished", map[string]any{"outcome": status, "tokens": e.opts.Session.Tokens})
	_, blocked, _ = e.opts.Hooks.Fire(ctx, "session_end", map[string]any{"session": e.opts.Session.ID, "status": status})
	_ = blocked
	return final, err
}

func (e *Engine) loop(ctx context.Context, prompt string) (string, error) {
	if e.system == "" {
		e.system = e.composeSystem()
	}
	var validationErrs []string
	retries := 0
	for step := 1; step <= e.opts.MaxSteps; step++ {
		// a cancelled context aborts the turn immediately — a provider that
		// ignores ctx must not turn an interrupt into a fresh completion
		if cErr := ctx.Err(); cErr != nil {
			return "", fmt.Errorf("agent turn cancelled: %w", cErr)
		}
		// deliver any steering that arrived between steps before the next
		// provider call, so the new direction is part of the next request
		for {
			s, ok := e.takeSteer()
			if !ok {
				break
			}
			e.handleSteer(ctx, s)
		}
		// request budget (FR-1.12)
		if e.opts.MaxRequests > 0 && e.requests >= e.opts.MaxRequests {
			return e.finalize(fmt.Sprintf("Request budget reached (%d requests); run aborted.", e.opts.MaxRequests))
		}
		if e.opts.MaxCostUSD > 0 && e.spend >= e.opts.MaxCostUSD {
			return e.finalize(fmt.Sprintf("Cost budget reached ($%.2f ≥ $%.2f); run aborted.", e.spend, e.opts.MaxCostUSD))
		}
		// compaction view of the transcript (FR-5.1)
		view := e.transcriptView(prompt, validationErrs)
		req := model.Request{System: e.system, Messages: view, Stop: []string{"</tool>"}}
		e.emit(Event{Type: "step", Data: map[string]any{"step": step, "messages": len(req.Messages)}})
		resp, perr := e.callProvider(ctx, req)
		if perr == nil && strings.TrimSpace(resp.Content) == "" && resp.Usage.Completion > 0 && ctx.Err() == nil {
			// reasoning models sometimes spend the whole completion thinking and
			// return no content — one immediate retry usually recovers
			e.emit(Event{Type: "info", Content: "empty completion (likely reasoning-only reply) — retrying once"})
			resp, perr = e.callProvider(ctx, req)
		}
		if perr != nil {
			telemetry.Event(e.opts.Telemetry, "tool_error", map[string]any{"stage": "provider", "error": perr.Error()})
			e.opts.Session.Messages = append(e.opts.Session.Messages, model.Message{Role: "assistant", Content: "[error] " + perr.Error(), Time: stamp()})
			_ = e.opts.Store.Save(e.opts.Session)
			return "", fmt.Errorf("provider %s failed: %w", e.Provider.Name(), perr)
		}
		if strings.TrimSpace(resp.Content) == "" {
			// FR-1.5: empty responses surface actionable errors
			hint := "check connectivity and /doctor"
			if resp.Usage.Completion > 0 {
				hint = fmt.Sprintf("%d completion tokens were consumed but no content arrived — the model likely produced a reasoning-only reply; pick a non-reasoning model or retry", resp.Usage.Completion)
			}
			return "", fmt.Errorf("provider %s returned an empty response (prompt=%d, completion=%d tokens); %s", e.Provider.Name(), resp.Usage.Prompt, resp.Usage.Completion, hint)
		}
		e.requests++
		e.opts.Session.Tokens += resp.Usage.Prompt + resp.Usage.Completion
		e.spend += estimateCost(e.opts.Pricing, e.opts.ProviderName, e.Model, resp.Usage)

		calls := parseToolCalls(resp.Content)
		e.opts.Session.Messages = append(e.opts.Session.Messages, model.Message{Role: "assistant", Content: resp.Content, Origin: "assistant", Agent: e.agentLabel(), Tokens: resp.Usage.Completion, Time: stamp()})
		if len(calls) == 0 {
			// A steer that landed while the final provider call was in flight
			// must not be dropped just because the model happened to finish.
			if s, ok := e.takeSteer(); ok {
				e.handleSteer(ctx, s)
				continue
			}
			// candidate final answer; structured-output validation (FR-13.4)
			if e.opts.JSONSchema != "" && retries < e.opts.StructuredRetries {
				if errs := validateSchemaText(e.opts.JSONSchema, resp.Content); len(errs) > 0 {
					validationErrs = errs
					retries++
					e.emit(Event{Type: "info", Content: "structured output failed validation; retrying with errors fed back"})
					e.opts.Session.Messages = append(e.opts.Session.Messages, model.Message{
						Role: "user",
						Content: "Your previous reply failed JSON-Schema validation:\n- " + strings.Join(errs, "\n- ") +
							"\nRespond again with ONLY the corrected JSON object.",
						Time: stamp(),
					})
					continue
				}
			}
			return e.finalize(resp.Content)
		}
		e.emit(Event{Type: "info", Content: fmt.Sprintf("step %d: %d tool call(s)", step, len(calls))})
		for _, call := range calls {
			e.execCall(ctx, call)
		}
		_ = e.opts.Store.Save(e.opts.Session)
	}
	return e.finalize("Max steps reached (" + itoa(e.opts.MaxSteps) + "); the task may be incomplete.")
}

// finalize stores the final result event.
func (e *Engine) finalize(content string) (string, error) {
	_ = e.opts.Store.Save(e.opts.Session)
	e.emit(Event{Type: "result", Content: content, Data: map[string]any{"tokens": e.opts.Session.Tokens, "spend": e.spend}})
	return content, nil
}

// callProvider wraps one provider call with streaming + failover (FR-4.6).
// Provider calls are real work: they hold a parallel-work slot (FR-21.5).
func (e *Engine) callProvider(ctx context.Context, req model.Request) (resp model.Response, err error) {
	return e.callProviderFn(ctx, req, nil)
}

// callProviderFn allows a caller (live steering) to choose how streamed
// tokens are labelled. A nil onToken uses the ordinary assistant token event.
func (e *Engine) callProviderFn(ctx context.Context, req model.Request, onToken func(string)) (resp model.Response, err error) {
	var werr error
	werr = e.withSlot(ctx, func() error {
		resp, err = e.providerCallFn(ctx, req, onToken)
		return nil
	})
	if werr != nil {
		return model.Response{}, werr
	}
	return resp, err
}

func (e *Engine) providerCallFn(ctx context.Context, req model.Request, streamFn func(string)) (model.Response, error) {
	var onToken func(string)
	if streamFn != nil {
		onToken = streamFn
	} else if e.opts.Events != nil {
		onToken = func(tok string) { e.emit(Event{Type: "token", Content: tok}) }
	}
	resp, err := e.attempt(ctx, req, onToken)
	if err == nil {
		return resp, nil
	}
	if !isTransportErr(err) {
		return resp, err
	}
	for _, fb := range e.opts.Fallbacks {
		if fb == e.opts.ProviderName {
			continue
		}
		prov, berr := e.opts.Reg.Build(fb)
		if berr != nil {
			continue
		}
		e.emit(Event{Type: "status", Content: fmt.Sprintf("failing over to provider %s", fb)})
		prev := e.Provider
		e.Provider = prov
		resp, err = e.attempt(ctx, req, onToken)
		if err == nil {
			e.opts.Session.Provider = fb // failover noted in session metadata
			return resp, nil
		}
		e.Provider = prev
	}
	return resp, err
}

func (e *Engine) attempt(ctx context.Context, req model.Request, onToken func(string)) (model.Response, error) {
	e.emit(Event{Type: "status", Content: "requesting " + e.Provider.Name()})
	resp, err := e.Provider.Complete(ctx, req, onToken)
	return resp, err
}

func isTransportErr(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	for _, s := range []string{"failed after", "connection refused", "timeout", "HTTP 429", "HTTP 500", "HTTP 502", "HTTP 503", "stream read", "context deadline"} {
		if strings.Contains(msg, s) {
			return true
		}
	}
	return false
}

type toolOutcome struct {
	result string
	status string
	ms     int64
}

// execCall runs one tool while staying responsive to live steering. The tool
// executes in a goroutine; while it is in flight, queued user messages are
// handled immediately and the running operation is named in the steering
// context. The transcript is only mutated here, by the run loop itself.
func (e *Engine) execCall(ctx context.Context, call toolCall) {
	name, args := call.Name, call.Args
	e.emit(Event{Type: "tool_start", Tool: name, Data: map[string]any{"args": args}})
	opKey := fmt.Sprintf("tool-%s-%d", name, time.Now().UnixNano())
	label := name
	if name == "hire" {
		label = "subagents (hire)"
	} else if name == "talk" {
		label = "employee reply (talk)"
	}
	e.setOp(opKey, label)
	defer e.setOp(opKey, "")
	done := make(chan toolOutcome, 1)
	go func() {
		done <- e.executeTool(ctx, name, args)
	}()
	for {
		select {
		case out := <-done:
			result := out.result
			e.opts.Session.Messages = append(e.opts.Session.Messages, model.Message{
				Role:    "tool",
				Content: "TOOL RESULTS for " + name + ":\n" + result,
				Origin:  "tool",
				Agent:   name,
				Time:    stamp(),
			})
			e.emit(Event{Type: "tool_end", Tool: name, Content: result, Data: map[string]any{
				"status": out.status, "ms": out.ms, "source": "tool", "agent": name,
			}})
			telemetry.Event(e.opts.Telemetry, "tool_called", map[string]any{"tool": name, "status": out.status})
			return
		case s, ok := <-e.steerCh:
			if !ok {
				continue
			}
			e.handleSteer(ctx, s)
		case <-ctx.Done():
			if e.joinTools {
				<-done
			}
			// The tool goroutine receives the same canceled context. Do not
			// mutate the transcript after the turn is interrupted.
			return
		}
	}
}

func (e *Engine) executeTool(ctx context.Context, name string, args map[string]any) toolOutcome {
	started := time.Now()
	result := ""
	status := "ok"

	tool, ok := e.opts.Tools.Get(name)
	if !ok {
		result = fmt.Sprintf("[tool] unknown tool %q; available: %s", name, strings.Join(e.opts.Tools.Names(), ", "))
		status = "error"
	} else if errs := e.opts.Tools.Validate(name, args); len(errs) > 0 {
		result = "INVALID ARGS for " + name + ":\n- " + strings.Join(errs, "\n- ") + "\nCall it again with corrected arguments."
		status = "invalid_args"
	} else if skip, _ := tool.(SlotSkipper); skip != nil && skip.SkipSlot() {
		// coordination tool (company hire/talk): waiting for employees is
		// not "running" — execute without occupying a work slot (FR-21.5)
		result, status = e.gatedExec(ctx, tool, args)
	} else {
		// tool execution is real work: a running command, a file read, or a
		// wait for the user's permission all count toward the parallel cap
		werr := e.withSlot(ctx, func() error {
			result, status = e.gatedExec(ctx, tool, args)
			return nil
		})
		if werr != nil {
			result = "[tool] cancelled while waiting for a work slot: " + werr.Error()
			status = "cancelled"
		}
	}
	result = e.opts.Env.Redact(truncate(result, tools.OutCap))
	return toolOutcome{result: result, status: status, ms: time.Since(started).Milliseconds()}
}

// gatedExec applies paths scope, permission engine and hooks around Exec.
func (e *Engine) gatedExec(ctx context.Context, tool tools.Tool, args map[string]any) (string, string) {
	op := tool.Op()
	target := targetFor(op, args)
	targets := []string{target}
	var grant *tools.FileRequest
	approvalOp := op
	switch tool.Name() {
	case "write", "edit", "apply_patch", "read", "list", "glob", "grep":
		if op == "read" || op == tool.Name() {
			req, err := tools.PrepareFiles(e.opts.Env.Root, tool.Name(), args)
			if err != nil {
				return "[tool] DENIED: invalid or restricted file target", "denied"
			}
			targets = req.Paths
			target = strings.Join(targets, ", ")
			if req.Prompt != "" {
				mode := e.opts.Perms.Mode
				if (op != "read" && mode != permission.Bypass) || len(e.pathsScope) > 0 {
					return "[tool] DENIED: file access outside allowed scope", "denied"
				}
				grant = req
				target = req.Prompt
				approvalOp = "file_once"
			}
		}
	}
	policy := e.opts.Perms
	root := e.opts.Env.Root
	var review permission.Review
	var shell permission.ShellContext
	var identity any = targets
	switch {
	case op == "company" && tool.Name() == "hire":
		target = "hire"
		review.CompanyHire(policy)
	case op == "bash":
		shell = permission.AnalyzeShell(root, target)
		review.Shell(policy, root, target, shell)
		identity = []any{target, shell, e.opts.Env.Sandbox}
		target = fmt.Sprintf("%q — %s", target, shell.Detail)
	case permission.FreshConsent(op) || op == "fetch" || op == "skill":
		data, err := json.Marshal(args)
		if err != nil {
			return "[tool] invalid request", "invalid_args"
		}
		target = tool.Name() + " " + string(data)
		identity = target
		key := tool.Name()
		switch op {
		case "mcp":
			key = tools.ArgsString(args, "server") + "/" + tools.ArgsString(args, "tool")
		case "fetch":
			key = tools.ArgsString(args, "url")
			if key == "" {
				key = tool.Name()
			}
		case "agent_add", "skill_add", "mcp_add", "skill":
			key = tools.ArgsString(args, "name")
		case "lsp":
			key = tools.ArgsString(args, "path")
		}
		review.Target(policy, op, key, false)
	default:
		if op == "apply_patch" {
			identity = args
			target = "apply_patch: " + target
		}
		for _, path := range targets {
			review.Target(policy, op, path, grant != nil)
		}
	}
	for _, path := range targets {
		if len(e.pathsScope) > 0 && permission.IsWriteOp(op) && (permission.FreshConsent(op) || !underAnyScope(e.pathsScope, path)) {
			return "[tool] DENIED: outside this subtask's assigned paths", "denied"
		}
	}
	if review.Blocked {
		return "[tool] DENIED by permission engine", "denied"
	}
	if review.Needs || review.Forced {
		scope, err := json.Marshal([]any{root, policy.Mode, op, tool.Name(), identity, target})
		if err != nil {
			return "[tool] invalid request", "invalid_args"
		}
		label := e.opts.Env.Redact(target)
		eligible := !policy.DisableAlways && !review.Forced && !review.Opaque && label == target && root != ""
		if !eligible || !permission.Saved(string(scope)) {
			if policy.Mode == permission.DontAsk || policy.AskFn == nil {
				return fmt.Sprintf("[tool] DENIED by permission engine (%s)", policy.Mode), "denied"
			}
			target = label
			if review.Forced && !permission.FreshConsent(approvalOp) {
				target = approvalOp + ": " + target
				approvalOp = "rule_ask"
			}
			if _, blocked, _ := e.opts.Hooks.Fire(ctx, "on_approval", map[string]any{"tool": tool.Name(), "op": op, "target": target}); blocked {
				return "[tool] BLOCKED by on_approval hook", "blocked"
			}
			if ctx.Err() != nil || !policy.Prompt(approvalOp, target, string(scope), eligible) {
				return "[tool] DENIED by permission engine — approval required or declined", "denied"
			}
		}
	}
	payload := map[string]any{"tool": tool.Name(), "op": op, "target": target, "args": args}
	if _, blocked, _ := e.opts.Hooks.Fire(ctx, "pre_tool", payload); blocked {
		return "[tool] BLOCKED by pre_tool hook", "blocked"
	}
	if ctx.Err() != nil {
		return "[tool] cancelled before execution", "cancelled"
	}
	if op == "bash" && !reflect.DeepEqual(shell, permission.AnalyzeShell(root, tools.ArgsString(args, "command"))) {
		return "[tool] DENIED: shell context changed", "denied"
	}
	var out string
	var err error
	if grant != nil {
		out, err = grant.ExecApproved(ctx, tool)
	} else {
		out, err = tool.Exec(ctx, args, func(chunk string) {
			e.emit(Event{Type: "tool_token", Tool: tool.Name(), Content: e.opts.Env.Redact(chunk), Data: map[string]any{"source": "tool", "agent": tool.Name()}})
		})
	}
	if err != nil && out == "" {
		out = "[tool error] " + err.Error()
		telemetry.Event(e.opts.Telemetry, "tool_error", map[string]any{"tool": tool.Name(), "error": e.opts.Env.Redact(err.Error())})
	} else if err != nil {
		out += "\n[tool error] " + err.Error()
	}
	hOut, blocked, _ := e.opts.Hooks.Fire(ctx, "post_tool", map[string]any{"tool": tool.Name(), "target": target, "output": truncate(out, 4000)})
	if blocked {
		out += "\nPOST_TOOL BLOCKED: " + hOut
	}
	if strings.TrimSpace(hOut) != "" && !blocked {
		out += "\nHOOK CONTEXT:\n" + hOut
	}
	if err != nil {
		return out, "error"
	}
	return out, "ok"
}

// targetFor extracts the permission target for an operation.
func targetFor(op string, args map[string]any) string {
	switch op {
	case "bash":
		return tools.ArgsString(args, "command")
	case "apply_patch":
		return "*patch*"
	default:
		return tools.ArgsString(args, "path")
	}
}

func underAnyScope(paths []string, target string) bool {
	norm := strings.Trim(target, "/")
	for _, p := range paths {
		p = strings.Trim(p, "/")
		if p == "" {
			return true
		}
		if norm == p || strings.HasPrefix(norm, p+"/") {
			return true
		}
	}
	return false
}

// --- tool-call protocol (FR-1.2) -------------------------------------------

type toolCall struct {
	Name string
	Args map[string]any
	Raw  string
}

var toolTagRe = regexp.MustCompile(`<tool>`)

// parseToolCalls extracts `<tool>{...}</tool>` calls with balanced-JSON
// extraction; malformed JSON yields a parse_error result (self-correction).
func parseToolCalls(content string) []toolCall {
	var calls []toolCall
	for _, loc := range toolTagRe.FindAllStringIndex(content, -1) {
		start := loc[0] + len("<tool>")
		jsonText, ok := balancedJSON(content[start:])
		if !ok {
			calls = append(calls, toolCall{Name: "parse_error", Raw: content[loc[0]:min(start+80, len(content))]})
			continue
		}
		// the closing </tool> may sit after whitespace (or be missing entirely
		// when a model truncates) — locate it, never assume it follows the JSON
		// byte-for-byte, and clamp to the content length (would panic otherwise)
		end := start + len(jsonText)
		j := end
		for j < len(content) && (content[j] == ' ' || content[j] == '\n' || content[j] == '\r' || content[j] == '\t') {
			j++
		}
		if strings.HasPrefix(content[j:], "</tool>") {
			j += len("</tool>")
		}
		if j > len(content) {
			j = len(content)
		}
		raw := content[loc[0]:j]
		var parsed struct {
			Name string          `json:"name"`
			Args json.RawMessage `json:"args"`
		}
		if err := json.Unmarshal([]byte(jsonText), &parsed); err != nil || parsed.Name == "" {
			calls = append(calls, toolCall{Name: "parse_error", Raw: raw})
			continue
		}
		args := map[string]any{}
		if len(parsed.Args) > 0 {
			_ = json.Unmarshal(parsed.Args, &args)
		}
		calls = append(calls, toolCall{Name: parsed.Name, Args: args, Raw: raw})
	}
	return append(calls, parseDSMLCalls(content)...)
}

// balancedJSON extracts the first balanced {...} starting at s[0]=='{'.
func balancedJSON(s string) (string, bool) {
	if len(s) == 0 || s[0] != '{' {
		return "", false
	}
	depth, inStr, esc := 0, false, false
	for i, c := range s {
		switch {
		case esc:
			esc = false
		case inStr && c == '\\':
			esc = true
		case c == '"':
			inStr = !inStr
		case inStr:
		case c == '{':
			depth++
		case c == '}':
			depth--
			if depth == 0 {
				return s[:i+1], true
			}
		}
	}
	return "", false
}

// extractJSONObject finds the first balanced JSON object in free text.
func extractJSONObject(s string) (string, bool) {
	i := strings.IndexByte(s, '{')
	if i < 0 {
		return "", false
	}
	return balancedJSON(s[i:])
}

// validateSchemaText validates a final answer against a draft-07 subset.
func validateSchemaText(schemaText, answer string) []string {
	var schema map[string]any
	if err := json.Unmarshal([]byte(schemaText), &schema); err != nil {
		return []string{"the provided --json-schema itself is not valid JSON: " + err.Error()}
	}
	text := strings.TrimSpace(answer)
	// strip markdown fences if present
	if strings.HasPrefix(text, "```") {
		text = strings.TrimPrefix(text, "```json")
		text = strings.TrimPrefix(text, "```")
		if i := strings.LastIndex(text, "```"); i >= 0 {
			text = text[:i]
		}
		text = strings.TrimSpace(text)
	}
	jsonText, ok := extractJSONObject(text)
	if !ok {
		return []string{"no JSON object found in the reply; respond with ONLY the JSON object"}
	}
	var val map[string]any
	if err := json.Unmarshal([]byte(jsonText), &val); err != nil {
		return []string{"reply is not valid JSON: " + err.Error()}
	}
	reg := tools.New()
	errs := reg.Validate("final", val)
	// reuse the validator with the user's schema by validating directly
	var out []string
	validateSchemaValue(schema, val, "output", &out)
	_ = errs
	return out
}

func validateSchemaValue(schema map[string]any, v any, path string, errs *[]string) {
	if t, ok := schema["type"].(string); ok && !tools.TypeMatches(t, v) {
		*errs = append(*errs, fmt.Sprintf("%s: expected %s", path, t))
		return
	}
	if en, ok := schema["enum"].([]any); ok {
		found := false
		for _, e := range en {
			if fmt.Sprintf("%v", e) == fmt.Sprintf("%v", v) {
				found = true
			}
		}
		if !found {
			*errs = append(*errs, fmt.Sprintf("%s: must be one of %v", path, en))
		}
	}
	if m, ok := v.(map[string]any); ok {
		props, _ := schema["properties"].(map[string]any)
		for k, sub := range props {
			if subMap, ok := sub.(map[string]any); ok {
				if cv, ok := m[k]; ok {
					validateSchemaValue(subMap, cv, path+"."+k, errs)
				} else if req, _ := schema["required"].([]any); req != nil {
					for _, r := range req {
						if fmt.Sprintf("%v", r) == k {
							*errs = append(*errs, fmt.Sprintf("%s: missing required %q", path, k))
						}
					}
				}
			}
		}
		if req, ok := schema["required"].([]any); ok {
			for _, r := range req {
				key := fmt.Sprintf("%v", r)
				if _, ok := m[key]; !ok {
					*errs = append(*errs, fmt.Sprintf("%s: missing required %q", path, key))
				}
			}
		}
	}
	if arr, ok := v.([]any); ok {
		if items, ok := schema["items"].(map[string]any); ok {
			for i, item := range arr {
				validateSchemaValue(items, item, fmt.Sprintf("%s[%d]", path, i), errs)
			}
		}
	}
}

// --- small helpers -----------------------------------------------------------

// ExtractToolSequence walks a transcript and returns the tool names the model
// invoked, in order — used by the eval harness and tests (FR-20.2).
func ExtractToolSequence(msgs []model.Message) []string {
	var out []string
	for _, m := range msgs {
		if m.Role != "assistant" {
			continue
		}
		for _, c := range parseToolCalls(m.Content) {
			if c.Name == "parse_error" {
				out = append(out, "parse_error")
			} else {
				out = append(out, c.Name)
			}
		}
	}
	return out
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "\n… (truncated)"
}

func itoa(n int) string { return fmt.Sprintf("%d", n) }

func stamp() string { return time.Now().UTC().Format(time.RFC3339) }

func modeOr(mode, root string) string {
	m := customModeOr(mode, root)
	switch m {
	case "planner", "agent", "architect", "coder", "ask":
		return m
	}
	if m != "" && customModeExists(m, root) {
		return m
	}
	return "coder"
}

// estimateCost prices one usage row (FR-19.3); pricing table is config-driven.
func estimateCost(pricing map[string]config.PriceCfg, provider, model string, u model.Usage) float64 {
	for _, key := range []string{provider + "/" + model, model, provider} {
		if p, ok := pricing[key]; ok {
			return float64(u.Prompt)/1e6*p.InputPerMTok + float64(u.Completion)/1e6*p.OutputPerMTok
		}
	}
	return 0
}

// OptionsCopy returns a copy of the engine's options — the template company
// mode builds its hierarchy from (FR-21.1).
func (e *Engine) OptionsCopy() Options { return e.opts }
