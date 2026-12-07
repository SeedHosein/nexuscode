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

func TestCurrentSlashWord(t *testing.T) {
	if w := currentSlashWord([]rune("/fork 3")); w != "/fork" {
		t.Fatalf("want /fork, got %q", w)
	}
	if w := currentSlashWord([]rune("/clea")); w != "/clea" {
		t.Fatalf("want /clea, got %q", w)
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
