package model

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestMockScriptReplay(t *testing.T) {
	p := NewMock("mock", []MockStep{
		{Tool: "read", Args: json.RawMessage(`{"path":"x"}`)},
		{Text: "all done"},
	})
	r1, err := p.Complete(context.Background(), Request{}, nil)
	if err != nil || !strings.Contains(r1.Content, `"name":"read"`) {
		t.Fatalf("step 1 should emit a tool call: %v %q", err, r1.Content)
	}
	r2, _ := p.Complete(context.Background(), Request{}, nil)
	if r2.Content != "all done" {
		t.Fatalf("step 2 should be the final text, got %q", r2.Content)
	}
	r3, _ := p.Complete(context.Background(), Request{}, nil)
	if r3.Content != "all done" {
		t.Fatalf("exhausted script repeats the last step, got %q", r3.Content)
	}
}

func TestOpenAIStreamingSSE(t *testing.T) {
	var gotStream bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer test-key" {
			t.Errorf("missing bearer header: %q", got)
		}
		var req oaReq
		_ = json.NewDecoder(r.Body).Decode(&req)
		gotStream = req.Stream
		w.Header().Set("Content-Type", "text/event-stream")
		w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"hel\"}}]}\n\n"))
		w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"lo\"}}]}\n\n"))
		w.Write([]byte("data: {\"choices\":[],\"usage\":{\"prompt_tokens\":11,\"completion_tokens\":2}}\n\n"))
		w.Write([]byte("data: [DONE]\n\n"))
	}))
	defer srv.Close()
	p := NewOpenAI("openai", "openai", srv.URL, "test-key", "gpt-test", nil, nil)
	var tokens []string
	resp, err := p.Complete(context.Background(), Request{System: "s", Messages: []Message{{Role: "user", Content: "hi"}}, Stop: []string{"</tool>"}}, func(t string) { tokens = append(tokens, t) })
	if err != nil {
		t.Fatal(err)
	}
	if !gotStream {
		t.Error("stream:true expected when a listener is attached")
	}
	if resp.Content != "hello" || len(tokens) != 2 {
		t.Fatalf("content=%q tokens=%v", resp.Content, tokens)
	}
	if resp.Usage.Prompt != 11 || resp.Usage.Completion != 2 {
		t.Fatalf("usage not parsed: %+v", resp.Usage)
	}
}

func TestAnthropicNonStream(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-api-key") != "ak" || r.Header.Get("anthropic-version") == "" {
			t.Error("anthropic headers missing")
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"content": []map[string]string{{"type": "text", "text": "hi "}, {"type": "text", "text": "there"}},
			"usage":   map[string]int{"input_tokens": 5, "output_tokens": 3},
		})
	}))
	defer srv.Close()
	p := NewAnthropic("anthropic", srv.URL, "ak", "claude-test", nil, nil)
	resp, err := p.Complete(context.Background(), Request{Messages: []Message{{Role: "tool", Content: "TOOL RESULTS"}}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Content != "hi there" {
		t.Fatalf("got %q", resp.Content)
	}
	if resp.Usage.Prompt != 5 || resp.Usage.Completion != 3 {
		t.Fatalf("usage %+v", resp.Usage)
	}
}

func TestToolResultsMapToUser(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req oaReq
		_ = json.NewDecoder(r.Body).Decode(&req)
		for _, m := range req.Messages {
			if m.Role == "tool" {
				t.Error("tool role leaked to the provider; must map to user")
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []map[string]any{{"message": map[string]string{"content": "ok"}}}})
	}))
	defer srv.Close()
	p := NewOpenAI("o", "openai", srv.URL, "", "m", nil, nil)
	if _, err := p.Complete(context.Background(), Request{Messages: []Message{{Role: "tool", Content: "x"}}}, nil); err != nil {
		t.Fatal(err)
	}
}

func TestKeyResolutionEnvThenFile(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "key")
	if err := os.WriteFile(file, []byte("file-key\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TEST_PROVIDER_KEY", "env-key")
	if got := EnvResolver("TEST_PROVIDER_KEY"); got != "env-key" {
		t.Fatalf("env-first resolution broken: %q", got)
	}
	os.Unsetenv("TEST_PROVIDER_KEY")
	t.Setenv("TEST_PROVIDER_KEY_FILE", file)
	if got := EnvResolver("TEST_PROVIDER_KEY"); got != "file-key" {
		t.Fatalf("<NAME>_FILE resolution broken: %q", got)
	}
}

func TestModelsDiscoveryShapes(t *testing.T) {
	openAI := []byte(`{"data":[{"id":"m1"},{"id":"m2"}]}`)
	bare := []byte(`["a", {"id":"b"}, {"name":"c"}]`)
	got1, err := parseModels(openAI)
	if err != nil || len(got1) != 2 {
		t.Fatalf("openai shape: %v %v", got1, err)
	}
	got2, err := parseModels(bare)
	if err != nil || len(got2) != 3 || got2[0] != "a" {
		t.Fatalf("bare-array fallback: %v %v", got2, err)
	}
}

func TestRegistryBuildsByType(t *testing.T) {
	reg := &Registry{Active: "mock", Cfg: map[string]ProviderCfg{
		"mock":  {Type: "mock"},
		"local": {Type: "openai-compatible", BaseURL: "http://127.0.0.1:11434/v1", Model: "llama3"},
	}}
	p, err := reg.Build("mock")
	if err != nil || p.Type() != "mock" {
		t.Fatalf("mock build: %v", err)
	}
	p, err = reg.Build("local")
	if err != nil || p.Name() != "local" {
		t.Fatalf("openai-compatible build: %v", err)
	}
	if _, err := reg.Build("missing"); err == nil {
		t.Fatal("unknown provider must error")
	}
}

func TestProviderErrorPrivacy(t *testing.T) {
	const masked = "syntheticPrefix****visibleTail"
	const frame = `{"error":{"message":"privateBody ` + masked + `"},"choices":[{"delta":{"content":"privateBody"}}]}`
	for _, tc := range []struct {
		name       string
		status     int
		body, want string
		stream     bool
	}{
		{"auth", 401, frame, "401", false},
		{"retry", 429, masked, "429", false},
		{"json", 200, frame, "error", false},
		{"stream", 200, "data: " + frame + "\n\n", "stream", true},
		{"event", 200, "event: error\ndata: " + masked + "\n\n", "stream", true},
		{"invalidURL", 0, "http://bad%zz/privateBody?key=" + masked, "URL", false},
		{"transport", 0, "invalid://host/privateBody?key=" + masked, "URL", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			url := tc.body
			if tc.status != 0 {
				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
					w.WriteHeader(tc.status)
					_, _ = w.Write([]byte(tc.body))
				}))
				defer srv.Close()
				url = srv.URL
			}
			check := func(name string, err error, output string) {
				t.Helper()
				if err == nil || !strings.Contains(err.Error(), tc.want) || !strings.Contains(err.Error(), "check") {
					t.Errorf("%s missing status or guidance: %v", name, err)
				}
				if err != nil {
					output += err.Error()
				}
				for _, marker := range []string{"privateBody", "syntheticPrefix", "visibleTail"} {
					if strings.Contains(output, marker) {
						t.Errorf("%s leaked %s", name, marker)
					}
				}
			}
			if !tc.stream {
				models, err := Models(context.Background(), ProviderCfg{}, url)
				check("discovery", err, strings.Join(models, ""))
			}
			for _, p := range []Provider{NewOpenAI("oa", "openai", url, "fixture", "m", nil, nil), NewAnthropic("an", url, "fixture", "m", nil, nil)} {
				var tokens string
				var cb func(string)
				if tc.stream {
					cb = func(s string) { tokens += s }
				}
				resp, err := p.Complete(context.Background(), Request{}, cb)
				check(p.Name(), err, tokens+resp.Content+resp.Err)
			}
		})
	}
}

func TestRetryOn5xxThenSuccess(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		if calls == 1 {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []map[string]any{{"message": map[string]string{"content": "recovered"}}}})
	}))
	defer srv.Close()
	p := NewOpenAI("o", "openai", srv.URL, "", "m", nil, nil)
	resp, err := p.Complete(context.Background(), Request{}, nil)
	if err != nil {
		t.Fatalf("transport failure should retry with backoff: %v", err)
	}
	if resp.Content != "recovered" || calls != 2 {
		t.Fatalf("calls=%d content=%q", calls, resp.Content)
	}
	_ = time.Millisecond
}
