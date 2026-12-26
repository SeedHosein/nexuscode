package skill

import (
	"strings"
	"testing"
)

func TestNewSkillRequiresInstructionsBeforeUse(t *testing.T) {
	r := &Registry{Root: t.TempDir(), GlobalDir: t.TempDir()}
	if _, err := r.Add("deploy", "deploy service"); err != nil {
		t.Fatal(err)
	}
	s, ok := r.Get("deploy")
	if !ok || s.Description != "deploy service" || !strings.Contains(s.Body, "deploy") || !strings.Contains(s.Body, "Do not run") {
		t.Fatalf("unfinished skill: %+v", s)
	}
}

func TestBundledSkills(t *testing.T) {
	r := &Registry{Root: t.TempDir(), GlobalDir: t.TempDir()}
	for plugin, name := range map[string]string{"agent-terminal": "agent-terminal", "agent-browser": "agent-browser", "hello-nexus": "plugin-demo", "template-go-service": "go-test-first"} {
		r.ExtendDir("../../plugins/" + plugin + "/skills")
		s, ok := r.Get(name)
		if !ok || s.Source != "plugin" || s.Description == "" || s.Body == "" {
			t.Errorf("missing plugin skill: %s", name)
		}
		for _, bad := range []string{"@latest", "gitsnap is automatic", "Verify the JSON-stdio envelope"} {
			if strings.Contains(s.Body, bad) {
				t.Errorf("%s: stale instruction %q", name, bad)
			}
		}
	}
}
