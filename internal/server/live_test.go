package server

import (
	"bufio"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/SeedHosein/nexuscode/internal/model"
)

func TestSteerRequiresLiveRun(t *testing.T) {
	s := New(serverApp(t), 0, "127.0.0.1", false, false)
	ts := httptest.NewServer(s.mux)
	defer ts.Close()
	for _, body := range []string{`{}`, `{"run":"missing","text":"go"}`, `{"session":"missing","text":"go"}`, `{"run":"missing","text":""}`} {
		resp, err := http.Post(ts.URL+"/api/steer", "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != 400 && resp.StatusCode != 404 {
			t.Fatalf("body %s: status %d", body, resp.StatusCode)
		}
	}
}

func TestLiveCompanyContinuesAfterRun(t *testing.T) {
	a := serverApp(t)
	a.Reg.MockSteps = []model.MockStep{{Text: "first company report"}, {Text: "follow up reply"}}
	s := New(a, 0, "127.0.0.1", false, false)
	ts := httptest.NewServer(s.mux)
	defer ts.Close()

	resp, err := http.Post(ts.URL+"/api/company/start", "application/json", strings.NewReader(`{"task":"ship the release"}`))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("company start status %d", resp.StatusCode)
	}
	runID, companyID := "", ""
	sc := bufio.NewScanner(resp.Body)
	for sc.Scan() {
		line := sc.Text()
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		var ev struct {
			Type string         `json:"type"`
			Data map[string]any `json:"data"`
		}
		if json.Unmarshal([]byte(strings.TrimPrefix(line, "data:")), &ev) != nil {
			continue
		}
		if ev.Type == "company_open" {
			runID, _ = ev.Data["run"].(string)
		}
		if ev.Type == "company_done" {
			companyID, _ = ev.Data["company"].(string)
		}
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	if runID == "" || companyID == "" {
		t.Fatalf("missing live company ids: run=%q company=%q", runID, companyID)
	}

	lc := s.findLiveCompany(runID)
	if lc == nil || lc.Company == nil {
		t.Fatal("missing live company")
	}
	// A reply can precede the final snapshot. Join even on a failed assertion.
	t.Cleanup(lc.Company.Shutdown)
	var snap liveCompanySnapshot
	get := func() {
		r, err := http.Get(ts.URL + "/api/company/live/" + runID)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		if r.StatusCode != 200 {
			t.Fatalf("live snapshot status %d", r.StatusCode)
		}
		if err := json.NewDecoder(r.Body).Decode(&snap); err != nil {
			t.Fatal(err)
		}
	}
	get()
	root := snap.Root
	if root == "" {
		t.Fatalf("missing root in live snapshot: %#v", snap)
	}
	if _, ok := snap.Nodes[root]; !ok {
		t.Fatalf("root %q missing from live snapshot nodes", root)
	}
	before := len(snap.Chats[root])

	body := `{"company":"` + runID + `","node":"` + root + `","text":"keep going after the run"}`
	r, err := http.Post(ts.URL+"/api/company/steer", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	var accepted map[string]any
	json.NewDecoder(r.Body).Decode(&accepted)
	r.Body.Close()
	if r.StatusCode != 200 || accepted["accepted"] != float64(1) {
		t.Fatalf("steer status=%d body=%v", r.StatusCode, accepted)
	}

	deadline := time.Now().Add(4 * time.Second)
	for {
		get()
		rows := snap.Chats[root]
		sawUser, sawReply := false, false
		for _, line := range rows[before:] {
			if line.Kind == "user" && strings.Contains(line.Text, "keep going") {
				sawUser = true
			}
			if line.Kind == "reply" && strings.TrimSpace(line.Text) != "" {
				sawReply = true
			}
		}
		if sawUser && sawReply && !snap.Running {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("company chat did not resume: %#v", rows)
		}
		time.Sleep(80 * time.Millisecond)
	}
}
