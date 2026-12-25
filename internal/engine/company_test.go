package engine

// Company mode tests (FR-21): a scripted mock run exercises the recursive
// tree (root hires two employees), the parallel-slot semantics (waiting for
// employees is not "running"; tool waits are), and the permission-denial
// escalation to the parent.

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/SeedHosein/nexuscode/internal/agent"
	"github.com/SeedHosein/nexuscode/internal/config"
	"github.com/SeedHosein/nexuscode/internal/model"
	"github.com/SeedHosein/nexuscode/internal/permission"
	"github.com/SeedHosein/nexuscode/internal/session"
	"github.com/SeedHosein/nexuscode/internal/skill"
	"github.com/SeedHosein/nexuscode/internal/tools"
	"github.com/SeedHosein/nexuscode/internal/undo"
)

// companyHarness wires a company over two scripted mock providers: "mockroot"
// drives the director (hire, hire, final), "mockwork" drives every employee.
func companyHarness(t *testing.T, rootSteps, workSteps []model.MockStep, opts func(*CompanyOpts)) (*Company, *session.Session, string) {
	return companyHarnessMode(t, rootSteps, workSteps, opts, "auto")
}

func companyHarnessMode(t *testing.T, rootSteps, workSteps []model.MockStep, opts func(*CompanyOpts), permMode string) (*Company, *session.Session, string) {
	t.Helper()
	root := t.TempDir()
	store, _ := session.NewStore()
	env := &tools.Env{
		Root: root, HiddenDir: filepath.Join(root, ".nexuscode.hiden"),
		Sessions: store, Skills: skill.NewRegistry(root), Agents: agent.NewRegistry(root),
		Snap: undo.NewStore(root), SessionID: "t", Active: store.Create(root, "coder", "", "mockroot", ""),
	}
	reg := tools.New()
	tools.RegisterAll(reg, env)
	sess := store.Create(root, "coder", "", "mockroot", "")
	regist := &model.Registry{
		Active: "mockroot",
		Cfg: map[string]model.ProviderCfg{
			"mockroot": {Type: "mock", Script: writeSteps(t, root, "root.json", rootSteps)},
			"mockwork": {Type: "mock", Script: writeSteps(t, root, "work.json", workSteps)},
		},
	}
	perms := permission.New(permMode)
	e, err := New(Options{
		Root: root, Reg: regist, ProviderName: "mockroot", ModelName: "director-model",
		MaxSteps: 12, Perms: perms, Tools: reg, Session: sess, Store: store, Env: env,
		Compaction: config.CompactionCfg{Enabled: false},
	})
	if err != nil {
		t.Fatal(err)
	}
	co := CompanyOpts{Task: "build the demo", RootAgent: "director"}
	if opts != nil {
		opts(&co)
	}
	comp := NewCompany(e.OptionsCopy(), co)
	return comp, sess, root
}

func writeSteps(t *testing.T, root, name string, steps []model.MockStep) string {
	t.Helper()
	b, _ := json.Marshal(steps)
	p := filepath.Join(root, name)
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestCompanyRunsRecursiveTree(t *testing.T) {
	comp, _, root := companyHarness(t,
		[]model.MockStep{
			{Tool: "hire", Args: json.RawMessage(`{"name":"worker-a","task":"do A","agent":"build","provider":"mockwork","model":"fast"}`)},
			{Tool: "hire", Args: json.RawMessage(`{"name":"worker-b","task":"do B","agent":"build","provider":"mockwork","model":"fast"}`)},
			{Text: "integrated both reports"},
		},
		[]model.MockStep{
			{Tool: "write", Args: json.RawMessage(`{"path":"out.md","content":"employee work"}`)},
			{Text: "employee final report"},
		},
		func(o *CompanyOpts) { o.AutoApprove = true },
	)
	final, err := comp.Run(context.Background())
	if err != nil {
		t.Fatalf("company run: %v", err)
	}
	if !strings.Contains(final, "integrated both reports") {
		t.Fatalf("final report missing: %q", final)
	}
	st := comp.State()
	if len(st.Nodes) != 3 {
		t.Fatalf("want 3 nodes (root + 2 employees), got %d", len(st.Nodes))
	}
	for id, n := range st.Nodes {
		if n.Status != nodeDone {
			t.Fatalf("node %s (%s) not done: %s", id, n.Name, n.Status)
		}
	}
	if st.Root == "" || len(children(&st, st.Root)) != 2 {
		t.Fatalf("root must have 2 employees")
	}
	if _, err := os.Stat(filepath.Join(root, ".nexuscode", "company", st.ID+".json")); err != nil {
		t.Fatalf("state not persisted: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "out.md")); err != nil {
		t.Fatalf("employee did not write its artefact: %v", err)
	}
	// reloaded history matches
	loaded, err := LoadCompany(root, st.ID)
	if err != nil || len(loaded.Nodes) != 3 {
		t.Fatalf("history reload failed: %v", err)
	}
}

func TestCompanyPermissionDenyEscalatesToParent(t *testing.T) {
	// employee A wants to run bash; the company user DENIES it; the parent
	// must receive the escalation and the guidance must land in the chat.
	comp, _, root := companyHarness(t,
		[]model.MockStep{
			{Tool: "hire", Args: json.RawMessage(`{"name":"shell-worker","task":"run the command","agent":"build","provider":"mockwork","model":"fast"}`)},
			{Text: "acknowledged denial"}, // the escalation consumes a provider turn
			{Tool: "talk", Args: json.RawMessage(`{"id":"n1","message":"user denied bash — write the output into result.md instead"}`)},
			{Text: "guided the employee"},
		},
		[]model.MockStep{
			{Tool: "bash", Args: json.RawMessage(`{"command":"echo hello > out.txt"}`)},
			{Tool: "write", Args: json.RawMessage(`{"path":"result.md","content":"wrote the output instead"}`)},
			{Text: "employee finished another way"},
		},
		nil, // interactive: the harness installs a deny-then-approve asker below
	)
	comp.opts.AutoApprove = false
	comp.AskHook = func(node *CompanyNode, op, target string) bool {
		return false // deny every ask
	}
	final, err := comp.Run(context.Background())
	if err != nil {
		t.Fatalf("company run: %v", err)
	}
	st := comp.State()
	for id, n := range st.Nodes {
		if n.Status != nodeDone {
			t.Fatalf("node %s (%s) not done: %s (%s)", id, n.Name, n.Status, n.Err)
		}
	}
	// the employee received the parent's guidance in its chat
	guided := false
	for _, m := range st.Nodes["n1"].Messages {
		if m.Role == "user" && strings.Contains(m.Content, "guidance from") {
			guided = true
		}
	}
	if !guided {
		t.Fatalf("employee chat missing parent guidance; messages: %d", len(st.Nodes["n1"].Messages))
	}
	if _, err := os.Stat(filepath.Join(root, "result.md")); err != nil {
		t.Fatalf("employee did not continue after denial: %v", err)
	}
	_ = final
}

func TestCompanySlotsWaitingVsRunning(t *testing.T) {
	// maxParallel = 1: the root waits slot-free for its employees; the two
	// employees may not overlap while their blocking tools run.
	var mu sync.Mutex
	overlapped := false
	inTool := 0
	comp, _, _ := companyHarness(t,
		[]model.MockStep{
			{Tool: "hire", Args: json.RawMessage(`{"name":"slow-a","task":"work","agent":"build","provider":"mockwork","model":"fast"}`)},
			{Tool: "hire", Args: json.RawMessage(`{"name":"slow-b","task":"work","agent":"build","provider":"mockwork","model":"fast"}`)},
			{Text: "done"},
		},
		[]model.MockStep{
			{Tool: "bash", Args: json.RawMessage(`{"command":"sleep 0.2"}`)},
			{Text: "worker done"},
		},
		func(o *CompanyOpts) { o.MaxParallel = 1; o.AutoApprove = true },
	)
	comp.opts.AutoApprove = false
	comp.AskHook = func(_ *CompanyNode, op, target string) bool { return op == "bash" && target == "sleep 0.2" }
	// observe slot usage from the limiter while the run progresses
	stop := make(chan struct{})
	go func() {
		for {
			select {
			case <-stop:
				return
			default:
			}
			if comp.slots.Active() > 1 {
				mu.Lock()
				overlapped = true
				mu.Unlock()
			}
			time.Sleep(5 * time.Millisecond)
		}
	}()
	defer close(stop)
	if _, err := comp.Run(context.Background()); err != nil {
		t.Fatalf("company run: %v", err)
	}
	if overlapped {
		t.Fatalf("two agents held work slots simultaneously with maxParallel=1")
	}
	if comp.slots.Active() != 0 {
		t.Fatalf("slots leaked: %d active after the run", comp.slots.Active())
	}
	_ = inTool
}

func TestCompanyAllowedProviderFilter(t *testing.T) {
	comp, _, _ := companyHarness(t,
		[]model.MockStep{
			{Tool: "hire", Args: json.RawMessage(`{"name":"bad-provider","task":"x","agent":"build","provider":"openai","model":"gpt"}`)},
			{Tool: "hire", Args: json.RawMessage(`{"name":"good-provider","task":"x","agent":"build","provider":"mockwork","model":"fast"}`)},
			{Text: "done"},
		},
		[]model.MockStep{{Text: "worker done"}},
		func(o *CompanyOpts) {
			o.AllowedProviders = []string{"mockwork"}
			o.AutoApprove = true
		},
	)
	if _, err := comp.Run(context.Background()); err != nil {
		t.Fatalf("company run: %v", err)
	}
	st := comp.State()
	if len(st.Nodes) != 2 { // the rejected hire must not create a node
		t.Fatalf("provider filter not enforced: %d nodes", len(st.Nodes))
	}
	for _, n := range st.Nodes {
		if n.Provider == "openai" {
			t.Fatalf("disallowed provider slipped through: %+v", n)
		}
	}
}

func TestCompanyPermQueueDecide(t *testing.T) {
	comp, _, root := companyHarnessMode(t,
		[]model.MockStep{
			{Tool: "hire", Args: json.RawMessage(`{"name":"asker","task":"run bash","agent":"build","provider":"mockwork","model":"fast"}`)},
			{Text: "done"},
		},
		[]model.MockStep{
			{Tool: "bash", Args: json.RawMessage(`{"command":"echo hi > approved.txt"}`)},
			{Text: "worker done"},
		},
		func(o *CompanyOpts) { o.AutoApprove = false },
		"default",
	)
	done := make(chan error, 1)
	go func() { _, err := comp.Run(context.Background()); done <- err }()
	// wait for the permission to appear in the queue
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if pend := comp.PendingPerms(); len(pend) > 0 {
			if !comp.DecidePerm(pend[0].ID, "approved") {
				t.Fatalf("DecidePerm rejected the id")
			}
			if err := <-done; err != nil {
				t.Fatalf("run: %v", err)
			}
			if _, err := os.Stat(root + "/approved.txt"); err != nil {
				t.Fatalf("approved command did not run: %v", err)
			}
			st := comp.State()
			if len(st.PermLog) == 0 || st.PermLog[0].Answer != "approved" {
				t.Fatalf("perm log missing: %+v", st.PermLog)
			}
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("permission never appeared in the queue")
}
