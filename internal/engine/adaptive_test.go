package engine

import (
	"context"
	"errors"
	"github.com/SeedHosein/nexuscode/internal/config"
	"github.com/SeedHosein/nexuscode/internal/model"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type adaptiveProbe struct {
	model.Provider
	calls   []model.Request
	streams []bool
	blank   model.Response
	after   int
}

func (p *adaptiveProbe) Complete(_ context.Context, r model.Request, f func(string)) (model.Response, error) {
	p.calls = append(p.calls, r)
	p.streams = append(p.streams, f != nil)
	if len(p.calls) > p.after {
		return model.Response{Content: "ok"}, nil
	}
	return p.blank, nil
}
func TestAdaptiveRecovery(t *testing.T) {
	for _, mode := range []string{"long", "length", "budget", "cost", "disabled", "filter", "partial", "fallback", "paused", "proactive"} {
		t.Run(mode, func(t *testing.T) {
			e, s, _, _ := engineHarness(t, []model.MockStep{{Text: "backup"}}, "coder", "default")
			p := &adaptiveProbe{Provider: e.Provider, after: 2, blank: model.Response{Usage: model.Usage{Prompt: 6138, Completion: 842}, HasReasoning: true, FinishReason: "stop"}}
			e.Provider = p
			e.opts.Events = func(Event) {}
			c := e.opts.Reg.Cfg["mock"]
			want := 3
			answer := "ok"
			s.Messages = []model.Message{{Role: "user", Content: "goal"}, {Role: "tool", Content: strings.Repeat("x", 24000)}}
			switch mode {
			case "length":
				p.blank.FinishReason = "length"
				c.Recovery.MaxOutputTokens = 1500
				c.Recovery.LowEffort = true
			case "proactive":
				c.Recovery.ContextChars = 5000
				p.after = 0
				want = 1
			case "budget":
				e.opts.MaxRequests = 1
				want = 1
				answer = ""
			case "cost":
				e.opts.MaxCostUSD = 0.001
				e.opts.Pricing = map[string]config.PriceCfg{"mock": {InputPerMTok: 1}}
				want = 1
				answer = ""
			case "disabled":
				c.Recovery.Disabled = true
				want = 1
				answer = ""
			case "filter":
				p.blank.FinishReason = "content_filter"
				want = 1
				answer = ""
			case "partial":
				p.blank.Content = "partial"
				p.blank.Incomplete = true
			case "fallback":
				p.after = 9
				e.opts.Reg.Cfg["other"] = model.ProviderCfg{Type: "mock"}
				e.opts.Fallbacks = []string{"other"}
				answer = "backup"
			case "paused":
				p.after = 9
				p.blank.HasReasoning = false
				answer = ""
			}
			e.opts.Reg.Cfg["mock"] = c
			out, err := e.Run(context.Background(), "continue")
			paused := errors.Is(err, ErrRecoveryPaused)
			switch mode {
			case "budget", "cost":
				// Budget exhaustion aborts the run; it is not a recovery pause.
				if len(p.calls) != want || err == nil || out != answer || paused {
					t.Fatalf("budget/cost: calls=%d out=%q err=%v", len(p.calls), out, err)
				}
			default:
				if len(p.calls) != want || out != answer || (answer == "") != paused {
					t.Fatalf("%d %q %v", len(p.calls), out, err)
				}
			}
			if mode == "paused" && strings.Contains(err.Error(), "reasoning") {
				t.Fatal(err)
			}
			if mode == "long" && (s.Tokens != 13960 || len(s.Messages) != 4 || !p.streams[0] || p.streams[1] || p.calls[2].Messages[0].Content != recoveryDigestHeader) {
				t.Fatal(s.Tokens, p.streams)
			}
			if mode == "length" && (p.calls[1].MaxTokens != 1500 || p.calls[1].ReasoningEffort != "low") {
				t.Fatal("wrong adaptation")
			}
			if mode == "proactive" && p.calls[0].Messages[0].Content != recoveryDigestHeader {
				t.Fatal("no proactive digest")
			}
		})
	}
}

type failTransportProbe struct {
	model.Provider
	calls int
}

func (p *failTransportProbe) Complete(context.Context, model.Request, func(string)) (model.Response, error) {
	p.calls++
	return model.Response{}, errors.New("mock request failed after 3 attempts: connection refused")
}

type failHTTP400Probe struct {
	model.Provider
	calls int
}

func (p *failHTTP400Probe) Complete(context.Context, model.Request, func(string)) (model.Response, error) {
	p.calls++
	return model.Response{}, errors.New("omniroute-free returned HTTP 400: check the endpoint URL, model and request settings")
}

func TestHTTP400FailoverUsesFallbackChain(t *testing.T) {
	e, _, _, _ := engineHarness(t, []model.MockStep{{Text: "backup"}}, "coder", "default")
	f := &failHTTP400Probe{Provider: e.Provider}
	e.Provider = f
	e.opts.Events = func(Event) {}
	c := e.opts.Reg.Cfg["mock"]
	c.Recovery.Disabled = true
	e.opts.Reg.Cfg["mock"] = c
	e.opts.Reg.Cfg["other"] = model.ProviderCfg{Type: "mock"}
	e.opts.Fallbacks = []string{"other"}
	out, err := e.Run(context.Background(), "سلام، حال شما چطور است؟")
	if err != nil || out != "backup" || f.calls != 1 {
		t.Fatalf("out=%q err=%v calls=%d", out, err, f.calls)
	}
}

func TestHTTP400ProviderFailoverEndToEnd(t *testing.T) {
	e, _, _, _ := engineHarness(t, []model.MockStep{{Text: "backup"}}, "coder", "default")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":{"message":"content-blocked"}}`))
	}))
	defer srv.Close()
	reg := &model.Registry{
		Cfg:        map[string]model.ProviderCfg{"p400": {Type: "openai", Model: "m", BaseURL: srv.URL}},
		Active:     "p400",
		Retries:    0,
		RetriesSet: true,
	}
	primary, err := reg.Build("p400")
	if err != nil {
		t.Fatal(err)
	}
	e.Provider = primary
	e.opts.Events = func(Event) {}
	c := e.opts.Reg.Cfg["mock"]
	c.Recovery.Disabled = true
	e.opts.Reg.Cfg["mock"] = c
	e.opts.Reg.Cfg["other"] = model.ProviderCfg{Type: "mock"}
	e.opts.Fallbacks = []string{"other"}
	out, err := e.Run(context.Background(), "سلام، حال شما چطور است؟")
	if err != nil || out != "backup" {
		t.Fatalf("out=%q err=%v", out, err)
	}
}

func TestTransportFailoverUsesFallbackChain(t *testing.T) {
	e, _, _, _ := engineHarness(t, []model.MockStep{{Text: "backup"}}, "coder", "default")
	f := &failTransportProbe{Provider: e.Provider}
	e.Provider = f
	e.opts.Events = func(Event) {}
	c := e.opts.Reg.Cfg["mock"]
	c.Recovery.Disabled = true // transport failover must not depend on recovery policy
	e.opts.Reg.Cfg["mock"] = c
	e.opts.Reg.Cfg["missing"] = model.ProviderCfg{Type: "does-not-exist"}
	e.opts.Reg.Cfg["other"] = model.ProviderCfg{Type: "mock"}
	e.opts.Fallbacks = []string{"missing", "other"}
	out, err := e.Run(context.Background(), "go")
	if err != nil || out != "backup" || f.calls != 1 {
		t.Fatalf("out=%q err=%v calls=%d", out, err, f.calls)
	}
}
