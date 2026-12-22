package engine

import (
	"testing"

	"github.com/SeedHosein/nexuscode/internal/agent"
	"github.com/SeedHosein/nexuscode/internal/permission"
)

func TestOptionsCopyPreservesPersonaReadOnly(t *testing.T) {
	comp, _, _ := companyHarness(t, nil, nil, nil)
	opts := comp.base
	opts.Agent = &agent.Agent{Name: "observer", ReadOnly: true}
	eng, err := New(opts)
	if err != nil {
		t.Fatal(err)
	}
	if !eng.OptionsCopy().ReadOnly {
		t.Fatal("resolved persona read-only must survive OptionsCopy")
	}
}

func TestCompanyNodePreservesPermissionPolicy(t *testing.T) {
	comp, _, _ := companyHarness(t, nil, nil, nil)
	comp.base.Perms.Allow = []string{"write:allowed.txt"}
	comp.base.Perms.Ask = []string{"write:review.txt"}
	comp.base.Perms.Deny = []string{"bash:*"}
	comp.base.Perms.Protect = []string{"protected.txt"}
	comp.st = &CompanyState{ID: "policy-test"}
	node := &CompanyNode{ID: "n0", Name: "worker", Agent: "build", Provider: "mockroot"}
	eng, err := comp.buildNodeEngine(node, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		op, target string
		want       permission.Decision
	}{
		{"write", "allowed.txt", permission.Allow},
		{"write", "review.txt", permission.Ask},
		{"bash", "echo unsafe", permission.Deny},
		{"write", "protected.txt", permission.Deny},
	} {
		if got := eng.opts.Perms.Check(tt.op, tt.target); got != tt.want {
			t.Errorf("Check(%q, %q) = %v, want %v", tt.op, tt.target, got, tt.want)
		}
	}
	// Persona guards and callbacks belong to each node, not its siblings/base.
	eng.opts.Perms.ReadOnly = true
	if comp.base.Perms.ReadOnly {
		t.Fatal("node permission engine aliases the base")
	}
}
