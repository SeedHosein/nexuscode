package agent

import (
	"strings"
	"testing"
)

func TestBuiltinPromptContracts(t *testing.T) {
	r := &Registry{Root: t.TempDir(), GlobalDir: t.TempDir()}
	for _, tc := range []struct {
		name, mode string
		readOnly   bool
		cues       []string
	}{
		{"plan", "planner", true, []string{"numbered", "acceptance"}},
		{"architect", "architect", true, []string{"ADR", "trade-offs"}},
		{"explore", "ask", true, []string{"file:line"}},
		{"review", "ask", true, []string{"verdict JSON", "only"}},
		{"orchestrator", "planner", false, []string{"JSON", "disjoint", "self-contained"}},
		{"director", "agent", false, []string{"hire", "talk", "verify"}},
		{"manager", "agent", false, []string{"hire", "talk", "risks"}},
		{"supervisor", "ask", true, []string{"brief"}},
	} {
		a, ok := r.Get(tc.name)
		if !ok || a.Mode != tc.mode || a.ReadOnly != tc.readOnly {
			t.Errorf("unexpected agent: %s: %+v", tc.name, a)
			continue
		}
		if tc.readOnly && !strings.Contains(a.Prompt, "read-only") {
			t.Errorf("%s lacks read-only guidance", tc.name)
		}
		for _, cue := range tc.cues {
			if !strings.Contains(a.Prompt, cue) {
				t.Errorf("%s missing %q", tc.name, cue)
			}
		}
	}
}
