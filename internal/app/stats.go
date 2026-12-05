package app

// Usage stats & cost analytics (FR-19.2 / FR-19.3): 30-day report from the
// session index plus per-provider/per-model estimated costs from the
// config pricing table.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/SeedHosein/nexuscode/internal/config"
)

// StatsRow aggregates one day.
type StatsRow struct {
	Date   string `json:"date"`
	Tokens int    `json:"tokens"`
	Runs   int    `json:"runs"`
}

// Report is the stats document.
type Report struct {
	Sessions    int            `json:"sessions"`
	ToolCalls   int            `json:"tool_calls"`
	Tokens      int            `json:"tokens"`
	ByDay       map[string]int `json:"by_day"`
	ByProvider  map[string]int `json:"by_provider"`
	ByMode      map[string]int `json:"by_mode"`
	CostUSD     float64        `json:"cost_usd_estimate"`
	Rows        []StatsRow     `json:"-"`
	pricingRows int
}

// Stats computes the 30-day usage report from the session store.
func (a *App) Stats(days int) *Report {
	if days <= 0 {
		days = 30
	}
	rep := &Report{ByDay: map[string]int{}, ByProvider: map[string]int{}, ByMode: map[string]int{}}
	rep.pricingRows = len(a.Cfg.Pricing)
	cutoff := time.Now().AddDate(0, 0, -days)
	entries, _ := os.ReadDir(a.Store.Dir)
	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) != ".json" || e.Name() == "index.json" {
			continue
		}
		var sess sessionLite
		b, err := os.ReadFile(filepath.Join(a.Store.Dir, e.Name()))
		if err != nil || sessionLiteUnmarshal(b, &sess) != nil {
			continue
		}
		if sess.Updated.Before(cutoff) {
			continue
		}
		rep.Sessions++
		rep.Tokens += sess.Tokens
		rep.ByProvider[sess.Provider] += sess.Tokens
		rep.ByMode[sess.Mode] += sess.Tokens
		day := sess.Updated.Format("2006-01-02")
		rep.ByDay[day] += sess.Tokens
		rep.ToolCalls += strings.Count(sess.Transcript, `"role":"tool"`)
		rep.CostUSD += EstimateCost(a.Cfg.Pricing, sess.Provider, sess.Model, sess.Tokens)
	}
	for d := range rep.ByDay {
		rep.Rows = append(rep.Rows, StatsRow{Date: d, Tokens: rep.ByDay[d]})
	}
	sort.Slice(rep.Rows, func(i, j int) bool { return rep.Rows[i].Date < rep.Rows[j].Date })
	return rep
}

// sessionLite reads only the fields stats needs (sessions are plain JSON, C-6).
type sessionLite struct {
	Tokens     int       `json:"tokens"`
	Provider   string    `json:"provider"`
	Model      string    `json:"model"`
	Mode       string    `json:"mode"`
	Updated    time.Time `json:"updated"`
	Transcript string    `json:"-"`
}

func sessionLiteUnmarshal(b []byte, s *sessionLite) error {
	var full struct {
		Tokens   int       `json:"tokens"`
		Provider string    `json:"provider"`
		Model    string    `json:"model"`
		Mode     string    `json:"mode"`
		Updated  time.Time `json:"updated"`
		Messages []struct {
			Role string `json:"role"`
		} `json:"messages"`
	}
	if err := json.Unmarshal(b, &full); err != nil {
		return err
	}
	s.Tokens, s.Provider, s.Model, s.Mode, s.Updated = full.Tokens, full.Provider, full.Model, full.Mode, full.Updated
	var sb strings.Builder
	for _, m := range full.Messages {
		sb.WriteString(`"role":"` + m.Role + `"` + "\n")
	}
	s.Transcript = sb.String()
	return nil
}

// EstimateCost prices a token total against the pricing table (FR-19.3);
// without a price row it estimates nothing (0).
func EstimateCost(pricing map[string]config.PriceCfg, provider, model string, tokens int) float64 {
	p, ok := pricing[provider+"/"+model]
	if !ok {
		p, ok = pricing[model]
	}
	if !ok {
		return 0
	}
	// split naively: assume 20% input, 80% output when only a total is known
	return float64(tokens)*0.2/1e6*p.InputPerMTok + float64(tokens)*0.8/1e6*p.OutputPerMTok
}

// String renders the 30-day usage report (FR-19.2).
func (r *Report) String() string {
	var b strings.Builder
	fmt.Fprintf(&b, "30-day usage: %d session(s), %d tool calls, %d tokens\n", r.Sessions, r.ToolCalls, r.Tokens)
	if r.Tokens > 0 {
		fmt.Fprintf(&b, "estimated cost: $%.4f (pricing table: %d row(s))\n", r.CostUSD, r.pricingRows)
	}
	b.WriteString("tokens by day:\n")
	for _, row := range r.Rows {
		bar := strings.Repeat("█", row.Tokens/2000)
		fmt.Fprintf(&b, "  %s  %8d %s\n", row.Date, row.Tokens, bar)
	}
	if len(r.ByProvider) > 0 {
		b.WriteString("by provider: ")
		for k, v := range r.ByProvider {
			fmt.Fprintf(&b, "%s=%d ", k, v)
		}
		b.WriteString("\n")
	}
	if len(r.ByMode) > 0 {
		b.WriteString("by mode: ")
		for k, v := range r.ByMode {
			fmt.Fprintf(&b, "%s=%d ", k, v)
		}
		b.WriteString("\n")
	}
	return b.String()
}

// CostBreakdown renders per-turn token totals of one session (FR-14.2 /cost).
func (a *App) CostBreakdown(sessID string, lastN int) string {
	sess, err := a.Store.Load(sessID)
	if err != nil {
		return err.Error()
	}
	var b strings.Builder
	total := 0
	type turn struct {
		n    int
		toks int
	}
	var turns []turn
	n := 0
	for _, m := range sess.Messages {
		if m.Role == "assistant" {
			n++
			turns = append(turns, turn{n, m.Tokens})
		}
	}
	if lastN > 0 && len(turns) > lastN {
		turns = turns[len(turns)-lastN:]
	}
	for _, t := range turns {
		fmt.Fprintf(&b, "turn %d: %d tokens\n", t.n, t.toks)
		total += t.toks
	}
	fmt.Fprintf(&b, "session total: %d tokens; est. cost: $%.4f\n", sess.Tokens, EstimateCost(a.Cfg.Pricing, sess.Provider, sess.Model, sess.Tokens))
	return b.String()
}
