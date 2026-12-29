package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/SeedHosein/nexuscode/internal/config"
	"github.com/SeedHosein/nexuscode/internal/model"
)

func testApp(t *testing.T) *App {
	t.Helper()
	t.Setenv("NEXUSCODE_DATA_DIR", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	os.Unsetenv("NEXUSCODE_CONFIG")
	root := t.TempDir()
	a, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func TestLoadWiresRuntime(t *testing.T) {
	a := testApp(t)
	if a.Store == nil || a.Agents == nil || a.Skills == nil || a.MCP == nil || a.Snap == nil || a.Reg == nil || a.Plugins == nil {
		t.Fatal("runtime wiring incomplete")
	}
	// 8 builtin agents (FR-10.1)
	names := map[string]bool{}
	for _, ag := range a.Agents.List() {
		names[ag.Name] = true
	}
	for _, want := range []string{"build", "plan", "architect", "explore", "review", "orchestrator", "test", "docs"} {
		if !names[want] {
			t.Fatalf("missing builtin agent %s (have %v)", want, names)
		}
	}
	// builtin tools registered (FR-3.1)
	reg := a.BaseTools()
	for _, want := range []string{"bash", "read", "write", "edit", "glob", "grep", "list", "fetch", "lsp", "todo_write", "snapshot", "session_list", "skill", "agent_list", "agent_add", "skill_add", "mcp_add", "mcp_call"} {
		if _, ok := reg.Get(want); !ok {
			t.Fatalf("missing builtin tool %s", want)
		}
	}
}

func TestEngineRunsThroughApp(t *testing.T) {
	a := testApp(t)
	a.Cfg.Provider = "mock"
	a.Reg.Active = "mock"
	a.Reg.Cfg["mock"] = config.ProviderCfg{Type: "mock"}
	a.Reg.MockSteps = []model.MockStep{
		{Tool: "write", Args: mustJSON(t, map[string]string{"path": "out.md", "content": "made by app test"})},
		{Text: "wrote out.md"},
	}
	sess, _, err := a.NewSession(EngineOpts{}, "", false, false)
	if err != nil {
		t.Fatal(err)
	}
	eng, err := a.NewEngine(EngineOpts{Permission: "bypassPermissions"}, sess)
	if err != nil {
		t.Fatal(err)
	}
	final, err := eng.Run(testCtx(), "make the file")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(final, "wrote out.md") {
		t.Fatalf("final: %q", final)
	}
	if _, err := os.Stat(filepath.Join(a.Root, "out.md")); err != nil {
		t.Fatalf("tool executed through the app wiring: %v", err)
	}
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	b, err := jsonMarshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// redaction layer tests (FR-8.6)
func TestRedactorRedactsSecrets(t *testing.T) {
	fn := RedactorFunc(&config.Config{Redaction: "redact"})
	out := fn("key AKIAABCDEFGHIJKLMNOP and sk-abcdef1234567890abcdef")
	if strings.Contains(out, "AKIAABCDEFGHIJKLMNOP") || strings.Contains(out, "sk-abcdef") {
		t.Fatalf("secrets leaked: %q", out)
	}
	if !strings.Contains(out, "[REDACTED]") {
		t.Fatalf("redaction marker missing: %q", out)
	}
	off := RedactorFunc(&config.Config{Redaction: "off"})
	if off != nil {
		t.Fatal("off mode must disable the redactor")
	}
	warn := RedactorFunc(&config.Config{Redaction: "warn"})
	if !strings.Contains(warn("AKIAABCDEFGHIJKLMNOP"), "redacted") {
		t.Fatal("warn mode must still redact and note it")
	}
	pem := RedactorFunc(nil)
	if pem == nil {
		t.Fatal("safe default: redaction on when unset")
	}
	if !strings.Contains(pem("-----BEGIN RSA PRIVATE KEY-----\nabc\n-----END RSA PRIVATE KEY-----"), "[REDACTED]") {
		t.Fatal("PEM block must be redacted")
	}
}

func TestEnsureWorkspaceLayout(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if err := EnsureWorkspace(root, false); err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{".nexuscode", ".nexuscode/agents", ".nexuscode/skills", ".nexuscode.hiden", ".nexuscode.hiden/snapshots", ".nexuscode.hiden/history"} {
		if _, err := os.Stat(filepath.Join(root, d)); err != nil {
			t.Fatalf("layout missing %s", d)
		}
	}
	if _, err := os.Stat(filepath.Join(root, ".nexuscode.hiden", "initialized.json")); err != nil {
		t.Fatal("initialized marker missing")
	}
	// second run is a no-op
	if err := EnsureWorkspace(root, false); err != nil {
		t.Fatalf("re-init: %v", err)
	}
}

func TestSetConfigKeyPersists(t *testing.T) {
	a := testApp(t)
	if err := a.SetConfigKey("max_steps", "17", true); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(a.Root, ".nexuscode", "config.json"))
	if !strings.Contains(string(b), "17") {
		t.Fatalf("persisted config: %s", b)
	}
	var persisted struct {
		MaxSteps int `json:"max_steps"`
	}
	if err := json.Unmarshal(b, &persisted); err != nil || persisted.MaxSteps != 17 {
		t.Fatalf("persisted max_steps must be a number: %s (err %v)", b, err)
	}
	if a.Cfg.MaxSteps != 17 {
		t.Fatalf("in-memory apply: %d", a.Cfg.MaxSteps)
	}
	// retries uses the same int coercion path.
	if err := a.SetConfigKey("retries", "4", true); err != nil {
		t.Fatal(err)
	}
	b, _ = os.ReadFile(filepath.Join(a.Root, ".nexuscode", "config.json"))
	var persistedRetries struct {
		Retries int `json:"retries"`
	}
	if err := json.Unmarshal(b, &persistedRetries); err != nil || persistedRetries.Retries != 4 {
		t.Fatalf("persisted retries must be a number: %s (err %v)", b, err)
	}
}

func TestCredentialStoreFlow(t *testing.T) {
	a := testApp(t)
	if err := a.AuthLogin("TEST_PROVIDER_KEY", "abc"); err != nil {
		t.Fatal(err)
	}
	if got := a.resolveKey("TEST_PROVIDER_KEY"); got != "abc" {
		t.Fatalf("stored credential resolved: %q", got)
	}
	if names := a.AuthList(); len(names) != 1 {
		t.Fatalf("auth list: %v", names)
	}
	// env var still takes precedence (FR-4.2)
	t.Setenv("TEST_PROVIDER_KEY", "env-wins")
	if got := a.resolveKey("TEST_PROVIDER_KEY"); got != "env-wins" {
		t.Fatalf("env precedence: %q", got)
	}
	if err := a.AuthLogout(""); err != nil {
		t.Fatal(err)
	}
	if len(a.AuthList()) != 0 {
		t.Fatal("logout must clear the store")
	}
}

func TestDoctorOutput(t *testing.T) {
	a := testApp(t)
	out := a.Doctor()
	for _, want := range []string{"version:", "workspace:", "permission mode:", "git snapshots:"} {
		if !strings.Contains(out, want) {
			t.Fatalf("doctor missing %q", want)
		}
	}
}

func TestStatsAndCost(t *testing.T) {
	a := testApp(t)
	a.Cfg.Provider = "mock"
	sess := a.Store.Create(a.Root, "coder", "", "mock", "m")
	sess.Tokens = 1000
	sess.Messages = []model.Message{{Role: "assistant", Tokens: 400}, {Role: "tool"}, {Role: "assistant", Tokens: 300}}
	a.Store.Save(sess)
	rep := a.Stats(30)
	if rep.Sessions != 1 || rep.Tokens != 1000 {
		t.Fatalf("stats: %+v", rep)
	}
	if rep.ToolCalls != 1 {
		t.Fatalf("tool-call counting from role==tool messages: %d", rep.ToolCalls)
	}
	out := a.CostBreakdown(sess.ID, 2)
	if !strings.Contains(out, "session total: 1000") {
		t.Fatalf("cost breakdown: %s", out)
	}
}

func TestPickEffortPrecedence(t *testing.T) {
	cases := []struct{ flag, prov, cfg, want string }{
		{"low", "high", "medium", "low"},
		{"", "high", "medium", "high"},
		{"", "", "medium", "medium"},
		{"", "", "", ""},
		{"bogus", "high", "", "bogus"},
		{"default", "high", "", ""},
	}
	for _, c := range cases {
		if got := pickEffort(c.flag, c.prov, c.cfg); got != c.want {
			t.Fatalf("pickEffort(%q,%q,%q)=%q want %q", c.flag, c.prov, c.cfg, got, c.want)
		}
	}
}
