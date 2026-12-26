package engine

import (
	"strings"
	"testing"
)

func TestCompanyPromptFollowUp(t *testing.T) {
	t.Logf("follow-up: %d bytes", len(followUp))
	if len(followUp) > 55 || !strings.Contains(followUp, "above") || !strings.Contains(followUp, "report") {
		t.Errorf("expected concise continuation for user or parent input: %q", followUp)
	}
}

func TestCompanyPromptDelegation(t *testing.T) {
	n := &CompanyNode{Name: "pod", Depth: 3}
	plain := CompanyProtocol(n, nil, nil)
	t.Logf("protocol: %d bytes", len(plain))
	if len(plain) > 1200 || strings.Contains(plain, "RESTRICTS") {
		t.Error("expected compact protocol without routing restrictions")
	}
	for _, want := range []string{`"pod"`, "independent", "depth or agent cap", "yourself with your tools", "talk(id, message)", "direct employees", "denial", "verification"} {
		if !strings.Contains(plain, want) {
			t.Errorf("missing %q", want)
		}
	}
	limited := CompanyProtocol(n, []string{"local", "mock"}, []string{"fast"})
	for _, want := range []string{"RESTRICTS employee providers to: local, mock", "RESTRICTS employee models to: fast"} {
		if !strings.Contains(limited, want) {
			t.Errorf("missing %q", want)
		}
	}
}
