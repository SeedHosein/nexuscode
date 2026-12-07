package engine

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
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

// engineHarness wires a deterministic engine over a temp workspace.
func engineHarness(t *testing.T, steps []model.MockStep, mode string, permMode string) (*Engine, *session.Session, *session.Store, string) {
	t.Helper()
	root := t.TempDir()
	store, _ := session.NewStore()
	env := &tools.Env{
		Root: root, HiddenDir: filepath.Join(root, ".nexuscode.hiden"),
		Sessions: store, Skills: skill.NewRegistry(root), Agents: agent.NewRegistry(root),
		Snap: undo.NewStore(root), SessionID: "t", Active: store.Create(root, mode, "", "mock", ""),
	}
	reg := tools.New()
	tools.RegisterAll(reg, env)
	sess := store.Create(root, mode, "", "mock", "")
	regist := &model.Registry{Active: "mock", Cfg: map[string]model.ProviderCfg{"mock": {Type: "mock"}}, MockSteps: steps}
	perms := permission.New(permMode)
	e, err := New(Options{
		Root: root, Reg: regist, ProviderName: "mock", Mode: mode,
		MaxSteps: 8, Perms: perms, Tools: reg, Session: sess, Store: store, Env: env,
		Compaction: config.CompactionCfg{Enabled: true, ThresholdChars: 60000, KeepRecent: 6},
	})
	if err != nil {
		t.Fatal(err)
	}
	return e, sess, store, root
}

func mustRun(t *testing.T, e *Engine, prompt string) string {
	t.Helper()
	out, err := e.Run(context.Background(), prompt)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	return out
}

func TestLoopExecutesToolCallsUntilFinalAnswer(t *testing.T) {
	e, sess, _, root := engineHarness(t, []model.MockStep{
		{Tool: "write", Args: json.RawMessage(`{"path":"notes.md","content":"nexuscode was here"}`)},
		{Text: "done: notes.md written"},
	}, "coder", "auto")
	final := mustRun(t, e, "write the note")
	if !strings.Contains(final, "done") {
		t.Fatalf("final answer: %q", final)
	}
	b, err := os.ReadFile(filepath.Join(root, "notes.md"))
	if err != nil || !strings.Contains(string(b), "nexuscode was here") {
		t.Fatalf("tool side effect missing: %v %q", err, b)
	}
	got := ExtractToolSequence(sess.Messages)
	if len(got) != 1 || got[0] != "write" {
		t.Fatalf("tool sequence: %v", got)
	}
	if sess.Tokens == 0 {
		t.Error("token usage must accumulate on the session (FR-1.9)")
	}
}

func TestEmptyPromptRejected(t *testing.T) {
	e, _, _, _ := engineHarness(t, nil, "coder", "default")
	if _, err := e.Run(context.Background(), "   "); err == nil || !strings.Contains(err.Error(), "empty prompt") {
		t.Fatalf("empty prompt must be rejected: %v", err)
	}
}

type emptyProvider struct{}

func (emptyProvider) Name() string { return "empty" }
func (emptyProvider) Type() string { return "openai" }
func (emptyProvider) Complete(context.Context, model.Request, func(string)) (model.Response, error) {
	return model.Response{Usage: model.Usage{Prompt: 7, Completion: 0}}, nil
}

func TestEmptyResponseSurfacesActionableError(t *testing.T) {
	e, _, _, _ := engineHarness(t, []model.MockStep{{Text: "x"}}, "coder", "default")
	e.Provider = emptyProvider{} // FR-1.5: never a silent turn
	_, err := e.Run(context.Background(), "hello")
	if err == nil || !strings.Contains(err.Error(), "empty response") {
		t.Fatalf("empty response must produce an actionable error: %v", err)
	}
}

func TestInvalidArgsNeverExecute(t *testing.T) {
	e, sess, _, root := engineHarness(t, []model.MockStep{
		{Tool: "write", Args: json.RawMessage(`{"path":123}`)}, // schema violation: path must be string
		{Text: "corrected"},
	}, "coder", "auto")
	mustRun(t, e, "go")
	found := false
	for _, m := range sess.Messages {
		if strings.Contains(m.Content, "INVALID ARGS for write") {
			found = true
		}
	}
	if !found {
		t.Fatal("model must receive a compact INVALID ARGS result (FR-3.2)")
	}
	if _, err := os.Stat(filepath.Join(root, "123")); !os.IsNotExist(err) {
		t.Fatal("invalid args must not execute (no file written)")
	}
}

func TestDeniedCallsReturnCompactMessage(t *testing.T) {
	e, sess, _, _ := engineHarness(t, []model.MockStep{
		{Tool: "bash", Args: json.RawMessage(`{"command":"rm -rf /"}`)},
		{Text: "understood, adapting"},
	}, "coder", "default") // default mode: bash asks, no interactive callback → deny
	mustRun(t, e, "clean up")
	found := false
	for _, m := range sess.Messages {
		if strings.Contains(m.Content, "[tool] DENIED by permission engine (default)") {
			found = true
		}
	}
	if !found {
		t.Fatal("denied call must return the compact DENIED message (FR-8.3)")
	}
}

func TestProtectedPathsDenyEvenInAuto(t *testing.T) {
	e, _, _, root := engineHarness(t, []model.MockStep{
		{Tool: "write", Args: json.RawMessage(`{"path":".env","content":"SECRET=1"}`)},
		{Text: "ok"},
	}, "coder", "auto")
	// wire protected paths through the harness engine options
	e.opts.Perms.Protect = []string{".env"}
	mustRun(t, e, "write env")
	if _, err := os.Stat(filepath.Join(root, ".env")); !os.IsNotExist(err) {
		t.Fatal("protected path write must be hard-denied (FR-8.7)")
	}
}

func TestParseToolCallsBalancedJSON(t *testing.T) {
	content := `Intro text
<tool>{"name":"read","args":{"path":"a{b}.go"}}</tool>
<tool>{"name":"grep","args":{"pattern":"}}x</tool>
`
	calls := parseToolCalls(content)
	if len(calls) != 2 {
		t.Fatalf("expected 2 calls (1 valid + 1 parse_error), got %d", len(calls))
	}
	if calls[0].Name != "read" || calls[0].Args["path"] != "a{b}.go" {
		t.Fatalf("balanced JSON broken: %+v", calls[0])
	}
	if calls[1].Name != "parse_error" {
		t.Fatalf("malformed JSON must yield parse_error: %+v", calls[1])
	}
}

// Regression: a model may put whitespace between the JSON object and the
// closing </tool> tag, or truncate before the tag at all — the raw slice must
// locate/clamp instead of assuming the tag follows the JSON byte-for-byte
// (slice bounds out of range panic with real providers).
func TestParseToolCallsClosingTagVariants(t *testing.T) {
	cases := []struct {
		name    string
		content string
		want    string
	}{
		{"tight tag", `<tool>{"name":"read","args":{}}</tool>`, "read"},
		{"newline before tag", "<tool>{\"name\":\"read\",\"args\":{}}\n</tool>", "read"},
		{"crlf before tag", "<tool>{\"name\":\"read\",\"args\":{}}\r\n</tool>", "read"},
		{"missing tag entirely", `<tool>{"name":"read","args":{}}`, "read"},
		{"trailing text no tag", `<tool>{"name":"read","args":{}} text tail`, "read"},
	}
	for _, c := range cases {
		calls := parseToolCalls(c.content)
		if len(calls) != 1 || calls[0].Name != c.want {
			t.Errorf("%s: got %d call(s), first=%q want %q", c.name, len(calls), firstCallName(calls), c.want)
		}
	}
}

func firstCallName(calls []toolCall) string {
	if len(calls) == 0 {
		return ""
	}
	return calls[0].Name
}

func TestStructuredOutputRetryLoop(t *testing.T) {
	e, sess, _, _ := engineHarness(t, []model.MockStep{
		{Text: "not json at all"},
		{Text: `{"name":"result","value":42}`},
	}, "coder", "auto")
	e.opts.JSONSchema = `{"type":"object","properties":{"name":{"type":"string"},"value":{"type":"integer"}},"required":["name","value"]}`
	final := mustRun(t, e, "produce structured output")
	var parsed map[string]any
	if err := json.Unmarshal([]byte(final), &parsed); err != nil {
		t.Fatalf("final must be schema-valid JSON: %q", final)
	}
	retried := false
	for _, m := range sess.Messages {
		if strings.Contains(m.Content, "failed JSON-Schema validation") {
			retried = true
		}
	}
	if !retried {
		t.Fatal("validation errors must be fed back to the model (FR-13.4)")
	}
}

func TestCompactionSummarizesOlderKeepsRecent(t *testing.T) {
	steps := []model.MockStep{{Text: "ack"}}
	e, sess, _, _ := engineHarness(t, steps, "agent", "auto")
	e.opts.Compaction.Enabled = true
	e.opts.Compaction.ThresholdChars = 2000
	e.opts.Compaction.KeepRecent = 4
	// stuff the transcript beyond the threshold
	for i := 0; i < 30; i++ {
		sess.Messages = append(sess.Messages, model.Message{Role: "user", Content: strings.Repeat("x", 200)})
	}
	view := e.transcriptView("", nil)
	if len(view) != 1+4 {
		t.Fatalf("compaction view: digest + recent, got %d messages", len(view))
	}
	if !strings.Contains(view[0].Content, "CONTEXT SUMMARY") {
		t.Fatalf("view[0] should carry the digest: %q", view[0].Content[:60])
	}
	if e.compactionCache == nil || e.compactionCache.summarizedTo != 26 {
		t.Fatalf("summarizedTo: %+v", e.compactionCache)
	}
}

func TestHistoryCapSixty(t *testing.T) {
	e, sess, _, _ := engineHarness(t, []model.MockStep{{Text: "ok"}}, "agent", "auto")
	for i := 0; i < 70; i++ {
		sess.Messages = append(sess.Messages, model.Message{Role: "user", Content: "m"})
	}
	view := e.transcriptView("", nil)
	if len(view) > 61 {
		t.Fatalf("history must cap at 60 (+ omission marker): %d", len(view))
	}
}

func TestBudgetAbortsRun(t *testing.T) {
	// the first step must force a second request so the budget check fires
	e, _, _, _ := engineHarness(t, []model.MockStep{
		{Tool: "read", Args: json.RawMessage(`{"path":"README.md"}`)},
		{Text: "more"},
	}, "agent", "auto")
	e.opts.MaxRequests = 1
	final, err := e.Run(context.Background(), "work")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(final, "budget reached") {
		t.Fatalf("budget abort message: %q", final)
	}
}

func TestExtractSequenceAndModes(t *testing.T) {
	msgs := []model.Message{
		{Role: "assistant", Content: `<tool>{"name":"read","args":{}}</tool>`},
		{Role: "tool", Content: "TOOL RESULTS"},
		{Role: "assistant", Content: "final"},
	}
	if seq := ExtractToolSequence(msgs); len(seq) != 1 || seq[0] != "read" {
		t.Fatalf("extract: %v", seq)
	}
	root := t.TempDir()
	if ResolveMode("bogus", root) != "coder" {
		t.Fatal("invalid mode falls back to coder (FR-2.1)")
	}
	if ResolveMode("planner", root) != "planner" {
		t.Fatal("planner mode resolves")
	}
	os.MkdirAll(filepath.Join(root, ".nexuscode", "modes"), 0o755)
	os.WriteFile(filepath.Join(root, ".nexuscode", "modes", "reviewer.md"), []byte("custom persona"), 0o644)
	if ResolveMode("reviewer", root) != "reviewer" {
		t.Fatal("custom markdown mode must resolve (FR-2.5)")
	}
}

func TestSystemPromptComposition(t *testing.T) {
	e, _, _, _ := engineHarness(t, nil, "coder", "auto")
	e.opts.SystemExtra = "always answer in Esperanto"
	sys := e.composeSystem()
	for _, want := range []string{"# Safety rules", "# Mode", "# Extra instructions", "# Workspace", "# Available tools", "# Tool protocol", "Esperanto"} {
		if !strings.Contains(sys, want) {
			t.Fatalf("system prompt missing %q", want)
		}
	}
	e.opts.SystemReplace = "REPLACED"
	if e.composeSystem() != "REPLACED" {
		t.Fatal("--system-prompt must replace entirely (FR-2.3)")
	}
}
