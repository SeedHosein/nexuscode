package engine

import (
	"context"
	"testing"

	"github.com/SeedHosein/nexuscode/internal/agent"
)

func TestEffortReachesRequests(t *testing.T) {
	e, _, _, _ := engineHarness(t, nil, "coder", "default")
	p := &adaptiveProbe{Provider: e.Provider, after: 0}
	e.Provider = p
	e.opts.Events = func(Event) {}
	e.Effort = "high"
	if _, err := e.Run(context.Background(), "go"); err != nil {
		t.Fatal(err)
	}
	if len(p.calls) != 1 || p.calls[0].ReasoningEffort != "high" {
		t.Fatalf("effort not sent: %+v", p.calls)
	}
}

func TestAgentEffortOverridesRunOptionAndInvalidIsRejected(t *testing.T) {
	e, _, _, _ := engineHarness(t, nil, "coder", "default")
	opts := e.opts
	opts.Agent = &agent.Agent{Name: "x", ReasoningEffort: "medium"}
	opts.ReasoningEffort = "high"
	ne, err := New(opts)
	if err != nil {
		t.Fatal(err)
	}
	if ne.Effort != "medium" {
		t.Fatalf("agent effort must win: %q", ne.Effort)
	}
	opts.Agent = nil
	opts.ReasoningEffort = "turbo"
	if _, err := New(opts); err == nil {
		t.Fatal("invalid effort must be rejected")
	}
}
