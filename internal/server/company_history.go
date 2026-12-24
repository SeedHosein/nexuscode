package server

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"sort"
	"strings"

	"github.com/SeedHosein/nexuscode/internal/engine"
)

type companyRunSummary struct {
	ID        string `json:"id"`
	Task      string `json:"task"`
	Created   string `json:"created"`
	RootAgent string `json:"root_agent"`
	Root      string `json:"root"`
	Done      bool   `json:"done"`
	NodeCount int    `json:"node_count"`
}

type companyMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
	Origin  string `json:"origin,omitempty"`
	Agent   string `json:"agent,omitempty"`
}

type companyHistoryNode struct {
	ID          string           `json:"id"`
	Parent      string           `json:"parent"`
	Name        string           `json:"name"`
	Agent       string           `json:"agent"`
	Provider    string           `json:"provider"`
	Model       string           `json:"model"`
	Instruction string           `json:"instruction"`
	Depth       int              `json:"depth"`
	Status      string           `json:"status"`
	Summary     string           `json:"summary"`
	Tokens      int              `json:"tokens"`
	StartedAt   string           `json:"started_at"`
	EndedAt     string           `json:"ended_at"`
	Messages    []companyMessage `json:"messages"`
}

type companyRunDetail struct {
	companyRunSummary
	MaxParallel int                           `json:"max_parallel"`
	Final       string                        `json:"final"`
	Order       []string                      `json:"order"`
	Nodes       map[string]companyHistoryNode `json:"nodes"`
}

func validCompanyRunID(id string) bool {
	if len(id) == 0 || len(id) > 128 {
		return false
	}
	for _, c := range id {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_') {
			return false
		}
	}
	return true
}

// Open the workspace first: opening the company path directly would allow a
// symlinked .nexuscode/company directory to escape the workspace. The nested
// Root also prevents run-file links from escaping the company store.
func (s *Server) openCompanyHistory() (*os.Root, error) {
	root, err := os.OpenRoot(s.app.Root)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	return root.OpenRoot(".nexuscode/company")
}

// Reuse the engine's persisted schema, not its unrestricted path loaders.
func readCompanyHistory(root *os.Root, id string) (*engine.CompanyState, error) {
	if !validCompanyRunID(id) {
		return nil, errors.New("invalid run id")
	}
	before, err := root.Lstat(id + ".json")
	if err != nil {
		return nil, err
	}
	if !before.Mode().IsRegular() {
		return nil, errors.New("invalid run file")
	}
	f, err := root.Open(id + ".json")
	if err != nil {
		return nil, err
	}
	defer f.Close()
	stat, err := f.Stat()
	if err != nil {
		return nil, err
	}
	const maxRunBytes = 16 << 20
	if !stat.Mode().IsRegular() || stat.Size() > maxRunBytes {
		return nil, errors.New("invalid run file")
	}
	b, err := io.ReadAll(io.LimitReader(f, maxRunBytes+1))
	if err != nil {
		return nil, err
	}
	if len(b) > maxRunBytes {
		return nil, errors.New("run too large")
	}
	var st engine.CompanyState
	if err := json.Unmarshal(b, &st); err != nil {
		return nil, err
	}
	if st.ID != id || st.Nodes == nil {
		return nil, errors.New("invalid run state")
	}
	return &st, nil
}

func summarizeCompanyRun(st *engine.CompanyState) companyRunSummary {
	return companyRunSummary{st.ID, st.Task, st.Created, st.RootAgent, st.Root, st.Done, len(st.Nodes)}
}

func (s *Server) handleCompanyRuns(w http.ResponseWriter, _ *http.Request) {
	out := make([]companyRunSummary, 0)
	root, err := s.openCompanyHistory()
	if err != nil {
		if os.IsNotExist(err) {
			writeJSON(w, 200, out)
		} else {
			http.Error(w, "company history unavailable", 500)
		}
		return
	}
	defer root.Close()
	dir, err := root.Open(".")
	if err != nil {
		http.Error(w, "company history unavailable", 500)
		return
	}
	defer dir.Close()
	entries, err := dir.ReadDir(-1)
	if err != nil {
		http.Error(w, "company history unavailable", 500)
		return
	}
	for _, entry := range entries {
		if !entry.Type().IsRegular() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		id := strings.TrimSuffix(entry.Name(), ".json")
		st, err := readCompanyHistory(root, id)
		if err == nil {
			out = append(out, summarizeCompanyRun(st))
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Created == out[j].Created {
			return out[i].ID < out[j].ID
		}
		return out[i].Created > out[j].Created
	})
	writeJSON(w, 200, out)
}

func buildCompanyDetail(st *engine.CompanyState) companyRunDetail {
	detail := companyRunDetail{companyRunSummary: summarizeCompanyRun(st), MaxParallel: st.MaxParallel, Final: st.Final, Order: append([]string{}, st.Order...), Nodes: map[string]companyHistoryNode{}}
	for id, n := range st.Nodes {
		if n == nil {
			continue
		}
		messages := make([]companyMessage, 0)
		for _, m := range n.Messages {
			switch m.Role {
			case "user", "assistant", "tool":
				messages = append(messages, companyMessage{Role: m.Role, Content: m.Content, Origin: m.Origin, Agent: m.Agent})
			}
		}
		detail.Nodes[id] = companyHistoryNode{n.ID, n.Parent, n.Name, n.Agent, n.Provider, n.Model, n.Instruction, n.Depth, n.Status, n.Summary, n.Tokens, n.StartedAt, n.EndedAt, messages}
	}
	return detail
}

func (s *Server) handleCompanyRun(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !validCompanyRunID(id) {
		http.Error(w, "invalid company run id", 400)
		return
	}
	root, err := s.openCompanyHistory()
	if err != nil {
		http.Error(w, "company run not found", 404)
		return
	}
	defer root.Close()
	st, err := readCompanyHistory(root, id)
	if err != nil {
		http.Error(w, "company run not found", 404)
		return
	}
	writeJSON(w, 200, buildCompanyDetail(st))
}
