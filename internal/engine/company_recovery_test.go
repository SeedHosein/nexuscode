package engine

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/SeedHosein/nexuscode/internal/model"
)

func TestCompanyRecoveryPhase(t *testing.T) {
	n := &CompanyNode{ID: "n0"}
	c := NewCompany(Options{}, CompanyOpts{})
	c.st = &CompanyState{}
	for _, s := range []string{"other", "recovery: retrying"} {
		c.nodeEvents(n)(Event{Type: "phase", Content: s})
	}
	if rows := c.Chats()[n.ID]; len(rows) != 1 || rows[0].Kind != "note" || !strings.Contains(rows[0].Text, "recovery: retrying") {
		t.Fatal(rows)
	}
}
func TestCompanyRecoveryFallbacks(t *testing.T) {
	c, _, _ := companyHarness(t, nil, nil, func(o *CompanyOpts) {
		o.AllowedProviders = []string{"mockroot", "bad", "ok", "blank", "unknown"}
		o.AllowedModels = []string{"safe"}
	})
	c.st = &CompanyState{ID: "test"}
	c.base.Reg.Model = "unsafe"
	for name, m := range map[string]string{"mockroot": "safe", "bad": "unsafe", "ok": "safe", "blank": "", "blocked": "safe"} {
		c.base.Reg.Cfg[name] = model.ProviderCfg{Type: "mock", Model: m}
	}
	c.base.Fallbacks = []string{"bad", "mockroot", "blocked", "blank", "unknown", "ok"}
	c.base.Compaction.Enabled = true
	eng, err := c.buildNodeEngine(&CompanyNode{ID: "n1", Provider: "mockwork", Model: "safe"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(eng.opts.Fallbacks, ",") != "ok" || c.base.Fallbacks[0] != "bad" {
		t.Fatal(eng.opts.Fallbacks)
	}
}
func TestCompanyRecoveryResume(t *testing.T) {
	c, _, root := companyHarness(t, []model.MockStep{{Text: "continued"}}, nil, nil)
	n := &CompanyNode{ID: "n0", Agent: "build", Name: "build", Provider: "mockroot", Status: "paused", Err: "recovery paused", Tokens: 900, Messages: []model.Message{{Role: "tool", Content: "TOOL RESULTS for read: preserved"}}}
	c.st = &CompanyState{ID: "resume", Root: n.ID, Order: []string{n.ID}, Nodes: map[string]*CompanyNode{n.ID: n}, Done: true}
	c.save()
	st, err := LoadCompany(root, "resume")
	if err != nil {
		t.Fatal(err)
	}
	r := ResumeCompany(c.base, *st, CompanyOpts{})
	r.Open(context.Background())
	t.Cleanup(r.Shutdown)
	if r.State().Nodes[n.ID].Status != "paused" || !r.Steer(n.ID, "continue please") {
		t.Fatal("cannot resume")
	}
	awaitCompanyStop(t, r, func(s CompanyState) bool { return s.Done })
	got := r.State().Nodes[n.ID]
	if got.Status != "done" || got.Err != "" || got.Tokens <= 900 || got.Messages[0] != n.Messages[0] || got.Messages[1].Content != "continue please" || got.Summary != "continued" {
		t.Fatal(got)
	}
}

type pausedCompanyProvider struct{ model.Provider }

func (p pausedCompanyProvider) Complete(context.Context, model.Request, func(string)) (model.Response, error) {
	return model.Response{}, fmt.Errorf("wrapped: %w", ErrRecoveryPaused)
}
func TestCompanyRecoveryPause(t *testing.T) {
	c, _, _ := companyHarness(t, nil, nil, nil)
	n := &CompanyNode{ID: "n0", Provider: "mockroot", Agent: "build", notices: []string{"queued"}}
	c.st = &CompanyState{ID: "pause", Root: n.ID, Nodes: map[string]*CompanyNode{n.ID: n}}
	ctx := c.startLocked(n, context.Background())
	eng, err := c.buildNodeEngine(n, nil)
	if err != nil {
		t.Fatal(err)
	}
	n.eng = eng
	eng.Provider = pausedCompanyProvider{eng.Provider}
	final, err := c.runNode(ctx, n, "task")
	if !errors.Is(err, ErrRecoveryPaused) || final != "" || n.Status != "paused" || n.Err == "" || !strings.Contains(RenderTree(c.st), "⏸") {
		t.Fatal(err, n.Status, n.Err)
	}
}

func TestCompanyRecoveryChildPause(t *testing.T) {
	for _, talk := range []bool{false, true} {
		steps := []model.MockStep{stopHire("mockwork")}
		if talk {
			steps = append(steps, model.MockStep{Tool: "talk", Args: []byte(`{"id":"n1","message":"again"}`)})
		}
		steps = append(steps, model.MockStep{Text: "false success"})
		c, _, root := companyHarness(t, steps, []model.MockStep{{Text: "first"}}, nil)
		calls := 0
		c.base.Events = func(ev Event) {
			if ev.Type == "step" && ev.Data["node"] == "n1" {
				calls++
				if !talk || calls == 2 {
					eng := c.st.Nodes["n1"].eng
					eng.Provider = pausedCompanyProvider{eng.Provider}
				}
			}
		}
		final, err := c.Run(context.Background())
		if final != "" || !errors.Is(err, ErrRecoveryPaused) {
			t.Fatalf("talk=%v final=%s err=%v", talk, final, err)
		}
		st, err := LoadCompany(root, c.State().ID)
		if err != nil {
			t.Fatal(err)
		}
		parent := st.Nodes[st.Root]
		last := parent.Messages[len(parent.Messages)-1]
		if !st.Done || st.Final != "" || parent.Status != "paused" || st.Nodes["n1"].Status != "paused" || last.Role != "tool" || !strings.Contains(last.Content, "paused") {
			t.Fatal(parent, last)
		}
	}
}
func TestCompanyRecoveryPausedSupervisor(t *testing.T) {
	c, _, _ := companyHarness(t, []model.MockStep{{Text: "unrequested"}}, nil, nil)
	parent := &CompanyNode{ID: "n0", Status: "paused", Provider: "mockroot"}
	child := &CompanyNode{ID: "n1", Parent: parent.ID, ctx: context.Background()}
	c.st = &CompanyState{ID: "paused", Root: parent.ID, Nodes: map[string]*CompanyNode{parent.ID: parent, child.ID: child}, Done: true}
	t.Cleanup(c.Shutdown)
	c.notifyParentOfDeny(child, "write", "file")
	if got := c.State().Nodes[parent.ID]; got.Status != "paused" || len(got.Messages) != 1 {
		t.Fatal(got)
	}
}

func TestCompanyRecoveryStopDoesNotResumeParent(t *testing.T) {
	c, _, _ := companyHarness(t, []model.MockStep{{Text: "unrequested"}}, nil, nil)
	parent := &CompanyNode{ID: "n0", Status: "paused", Provider: "mockroot"}
	child := &CompanyNode{ID: "n1", Parent: parent.ID}
	c.st = &CompanyState{ID: "paused", Root: parent.ID, Nodes: map[string]*CompanyNode{parent.ID: parent, child.ID: child}}
	c.startLocked(child, context.Background())
	t.Cleanup(c.Shutdown)
	if err := c.StopNode(child.ID); err != nil {
		t.Fatal(err)
	}
	if got := c.State().Nodes[parent.ID]; got.Status != "paused" || len(got.Messages) != 1 {
		t.Fatal(got)
	}
}
