package engine

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/SeedHosein/nexuscode/internal/model"
)

func TestCompanyStateSnapshotIsolation(t *testing.T) {
	c := NewCompany(Options{Root: t.TempDir()}, CompanyOpts{})
	c.st = &CompanyState{
		ID: "snapshot", AllowedProviders: []string{"provider"}, AllowedModels: []string{"model"},
		Order: []string{"n0"}, PermLog: []PermRequest{{ID: "p0", Answer: "approved"}},
		AlwaysAllowed: []string{"read\nfile"},
		Nodes: map[string]*CompanyNode{"n0": {ID: "n0", Status: nodeWorking,
			Messages: []model.Message{{Content: "original"}}}},
	}
	snapshot := c.State()
	snapshot.AllowedProviders[0] = "changed"
	snapshot.AllowedModels[0] = "changed"
	snapshot.Order[0] = "changed"
	snapshot.PermLog[0].Answer = "changed"
	snapshot.AlwaysAllowed[0] = "changed"
	snapshot.Nodes["n0"].Status = nodeDone
	snapshot.Nodes["n0"].Messages[0].Content = "changed"
	got := c.State()
	if got.AllowedProviders[0] != "provider" || got.AllowedModels[0] != "model" ||
		got.Order[0] != "n0" || got.PermLog[0].Answer != "approved" ||
		got.AlwaysAllowed[0] != "read\nfile" || got.Nodes["n0"].Status != nodeWorking ||
		got.Nodes["n0"].Messages[0].Content != "original" {
		t.Fatal("mutating a snapshot changed live company state")
	}
}

func TestCompanySaveConcurrentUpdates(t *testing.T) {
	c := NewCompany(Options{Root: t.TempDir()}, CompanyOpts{})
	c.st = &CompanyState{ID: "concurrent", Nodes: map[string]*CompanyNode{
		"n0": {ID: "n0", Messages: []model.Message{{Content: "original"}}},
	}, Order: []string{"n0"}, PermLog: []PermRequest{{ID: "p0"}}}
	var wg sync.WaitGroup
	start := make(chan struct{})
	for worker := 0; worker < 3; worker++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			for i := 0; i < 50; i++ {
				c.save()
			}
		}()
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		<-start
		for i := 0; i < 100; i++ {
			c.mu.Lock()
			c.st.Nodes["n0"].Tokens = i
			c.st.PermLog[0].Answer = fmt.Sprint(i)
			c.st.Nodes["n0"].mu.Lock()
			c.st.Nodes["n0"].Messages[0].Content = fmt.Sprint(i)
			c.st.Nodes["n0"].mu.Unlock()
			c.mu.Unlock()
		}
	}()
	close(start)
	wg.Wait()
	c.save()
	loaded, err := LoadCompany(c.root, "concurrent")
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Nodes["n0"].Tokens != 99 || loaded.Nodes["n0"].Messages[0].Content != "99" || loaded.PermLog[0].Answer != "99" {
		t.Fatal("persisted state does not contain final updates")
	}
}

func TestCompanyImmediateEmployeeFollowUp(t *testing.T) {
	c, _, _ := companyHarness(t, []model.MockStep{
		{Tool: "hire", Args: []byte(`{"name":"worker","task":"work","agent":"build","provider":"mockwork","model":"fast"}`)},
		{Tool: "talk", Args: []byte(`{"id":"n1","message":"review again"}`)},
		{Text: "accepted"},
	}, []model.MockStep{{Text: "first report"}, {Text: "updated report"}}, func(o *CompanyOpts) { o.AutoApprove = true })
	finishedEvent := make(chan string, 1)
	c.base.Events = func(ev Event) {
		if ev.Type == "phase" && strings.HasPrefix(ev.Content, "company: worker finished (") {
			finishedEvent <- ev.Content
		}
	}
	if _, err := c.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	st := c.State()
	if st.Nodes["n1"].Summary != "updated report" {
		t.Fatalf("follow-up report = %q", st.Nodes["n1"].Summary)
	}
	// The mock's first turn uses 100 prompt + 20 + len(text)/4 tokens.
	// A resumed node has a larger cumulative count, which must not leak here.
	want := fmt.Sprintf("company: worker finished (%d tok)", 120+len("first report")/4)
	select {
	case finished := <-finishedEvent:
		if finished != want {
			t.Fatalf("completion event = %q, want %q", finished, want)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("missing employee completion event")
	}
}
