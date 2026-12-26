package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/SeedHosein/nexuscode/internal/model"
)

func TestRunSubtaskJoinsToolOnCancel(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		e, _, _, _ := engineHarness(t, []model.MockStep{{Tool: "slow_tool", Args: []byte(`{}`)}}, "coder", "auto")
		e.JoinToolsOnCancel()
		tool := &steerSlowTool{started: make(chan struct{}), release: make(chan struct{})}
		e.opts.Tools.Register(tool, map[string]any{"type": "object"})
		// Hold the tool inside its output callback while cancellation propagates.
		blocked, release := make(chan struct{}), make(chan struct{})
		e.opts.Events = func(ev Event) {
			if ev.Type == "tool_token" {
				close(blocked)
				<-release
			}
		}
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		done := make(chan struct{})
		go func() {
			defer close(done)
			e.runSubtask(ctx, "parent", subtaskPlan{Name: "worker", Agent: "explore", Instruction: "work"}, OrchestratorOpts{})
		}()
		select {
		case <-blocked:
		case <-done:
			t.Fatal("subtask returned without running the tool")
		}
		cancel()
		synctest.Wait()
		select {
		case <-done:
			t.Error("canceled subtask returned before its tool finished")
		default:
		}
		close(release)
		<-done
	})
}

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

type stageRecorder struct {
	model.Provider
	requests []model.Request
	replies  []string
}

func (p *stageRecorder) Complete(_ context.Context, req model.Request, _ func(string)) (model.Response, error) {
	p.requests = append(p.requests, req)
	if len(p.replies) == 0 {
		return model.Response{}, nil
	}
	text := p.replies[0]
	p.replies = p.replies[1:]
	return model.Response{Content: text}, nil
}

func TestTeamDelegationContext(t *testing.T) {
	const task = "Delegate to explore to compute 2+2."
	for _, tc := range []struct {
		agents         []string
		worker, report string
	}{
		{[]string{"explore"}, "explore", "2+2=4"},
		{nil, "build", "No explore result"},
	} {
		t.Run(tc.worker, func(t *testing.T) {
			e, _, _, _ := engineHarness(t, nil, "coder", "auto")
			p := &stageRecorder{Provider: e.Provider, replies: []string{tc.report, `{"verdict":"changes_requested","summary":"check","feedback":[]}`}}
			e.Provider = p
			if _, err := e.Team(context.Background(), task, tc.agents, "", OrchestratorOpts{}); err != nil {
				t.Fatal(err)
			}
			if len(p.requests) != 2 {
				t.Fatalf("got %d requests, want worker and review", len(p.requests))
			}
			worker := p.requests[0].Messages[0].Content
			review := p.requests[1].Messages[0].Content
			for _, want := range []string{"Team worker: " + tc.worker, "Assigned workers: " + tc.worker, "Do not re-delegate", task} {
				if !strings.Contains(worker, want) {
					t.Errorf("worker missing %q: %s", want, worker)
				}
			}
			for _, want := range []string{task, "Assigned workers: " + tc.worker, "not proof of tool use", "(agent " + tc.worker + ")\n" + tc.report} {
				if !strings.Contains(review, want) {
					t.Errorf("review missing %q: %s", want, review)
				}
			}
		})
	}
}

func TestStageProtocols(t *testing.T) {
	e, _, _, _ := engineHarness(t, nil, "coder", "auto")
	p := &stageRecorder{Provider: e.Provider, replies: []string{`{"subtasks":[{"instruction":"work"}]}`, "report", `{"subtasks":[]}`, `{"verdict":"approved","summary":"ok","feedback":[]}`}}
	e.Provider = p
	if _, err := e.Orchestrate(context.Background(), "task", OrchestratorOpts{MaxSubtasks: 2, MaxIters: 1}); err != nil {
		t.Fatal(err)
	}
	if len(p.requests) != 4 {
		t.Fatalf("requests: %d", len(p.requests))
	}
	for _, i := range []int{0, 2} {
		sys := p.requests[i].System
		if !strings.Contains(sys, `"subtasks":[{`) || !strings.Contains(sys, "at most 2") || len(p.requests[i].Stop) != 0 {
			t.Errorf("stage %d lacks standalone capped JSON protocol", i)
		}
	}
	if !strings.Contains(p.requests[2].System, `{"subtasks":[]}`) {
		t.Error("missing no-gap response")
	}
	sys := p.requests[3].System
	for _, want := range []string{`"verdict":"approved",`, `"verdict":"changes_requested",`, "evidence"} {
		if !strings.Contains(sys, want) {
			t.Errorf("review missing %s", want)
		}
	}
}

func TestStageModelOverrides(t *testing.T) {
	e, _, _, _ := engineHarness(t, nil, "coder", "auto")
	models := make(chan string, 4)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Model string }
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
		}
		models <- req.Model
		fmt.Fprint(w, `{"choices":[{"message":{"content":"{\"verdict\":\"approved\"}"}}]}`)
	}))
	defer srv.Close()
	reg := &model.Registry{Active: "main", Model: "default", Cfg: map[string]model.ProviderCfg{
		"main":  {BaseURL: srv.URL, Model: "base"},
		"other": {BaseURL: srv.URL, Model: "alternate"},
	}}
	e.opts.Reg, e.opts.ProviderName = reg, reg.Active
	p, err := reg.Build("")
	if err != nil {
		t.Fatal(err)
	}
	e.Provider = p
	ctx := context.Background()
	oo := OrchestratorOpts{PlanModel: "planner", ReviewProvider: "other", ReviewModel: "reviewer"}
	if _, err := e.planRun(ctx, "task", oo); err != nil {
		t.Fatal(err)
	}
	e.detectGaps(ctx, "task", nil, oo)
	if _, err := e.reviewRun(ctx, "task", nil, oo); err != nil {
		t.Fatal(err)
	}
	if _, err := e.planRun(ctx, "task", OrchestratorOpts{}); err != nil {
		t.Fatal(err)
	}
	close(models)
	for _, want := range []string{"planner", "planner", "reviewer", "default"} {
		if got := <-models; got != want {
			t.Errorf("model = %q, want %q", got, want)
		}
	}
	if reg.Active != "main" || reg.Model != "default" || reg.Cfg["other"].Model != "alternate" || e.Provider != p {
		t.Error("stage override changed shared routing")
	}
}
