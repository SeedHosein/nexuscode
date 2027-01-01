package permission

import "testing"

// An allow rule that matches the whole command is the user's decision to run
// it; analyzer opacity must not force a prompt on top. Without the rule the
// same opaque command still prompts, and deny rules still block it.
func TestAllowRuleCoversOpaqueShellCommand(t *testing.T) {
	root := t.TempDir()
	cmd := "pnpm -r test"
	ctx := AnalyzeShell(root, cmd)
	if ctx.Stable {
		t.Fatalf("fixture must be opaque, got %+v", ctx)
	}

	r := &Review{}
	r.Shell(&Engine{Mode: Auto, Allow: []string{"bash:**"}}, root, cmd, ctx)
	if r.Needs || r.Blocked {
		t.Fatalf("allow rule must suppress the prompt: %+v", r)
	}

	r = &Review{}
	r.Shell(&Engine{Mode: Auto}, root, cmd, ctx)
	if !r.Needs {
		t.Fatalf("without an allow rule the opaque command must prompt")
	}

	r = &Review{}
	r.Shell(&Engine{Mode: Auto, Allow: []string{"bash:**"}, Deny: []string{"bash:**/*pnpm -r test*"}}, root, cmd, ctx)
	if !r.Blocked {
		t.Fatalf("deny rule must still block: %+v", r)
	}
}
