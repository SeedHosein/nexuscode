package engine

// Multi-agent orchestration (FR-7): `orchestrate` plans 1–8 parallel subtasks,
// runs them with isolated tool environments and per-subtask provider/model,
// then applies the mandatory reviewer gate with a fix loop (FR-7.1);
// `team` runs a fixed parallel team with a single review pass (FR-7.2).
// v1.6 extensions: shared scratchpad hand-off (FR-7.7) and dynamic replan.

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"

	"github.com/SeedHosein/nexuscode/internal/agent"
	"github.com/SeedHosein/nexuscode/internal/model"
)

// OrchestratorOpts tune the pipeline.
type OrchestratorOpts struct {
	Reviewer string // agent name for the final reviewer (default "review")
	MaxIters int    // review→fix rounds; 0 (default) repeats until the reviewer
	// approves or the caller cancels the context, N caps the loop at N rounds
	MaxSubtasks                 int    // 1–8 (default 6)
	PlanProvider, PlanModel     string // per-stage routing (FR-4.7)
	ReviewProvider, ReviewModel string
	FixProvider, FixModel       string
	NoReplan                    bool   // disable dynamic replan (FR-7.8)
	Scratchpad                  string // path of the shared scratch file (FR-7.7); "" disables
}

type subtaskPlan struct {
	Name        string   `json:"name"`
	Agent       string   `json:"agent"`
	Mode        string   `json:"mode"`
	Instruction string   `json:"instruction"`
	Paths       []string `json:"paths"`
	Provider    string   `json:"provider"`
	Model       string   `json:"model"`
}

type plan struct {
	Subtasks []subtaskPlan `json:"subtasks"`
}

type verdict struct {
	Verdict  string `json:"verdict"`
	Summary  string `json:"summary"`
	Feedback []struct {
		ID          string `json:"id"`
		Instruction string `json:"instruction"`
	} `json:"feedback"`
}

// Orchestrate runs the plan → parallel wave → review → fix loop.
func (e *Engine) Orchestrate(ctx context.Context, task string, oo OrchestratorOpts) (string, error) {
	if oo.Reviewer == "" {
		oo.Reviewer = "review"
	}
	// MaxIters <= 0 means: keep the review→fix loop going until the reviewer
	// approves or the caller cancels (v1.7.5 — previously it stopped after 2
	// rounds, leaving reviewer feedback unaddressed)
	if oo.MaxSubtasks <= 0 {
		oo.MaxSubtasks = 6
	}
	if oo.MaxSubtasks > 8 {
		oo.MaxSubtasks = 8
	}
	if oo.Scratchpad == "" {
		oo.Scratchpad = e.scratchPath()
	}

	// Phase 1: plan
	e.emit(Event{Type: "phase", Content: "orchestration: planning"})
	planText, err := e.planRun(ctx, task, oo)
	if err != nil {
		return "", err
	}
	subtasks, err := parsePlan(planText, oo.MaxSubtasks)
	if err != nil {
		return "", fmt.Errorf("orchestrator plan was not parseable: %w\nraw plan:\n%s", err, truncate(planText, 4000))
	}
	results := e.runWave(ctx, task, subtasks.Subtasks, oo)

	// Phase 1.5: dynamic replan (FR-7.8) — one round when gaps remain
	if !oo.NoReplan {
		if gaps := e.detectGaps(ctx, task, results); len(gaps) > 0 {
			e.emit(Event{Type: "phase", Content: fmt.Sprintf("orchestration: replan with %d gap subtask(s)", len(gaps))})
			gapResults := e.runWave(ctx, task, gaps, oo)
			results = append(results, gapResults...)
		}
	}

	// Phase 2: review gate (FR-7.1) — repeats until approved, the caller
	// cancels, or MaxIters caps the loop
	for iter := 0; oo.MaxIters <= 0 || iter < oo.MaxIters; iter++ {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		e.emit(Event{Type: "phase", Content: fmt.Sprintf("orchestration: review round %d", iter+1)})
		v, err := e.reviewRun(ctx, task, results, oo)
		if err != nil {
			return "", fmt.Errorf("reviewer failed: %w", err)
		}
		e.emit(Event{Type: "phase", Content: "verdict: " + v.Verdict + " — " + v.Summary})
		e.opts.Session.Messages = append(e.opts.Session.Messages, model.Message{
			Role:    "assistant",
			Content: fmt.Sprintf("PHASE review round %d: verdict=%s summary=%s", iter+1, v.Verdict, v.Summary),
			Time:    stamp(),
		})
		_ = e.opts.Store.Save(e.opts.Session)
		if v.Verdict == "approved" {
			return e.finalize("Orchestration approved after " + itoa(iter+1) + " review round(s).\n\n" + v.Summary + "\n\n" + aggregate(results))
		}
		// dispatch feedback items as fix subtasks (FR-7.1)
		var fixes []subtaskPlan
		for _, fb := range v.Feedback {
			fixes = append(fixes, subtaskPlan{
				Name: "fix-" + fb.ID, Agent: pickFixAgent(oo), Instruction: fb.Instruction,
			})
		}
		if len(fixes) == 0 {
			return e.finalize("Reviewer requested changes but gave no feedback items.\n\n" + v.Summary)
		}
		e.emit(Event{Type: "phase", Content: fmt.Sprintf("orchestration: %d fix subtask(s)", len(fixes))})
		results = append(results, e.runWave(ctx, task, fixes, oo)...)
	}
	if oo.MaxIters > 0 {
		return e.finalize("Max review iterations reached; review still not approved.\n" + aggregate(results))
	}
	return e.finalize("Review loop ended without approval.\n" + aggregate(results))
}

// FixRound runs another fix round against the same session until the reviewer
// approves (FR-7.6, TUI `fix <instruction>`).
func (e *Engine) FixRound(ctx context.Context, instruction string, oo OrchestratorOpts) (string, error) {
	if oo.Reviewer == "" {
		oo.Reviewer = "review"
	}
	oo.MaxIters = 1
	e.emit(Event{Type: "phase", Content: "fix round: " + instruction})
	results := e.runWave(ctx, instruction, []subtaskPlan{{Name: "fix", Agent: pickFixAgent(oo), Instruction: instruction}}, oo)
	v, err := e.reviewRun(ctx, instruction, results, oo)
	if err != nil {
		return "", err
	}
	e.opts.Session.Messages = append(e.opts.Session.Messages, model.Message{
		Role: "assistant", Content: "PHASE fix round: verdict=" + v.Verdict + " summary=" + v.Summary, Time: stamp(),
	})
	_ = e.opts.Store.Save(e.opts.Session)
	return e.finalize("Fix round " + v.Verdict + ": " + v.Summary + "\n\n" + aggregate(results))
}

// Team runs a fixed parallel team with a single review pass (FR-7.2).
func (e *Engine) Team(ctx context.Context, task string, agentNames []string, reviewer string, oo OrchestratorOpts) (string, error) {
	if reviewer == "" {
		reviewer = "architect"
	}
	if oo.Reviewer == "" {
		oo.Reviewer = reviewer
	}
	oo.MaxIters = 1
	var subtasks []subtaskPlan
	for _, name := range agentNames {
		a, ok := e.opts.Env.Agents.Get(name)
		if !ok {
			return "", fmt.Errorf("unknown agent %q for team run", name)
		}
		st := subtaskPlan{Name: name, Agent: name, Instruction: task}
		if a != nil {
			st.Mode = a.Mode
		}
		subtasks = append(subtasks, st)
	}
	if len(subtasks) == 0 {
		subtasks = []subtaskPlan{{Name: "build", Agent: "build", Instruction: task}}
	}
	e.emit(Event{Type: "phase", Content: fmt.Sprintf("team: %d agent(s) in parallel", len(subtasks))})
	results := e.runWave(ctx, task, subtasks, oo)
	e.emit(Event{Type: "phase", Content: "team: single review pass"})
	v, err := e.reviewRun(ctx, task, results, oo)
	if err != nil {
		return "", err
	}
	e.opts.Session.Messages = append(e.opts.Session.Messages, model.Message{
		Role: "assistant", Content: "PHASE team review: verdict=" + v.Verdict + " summary=" + v.Summary, Time: stamp(),
	})
	_ = e.opts.Store.Save(e.opts.Session)
	return e.finalize("Team run complete (" + v.Verdict + ").\n\n" + v.Summary + "\n\n" + aggregate(results))
}

// planRun asks the orchestrator persona for a JSON plan.
func (e *Engine) planRun(ctx context.Context, task string, oo OrchestratorOpts) (string, error) {
	orch, _ := e.opts.Env.Agents.Get("orchestrator")
	sys := e.systemWithAgent(orch, oo.PlanProvider, oo.PlanModel)
	prompt := task + "\n\n" + OrchestrationProtocol
	prov := e.stageProvider(oo.PlanProvider)
	resp, err := prov.Complete(ctx, model.Request{System: sys, Messages: []model.Message{{Role: "user", Content: prompt}}, Stop: []string{"</tool>"}}, nil)
	if err != nil {
		return "", err
	}
	e.opts.Session.Tokens += resp.Usage.Prompt + resp.Usage.Completion
	return resp.Content, nil
}

// reviewRun asks the reviewer persona for a verdict JSON.
func (e *Engine) reviewRun(ctx context.Context, task string, results []subResult, oo OrchestratorOpts) (verdict, error) {
	rev, _ := e.opts.Env.Agents.Get(oo.Reviewer)
	sys := e.systemWithAgent(rev, oo.ReviewProvider, oo.ReviewModel)
	prompt := "Original task:\n" + task + "\n\nAggregated subtask results:\n" + aggregate(results) + "\n\n" + ReviewProtocol
	prov := e.stageProvider(oo.ReviewProvider)
	resp, err := prov.Complete(ctx, model.Request{System: sys, Messages: []model.Message{{Role: "user", Content: prompt}}}, nil)
	if err != nil {
		return verdict{}, err
	}
	e.opts.Session.Tokens += resp.Usage.Prompt + resp.Usage.Completion
	var v verdict
	if raw, ok := extractJSONObject(resp.Content); ok {
		if jerr := strictUnmarshal(raw, &v); jerr == nil && (v.Verdict == "approved" || v.Verdict == "changes_requested") {
			return v, nil
		}
	}
	return verdict{}, fmt.Errorf("verdict JSON not parseable from reviewer response:\n%s", truncate(resp.Content, 2000))
}

// detectGaps asks the orchestrator whether results leave gaps (FR-7.8).
func (e *Engine) detectGaps(ctx context.Context, task string, results []subResult) []subtaskPlan {
	sys := e.systemWithAgent(mustAgent(e.opts.Env.Agents, "orchestrator"), "", "")
	prompt := "Original task:\n" + task + "\n\nResults so far:\n" + aggregate(results) +
		"\n\nIf pieces of the task are MISSING, respond with ONLY a plan JSON for follow-up subtasks (same schema as before). If nothing is missing, respond with exactly {\"subtasks\":[]}."
	prov := e.stageProvider("")
	resp, err := prov.Complete(ctx, model.Request{System: sys, Messages: []model.Message{{Role: "user", Content: prompt}}}, nil)
	if err != nil {
		return nil
	}
	e.opts.Session.Tokens += resp.Usage.Prompt + resp.Usage.Completion
	gaps, err := parsePlan(resp.Content, 8)
	if err != nil || len(gaps.Subtasks) == 0 {
		return nil
	}
	return gaps.Subtasks
}

func mustAgent(reg *agent.Registry, name string) *agent.Agent {
	a, _ := reg.Get(name)
	return a
}

// runWave executes subtasks in parallel with isolated tool environments.
func (e *Engine) runWave(ctx context.Context, task string, subtasks []subtaskPlan, oo OrchestratorOpts) []subResult {
	var wg sync.WaitGroup
	var mu sync.Mutex
	var results []subResult
	for i := range subtasks {
		st := subtasks[i]
		wg.Add(1)
		go func() {
			defer wg.Done()
			res := e.runSubtask(ctx, task, st, oo)
			mu.Lock()
			results = append(results, res)
			mu.Unlock()
		}()
	}
	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()
	// While a wave of subagents is running, keep accepting live steering for
	// the parent agent. Its steering reply does not disturb subtask transcripts.
	for {
		select {
		case <-done:
			return results
		case s, ok := <-e.steerCh:
			if !ok {
				continue
			}
			e.handleSteer(ctx, s)
		}
	}
}

type subResult struct {
	Name   string
	Agent  string
	Output string
	Err    string
}

func (r subResult) String() string {
	out := r.Output
	if r.Err != "" {
		out += "\n[subagent error] " + r.Err
	}
	return fmt.Sprintf("### subtask %s (agent %s)\n%s", r.Name, r.Agent, out)
}

// runSubtask builds an isolated engine for one subtask and runs it.
func (e *Engine) runSubtask(ctx context.Context, task string, st subtaskPlan, oo OrchestratorOpts) subResult {
	ag, ok := e.opts.Env.Agents.Get(st.Agent)
	if !ok {
		return subResult{Name: st.Name, Agent: st.Agent, Err: fmt.Sprintf("unknown agent %q", st.Agent)}
	}
	instruction := st.Instruction
	if oo.Scratchpad != "" {
		instruction += "\n\nA shared scratchpad exists at " + oo.Scratchpad +
			": read it with the read tool and append structured findings/notes with the write or edit tool so sibling subtasks can pick up your hand-offs."
	}
	sub := &Engine{
		Provider:   e.Provider,
		Model:      st.Model,
		Mode:       modeOr(st.Mode, e.opts.Root),
		opts:       e.opts,
		agent:      ag,
		pathsScope: st.Paths,
		joinTools:  e.joinTools,
		steerCh:    make(chan steerSignal, 8),
		ops:        map[string]string{},
	}
	if st.Provider != "" {
		if prov, err := e.opts.Reg.Build(st.Provider); err == nil {
			sub.Provider = prov
		}
	} else if oo.PlanProvider != "" && st.Name == "plan" {
		// stage routing (FR-4.7): cheap models for mechanical stages
		if prov, err := e.opts.Reg.Build(oo.PlanProvider); err == nil {
			sub.Provider = prov
		}
	}
	sub.system = sub.composeSystem()
	if sub.opts.MaxSteps <= 0 {
		sub.opts.MaxSteps = 12
	}
	// Fresh ephemeral transcript per subagent (isolated from the orchestrator).
	// loop consumes Session.Messages; unlike Run, it does not append instruction.
	ephemeral := *e.opts.Session
	ephemeral.ID = e.opts.Session.ID + "-sub-" + st.Name
	ephemeral.Messages = []model.Message{{Role: "user", Content: instruction, Origin: "user", Agent: "user", Time: stamp()}}
	ephemeral.Todos = nil
	sub.opts.Session = &ephemeral
	sub.opts.Store = e.opts.Store
	sub.opts.Events = func(ev Event) {
		if ev.Data == nil {
			ev.Data = map[string]any{}
		}
		ev.Data["source"] = "subagent"
		ev.Data["agent"] = st.Name
		ev.Data["parent_agent"] = e.agentLabel()
		e.emit(ev)
	}

	final, err := sub.loop(ctx, instruction)
	res := subResult{Name: st.Name, Agent: st.Agent, Output: final}
	if err != nil {
		res.Err = err.Error()
	}
	return res
}

// strictUnmarshal parses JSON text into v, trimming surrounding whitespace.
func strictUnmarshal(raw string, v any) error {
	return json.Unmarshal([]byte(strings.TrimSpace(raw)), v)
}

// scratchPath derives the per-orchestration scratchpad file (FR-7.7).
func (e *Engine) scratchPath() string {
	return e.opts.Root + "/.nexuscode.hiden/scratch/" + e.opts.Session.ID + ".md"
}

// parsePlan extracts the plan JSON tolerating prose fences (FR-7.3).
func parsePlan(text string, max int) (*plan, error) {
	raw, ok := extractJSONObject(text)
	if !ok {
		return nil, fmt.Errorf("no JSON object found")
	}
	var p plan
	if err := strictUnmarshal(raw, &p); err != nil {
		return nil, err
	}
	if len(p.Subtasks) == 0 {
		return nil, fmt.Errorf("plan has no subtasks")
	}
	if len(p.Subtasks) > max {
		p.Subtasks = p.Subtasks[:max]
	}
	for i := range p.Subtasks {
		if p.Subtasks[i].Agent == "" {
			p.Subtasks[i].Agent = "build"
		}
		if p.Subtasks[i].Name == "" {
			p.Subtasks[i].Name = fmt.Sprintf("subtask-%d", i+1)
		}
		if strings.TrimSpace(p.Subtasks[i].Instruction) == "" {
			return nil, fmt.Errorf("subtask %q has no instruction", p.Subtasks[i].Name)
		}
	}
	return &p, nil
}

func (e *Engine) systemWithAgent(a *agent.Agent, provOverride, modelOverride string) string {
	var b strings.Builder
	b.WriteString("# Safety rules\n- Never destroy data or touch credentials.\n- Verify your work; report honestly.\n\n")
	if a != nil && a.Prompt != "" {
		b.WriteString("# Persona\n" + a.Prompt + "\n\n")
	}
	b.WriteString("You cannot call tools unless told otherwise; produce your final text answer directly.")
	if provOverride != "" || modelOverride != "" {
		b.WriteString("\n(Stage routing active: " + provOverride + "/" + modelOverride + ")")
	}
	return b.String()
}

func (e *Engine) stageProvider(name string) model.Provider {
	if name == "" || name == e.opts.ProviderName {
		return e.Provider
	}
	if prov, err := e.opts.Reg.Build(name); err == nil {
		return prov
	}
	return e.Provider
}

func pickFixAgent(oo OrchestratorOpts) string {
	// stage routing for fix subtasks (FR-4.7 model_fix); agent stays "build"
	return "build"
}

func aggregate(results []subResult) string {
	var b strings.Builder
	for _, r := range results {
		b.WriteString(r.String() + "\n\n")
	}
	return strings.TrimSpace(b.String())
}
