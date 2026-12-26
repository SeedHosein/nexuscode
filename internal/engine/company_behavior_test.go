package engine

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/SeedHosein/nexuscode/internal/model"
)

func TestCompanyHirePreservesKnownPersona(t *testing.T) {
	c, _, root := companyHarness(t, []model.MockStep{
		{Tool: "hire", Args: json.RawMessage(`{"name":"auditor","task":"inspect only","agent":"supervisor","provider":"mockwork","model":"fast"}`)},
		{Text: "reviewed"},
	}, []model.MockStep{
		{Tool: "write", Args: json.RawMessage(`{"path":"forbidden.txt","content":"should not be written"}`)},
		{Text: "audit complete"},
	}, func(o *CompanyOpts) { o.AutoApprove = true })
	if _, err := c.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	n := c.State().Nodes["n1"]
	if n.Agent != "supervisor" {
		t.Errorf("known persona replaced: got %q, want supervisor", n.Agent)
	}
	if _, err := os.Stat(filepath.Join(root, "forbidden.txt")); !os.IsNotExist(err) {
		t.Errorf("read-only employee wrote a file: stat error = %v", err)
	}
}

func TestCompanyRunWaitsForEmployeeCompletionEvents(t *testing.T) {
	c, _, _ := companyHarness(t, []model.MockStep{
		{Tool: "hire", Args: json.RawMessage(`{"name":"worker","task":"work","agent":"build","provider":"mockwork","model":"fast"}`)},
		{Text: "done"},
	}, []model.MockStep{{Text: "employee done"}}, func(o *CompanyOpts) { o.AutoApprove = true })
	entered, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	defer once.Do(func() { close(release) })
	c.base.Events = func(ev Event) {
		if ev.Type == "phase" && strings.HasPrefix(ev.Content, "company: worker finished (") {
			close(entered)
			<-release
		}
	}
	done := make(chan error, 1)
	go func() { _, err := c.Run(context.Background()); done <- err }()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("employee never reached completion event")
	}
	select {
	case err := <-done:
		t.Fatalf("Run returned while employee completion callback was still running: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	once.Do(func() { close(release) })
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not finish")
	}
}

func TestCompanyHireApproval(t *testing.T) {
	for _, tc := range []struct {
		mode, rule     string
		hires, prompts int
	}{
		{"default", "", 1, 0}, {"acceptEdits", "", 1, 0}, {"acceptEdits", "ask", 0, 1}, {"acceptEdits", "deny", 0, 0},
	} {
		t.Run(tc.mode+"/"+tc.rule, func(t *testing.T) {
			c, _, _ := companyHarnessMode(t, []model.MockStep{
				{Tool: "hire", Args: json.RawMessage(`{"name":"worker","task":"report","agent":"build","provider":"mockwork","model":"fast"}`)}, {Text: "done"},
			}, []model.MockStep{{Text: "reported"}}, nil, tc.mode)
			if tc.rule == "ask" {
				c.base.Perms.Ask = []string{"company:**"}
			}
			if tc.rule == "deny" {
				c.base.Perms.Deny = []string{"company:**"}
			}
			c.base.Events = func(Event) {
				for _, req := range c.PendingPerms() {
					c.DecidePerm(req.ID, "denied")
				}
			}
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			if _, err := c.Run(ctx); err != nil {
				t.Fatal(err)
			}
			state := c.State()
			if len(state.Nodes) != 1+tc.hires || len(state.PermLog) != tc.prompts {
				t.Fatalf("nodes=%d prompts=%v", len(state.Nodes), state.PermLog)
			}
		})
	}
}
