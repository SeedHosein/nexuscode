package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Run the actual command in a child so workspace, config and signal handlers
// cannot leak between tests or interfere with other command tests.
func TestCompanyCommandProcess(t *testing.T) {
	if os.Getenv("NEXUSCODE_COMPANY_TEST_CHILD") != "1" {
		return
	}
	var args []string
	if err := json.Unmarshal([]byte(os.Getenv("NEXUSCODE_COMPANY_TEST_ARGS")), &args); err != nil {
		t.Fatal(err)
	}
	os.Exit(cmdCompany(args))
}

func companyCommandFixture(t *testing.T, flags []string, config map[string]any) (string, *exec.Cmd) {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".nexuscode"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeJSON := func(path string, value any) {
		t.Helper()
		data, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	script := filepath.Join(root, "root.json")
	writeJSON(script, []map[string]any{
		{"tool": "bash", "args": map[string]string{"command": "printf approved > approval-proof.txt"}},
		{"text": "permission probe complete"},
	})
	cfg := map[string]any{
		"provider": "root", "permission": "default", "git_snapshots": false,
		"providers": map[string]any{"root": map[string]string{"type": "mock", "model": "root-model", "script": script}},
	}
	for k, v := range config {
		cfg[k] = v
	}
	writeJSON(filepath.Join(root, ".nexuscode", "config.json"), cfg)
	args := append([]string{"--provider", "root", "--no-session", "--max-steps", "3"}, flags...)
	args = append(args, "verify headless permissions")
	encoded, _ := json.Marshal(args)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	t.Cleanup(cancel)
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestCompanyCommandProcess$")
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "NEXUSCODE_COMPANY_TEST_CHILD=1", "NEXUSCODE_COMPANY_TEST_ARGS="+string(encoded),
		"XDG_CONFIG_HOME="+filepath.Join(root, "config"), "XDG_DATA_HOME="+filepath.Join(root, "data"))
	return root, cmd
}

func TestCompanyHeadlessPermissionPolicies(t *testing.T) {
	for _, tt := range []struct {
		name   string
		flags  []string
		config map[string]any
	}{
		{name: "long yes", flags: []string{"--yes"}},
		{name: "short yes", flags: []string{"-y"}},
		{name: "explicit auto", flags: []string{"--permission", "auto"}},
		{name: "configured auto", config: map[string]any{"permission": "auto"}},
		{name: "plan survives yes", flags: []string{"--yes", "--permission", "plan"}},
		{name: "ask mode survives yes", flags: []string{"--yes", "--mode", "ask"}},
		{name: "deny rule survives yes", flags: []string{"--yes"}, config: map[string]any{"permission_rules": map[string]any{"deny": []string{"bash:*"}}}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			root, cmd := companyCommandFixture(t, tt.flags, tt.config)
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("command did not complete: %v\n%s", err, out)
			}
			_, err = os.Stat(filepath.Join(root, "approval-proof.txt"))
			if !os.IsNotExist(err) {
				t.Fatalf("expected headless shell denial; artifact stat=%v\n%s", err, out)
			}
		})
	}
}

func TestCompanyHeadlessInterrupt(t *testing.T) {
	root, cmd := companyCommandFixture(t, []string{"--yes"}, nil)
	// Block in a loopback fetch, not a shell requiring interactive consent.
	started := make(chan struct{}, 1)
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started <- struct{}{}
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	defer server.Close()
	defer close(release)
	script := `[{"tool":"fetch","args":{"url":"` + server.URL + `"}},{"text":"should not finish"}]`
	if err := os.WriteFile(filepath.Join(root, "root.json"), []byte(script), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		t.Fatal("tool did not start")
	}
	if err := cmd.Process.Signal(os.Interrupt); err != nil {
		t.Fatal(err)
	}
	err := cmd.Wait()
	if exit, ok := err.(*exec.ExitError); !ok || exit.ExitCode() != 130 {
		t.Fatalf("want graceful exit 130, got %v", err)
	}
	states, _ := filepath.Glob(filepath.Join(root, ".nexuscode", "company", "*.json"))
	if len(states) != 1 {
		t.Fatalf("want persisted interrupted company; files=%v", states)
	}
	data, err := os.ReadFile(states[0])
	if err != nil || !strings.Contains(string(data), `"stopped"`) {
		t.Fatalf("want stopped node in saved company: %v\n%s", err, data)
	}
}

func TestCompanyHeadlessPermissionDefaultDenies(t *testing.T) {
	root, cmd := companyCommandFixture(t, nil, nil)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("command did not complete: %v\n%s", err, out)
	}
	if _, err := os.Stat(filepath.Join(root, "approval-proof.txt")); !os.IsNotExist(err) {
		t.Fatalf("default headless permission ask executed bash; stat error=%v\n%s", err, out)
	}
}
