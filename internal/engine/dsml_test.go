package engine

import "testing"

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
}

func TestCompanyChatsHideStreamedDSMLMarkup(t *testing.T) {
	c := &Company{chats: map[string][]ChatLine{
		"n0": {
			{Kind: "reply", Text: `<｜｜DSML｜｜ calls>
<｜｜DSML｜｜ invoke name="write">
<｜｜DSML｜｜ parameter name="path" string="true">a.txt</｜｜DSML｜｜ parameter>
</｜｜DSML｜｜ invoke>
</｜｜DSML｜｜ calls>`},
			{Kind: "tool", Text: "← write [ok]"},
			{Kind: "reply", Text: "Done."},
		},
	}}
	rows := c.Chats()["n0"]
	if len(rows) != 2 || rows[0].Kind != "tool" || rows[1].Text != "Done." {
		t.Fatalf("streamed DSML leaked into chats: %+v", rows)
	}
}
