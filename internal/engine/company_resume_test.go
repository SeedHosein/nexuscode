package engine

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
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

func TestCompanyGrowsTeamAfterFirstReports(t *testing.T) {
	comp, _, _ := companyHarness(t,
		[]model.MockStep{
			{Tool: "hire", Args: json.RawMessage(`{"name":"first","task":"do A","agent":"build","provider":"mockwork","model":"fast"}`)},
			{Tool: "hire", Args: json.RawMessage(`{"name":"second","task":"do B","agent":"build","provider":"mockwork","model":"fast"}`)},
			{Tool: "hire", Args: json.RawMessage(`{"name":"third","task":"do C","agent":"build","provider":"mockwork","model":"fast"}`)},
			{Text: "work split across three employees"},
		},
		[]model.MockStep{{Text: "employee report"}},
		func(o *CompanyOpts) { o.AutoApprove = true },
	)
	final, err := comp.Run(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if final != "work split across three employees" {
		t.Fatalf("unexpected final: %q", final)
	}
	st := comp.State()
	if len(st.Nodes) != 4 {
		t.Fatalf("root should have grown to 4 nodes, got %d", len(st.Nodes))
	}
	if kids := children(&st, st.Root); len(kids) != 3 {
		t.Fatalf("root should have 3 employees hired stage by stage, got %d", len(kids))
	}
	if !companyPromptAllowsGrowth() {
		t.Fatal("company protocol must tell agents team size is theirs to grow at any stage")
	}
}

func companyPromptAllowsGrowth() bool {
	txt := CompanyProtocol(&CompanyNode{Name: "lead"}, nil, nil)
	for _, want := range []string{"Team size is yours to decide", "at the start or halfway through", "as many as their piece of work needs"} {
		if !strings.Contains(txt, want) {
			return false
		}
	}
	return true
}

// TestCompanyEveryLevelCanHire shows that a manager hired by the root can
// decide on its own how many helpers its work needs.
func TestCompanyEveryLevelCanHire(t *testing.T) {
	rootSteps := []model.MockStep{
		{Tool: "hire", Args: json.RawMessage(`{"name":"lead","task":"coordinate helpers","agent":"build","provider":"mocklead","model":"lead-model"}`)},
		{Text: "lead integrated everything"},
	}
	leadSteps := []model.MockStep{
		{Tool: "hire", Args: json.RawMessage(`{"name":"helper-a","task":"part A","agent":"build","provider":"mockwork","model":"fast"}`)},
		{Tool: "hire", Args: json.RawMessage(`{"name":"helper-b","task":"part B","agent":"build","provider":"mockwork","model":"fast"}`)},
		{Text: "lead report"},
	}
	workSteps := []model.MockStep{{Text: "helper report"}}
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
			"mockwork": {Type: "mock", Script: writeSteps(t, root, "work.json", workSteps)},
		},
	}
	e, err := New(Options{
		Root: root, Reg: regist, ProviderName: "mockroot", ModelName: "director-model",
		MaxSteps: 12, Perms: permission.New("auto"), Tools: reg, Session: sess, Store: store, Env: env,
		Compaction: config.CompactionCfg{Enabled: false},
	})
	if err != nil {
		t.Fatal(err)
	}
	comp := NewCompany(e.OptionsCopy(), CompanyOpts{Task: "nested", RootAgent: "director", AutoApprove: true})
	final, err := comp.Run(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if final != "lead integrated everything" {
		t.Fatalf("unexpected final: %q", final)
	}
	st := comp.State()
	if len(st.Nodes) != 4 {
		t.Fatalf("want root + lead + 2 helpers = 4 nodes, got %d", len(st.Nodes))
	}
	var lead *CompanyNode
	for _, n := range st.Nodes {
		if n.Name == "lead" {
			lead = n
		}
	}
	if lead == nil || lead.Depth != 1 {
		t.Fatalf("lead node missing or at wrong depth: %+v", lead)
	}
	if kids := children(&st, lead.ID); len(kids) != 2 {
		t.Fatalf("lead should have hired 2 helpers on its own, got %d", len(kids))
	}
}

// TestResumeCompanyContinuesEverySession reopens a finished company and
// verifies that both the root and an employee chat can be continued, with the
// previous transcript hydrated for the live UI.
func TestResumeCompanyContinuesEverySession(t *testing.T) {
	comp, _, _ := companyHarness(t,
		[]model.MockStep{
			{Tool: "hire", Args: json.RawMessage(`{"name":"worker","task":"do A","agent":"build","provider":"mockwork","model":"fast"}`)},
			{Text: "root final report"},
		},
		[]model.MockStep{{Text: "worker final report"}},
		func(o *CompanyOpts) { o.AutoApprove = true },
	)
	if _, err := comp.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	st := comp.State()
	workerID := ""
	for id, n := range st.Nodes {
		if n.Name == "worker" {
			workerID = id
		}
	}
	if workerID == "" {
		t.Fatal("worker node not found")
	}
	reopened := ResumeCompany(comp.base, st, CompanyOpts{AutoApprove: true})
	reopened.Open(context.Background())
	if len(reopened.Chats()[workerID]) == 0 {
		t.Fatal("resumed company did not hydrate worker chat from transcript")
	}
	if reopened.State().Done == false {
		t.Fatal("finished company should report done after reopen")
	}
	if got := reopened.Broadcast("continue all sessions"); got != 2 {
		t.Fatalf("broadcast should continue both root and worker, accepted %d", got)
	}
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		chats := reopened.Chats()
		if countLines(chats[workerID], "worker final report") >= 2 && countLines(chats[st.Root], "root final report") >= 2 {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("resumed sessions never produced follow-up replies; worker=%v root=%v",
		textsOf(reopened.Chats()[workerID]), textsOf(reopened.Chats()[st.Root]))
}

func countLines(lines []ChatLine, text string) int {
	n := 0
	for _, l := range lines {
		if l.Text == text {
			n++
		}
	}
	return n
}

func textsOf(lines []ChatLine) []string {
	out := make([]string, 0, len(lines))
	for _, l := range lines {
		out = append(out, l.Kind+": "+l.Text)
	}
	return out
}
