package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/SeedHosein/nexuscode/internal/model"
)

func stopHire(name string) model.MockStep {
	return model.MockStep{Tool: "hire", Args: json.RawMessage(fmt.Sprintf(`{"name":"%s","task":"manage %s delivery","agent":"build","provider":"%s","model":"fast"}`, name, name, name))}
}

func stopAsk() model.MockStep {
	return model.MockStep{Tool: "bash", Args: json.RawMessage(`{"command":"echo synthetic"}`)}
}

func stopRun(t *testing.T, c *Company) <-chan error {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	t.Cleanup(cancel)
	done := make(chan error, 1)
	go func() { _, err := c.Run(ctx); done <- err }()
	for len(c.PendingPerms()) == 0 {
		select {
		case err := <-done:
			t.Fatalf("ended before permission: %v", err)
		case <-time.After(time.Millisecond):
		}
	}
	return done
}

func TestCompanyStopDeep(t *testing.T) {
	c, _, root := companyHarnessMode(t, []model.MockStep{stopHire("lead"), {Text: "replanned"}}, []model.MockStep{stopAsk()}, nil, "default")
	for name, steps := range map[string][]model.MockStep{"lead": {stopHire("sub")}, "sub": {stopHire("mockwork")}} {
		c.base.Reg.Cfg[name] = model.ProviderCfg{Type: "mock", Script: writeSteps(t, root, name+".json", steps)}
	}
	done := stopRun(t, c)
	if c.PendingPerms()[0].Node != "n3" {
		t.Fatal(c.PendingPerms())
	}
	if err := c.StopNode("n1"); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("blocked subtree")
	}
	s, err := LoadCompany(root, c.State().ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"n1", "n2", "n3"} {
		if s.Nodes[id].Status != nodeStopped {
			t.Fatal(id, s.Nodes[id].Status)
		}
	}
	if s.Final != "replanned" || s.PermLog[0].Answer != "denied" || c.DecidePerm("p1", "always") {
		t.Fatal(s.Final, s.PermLog)
	}
	for _, m := range s.Nodes["n0"].Messages {
		if strings.Contains(m.Content, "stopped") && strings.Contains(m.Content, "manage lead delivery") && strings.Contains(m.Content, "reassign") {
			return
		}
	}
	t.Fatal("supervisor lacked stop context")
}

func awaitCompanyStop(t *testing.T, c *Company, ready func(CompanyState) bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if ready(c.State()) {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("timed out waiting for company state")
}

func TestCompanyStopCEO(t *testing.T) {
	c, _, root := companyHarnessMode(t, []model.MockStep{stopHire("mockwork"), {Text: "fresh reply"}}, []model.MockStep{stopAsk()}, nil, "default")
	done := stopRun(t, c)
	if err := c.StopNode("n0"); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != context.Canceled {
		t.Fatal(err)
	}
	st, err := LoadCompany(root, c.State().ID)
	if err != nil {
		t.Fatal(err)
	}
	if !st.Done || st.Final != "" || st.Nodes["n0"].Status != nodeStopped || st.Nodes["n1"].Status != nodeStopped {
		t.Fatal(st)
	}
	if c.Steer("n0", " ") || !c.Steer("n0", "new plan") {
		t.Fatal("CEO prompt rejected")
	}
	awaitCompanyStop(t, c, func(s CompanyState) bool { return s.Done && s.Final == "fresh reply" })
	r := c.State().Nodes["n0"]
	if r.Err != "" || r.Status != nodeDone || c.State().Nodes["n1"].Status != nodeStopped {
		t.Fatal(r.Err, r.Status)
	}
}

func TestCompanyStopIndependentWorker(t *testing.T) {
	c, _, _ := companyHarnessMode(t, []model.MockStep{stopHire("mockwork"), stopHire("mockwork"), {Text: "first"}, {Text: "reassigned"}}, []model.MockStep{{Text: "ready"}, stopAsk(), {Text: "completed"}}, nil, "default")
	if _, err := c.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !c.Steer("n1", "start") || !c.Steer("n2", "also start") {
		t.Fatal("not resumed")
	}
	awaitCompanyStop(t, c, func(s CompanyState) bool { return len(c.PendingPerms()) == 2 })
	if err := c.StopNode("n1"); err != nil {
		t.Fatal(err)
	}
	awaitCompanyStop(t, c, func(s CompanyState) bool {
		return s.Nodes["n1"].Status == nodeStopped && s.Nodes["n0"].Summary == "reassigned"
	})
	asks := c.PendingPerms()
	if len(asks) != 1 || asks[0].Node != "n2" || c.State().Done {
		t.Fatal(asks)
	}
	c.DecidePerm(asks[0].ID, "approved")
	awaitCompanyStop(t, c, func(s CompanyState) bool { return s.Done && s.Nodes["n2"].Status == nodeDone })
	if c.State().Final != "reassigned" {
		t.Fatal(c.State().Final)
	}
}

func TestCompanyStopDuringPermissionEvent(t *testing.T) {
	c, _, _ := companyHarnessMode(t, []model.MockStep{stopHire("mockwork")}, []model.MockStep{stopAsk()}, nil, "default")
	entered, release := make(chan struct{}), make(chan struct{})
	c.base.Events = func(ev Event) {
		if strings.Contains(ev.Content, "needs permission") {
			close(entered)
			<-release
		}
	}
	done := stopRun(t, c)
	<-entered
	err := c.StopNode("n0")
	snapshot, loadErr := LoadCompany(c.root, c.State().ID)
	late := c.DecidePerm("p1", "always")
	close(release)
	if <-done != context.Canceled || err != nil || late || len(c.State().AlwaysAllowed) != 0 {
		t.Fatal("late approval after stop", late, err)
	}
	if loadErr != nil || snapshot.Nodes["n0"].Status != nodeStopped || snapshot.Nodes["n1"].Status != nodeStopped || snapshot.Done {
		t.Fatal("stop intent not persisted before join", loadErr)
	}
}

func TestCompanyStopIdleCEOWithActiveChild(t *testing.T) {
	c, _, _ := companyHarnessMode(t, []model.MockStep{stopHire("mockwork"), {Text: "original"}, {Text: "new answer"}}, []model.MockStep{{Text: "ready"}, stopAsk()}, nil, "default")
	if _, err := c.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !c.Steer("n1", "start") {
		t.Fatal("worker not resumed")
	}
	awaitCompanyStop(t, c, func(s CompanyState) bool { return len(c.PendingPerms()) == 1 })
	if err := c.StopNode("n0"); err != nil {
		t.Fatal(err)
	}
	awaitCompanyStop(t, c, func(s CompanyState) bool { return s.Done })
	s := c.State()
	if s.Nodes["n0"].Status != nodeStopped || s.Final != "" {
		t.Fatal(s.Final, s.Nodes["n0"].Status)
	}
}

func TestCompanyDenialResumesSupervisor(t *testing.T) {
	c, _, _ := companyHarnessMode(t, []model.MockStep{stopHire("mockwork"), {Text: "initial"}, {Text: "replanned"}}, []model.MockStep{{Text: "ready"}, stopAsk(), {Text: "blocked"}}, nil, "default")
	if _, err := c.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !c.Steer("n1", "start") {
		t.Fatal("not resumed")
	}
	awaitCompanyStop(t, c, func(CompanyState) bool { return len(c.PendingPerms()) == 1 })
	c.DecidePerm(c.PendingPerms()[0].ID, "denied")
	awaitCompanyStop(t, c, func(s CompanyState) bool { return s.Done })
	s := c.State()
	if s.Final != "replanned" {
		t.Fatalf("supervisor final: %q", s.Final)
	}
	for _, m := range s.Nodes[s.Root].Messages {
		if strings.Contains(m.Content, "permission DENIED") {
			return
		}
	}
	t.Fatal("missing denial context")
}

func TestCompanyDenialFullQueue(t *testing.T) {
	eng := &Engine{steerCh: make(chan steerSignal, 1)}
	eng.active.Store(true)
	eng.Steer("busy")
	parent := &CompanyNode{eng: eng}
	parent.ctx, parent.cancel = context.WithCancel(context.Background())
	defer parent.cancel()
	c := &Company{st: &CompanyState{Nodes: map[string]*CompanyNode{"n0": parent}}, chats: map[string][]ChatLine{}}
	c.notifyParentOfDeny(&CompanyNode{ID: "n1", Parent: "n0", ctx: parent.ctx}, "bash", "test")
	if len(parent.notices) != 1 || !strings.Contains(parent.notices[0], "permission DENIED") {
		t.Fatal(parent.notices)
	}
}

func TestCompanyShutdownJoinsResumedSupervisor(t *testing.T) {
	c, _, root := companyHarnessMode(t, []model.MockStep{stopHire("mockwork"), {Text: "initial"}, stopAsk()}, []model.MockStep{{Text: "ready"}, stopAsk()}, nil, "default")
	if _, err := c.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !c.Steer("n1", "start") {
		t.Fatal("not resumed")
	}
	awaitCompanyStop(t, c, func(CompanyState) bool { return len(c.PendingPerms()) == 1 })
	if err := c.StopNode("n1"); err != nil {
		t.Fatal(err)
	}
	awaitCompanyStop(t, c, func(CompanyState) bool { return len(c.PendingPerms()) == 1 })
	c.Shutdown()
	s, err := LoadCompany(root, c.State().ID)
	if err != nil {
		t.Fatal(err)
	}
	if !s.Done || s.Nodes[s.Root].Status != nodeStopped || s.PermLog[1].Answer != "denied" {
		t.Fatal(s)
	}
	if c.Steer("n0", "late") {
		t.Fatal("accepted work after shutdown")
	}
	c.Shutdown()
}
