package model

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestProviderRetryDefaultsAndConfig(t *testing.T) {
	// Constructors default to 3 retries; the registry overrides from config.
	p := NewOpenAI("o", "openai", "http://127.0.0.1:1", "", "m", nil, nil)
	if got := p.(*openaiProvider).retries; got != 3 {
		t.Fatalf("default openai retries = %d, want 3", got)
	}
	ap := NewAnthropic("a", "http://127.0.0.1:1", "", "m", nil, nil)
	if got := ap.(*anthropicProvider).retries; got != 3 {
		t.Fatalf("default anthropic retries = %d, want 3", got)
	}
	for _, n := range []int{0, 2, 5} {
		reg := &Registry{Cfg: map[string]ProviderCfg{"o": {Type: "openai", Model: "m", BaseURL: "http://127.0.0.1:1"}}, Active: "o", Retries: n, RetriesSet: true}
		built, err := reg.Build("o")
		if err != nil {
			t.Fatalf("build: %v", err)
		}
		if got := built.(*openaiProvider).retries; got != n {
			t.Fatalf("registry retries = %d, want %d", got, n)
		}
	}
}

func TestProviderRetryWithBackoffThenSuccess(t *testing.T) {
	calls := 0
	var times []time.Time
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		times = append(times, time.Now())
		if calls <= 2 {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []map[string]any{{"message": map[string]string{"content": "recovered"}}}})
	}))
	defer srv.Close()
	reg := &Registry{Cfg: map[string]ProviderCfg{"o": {Type: "openai", Model: "m", BaseURL: srv.URL}}, Active: "o", Retries: 2, RetriesSet: true}
	p, err := reg.Build("o")
	if err != nil {
		t.Fatal(err)
	}
	resp, err := p.Complete(context.Background(), Request{}, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Content != "recovered" || calls != 3 {
		t.Fatalf("calls=%d content=%q", calls, resp.Content)
	}
	if d1 := times[1].Sub(times[0]); d1 < 450*time.Millisecond || d1 > 1200*time.Millisecond {
		t.Fatalf("first retry delay = %v, want ~0.5s", d1)
	}
	if d2 := times[2].Sub(times[1]); d2 < 900*time.Millisecond || d2 > 1700*time.Millisecond {
		t.Fatalf("second retry delay = %v, want ~1s", d2)
	}
}

func TestProviderZeroRetriesDisables(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer srv.Close()
	reg := &Registry{Cfg: map[string]ProviderCfg{"o": {Type: "openai", Model: "m", BaseURL: srv.URL}}, Active: "o", Retries: 0, RetriesSet: true}
	p, err := reg.Build("o")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Complete(context.Background(), Request{}, nil); err == nil {
		t.Fatal("expected error")
	}
	if calls != 1 {
		t.Fatalf("retries=0 must not retry; calls=%d", calls)
	}
}

func TestProviderRetriesStreamError(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		w.Header().Set("Content-Type", "text/event-stream")
		if calls == 1 {
			_, _ = w.Write([]byte("event: error\ndata: {\"message\":\"upstream cut\"}\n\n"))
			return
		}
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"ok\"},\"finish_reason\":\"stop\"}]}\n\n"))
		_, _ = w.Write([]byte("data: [DONE]\n\n"))
	}))
	defer srv.Close()
	p := NewOpenAI("o", "openai", srv.URL, "", "m", nil, nil).(*openaiProvider)
	p.retries = 1
	var got string
	resp, err := p.Complete(context.Background(), Request{}, func(tok string) { got += tok })
	if err != nil {
		t.Fatalf("stream error should be retried: %v", err)
	}
	if calls != 2 || got != "ok" || resp.Content != "ok" {
		t.Fatalf("calls=%d got=%q content=%q", calls, got, resp.Content)
	}
}

func TestProviderDoesNotRetryAfterPartialStream(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"partial\"}}]}\n\n"))
		_, _ = w.Write([]byte("event: error\ndata: {\"message\":\"cut\"}\n\n"))
	}))
	defer srv.Close()
	p := NewOpenAI("o", "openai", srv.URL, "", "m", nil, nil).(*openaiProvider)
	p.retries = 3
	var got string
	_, err := p.Complete(context.Background(), Request{}, func(tok string) { got += tok })
	if err == nil || !strings.Contains(err.Error(), "stream") {
		t.Fatalf("expected stream error, got %v", err)
	}
	if calls != 1 {
		t.Fatalf("must not retry after partial stream; calls=%d", calls)
	}
	if got != "partial" {
		t.Fatalf("got=%q", got)
	}
}

func TestAnthropicRetryOn429(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		if calls == 1 {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"content":     []map[string]any{{"type": "text", "text": "ok"}},
			"stop_reason": "end_turn",
			"usage":       map[string]int{"input_tokens": 1, "output_tokens": 1},
		})
	}))
	defer srv.Close()
	p := NewAnthropic("a", srv.URL, "", "m", nil, nil).(*anthropicProvider)
	p.retries = 1
	resp, err := p.Complete(context.Background(), Request{}, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if calls != 2 || resp.Content != "ok" {
		t.Fatalf("calls=%d content=%q", calls, resp.Content)
	}
}

func TestProviderRetryOn400ThenSuccess(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		if calls == 1 {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":{"message":"content-blocked"}}`))
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []map[string]any{{"message": map[string]string{"content": "recovered"}}}})
	}))
	defer srv.Close()
	p := NewOpenAI("o", "openai", srv.URL, "", "m", nil, nil).(*openaiProvider)
	p.retries = 1
	resp, err := p.Complete(context.Background(), Request{}, nil)
	if err != nil {
		t.Fatalf("HTTP 400 should be retried: %v", err)
	}
	if calls != 2 || resp.Content != "recovered" {
		t.Fatalf("calls=%d content=%q", calls, resp.Content)
	}
}

func TestAnthropicRetryOn400ThenSuccess(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		if calls == 1 {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":{"message":"content-blocked"}}`))
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"content":     []map[string]any{{"type": "text", "text": "ok"}},
			"stop_reason": "end_turn",
			"usage":       map[string]int{"input_tokens": 1, "output_tokens": 1},
		})
	}))
	defer srv.Close()
	p := NewAnthropic("a", srv.URL, "", "m", nil, nil).(*anthropicProvider)
	p.retries = 1
	resp, err := p.Complete(context.Background(), Request{}, nil)
	if err != nil {
		t.Fatalf("HTTP 400 should be retried: %v", err)
	}
	if calls != 2 || resp.Content != "ok" {
		t.Fatalf("calls=%d content=%q", calls, resp.Content)
	}
}
