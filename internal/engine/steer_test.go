package engine

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/SeedHosein/nexuscode/internal/model"
)

type steerSlowTool struct {
	started chan struct{}
	release chan struct{}
}

func (s *steerSlowTool) Name() string   { return "slow_tool" }
func (s *steerSlowTool) Schema() string { return "slow_tool — blocks until released" }
func (s *steerSlowTool) Op() string     { return "read" }
func (s *steerSlowTool) Exec(ctx context.Context, _ map[string]any, out func(string)) (string, error) {
	out("working ")
	close(s.started)
	select {
	case <-s.release:
	case <-ctx.Done():
		return "", ctx.Err()
	}
	return "slow result complete", nil
}

func TestSteerDeliveredWhileToolIsStillRunning(t *testing.T) {
	e, sess, _, _ := engineHarness(t, []model.MockStep{
		{Tool: "slow_tool", Args: json.RawMessage(`{}`)},
		{Text: "steer acknowledged"},
		{Text: "final answer"},
	}, "coder", "auto")
	tool := &steerSlowTool{started: make(chan struct{}), release: make(chan struct{})}
	e.opts.Tools.Register(tool, map[string]any{"type": "object"})
	events := make(chan Event, 128)
	e.opts.Events = func(ev Event) { events <- ev }

	done := make(chan string, 1)
	go func() {
		final, err := e.Run(context.Background(), "start the slow task")
		if err != nil {
			t.Errorf("run: %v", err)
		}
		done <- final
	}()
	select {
	case <-tool.started:
	case <-time.After(3 * time.Second):
		t.Fatal("slow tool never started")
	}
	if !e.Steer("please focus on security") {
		t.Fatal("steer was not accepted during tool execution")
	}
	// The steering turn must complete while the tool is still blocked.
	sawResult := false
	deadline := time.After(3 * time.Second)
	for !sawResult {
		select {
		case ev := <-events:
			if ev.Type == "steer_result" {
				if !strings.Contains(ev.Content, "steer acknowledged") {
					t.Fatalf("steer result = %q", ev.Content)
				}
				if ev.Data["source"] != "assistant" || ev.Data["steer"] != true {
					t.Fatalf("steer result metadata = %#v", ev.Data)
				}
				sawResult = true
			}
		case <-deadline:
			t.Fatal("steer was queued until the tool finished instead of delivered immediately")
		}
	}
	close(tool.release)
	select {
	case final := <-done:
		if !strings.Contains(final, "final answer") {
			t.Fatalf("final = %q", final)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("run did not finish after tool released")
	}
	// Transcript order: the live user steer and its acknowledgement land while
	// the tool is running; the tool result follows after it completes.
	origins := []string{}
	for _, m := range sess.Messages {
		origins = append(origins, m.Origin)
	}
	joined := strings.Join(origins, ",")
	if !strings.Contains(joined, "user,assistant,steer,assistant,tool,assistant") {
		t.Fatalf("unexpected transcript origins: %s", joined)
	}
}

func TestSteerUsesCachedHistoryWithoutCompacting(t *testing.T) {
	e, s, _, _ := engineHarness(t, nil, "coder", "auto")
	p := &stageRecorder{Provider: e.Provider, replies: []string{"Understood."}}
	e.Provider = p
	s.Messages = make([]model.Message, 80)
	e.compactionCache = &compactionState{summary: "remember this", summarizedTo: 76}
	e.opts.Compaction.ThresholdChars = 1
	e.handleSteer(context.Background(), steerSignal{Source: "parent", Agent: "lead", Text: "pause"})
	if len(p.requests) != 1 {
		t.Fatal("unexpected provider calls")
	}
	req := p.requests[0]
	if len(req.Messages) != 6 || !strings.Contains(req.Messages[0].Content, "remember this") || req.Messages[5].Content != "[guidance from lead] pause" {
		t.Errorf("wrong steering history (%d messages)", len(req.Messages))
	}
	if req.MaxTokens <= 0 || req.MaxTokens > 256 || len(req.Stop) == 0 || req.Stop[0] != "<tool>" {
		t.Error("expected bounded text stopping before tool markup")
	}
}
