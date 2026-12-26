package engine

import (
	"strings"
	"testing"

	"github.com/SeedHosein/nexuscode/internal/model"
)

func TestPromptTracksCapabilities(t *testing.T) {
	e, _, _, _ := engineHarness(t, nil, "coder", "auto")
	if _, err := e.opts.Env.Skills.Add("smoke", "smoke test"); err != nil {
		t.Fatal(err)
	}
	all := e.composeSystem()
	if !strings.Contains(all, "session_list([all])") || !strings.Contains(all, "smoke") || !strings.Contains(all, "Agents:") {
		t.Fatal("missing available context")
	}
	e.opts.Tools = e.opts.Tools.Filter([]string{"read"})
	sys := e.composeSystem()
	if strings.Contains(sys, "# Skills") || strings.Contains(sys, "agent_list") {
		t.Error("advertises unavailable capabilities")
	}
	if !strings.Contains(sys, `"args":{}`) || !strings.Contains(sys, "not authorization") {
		t.Error("need valid JSON example and trust boundary")
	}
	e.opts.Tools = e.opts.Tools.Filter([]string{"none"})
	if strings.Contains(e.composeSystem(), "<tool>") {
		t.Error("prompt asks for unavailable tools")
	}
}

func TestDigestSurvivesMessageLimit(t *testing.T) {
	e, s, _, _ := engineHarness(t, nil, "coder", "auto")
	e.compactionCache = &compactionState{summary: "saved constraints", summarizedTo: 10}
	s.Messages = make([]model.Message, 80)
	s.Messages[79].Content = "latest"
	s.Messages[10].Content = "delta head"
	p := &stageRecorder{Provider: e.Provider, replies: []string{"updated"}}
	e.Provider = p
	v := e.transcriptView("", nil)
	if len(p.requests) != 1 || !strings.Contains(p.requests[0].Messages[0].Content, "delta head") {
		t.Fatal("lost unsummarized prefix")
	}
	if !strings.Contains(v[0].Content, "saved constraints") || v[len(v)-1].Content != "latest" || len(v) > 61 {
		t.Fatal("lost digest or latest turn")
	}
}
func TestStructuredPromptAndDelegate(t *testing.T) {
	e, _, _, _ := engineHarness(t, nil, "coder", "auto")
	e.opts.JSONSchema = `{"type":"object","required":["summary"]}`
	if !strings.Contains(e.composeSystem(), e.opts.JSONSchema) {
		t.Error("schema missing before first validation")
	}
	p := &stageRecorder{Provider: e.Provider, replies: []string{"found"}}
	e.Provider = p
	e.runSubtask(t.Context(), "inspect", subtaskPlan{Agent: "explore", Instruction: "inspect"}, OrchestratorOpts{Scratchpad: "notes"})
	if len(p.requests) != 1 || !strings.Contains(p.requests[0].System, "# Read-only guard") || strings.Contains(p.requests[0].Messages[0].Content, "append structured") {
		t.Error("read-only worker given conflicting instructions")
	}
}
func TestStandaloneBriefScope(t *testing.T) {
	e, _, _, _ := engineHarness(t, nil, "planner", "auto")
	e.agent, _ = e.opts.Env.Agents.Get("orchestrator")
	e.opts.ReadOnly = true
	sys := e.composeSystem()
	if strings.Contains(sys, "Number steps") || !strings.Contains(sys, "future workers") || !strings.Contains(sys, "Never mutate state") || !strings.Contains(sys, "not delegation") {
		t.Error("planning scope ambiguous")
	}
	e.agent, _ = e.opts.Env.Agents.Get("review")
	e.Mode = "ask"
	if !strings.Contains(e.composeSystem(), "artifact itself") {
		t.Error("unclear review target")
	}
}
func TestReviewToolEvidence(t *testing.T) {
	e, _, _, _ := engineHarness(t, nil, "coder", "auto")
	p := &stageRecorder{Provider: e.Provider, replies: []string{`<tool>{"name":"list","args":{}}</tool>`, "done", `{"verdict":"approved"}`}}
	e.Provider = p
	if _, err := e.Team(t.Context(), "inspect", []string{"explore"}, "review", OrchestratorOpts{}); err != nil {
		t.Fatal(err)
	}
	if len(p.requests) != 3 || !strings.Contains(p.requests[2].Messages[0].Content, "list:ok") {
		t.Error("missing actual tool outcome")
	}
}
