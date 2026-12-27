package model

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestFinishReasonAllowlistNormalization(t *testing.T) {
	cases := map[string]string{
		"stop":                  "stop",
		" STOP ":                "stop",
		"end_turn":              "stop",
		"stop_sequence":         "stop",
		"length":                "length",
		"max_tokens":            "length",
		"max_output_tokens":     "length",
		"tool_calls":            "tool_calls",
		"tool_use":              "tool_calls",
		"function_call":         "tool_calls",
		"content_filter":        "content_filter",
		"refusal":               "refusal",
		"":                      "unknown",
		"private-provider-junk": "unknown",
		"failed: secret detail": "unknown",
	}
	for raw, want := range cases {
		if got := normalizeFinishReason(raw); got != want {
			t.Errorf("normalizeFinishReason(%q) = %q, want %q", raw, got, want)
		}
	}
}

func TestResponseMetadataFields(t *testing.T) {
	r := Response{FinishReason: "stop", HasReasoning: true, HasToolCalls: true, Incomplete: true}
	if r.FinishReason != "stop" || !r.HasReasoning || !r.HasToolCalls || !r.Incomplete {
		t.Fatalf("response metadata fields missing or wrong: %+v", r)
	}
}

func TestOpenAISSEFinishReasonAndHiddenPayloads(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"reasoning_content\":\"SECRET-REASONING\"}}]}\n\n"))
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0,\"id\":\"c1\",\"type\":\"function\",\"function\":{\"name\":\"read\",\"arguments\":\"{}\"}}]}}]}\n\n"))
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"hi\"},\"finish_reason\":null}]}\n\n"))
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{},\"finish_reason\":\"length\"}]}\n\n"))
		_, _ = w.Write([]byte("data: {\"choices\":[],\"usage\":{\"prompt_tokens\":3,\"completion_tokens\":1}}\n\n"))
		_, _ = w.Write([]byte("data: [DONE]\n\n"))
	}))
	defer srv.Close()

	p := NewOpenAI("o", "openai", srv.URL, "", "m", nil, nil)
	var tokens []string
	resp, err := p.Complete(context.Background(), Request{Messages: []Message{{Role: "user", Content: "hi"}}}, func(s string) {
		tokens = append(tokens, s)
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Content != "hi" || len(tokens) != 1 || tokens[0] != "hi" {
		t.Fatalf("content/tokens leaked hidden payloads: %q %v", resp.Content, tokens)
	}
	if !resp.HasReasoning || !resp.HasToolCalls {
		t.Fatalf("metadata flags missing: %+v", resp)
	}
	if resp.FinishReason != "length" || !resp.Incomplete {
		t.Fatalf("finish metadata wrong: %+v", resp)
	}
}

func TestOpenAIJSONMetadataAndHiddenPayloads(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{
				"message": map[string]any{
					"content":           "answer",
					"reasoning_content": "SECRET-REASONING",
					"tool_calls":        []map[string]any{{"id": "c1", "type": "function", "function": map[string]string{"name": "read", "arguments": "{}"}}},
				},
				"finish_reason": "stop",
			}},
			"usage": map[string]int{"prompt_tokens": 4, "completion_tokens": 2},
		})
	}))
	defer srv.Close()

	p := NewOpenAI("o", "openai", srv.URL, "", "m", nil, nil)
	resp, err := p.Complete(context.Background(), Request{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Content != "answer" {
		t.Fatalf("content leaked hidden payloads: %q", resp.Content)
	}
	if resp.FinishReason != "stop" || resp.Incomplete {
		t.Fatalf("finish metadata wrong: %+v", resp)
	}
	if !resp.HasReasoning || !resp.HasToolCalls {
		t.Fatalf("metadata flags missing: %+v", resp)
	}
}

func TestOpenAIFinishReasonUnknownAndIncompleteReasons(t *testing.T) {
	for _, tc := range []struct {
		raw        string
		wantFinish string
		wantInc    bool
	}{
		{"content_filter", "content_filter", true},
		{"refusal", "refusal", true},
		{"provider-private-detail", "unknown", false},
	} {
		t.Run(tc.raw, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_ = json.NewEncoder(w).Encode(map[string]any{
					"choices": []map[string]any{{"message": map[string]string{"content": "x"}, "finish_reason": tc.raw}},
				})
			}))
			defer srv.Close()
			p := NewOpenAI("o", "openai", srv.URL, "", "m", nil, nil)
			resp, err := p.Complete(context.Background(), Request{}, nil)
			if err != nil {
				t.Fatal(err)
			}
			if resp.FinishReason != tc.wantFinish || resp.Incomplete != tc.wantInc {
				t.Fatalf("raw=%q response=%+v", tc.raw, resp)
			}
		})
	}
}

func TestStreamWithoutTerminalMarkerIsIncomplete(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"partial\"}}]}\n\n"))
	}))
	defer srv.Close()

	p := NewOpenAI("o", "openai", srv.URL, "", "m", nil, nil)
	resp, err := p.Complete(context.Background(), Request{}, func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Content != "partial" || resp.FinishReason != "unknown" || !resp.Incomplete {
		t.Fatalf("truncated stream not flagged: %+v", resp)
	}
}

func TestMalformedStreamFrameIsIncomplete(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"partial\"}}]}\n\n"))
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":\n\n"))
		_, _ = w.Write([]byte("data: [DONE]\n\n"))
	}))
	defer srv.Close()

	p := NewOpenAI("o", "openai", srv.URL, "", "m", nil, nil)
	resp, err := p.Complete(context.Background(), Request{}, func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	if !resp.Incomplete {
		t.Fatalf("damaged stream marked complete: %+v", resp)
	}
}

func TestReasoningEffortSentOnlyWhenSet(t *testing.T) {
	var got []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		got = append(got, body)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]string{"content": "ok"}, "finish_reason": "stop"}},
		})
	}))
	defer srv.Close()

	p := NewOpenAI("o", "openai", srv.URL, "", "m", nil, nil)
	if _, err := p.Complete(context.Background(), Request{ReasoningEffort: "low"}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Complete(context.Background(), Request{}, nil); err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d requests", len(got))
	}
	if got[0]["reasoning_effort"] != "low" {
		t.Fatalf("reasoning_effort not sent: %v", got[0])
	}
	if _, ok := got[1]["reasoning_effort"]; ok {
		t.Fatalf("reasoning_effort should be omitted when empty: %v", got[1])
	}
}

func TestAnthropicJSONMetadataAndHiddenPayloads(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"content": []map[string]any{
				{"type": "thinking", "thinking": "SECRET-REASONING"},
				{"type": "text", "text": "visible"},
				{"type": "tool_use", "id": "t1", "name": "read", "input": map[string]string{"path": "SECRET-TOOL"}},
			},
			"stop_reason": "max_tokens",
			"usage":       map[string]int{"input_tokens": 5, "output_tokens": 3},
		})
	}))
	defer srv.Close()

	p := NewAnthropic("a", srv.URL, "ak", "claude-test", nil, nil)
	resp, err := p.Complete(context.Background(), Request{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Content != "visible" {
		t.Fatalf("content leaked hidden payloads: %q", resp.Content)
	}
	if resp.FinishReason != "length" || !resp.Incomplete {
		t.Fatalf("finish metadata wrong: %+v", resp)
	}
	if !resp.HasReasoning || !resp.HasToolCalls {
		t.Fatalf("metadata flags missing: %+v", resp)
	}
	if resp.Usage.Prompt != 5 || resp.Usage.Completion != 3 {
		t.Fatalf("usage wrong: %+v", resp.Usage)
	}
}

func TestAnthropicSSEMetadataAndHiddenPayloads(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"usage\":{\"input_tokens\":7}}}\n\n"))
		_, _ = w.Write([]byte("event: content_block_start\ndata: {\"type\":\"content_block_start\",\"content_block\":{\"type\":\"thinking\"}}\n\n"))
		_, _ = w.Write([]byte("event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"thinking_delta\",\"thinking\":\"SECRET-REASONING\"}}\n\n"))
		_, _ = w.Write([]byte("event: content_block_start\ndata: {\"type\":\"content_block_start\",\"content_block\":{\"type\":\"tool_use\",\"name\":\"read\"}}\n\n"))
		_, _ = w.Write([]byte("event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"input_json_delta\",\"partial_json\":\"SECRET-TOOL\"}}\n\n"))
		_, _ = w.Write([]byte("event: content_block_start\ndata: {\"type\":\"content_block_start\",\"content_block\":{\"type\":\"text\"}}\n\n"))
		_, _ = w.Write([]byte("event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"text_delta\",\"text\":\"ok\"}}\n\n"))
		_, _ = w.Write([]byte("event: message_delta\ndata: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"end_turn\"},\"usage\":{\"output_tokens\":2}}\n\n"))
		_, _ = w.Write([]byte("event: message_stop\ndata: {\"type\":\"message_stop\"}\n\n"))
	}))
	defer srv.Close()

	p := NewAnthropic("a", srv.URL, "ak", "claude-test", nil, nil)
	var tokens []string
	resp, err := p.Complete(context.Background(), Request{}, func(s string) { tokens = append(tokens, s) })
	if err != nil {
		t.Fatal(err)
	}
	if resp.Content != "ok" || len(tokens) != 1 || tokens[0] != "ok" {
		t.Fatalf("content/tokens leaked hidden payloads: %q %v", resp.Content, tokens)
	}
	if resp.FinishReason != "stop" || resp.Incomplete {
		t.Fatalf("finish metadata wrong: %+v", resp)
	}
	if !resp.HasReasoning || !resp.HasToolCalls {
		t.Fatalf("metadata flags missing: %+v", resp)
	}
	if resp.Usage.Prompt != 7 || resp.Usage.Completion != 2 {
		t.Fatalf("usage wrong: %+v", resp.Usage)
	}
}

func TestAnthropicToolUseFinishReason(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("event: content_block_start\ndata: {\"type\":\"content_block_start\",\"content_block\":{\"type\":\"tool_use\",\"name\":\"read\"}}\n\n"))
		_, _ = w.Write([]byte("event: message_delta\ndata: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"tool_use\"}}\n\n"))
		_, _ = w.Write([]byte("event: message_stop\ndata: {\"type\":\"message_stop\"}\n\n"))
	}))
	defer srv.Close()

	p := NewAnthropic("a", srv.URL, "ak", "claude-test", nil, nil)
	resp, err := p.Complete(context.Background(), Request{}, func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	if resp.FinishReason != "tool_calls" || resp.Incomplete || !resp.HasToolCalls {
		t.Fatalf("tool_use metadata wrong: %+v", resp)
	}
	if strings.Contains(resp.Content, "read") {
		t.Fatalf("tool leaked into content: %q", resp.Content)
	}
}

func TestStreamTerminalSignals(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		want       Response
	}{
		{"done", `data: [DONE]`, Response{FinishReason: "unknown"}},
		{"finish", `data: {"choices":[{"finish_reason":"tool_calls"}]}`, Response{FinishReason: "tool_calls", HasToolCalls: true}},
		{"anthropic-stop", `data: {"type":"message_stop"}`, Response{FinishReason: "unknown"}},
		{"anthropic-cut", `data: {"type":"content_block_delta","delta":{"type":"thinking_delta","text":"hidden"}}`, Response{FinishReason: "unknown", HasReasoning: true, Incomplete: true}},
		{"anthropic-finish", `data: {"type":"message_delta","delta":{"stop_reason":"end_turn"}}`, Response{FinishReason: "stop"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(tc.body)) }))
			defer srv.Close()
			p := NewOpenAI("o", "openai", srv.URL, "", "m", nil, nil)
			if strings.HasPrefix(tc.name, "anthropic") {
				p = NewAnthropic("a", srv.URL, "", "m", nil, nil)
			}
			got, err := p.Complete(t.Context(), Request{}, func(string) { t.Error("unexpected text") })
			if err != nil || got != tc.want {
				t.Fatalf("got %+v, %v; want %+v", got, err, tc.want)
			}
		})
	}
}

func TestProviderCfgRecoveryJSON(t *testing.T) {
	var cfg ProviderCfg
	if err := json.Unmarshal([]byte(`{"type":"openai","recovery":{"disabled":true,"low_effort":true,"max_output_tokens":4096,"context_chars":12000}}`), &cfg); err != nil {
		t.Fatal(err)
	}
	want := RecoveryCfg{Disabled: true, LowEffort: true, MaxOutputTokens: 4096, ContextChars: 12000}
	if cfg.Recovery != want {
		t.Fatalf("recovery cfg = %+v, want %+v", cfg.Recovery, want)
	}
	b, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	var raw map[string]any
	if err := json.Unmarshal(b, &raw); err != nil {
		t.Fatal(err)
	}
	rec, ok := raw["recovery"].(map[string]any)
	if !ok {
		t.Fatalf("recovery key missing: %s", b)
	}
	for _, key := range []string{"disabled", "low_effort", "max_output_tokens", "context_chars"} {
		if _, ok := rec[key]; !ok {
			t.Fatalf("recovery key %q missing: %s", key, b)
		}
	}
}
