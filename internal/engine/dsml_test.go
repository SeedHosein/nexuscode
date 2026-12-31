package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/SeedHosein/nexuscode/internal/agent"
	"github.com/SeedHosein/nexuscode/internal/model"
)

func TestParseDSMLToolCalls(t *testing.T) {
	content := `Let me inspect the files.
<｜｜DSML｜｜ calls>
<｜｜DSML｜｜ invoke name="list">

</｜｜DSML｜｜ invoke>
<｜｜DSML｜｜ invoke name="write">
<｜｜DSML｜｜ parameter name="path" string="true">notes/a.txt</｜｜DSML｜｜ parameter>
<｜｜DSML｜｜ parameter name="content" string="true">line one
line two</｜｜DSML｜｜ parameter>
</｜｜DSML｜｜ invoke>
<｜｜DSML｜｜ invoke name="grep">
<｜｜DSML｜｜ parameter name="pattern" string="true">` + "`x{y}`" + `</｜｜DSML｜｜ parameter>
<｜｜DSML｜｜ parameter name="limit" string="false">3</｜｜DSML｜｜ parameter>
</｜｜DSML｜｜ invoke>
</｜｜DSML｜｜ calls>`
	calls := parseToolCalls(content)
	if len(calls) != 3 {
		t.Fatalf("got %d calls: %+v", len(calls), calls)
	}
	if calls[0].Name != "list" || len(calls[0].Args) != 0 {
		t.Fatalf("list call = %+v", calls[0])
	}
	if calls[1].Name != "write" || calls[1].Args["path"] != "notes/a.txt" || calls[1].Args["content"] != "line one\nline two" {
		t.Fatalf("write call = %+v", calls[1])
	}
	if calls[2].Name != "grep" || calls[2].Args["pattern"] != "`x{y}`" || calls[2].Args["limit"] != float64(3) {
		t.Fatalf("grep call = %+v", calls[2])
	}
	if got := stripToolSpans(content); got != "Let me inspect the files." {
		t.Fatalf("stripToolSpans left DSML behind: %q", got)
	}
}

func TestParseToolCallsMixesTextProtocolAndDSML(t *testing.T) {
	content := `<tool>{"name":"read","args":{"path":"a.go"}}</tool>` + "\n" +
		`<｜｜DSML｜｜ calls><｜｜DSML｜｜ invoke name="list"></｜｜DSML｜｜ invoke></｜｜DSML｜｜ calls>`
	calls := parseToolCalls(content)
	if len(calls) != 2 || calls[0].Name != "read" || calls[1].Name != "list" {
		t.Fatalf("mixed calls = %+v", calls)
	}
	hybrid := `<tool>{"name":"read","args":{"path":"b.go"}}</tool></｜｜DSML｜｜ parameter>
</｜｜DSML｜｜ invoke>
</｜｜DSML｜｜ calls>`
	got := parseToolCalls(hybrid)
	if len(got) != 1 || got[0].Name != "read" {
		t.Fatalf("hybrid call = %+v", got)
	}
}

func TestParseDSMLRecoversHighContextMarkup(t *testing.T) {
	cases := []struct {
		name, content string
		check         func(t *testing.T, call toolCall)
	}{
		{
			name: "single-bar markers and args wrapper",
			content: `<DSML｜ calls>
<DSML｜ invoke name="bash">
<DSML｜ parameter name="args" string="false">{"command": "echo ok", "timeout_ms": 60000}</DSML｜ parameter>
</DSML｜ invoke>
</DSML｜ calls>`,
			check: func(t *testing.T, c toolCall) {
				if c.Name != "bash" || c.Args["command"] != "echo ok" || c.Args["timeout_ms"] != float64(60000) {
					t.Fatalf("single-bar call = %+v", c)
				}
				if _, nested := c.Args["args"]; nested {
					t.Fatalf("args wrapper not flattened: %+v", c.Args)
				}
			},
		},
		{
			name:    "inline invoke shorthand",
			content: `<｜｜DSML｜｜ calls>\n<｜｜DSML｜｜ invoke name="read","args":{"path":"a.go"}}`,
			check: func(t *testing.T, c toolCall) {
				if c.Name != "read" || c.Args["path"] != "a.go" {
					t.Fatalf("inline invoke call = %+v", c)
				}
			},
		},
		{
			name: "missing invoke close and malformed closing parameter",
			content: `<｜｜DSML｜｜ calls>
<｜｜DSML｜｜ invoke name="read">
<｜｜DSML｜｜ parameter name="path" string="true">a.go</｜｜DSML｜｜ parameter>
<｜｜DSML｜｜ parameter name="max" string="false">60</｜｜DSML｜｜ parameter>
</｜｜DSML｜｜ parameter name="ignore_case" string="true">true</｜｜DSML｜｜ parameter>
</｜｜DSML｜｜ calls>`,
			check: func(t *testing.T, c toolCall) {
				if c.Name != "read" || c.Args["path"] != "a.go" || c.Args["max"] != float64(60) || c.Args["ignore_case"] != "true" {
					t.Fatalf("no-invoke-close call = %+v", c)
				}
			},
		},
		{
			name:    "inline parameter JSON",
			content: `<｜｜DSML｜｜ calls><｜｜DSML｜｜ invoke name="list"><｜｜DSML｜｜ parameter name="args":{"path":"a"}}</｜｜DSML｜｜ parameter></｜｜DSML｜｜ invoke></｜｜DSML｜｜ calls>`,
			check: func(t *testing.T, c toolCall) {
				if c.Name != "list" || c.Args["path"] != "a" {
					t.Fatalf("inline parameter call = %+v", c)
				}
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			calls := parseToolCalls(tc.content)
			if len(calls) != 1 {
				t.Fatalf("got %d calls: %+v", len(calls), calls)
			}
			tc.check(t, calls[0])
			if got := stripToolSpans(tc.content); got != "" {
				t.Fatalf("stripToolSpans leaked markup: %q", got)
			}
		})
	}
}

func TestParseDSMLUnreadableBecomesParseError(t *testing.T) {
	for _, content := range []string{
		"<｜｜DSML｜｜ calls>\\n<｜｜DSML｜｜ invoke",
		`<｜DSML｜>broken markup without invoke`,
		`<｜｜DSML｜｜ calls></｜｜DSML｜｜ calls>`,
	} {
		calls := parseToolCalls(content)
		if len(calls) != 1 || calls[0].Name != "parse_error" {
			t.Fatalf("content %q produced %+v, want one parse_error", content, calls)
		}
	}
}

func TestEngineExecutesMalformedDSMLToolCall(t *testing.T) {
	e, sess, _, root := engineHarness(t, []model.MockStep{
		{Contents: `<DSML｜ calls>
<DSML｜ invoke name="write">
<DSML｜ parameter name="args" string="false">{"path":"dsml.txt","content":"recovered"}</DSML｜ parameter>
</DSML｜ invoke>
</DSML｜ calls>`},
		{Text: "fixed"},
	}, "coder", "auto")
	final := mustRun(t, e, "write through malformed DSML")
	if !strings.Contains(final, "fixed") {
		t.Fatalf("final answer = %q", final)
	}
	b, err := os.ReadFile(filepath.Join(root, "dsml.txt"))
	if err != nil || string(b) != "recovered" {
		t.Fatalf("malformed DSML never executed write: %v %q", err, b)
	}
	if got := ExtractToolSequence(sess.Messages); len(got) != 1 || got[0] != "write" {
		t.Fatalf("tool sequence = %v", got)
	}
}

func TestEngineRetriesAfterUnreadableDSML(t *testing.T) {
	e, _, _, _ := engineHarness(t, []model.MockStep{
		{Contents: "<｜｜DSML｜｜ calls>\n<｜｜DSML｜｜ invoke"},
		{Text: "recovered"},
	}, "coder", "auto")
	final := mustRun(t, e, "recover from broken DSML")
	if strings.TrimSpace(final) != "recovered" {
		t.Fatalf("final answer = %q, want recovered answer instead of raw DSML", final)
	}
}

func TestCompanyChatsHideStreamedDSMLMarkup(t *testing.T) {
	c := &Company{chats: map[string][]ChatLine{
		"n0": {
			{Kind: "reply", Text: `<｜｜DSML｜｜ calls>
<｜｜DSML｜｜ invoke name="write">
<｜｜DSML｜｜ parameter name="path" string="true">a.txt</｜｜DSML｜｜ parameter>
</｜｜DSML｜｜ invoke>
</｜｜DSML｜｜ calls>`},
			{Kind: "reply", Text: `<DSML｜ calls>
<DSML｜ invoke name="read">
<DSML｜ parameter name="path" string="true">b.txt</DSML｜ parameter>
</DSML｜ invoke>
</DSML｜ calls>`},
			{Kind: "tool", Text: "← write [ok]"},
			{Kind: "reply", Text: "Done."},
		},
	}}
	rows := c.Chats()["n0"]
	if len(rows) != 2 || rows[0].Kind != "tool" || rows[1].Text != "Done." {
		t.Fatalf("streamed DSML leaked into chats: %+v", rows)
	}
}

func TestCompanyNodeStepFloor(t *testing.T) {
	if got := nodeMaxSteps(nil, 8); got != companyMinMaxSteps {
		t.Fatalf("nodeMaxSteps(8) = %d, want floor %d", got, companyMinMaxSteps)
	}
	if got := nodeMaxSteps(nil, 250); got != 250 {
		t.Fatalf("nodeMaxSteps(250) = %d, want 250", got)
	}
	if got := nodeMaxSteps(&agent.Agent{MaxSteps: 30}, 8); got != 30 {
		t.Fatalf("persona max_steps = %d, want 30", got)
	}
}

func TestCompanyEmployeeRunsPastLowBaseStepLimit(t *testing.T) {
	work := make([]model.MockStep, 0, 16)
	for i := 0; i < 15; i++ {
		work = append(work, model.MockStep{Tool: "write", Args: json.RawMessage(fmt.Sprintf(`{"path":"step-%02d.txt","content":"%d"}`, i, i))})
	}
	work = append(work, model.MockStep{Text: "finished long job"})
	c, _, root := companyHarness(t,
		[]model.MockStep{
			{Tool: "hire", Args: json.RawMessage(`{"name":"worker","task":"do long work","agent":"build","provider":"mockwork","model":"fast"}`)},
			{Text: "accepted"},
		}, work, func(o *CompanyOpts) { o.AutoApprove = true })
	if _, err := c.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	n := c.State().Nodes["n1"]
	if n.Status != nodeDone || !strings.Contains(n.Summary, "finished long job") {
		t.Fatalf("employee stopped early: status=%s summary=%q", n.Status, n.Summary)
	}
	if _, err := os.Stat(filepath.Join(root, "step-14.txt")); err != nil {
		t.Fatalf("15th tool step did not run: %v", err)
	}
}
