package tui

import (
	"strings"
	"testing"
)

func TestStreamFilterPlainPasses(t *testing.T) {
	var f streamFilter
	got := f.feed("hello world") + f.flush()
	if got != "hello world" {
		t.Fatalf("plain text mangled: %q", got)
	}
}

func TestStreamFilterSuppressesToolSpan(t *testing.T) {
	var f streamFilter
	got := f.feed(`analysis <tool>{"name":"read","args":{"path":"a.go"}}</tool> done`) + f.flush()
	want := "analysis  done"
	if got != want {
		t.Fatalf("tool span leaked: %q (want %q)", got, want)
	}
}

func TestStreamFilterSplitTokens(t *testing.T) {
	var f streamFilter
	var got string
	for _, tok := range []string{"run ", "<to", "ol>{\"name\":\"grep", ",\"args\":{}}</to", "ol>"} {
		got += f.feed(tok)
	}
	got += f.flush()
	if got != "run " {
		t.Fatalf("split tool span leaked: %q", got)
	}
}

func TestStreamFilterMultipleSpansAndLt(t *testing.T) {
	var f streamFilter
	got := f.feed("a < b <tool>{}</tool> c <tool>{}</tool> d") + f.flush()
	if got != "a < b  c  d" {
		t.Fatalf("got %q", got)
	}
}

func TestStreamFilterFlushInsideToolDropsHeld(t *testing.T) {
	var f streamFilter
	got := f.feed("text <tool>{\"partial\":")
	if got != "text " {
		t.Fatalf("feed should emit the prose before the span, got %q", got)
	}
	if got := f.flush(); got != "" {
		t.Fatalf("flush inside tool must drop held text, got %q", got)
	}
}

func TestSlashSuggestionsPrefixFirst(t *testing.T) {
	all := []slashCmd{
		{"orchestrate", "o"}, {"clear", "cl"}, {"cost", "co"}, {"copy", "cp"},
	}
	got := slashSuggestions(all, "co", 0)
	if len(got) != 2 {
		t.Fatalf("want 2 matches, got %d", len(got))
	}
	if got[0].name != "copy" || got[1].name != "cost" {
		t.Fatalf("ranking wrong: %v", got)
	}
	got = slashSuggestions(all, "or", 0)
	if len(got) != 1 || got[0].name != "orchestrate" {
		t.Fatalf("substring match wrong: %v", got)
	}
}

func TestSlashSuggestionsEmptyQueryListsAll(t *testing.T) {
	all := []slashCmd{{"help", "h"}, {"quit", "q"}}
	got := slashSuggestions(all, "", 0)
	if len(got) != 2 {
		t.Fatalf("empty query should list all, got %d", len(got))
	}
}

func TestSlashSuggestionsLimit(t *testing.T) {
	all := []slashCmd{{"aa", ""}, {"aab", ""}, {"aabc", ""}}
	got := slashSuggestions(all, "a", 2)
	if len(got) != 2 {
		t.Fatalf("limit not applied: %d", len(got))
	}
}

func TestAnalyzeLineSlashCommand(t *testing.T) {
	q := analyzeLine([]rune("/"))
	if q.kind != compSlashCmd || q.word != "" || q.tokStart != 1 {
		t.Fatalf("lone slash must open the command list: %+v", q)
	}
	q = analyzeLine([]rune("/clea"))
	if q.kind != compSlashCmd || q.word != "clea" {
		t.Fatalf("partial command: %+v", q)
	}
	q = analyzeLine([]rune("/model gpt"))
	if q.kind != compSlashArg || q.cmd != "model" || q.word != "gpt" {
		t.Fatalf("argument token: %+v", q)
	}
	q = analyzeLine([]rune("/model "))
	if q.kind != compSlashArg || q.word != "" {
		t.Fatalf("trailing space must list arguments: %+v", q)
	}
}

func TestAnalyzeLineAtFile(t *testing.T) {
	q := analyzeLine([]rune("fix @src/ma"))
	if q.kind != compFile || q.word != "src/ma" || q.quoted {
		t.Fatalf("plain @ref: %+v", q)
	}
	if i := strings.Index("fix @src/ma", "src/ma"); i != q.tokStart { // tokStart points right after '@'
		t.Fatalf("tokStart %d does not match the token at %d", q.tokStart, i)
	}
	q = analyzeLine([]rune(`@"my docs/file with space`))
	if q.kind != compFile || q.word != "my docs/file with space" || !q.quoted {
		t.Fatalf("quoted @ref: %+v", q)
	}
	q = analyzeLine([]rune("plain text has no ref but email me@example.com works"))
	if q.kind != compNone {
		t.Fatalf("mid-word @ must not complete: %+v", q)
	}
}

func TestReplacementQuotesSpaces(t *testing.T) {
	q := analyzeLine([]rune("see @a"))
	cand := slashCmd{"my file.txt", ""}
	if got := replacementFor(q, cand); got != `"my file.txt"` {
		t.Fatalf("spaces must be quoted: %q", got)
	}
	q = analyzeLine([]rune(`@"my `))
	if got := replacementFor(q, cand); got != `my file.txt"` {
		t.Fatalf("inside an open quote the raw keeps its opener: %q", got)
	}
	q = analyzeLine([]rune("/"))
	cand = slashCmd{"help", ""}
	if got := tokenText(q, cand); got != "help" {
		t.Fatalf("slash token replaces after the leading /: %q", got)
	}
}

func TestFilterCandidatesRanking(t *testing.T) {
	all := []slashCmd{{"fullscreen", ""}, {"fix", ""}, {"fork", ""}}
	got := filterCandidates(all, "f")
	if len(got) != 3 || got[0].name != "fix" || got[1].name != "fork" || got[2].name != "fullscreen" {
		t.Fatalf("prefix ranking wrong: %v", got)
	}
}

func TestWrapHandlesEmptyAndLong(t *testing.T) {
	if got := wrap("", 5); got != "" {
		t.Fatalf("empty wrap: %q", got)
	}
	got := wrap(strings.Repeat("x", 12), 5)
	if got != "xxxxx\nxxxxx\nxx" {
		t.Fatalf("wrap: %q", got)
	}
}

func TestTruncVisible(t *testing.T) {
	if got := truncVisible("abcdef", 4); got != "abc…" {
		t.Fatalf("trunc: %q", got)
	}
	if got := truncVisible("ab", 4); got != "ab" {
		t.Fatalf("no-trunc: %q", got)
	}
	if got := truncVisible("abc", 0); got != "" {
		t.Fatalf("zero width: %q", got)
	}
}
