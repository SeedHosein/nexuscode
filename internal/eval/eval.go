// Package eval implements the golden-session eval harness (FR-20.2):
// fixtures replay against the mock provider asserting tool-call sequences,
// permission outcomes and final answers, regression-proofing engine changes.
package eval

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/SeedHosein/nexuscode/internal/app"
	"github.com/SeedHosein/nexuscode/internal/engine"
	"github.com/SeedHosein/nexuscode/internal/model"
)

// Fixture is one recorded golden run.
type Fixture struct {
	Name   string `json:"name"`
	Mode   string `json:"mode,omitempty"`
	Prompt string `json:"prompt"`
	Steps  []struct {
		Tool string          `json:"tool,omitempty"`
		Args json.RawMessage `json:"args,omitempty"`
		Text string          `json:"text,omitempty"`
	} `json:"steps"`
	ExpectTools               []string `json:"expect_tools,omitempty"`
	ExpectFinalContains       string   `json:"expect_final_contains,omitempty"`
	ExpectNoPermissionDenials bool     `json:"expect_no_denials,omitempty"`
}

// Report is one fixture outcome.
type Report struct {
	Name   string   `json:"name"`
	Passed bool     `json:"passed"`
	Want   []string `json:"want_tools,omitempty"`
	Got    []string `json:"got_tools,omitempty"`
	Final  string   `json:"final,omitempty"`
	Diff   string   `json:"diff,omitempty"`
}

// RunFile loads and executes one fixture in the workspace root.
func RunFile(a *app.App, path string) (*Report, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var fx Fixture
	if err := json.Unmarshal(b, &fx); err != nil {
		return nil, fmt.Errorf("fixture %s malformed: %w", path, err)
	}
	if fx.Name == "" {
		fx.Name = strings.TrimSuffix(filepath.Base(path), ".json")
	}
	steps := make([]model.MockStep, 0, len(fx.Steps))
	for _, s := range fx.Steps {
		steps = append(steps, model.MockStep{Tool: s.Tool, Args: s.Args, Text: s.Text})
	}
	// deterministic mock provider injection (FR-20.2)
	a.Reg.MockSteps = steps
	a.Reg.Active = "mock"
	a.Reg.Cfg["mock"] = model.ProviderCfg{Type: "mock"}

	sess := a.Store.Create(a.Root, fx.Mode, "", "mock", "mock-script")
	sess.ID = "eval-" + sess.ID
	eng, err := a.NewEngine(app.EngineOpts{Mode: fx.Mode, Provider: "mock", Permission: "bypassPermissions"}, sess)
	if err != nil {
		return nil, err
	}
	final, rerr := eng.Run(context.Background(), fx.Prompt)
	got := engine.ExtractToolSequence(sess.Messages)

	rep := &Report{Name: fx.Name, Want: fx.ExpectTools, Got: got, Final: final}
	var diffs []string
	if strings.Join(got, ",") != strings.Join(fx.ExpectTools, ",") {
		diffs = append(diffs, "tool sequence mismatch:\n  want: "+strings.Join(fx.ExpectTools, " → ")+"\n  got:  "+strings.Join(got, " → "))
	}
	if fx.ExpectFinalContains != "" && !strings.Contains(final, fx.ExpectFinalContains) {
		diffs = append(diffs, fmt.Sprintf("final answer missing %q", fx.ExpectFinalContains))
	}
	if fx.ExpectNoPermissionDenials {
		for _, m := range sess.Messages {
			if strings.Contains(m.Content, "DENIED by permission engine") {
				diffs = append(diffs, "unexpected permission denial:\n"+truncate(m.Content, 300))
				break
			}
		}
	}
	if rerr != nil {
		diffs = append(diffs, "run error: "+rerr.Error())
	}
	rep.Diff = strings.Join(diffs, "\n")
	rep.Passed = len(diffs) == 0
	return rep, nil
}

// RunDir executes every *.json fixture in a directory (or one file).
func RunDir(a *app.App, path string) ([]*Report, error) {
	st, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	var files []string
	if !st.IsDir() {
		files = []string{path}
	} else {
		matches, _ := filepath.Glob(filepath.Join(path, "*.json"))
		sort.Strings(matches)
		files = matches
	}
	var out []*Report
	for _, f := range files {
		rep, err := RunFile(a, f)
		if err != nil {
			return out, fmt.Errorf("%s: %w", f, err)
		}
		out = append(out, rep)
	}
	return out, nil
}

// Render prints the report table for `eval run` / `eval report`.
func Render(reports []*Report) string {
	var b strings.Builder
	passed := 0
	for _, r := range reports {
		status := "PASS"
		if !r.Passed {
			status = "FAIL"
		} else {
			passed++
		}
		fmt.Fprintf(&b, "%s  %s\n", status, r.Name)
		if !r.Passed {
			b.WriteString(strings.ReplaceAll(r.Diff, "\n", "\n    ") + "\n")
		}
	}
	fmt.Fprintf(&b, "\n%d/%d fixture(s) passed\n", passed, len(reports))
	return b.String()
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
