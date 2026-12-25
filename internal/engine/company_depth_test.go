package engine

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/SeedHosein/nexuscode/internal/agent"
	"github.com/SeedHosein/nexuscode/internal/config"
	"github.com/SeedHosein/nexuscode/internal/model"
	"github.com/SeedHosein/nexuscode/internal/permission"
	"github.com/SeedHosein/nexuscode/internal/session"
	"github.com/SeedHosein/nexuscode/internal/skill"
	"github.com/SeedHosein/nexuscode/internal/tools"
	"github.com/SeedHosein/nexuscode/internal/undo"
)

// TestCompanyArbitraryDepthWithWorkingLeaves proves delegation is not limited to
// a single layer: a node at any depth can hire its own employees, and a leaf
// (no employees of its own) performs real work itself. Root -> lead -> sub ->
// two workers is depth 3 with default unlimited --max-depth.
func TestCompanyArbitraryDepthWithWorkingLeaves(t *testing.T) {
	rootSteps := []model.MockStep{
		{Tool: "hire", Args: json.RawMessage(`{"name":"lead","task":"run the thread","agent":"build","provider":"mocklead","model":"lead-model"}`)},
		{Text: "root integrated lead"},
	}
	leadSteps := []model.MockStep{
		{Tool: "hire", Args: json.RawMessage(`{"name":"sub","task":"coordinate workers","agent":"build","provider":"mocksub","model":"sub-model"}`)},
		{Text: "lead integrated sub"},
	}
	subSteps := []model.MockStep{
		{Tool: "hire", Args: json.RawMessage(`{"name":"worker-a","task":"leaf A","agent":"build","provider":"mockwork","model":"fast"}`)},
		{Tool: "hire", Args: json.RawMessage(`{"name":"worker-b","task":"leaf B","agent":"build","provider":"mockwork","model":"fast"}`)},
		{Text: "sub integrated workers"},
	}
	workSteps := []model.MockStep{
		{Tool: "write", Args: json.RawMessage(`{"path":"leaf.md","content":"real leaf work at depth 3"}`)},
		{Text: "worker did real work itself"},
	}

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
			"mocklead": {Type: "mock", Script: writeSteps(t, root, "lead.json", leadSteps)},
			"mocksub":  {Type: "mock", Script: writeSteps(t, root, "sub.json", subSteps)},
			"mockwork": {Type: "mock", Script: writeSteps(t, root, "work.json", workSteps)},
		},
	}
	e, err := New(Options{
		Root: root, Reg: regist, ProviderName: "mockroot", ModelName: "director-model",
		MaxSteps: 16, Perms: permission.New("auto"), Tools: reg, Session: sess, Store: store, Env: env,
		Compaction: config.CompactionCfg{Enabled: false},
	})
	if err != nil {
		t.Fatal(err)
	}
	comp := NewCompany(e.OptionsCopy(), CompanyOpts{Task: "nested three deep", RootAgent: "director", AutoApprove: true})
	final, err := comp.Run(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if final != "root integrated lead" {
		t.Fatalf("unexpected final: %q", final)
	}
	if _, err := os.Stat(filepath.Join(root, "leaf.md")); err != nil {
		t.Fatalf("depth-3 leaf did not do real work: %v", err)
	}
	st := comp.State()
	if len(st.Nodes) != 5 {
		t.Fatalf("want root+lead+sub+2 workers = 5 nodes, got %d", len(st.Nodes))
	}
	want := map[string]int{"lead": 1, "sub": 2, "worker-a": 3, "worker-b": 3}
	found := map[string]*CompanyNode{}
	for _, n := range st.Nodes {
		found[n.Name] = n
	}
	for name, depth := range want {
		n, ok := found[name]
		if !ok || n.Depth != depth {
			t.Fatalf("node %s missing or at wrong depth: %+v (want %d)", name, n, depth)
		}
	}
	if kids := children(&st, found["lead"].ID); len(kids) != 1 {
		t.Fatalf("lead should have hired 1 sub, got %d", len(kids))
	}
	if kids := children(&st, found["sub"].ID); len(kids) != 2 {
		t.Fatalf("sub should have hired 2 workers, got %d", len(kids))
	}
}
