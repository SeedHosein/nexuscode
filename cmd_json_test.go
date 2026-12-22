package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestJSONCommandProcess(t *testing.T) {
	command := os.Getenv("NEXUSCODE_JSON_TEST_COMMAND")
	if command == "" {
		return
	}
	var args []string
	if err := json.Unmarshal([]byte(os.Getenv("NEXUSCODE_COMPANY_TEST_ARGS")), &args); err != nil {
		t.Fatal(err)
	}
	switch command {
	case "run":
		os.Exit(cmdRun(args, false))
	case "team":
		os.Exit(cmdTeam(args))
	}
	t.Fatal("unknown child command")
}

func jsonCommandFixture(t *testing.T, command string, flags []string) (string, []byte, []byte) {
	t.Helper()
	root, cmd := companyCommandFixture(t, flags, nil)
	// Reuse the isolated process/config fixture, but provide deterministic final
	// text (also a valid team verdict) instead of a permission probe.
	if err := os.WriteFile(filepath.Join(root, "root.json"), []byte(`[{"text":"{\"verdict\":\"approved\",\"summary\":\"fixture complete\"}"}]`), 0600); err != nil {
		t.Fatal(err)
	}
	cmd.Args = []string{os.Args[0], "-test.run=^TestJSONCommandProcess$"}
	cmd.Env = append(cmd.Env, "NEXUSCODE_COMPANY_TEST_CHILD=0", "NEXUSCODE_JSON_TEST_COMMAND="+command,
		"NEXUSCODE_CONFIG=", "NEXUSCODE_DATA_DIR="+filepath.Join(root, "data"), "HOME="+root)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("%s failed: %v\nstdout=%s\nstderr=%s", command, err, stdout.String(), stderr.String())
	}
	return root, stdout.Bytes(), stderr.Bytes()
}

func TestRunJSONFirstWorkspaceStdout(t *testing.T) {
	_, out, errOut := jsonCommandFixture(t, "run", []string{"--json", "--agent", "explore"})
	var result map[string]any
	if err := json.Unmarshal(out, &result); err != nil {
		t.Fatalf("stdout is not one JSON result: %v\n%s", err, out)
	}
	if result["mode"] != "ask" {
		t.Errorf("effective persona mode=%v", result["mode"])
	}
	if !strings.Contains(string(errOut), "tip: add") {
		t.Errorf("missing stderr onboarding tip: %s", errOut)
	}
}

func TestTeamJSONResult(t *testing.T) {
	_, out, _ := jsonCommandFixture(t, "team", []string{"--json", "--agents", "build", "--reviewer", "review"})
	var result struct {
		Session string `json:"session"`
		Result  string `json:"result"`
		Tokens  int    `json:"tokens"`
	}
	if err := json.Unmarshal(out, &result); err != nil {
		t.Fatalf("stdout is not structured team JSON: %v\n%s", err, out)
	}
	if result.Session == "" || !strings.Contains(result.Result, "fixture complete") {
		t.Fatalf("incomplete team result: %+v", result)
	}
}
