package engine

import (
	"context"
	"strings"
	"testing"

	"github.com/SeedHosein/nexuscode/internal/model"
)

// Unlike a scripted response alone, this mock checks the actual request sent
// to the provider: an empty worker transcript must not look like success.
type instructionProvider struct {
	requests []model.Request
}

func (*instructionProvider) Name() string { return "instruction-check" }
func (*instructionProvider) Type() string { return "mock" }
func (p *instructionProvider) Complete(_ context.Context, req model.Request, _ func(string)) (model.Response, error) {
	p.requests = append(p.requests, req)
	text := "What would you like me to look into?"
	if len(req.Messages) == 1 && req.Messages[0].Role == "user" && strings.Contains(req.Messages[0].Content, "Compute 2+2") {
		text = "WORKER_OK 4"
	}
	return model.Response{Content: text}, nil
}

func TestRunSubtaskDeliversInstructionInIsolatedTranscript(t *testing.T) {
	for _, compact := range []bool{false, true} {
		name := "without_compaction"
		if compact {
			name = "with_compaction"
		}
		t.Run(name, func(t *testing.T) {
			e, parent, _, _ := engineHarness(t, nil, "coder", "default")
			e.opts.Compaction.Enabled = compact
			parent.Messages = []model.Message{{Role: "user", Content: "Private parent context"}}
			p := &instructionProvider{}
			e.Provider = p
			instruction := "Compute 2+2 and return WORKER_OK 4."
			scratch := "shared-notes.md"
			result := e.runSubtask(context.Background(), "Parent task", subtaskPlan{
				Name: "arithmetic", Agent: "explore", Instruction: instruction,
			}, OrchestratorOpts{Scratchpad: scratch})
			if result.Err != "" || result.Output != "WORKER_OK 4" {
				t.Errorf("worker did not receive its task: result=%+v", result)
			}
			if len(p.requests) != 1 {
				t.Fatalf("provider requests = %d, want 1", len(p.requests))
			}
			messages := p.requests[0].Messages
			if len(messages) != 1 || messages[0].Role != "user" || !strings.HasPrefix(messages[0].Content, instruction) || !strings.Contains(messages[0].Content, scratch) {
				t.Errorf("worker request must contain only its instruction and scratchpad handoff; got %+v", messages)
			}
			if len(parent.Messages) != 1 || parent.Messages[0].Content != "Private parent context" {
				t.Errorf("worker modified parent transcript: %+v", parent.Messages)
			}
			if !strings.Contains(p.requests[0].System, "# Available tools") || !strings.Contains(p.requests[0].System, "# Tool protocol") || !strings.Contains(p.requests[0].System, "# Persona") {
				t.Errorf("worker system prompt must carry persona and tool protocol, got %q", p.requests[0].System)
			}
		})
	}
}
