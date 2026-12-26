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
