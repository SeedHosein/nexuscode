package permission

import "testing"

func TestModeDefaults(t *testing.T) {
	cases := []struct {
		mode string
		op   string
		want Decision
	}{
		{"default", "read", Allow},
		{"default", "write", Deny}, // no interactive callback → deny (FR-8.2)
		{"default", "bash", Deny},
		{"acceptEdits", "write", Allow},
		{"acceptEdits", "bash", Deny},
		{"plan", "read", Allow},
		{"plan", "write", Deny},
		{"plan", "bash", Deny},
		{"auto", "write", Allow},
		{"auto", "bash", Deny},
		{"dontAsk", "write", Deny},
		{"dontAsk", "read", Allow},
		{"bypassPermissions", "bash", Deny},
		{"bogus", "read", Allow}, // invalid mode falls back to default
		{"bogus", "write", Deny},
	}
	for _, tc := range cases {
		e := New(tc.mode)
		if got := e.Check(tc.op, "some/path"); got != tc.want {
			t.Errorf("mode %s op %s: got %v want %v", tc.mode, tc.op, got, tc.want)
		}
	}
}

func TestRulesLastMatchWins(t *testing.T) {
	e := New("default")
	e.Allow = []string{"write:src/**"}
	e.Ask = []string{"write:src/config.yaml"}
	e.Deny = []string{"write:src/secret/**"}
	if e.Check("write", "src/main.go") != Allow {
		t.Error("src/main.go should be allowed")
	}
	if e.Check("write", "src/config.yaml") != Ask {
		t.Error("src/config.yaml should ask")
	}
	if e.Check("write", "src/secret/key.pem") != Deny {
		t.Error("src/secret/key.pem should be denied")
	}
	if e.Check("write", "docs/x.md") != Deny {
		t.Error("unmatched write falls back to mode default (deny without ask fn)")
	}
}

func TestProtectedPathsHardDeny(t *testing.T) {
	e := New("bypassPermissions")
	e.Protect = []string{".github/workflows/**", "go.sum"}
	if e.Check("write", ".github/workflows/ci.yml") != Deny {
		t.Error("protected paths deny even under bypassPermissions (FR-8.7)")
	}
	if e.Check("edit", "go.sum") != Deny {
		t.Error("go.sum protected")
	}
	if e.Check("write", "main.go") != Allow {
		t.Error("unprotected path stays allowed under bypass")
	}
}

func TestInteractiveAsk(t *testing.T) {
	e := New("default")
	e.AskFn = func(op, target string) bool { return true }
	if e.Check("bash", "ls") != Ask {
		t.Error("default mode bash should ask with a callback")
	}
	if !e.Approve("bash", "ls") {
		t.Error("Approve should consult the callback")
	}
	e.AskFn = func(op, target string) bool { return false }
	if e.Check("bash", "ls") != Ask || e.Approve("bash", "ls") {
		t.Error("declined ask must not run")
	}
}

func TestReadOnlyGuard(t *testing.T) {
	e := New("auto")
	e.ReadOnly = true
	if e.Check("write", "x.txt") != Deny {
		t.Error("read-only guard denies writes even in auto mode")
	}
	if e.Check("read", "x.txt") != Allow {
		t.Error("reads stay allowed")
	}
}

func TestFreshConsent(t *testing.T) {
	for _, mode := range ValidModes {
		e := New(mode)
		e.AskFn = func(string, string) bool { return true }
		e.Allow = []string{"*"}
		for _, op := range []string{"bash", "mcp", "plugin", "lsp", "agent_add", "skill_add", "mcp_add"} {
			want := Ask
			if e.Mode == Plan || e.Mode == DontAsk {
				want = Deny
			}
			if e.Check(op, "task") != want {
				t.Errorf("%s %s", mode, op)
			}
			e.ReadOnly = true
			if e.Check(op, "task") != Deny {
				t.Fatal("expected read-only denial", op)
			}
			e.ReadOnly = false
		}
		e.Deny = []string{"bash:*"}
		if e.Check("bash", "task") != Deny {
			t.Fatal("deny must win")
		}
	}
}

func TestValidMode(t *testing.T) {
	for _, m := range ValidModes {
		if !ValidMode(m) {
			t.Errorf("ValidMode(%s) should be true", m)
		}
	}
	if ValidMode("yolo") {
		t.Error("unknown mode rejected")
	}
}
