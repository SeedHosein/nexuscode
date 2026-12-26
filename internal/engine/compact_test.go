package engine

import (
	"github.com/SeedHosein/nexuscode/internal/model"
	"strings"
	"testing"
)

func TestIncrementalCompaction(t *testing.T) {
	e, s, _, _ := engineHarness(t, nil, "coder", "auto")
	e.opts.Compaction.ThresholdChars = 500
	e.opts.Compaction.KeepRecent = 2
	p := &stageRecorder{Provider: e.Provider, replies: []string{"first digest", "second digest", "merged digest"}}
	e.Provider = p
	s.Messages = []model.Message{{Role: "user", Content: strings.Repeat("old", 200)}, {Role: "assistant", Content: "a"}, {Role: "user", Content: "b"}, {Role: "assistant", Content: "c"}, {Role: "user", Content: "d"}}
	e.transcriptView("", nil)
	s.Messages = append(s.Messages, model.Message{Role: "user", Content: "extra"})
	e.transcriptView("", nil)
	if len(p.requests) != 1 {
		t.Fatalf("recompressed below budget: %d calls", len(p.requests))
	}
	for i := 0; i < 2; i++ {
		s.Messages = append(s.Messages, model.Message{Role: "user", Content: strings.Repeat("new", 200)}, model.Message{Role: "assistant", Content: "answer"}, model.Message{Role: "user", Content: "next"})
		view := e.transcriptView("", nil)
		if len(view) != 3 || len(p.requests) != i+2 {
			t.Fatal("expected incremental pass and two recent messages")
		}
		input := p.requests[i+1].Messages[0].Content
		if strings.Contains(input, "oldold") || !strings.Contains(input, "newnew") {
			t.Fatal("replayed raw history or lost delta")
		}
		if i == 1 && (!strings.Contains(input, "first digest") || !strings.Contains(view[0].Content, "merged digest") || strings.Contains(view[0].Content, "first digest")) {
			t.Fatal("prior eras not folded")
		}
	}
}
