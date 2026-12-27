package tui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/SeedHosein/nexuscode/internal/app"

	"github.com/SeedHosein/nexuscode/internal/engine"
	"github.com/SeedHosein/nexuscode/internal/model"
)

func TestFullscreenCompanyInitLoadsNewestSavedRun(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, ".nexuscode", "company")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"2026-01", "2026-02"} {
		st := engine.CompanyState{ID: id, Created: id, Root: "director", Order: []string{"director"}, Nodes: map[string]*engine.CompanyNode{"director": {ID: "director"}}}
		data, err := json.Marshal(st)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, id+".json"), data, 0644); err != nil {
			t.Fatal(err)
		}
	}
	s := &fsState{ui: &UI{a: &app.App{Root: root}}}
	s.companyInit()
	if !s.companyHasTabs() || s.coState.ID != "2026-02" {
		t.Fatalf("newest saved company not loaded: %#v", s.coState)
	}
	if got := strings.Join(s.coTabs, ","); got != "main,graph,director" {
		t.Fatalf("tabs = %q", got)
	}
	if s.coLive != nil {
		t.Fatal("saved history must remain read-only")
	}
}

func TestCompanyHistoryRendersSavedTranscript(t *testing.T) {
	n := &engine.CompanyNode{ID: "root", Name: "Director", Status: "done", Instruction: "original brief", Summary: "final report", Messages: []model.Message{
		{Role: "system", Content: "private system instruction"},
		{Role: "user", Content: "original brief"},
		{Role: "assistant", Content: "first response\nsecond response line"},
		{Role: "user", Content: "follow-up\nfull question"},
		{Role: "tool", Content: "TOOL RESULTS for read_file: saved result"},
		{Role: "assistant", Content: "final report"},
	}}
	cv := &companyView{st: engine.CompanyState{Nodes: map[string]*engine.CompanyNode{"root": n}}}
	got := strings.Join(cv.chatLinesFor("root", 100, 40, 0), "\n")
	for _, want := range []string{"first response", "second response line", "follow-up", "full question", "read_file", "saved result"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %s", want, got)
		}
	}
	for _, want := range []string{"original brief", "final report"} {
		if strings.Count(got, want) != 1 {
			t.Errorf("duplicated/missing %q in %s", want, got)
		}
	}
	if strings.Contains(got, "private system") {
		t.Error("system prompt leaked into history")
	}
}

func TestCompanyChatKeepsLegacyFallback(t *testing.T) {
	n := &engine.CompanyNode{ID: "root", Instruction: "legacy brief", Summary: "legacy report"}
	cv := &companyView{st: engine.CompanyState{Nodes: map[string]*engine.CompanyNode{"root": n}}}
	got := strings.Join(cv.chatLinesFor("root", 100, 10, 0), "\n")
	for _, want := range []string{"legacy brief", "legacy report"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %s", want, got)
		}
	}
}

func TestCompanyLiveChatDoesNotReplaySavedMessages(t *testing.T) {
	n := &engine.CompanyNode{ID: "root", Messages: []model.Message{{Role: "assistant", Content: "same reply"}}}
	cv := &companyView{live: &engine.Company{}, st: engine.CompanyState{Nodes: map[string]*engine.CompanyNode{"root": n}}, chatFeed: map[string][]engine.ChatLine{"root": {{Kind: "reply", Text: "same reply"}}}}
	got := strings.Join(cv.chatLinesFor("root", 100, 10, 0), "\n")
	if strings.Count(got, "same reply") != 1 {
		t.Fatalf("live reply duplicated/missing: %s", got)
	}
}

func TestTUICompanyQueuesHistoryOpen(t *testing.T) {
	u := &UI{}
	if got := u.slash("tui company"); got != actionCompany {
		t.Fatalf("action = %d, want company", got)
	}
	if u.companyTask != "open" {
		t.Fatalf("company request = %q, want open (same as /company open)", u.companyTask)
	}
}
func TestCompanyTurnStepLimit(t *testing.T) {
	for _, limit := range []int{150, 3, 0} {
		u := &UI{maxSteps: limit}
		if got := engineOptsFor(u).MaxSteps; got != limit {
			t.Errorf("Company engine options: got MaxSteps=%d, want %d", got, limit)
		}
	}
}
