package agent

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAgentReasoningEffortFrontmatterAndExtends(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) string {
		p := filepath.Join(dir, name+".md")
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	parent := write("parent", "---\nreasoning_effort: High\nmax_steps: 9\n---\nparent prompt\n")
	child := write("child", "---\nextends: parent\n---\nchild prompt\n")
	pa, err := ParseFile(parent)
	if err != nil || pa.ReasoningEffort != "high" {
		t.Fatalf("parent effort: %v %q", err, pa.ReasoningEffort)
	}
	ca, err := ParseFile(child)
	if err != nil {
		t.Fatal(err)
	}
	ca.Name, ca.Extends = "child", "parent"
	pa.Name = "parent"
	got := resolveExtends(map[string]*Agent{"parent": pa, "child": ca}, "child", map[string]bool{})
	if got.ReasoningEffort != "high" {
		t.Fatalf("extends did not inherit reasoning_effort: %q", got.ReasoningEffort)
	}
}
