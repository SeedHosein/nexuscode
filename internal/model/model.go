// Package model defines the provider-neutral LLM interface and the shipped
// adapters: openai-compatible (SSE), anthropic-compatible (SSE), gemini
// (OpenAI-shaped endpoint) and an offline deterministic mock provider (FR-4).
// All outbound clients honor standard proxy env vars via http.DefaultTransport.
package model

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

// Message is one transcript turn (shared shape with sessions).
type Message struct {
	Role    string `json:"role"` // system|user|assistant|tool
	Content string `json:"content"`
	Agent   string `json:"agent,omitempty"`
	Origin  string `json:"origin,omitempty"` // user|steer|assistant|tool|parent|subagent
	Tokens  int    `json:"tokens,omitempty"`
	Time    string `json:"time,omitempty"`
}

// Request is one provider call; tool results travel as user-role messages.
type Request struct {
	System    string
	Messages  []Message
	Stop      []string
	MaxTokens int
}

// Usage carries token accounting (FR-1.9); CacheRead reports prompt-cache
// hits when the provider supports them (FR-1.11).
type Usage struct {
	Prompt     int `json:"prompt_tokens"`
	Completion int `json:"completion_tokens"`
	CacheRead  int `json:"cache_read_tokens,omitempty"`
}

// Response is one completion.
type Response struct {
	Content string
	Usage   Usage
	Err     string // provider-classified transport error text, empty on success
}

// Provider is the minimal surface every adapter implements.
type Provider interface {
	Name() string
	Type() string
	Complete(ctx context.Context, req Request, onToken func(string)) (Response, error)
}

// KeyResolver resolves provider API keys: env → <NAME>_FILE → credential store.
type KeyResolver func(envVar string) string

// EnvResolver is the default resolver (FR-4.2).
func EnvResolver(envVar string) string { v, _ := EnvCredential(envVar); return v }

// EnvCredential returns the key and a separate non-secret source label.
func EnvCredential(name string) (string, string) {
	if v := os.Getenv(name); v != "" {
		return v, "environment " + name
	}
	if path := strings.TrimSpace(os.Getenv(name + "_FILE")); path != "" {
		if b, err := os.ReadFile(path); err == nil {
			return strings.TrimSpace(string(b)), "file " + name + "_FILE"
		}
	}
	return "", ""
}

// StatusFn receives transport status events (connecting / sent / retry n/m).
type StatusFn func(format string, args ...any)

// ProviderCfg describes one named provider endpoint (FR-4.1); shared with config.
type ProviderCfg struct {
	Type              string            `json:"type,omitempty"`
	Model             string            `json:"model,omitempty"`
	BaseURL           string            `json:"base_url,omitempty"`
	APIKeyEnv         string            `json:"api_key_env,omitempty"`
	ModelsURL         string            `json:"models_url,omitempty"`
	FallbackProviders []string          `json:"fallback_providers,omitempty"`
	Headers           map[string]string `json:"headers,omitempty"`
	Script            string            `json:"script,omitempty"`       // mock provider fixture
	PromptCache       bool              `json:"prompt_cache,omitempty"` // Anthropic cache_control on the system prompt (FR-1.11)
}

func (c ProviderCfg) endpoint() string {
	if c.BaseURL != "" {
		return c.BaseURL
	}
	switch c.Type {
	case "anthropic", "anthropic-compatible":
		return "https://api.anthropic.com"
	case "", "openai", "openai-compatible", "gemini":
		return "https://api.openai.com/v1"
	}
	return ""
}

// Destination projects only the configured chat origin, never credentials or paths.
func (c ProviderCfg) Destination() string {
	if c.Type == "mock" {
		return ""
	}
	u, err := url.Parse(c.endpoint())
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" || u.User != nil || strings.Contains(u.Host, "%") {
		return ""
	}
	return u.Scheme + "://" + u.Host
}

// --- openai-compatible -------------------------------------------------

type openaiProvider struct {
	name, typ, baseURL, apiKey string
	model                      string
	headers                    map[string]string
	hc                         *http.Client
	status                     StatusFn
}

// NewOpenAI builds an OpenAI-compatible provider (type openai/gemini/openai-compatible).
func NewOpenAI(name, typ, baseURL, apiKey, model string, headers map[string]string, status StatusFn) Provider {
	return &openaiProvider{name: name, typ: typ, baseURL: strings.TrimRight(baseURL, "/"), apiKey: apiKey, model: model, headers: headers, hc: http.DefaultClient, status: status}
}

type oaReq struct {
	Model      string       `json:"model"`
	Messages   []oaMsg      `json:"messages"`
	Stop       []string     `json:"stop,omitempty"`
	Stream     bool         `json:"stream"`
	MaxToks    int          `json:"max_tokens,omitempty"`
	StreamOpts *oaStreamOpt `json:"stream_options,omitempty"`
}
type oaStreamOpt struct {
	IncludeUsage bool `json:"include_usage"`
}
type oaMsg struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

func (p *openaiProvider) Name() string { return p.name }
func (p *openaiProvider) Type() string { return p.typ }

func (p *openaiProvider) Complete(ctx context.Context, req Request, onToken func(string)) (Response, error) {
	body := oaReq{Model: p.model, Stream: onToken != nil}
	if onToken != nil {
		body.StreamOpts = &oaStreamOpt{IncludeUsage: true}
	}
	body.Stop = req.Stop
	body.MaxToks = req.MaxTokens
	if req.System != "" {
		body.Messages = append(body.Messages, oaMsg{Role: "system", Content: req.System})
	}
	for _, m := range req.Messages {
		role := m.Role
		if role == "tool" {
			role = "user" // FR-4.2: tool results mapped to user for providers
		}
		body.Messages = append(body.Messages, oaMsg{Role: role, Content: m.Content})
	}
	resp, err := p.post(ctx, "/chat/completions", body)
	if err != nil {
		return Response{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return Response{}, statusError(p.name, resp.StatusCode)
	}
	if onToken == nil {
		var out struct {
			errorFrame
			Choices []struct {
				Message struct{ Content string } `json:"message"`
			} `json:"choices"`
			Usage Usage `json:"usage"`
		}
		if err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&out); err != nil || out.failed() {
			if ctx.Err() != nil {
				return Response{}, ctx.Err()
			}
			return Response{}, errResponse
		}
		content := ""
		if len(out.Choices) > 0 {
			content = out.Choices[0].Message.Content
		}
		return Response{Content: content, Usage: out.Usage}, nil
	}
	return p.streamSSE(resp, onToken)
}

// streamSSE parses the OpenAI SSE shape and returns the accumulated response.
func (p *openaiProvider) streamSSE(resp *http.Response, onToken func(string)) (Response, error) {
	var content strings.Builder
	var usage Usage
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 0, 64*1024), 1<<20)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if event, ok := strings.CutPrefix(line, "event:"); ok && strings.TrimSpace(event) == "error" {
			return Response{Content: content.String(), Usage: usage}, errStream
		}
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		payload := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if payload == "[DONE]" {
			break
		}
		var ev struct {
			errorFrame
			Choices []struct {
				Delta struct{ Content string } `json:"delta"`
			} `json:"choices"`
			Usage *Usage `json:"usage"`
		}
		err := json.Unmarshal([]byte(payload), &ev)
		if ev.failed() {
			return Response{Content: content.String(), Usage: usage}, errStream
		}
		if err != nil {
			continue // tolerate keep-alives and partial events
		}
		if ev.Usage != nil {
			usage = *ev.Usage
		}
		for _, ch := range ev.Choices {
			if ch.Delta.Content != "" {
				content.WriteString(ch.Delta.Content)
				onToken(ch.Delta.Content)
			}
		}
	}
	if err := sc.Err(); err != nil {
		return Response{Content: content.String(), Usage: usage}, transportError(err)
	}
	return Response{Content: content.String(), Usage: usage}, nil
}

func (p *openaiProvider) post(ctx context.Context, path string, body any) (*http.Response, error) {
	buf, _ := json.Marshal(body)
	url := p.baseURL + path
	var backoff time.Duration
	for attempt := 0; ; attempt++ {
		if p.status != nil && attempt == 0 {
			p.status("connecting to %s", p.name)
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(buf))
		if err != nil {
			return nil, transportError(err)
		}
		req.Header.Set("Content-Type", "application/json")
		if p.apiKey != "" {
			req.Header.Set("Authorization", "Bearer "+p.apiKey)
		}
		for k, v := range p.headers {
			req.Header.Set(k, v)
		}
		resp, err := p.hc.Do(req)
		if err == nil && (attempt >= 2 || resp.StatusCode < 500 && resp.StatusCode != 429) {
			if p.status != nil {
				p.status("sent %s", p.name)
			}
			return resp, nil
		}
		if resp != nil {
			resp.Body.Close()
		}
		if attempt >= 2 || ctx.Err() != nil {
			return nil, fmt.Errorf("%s request failed after %d attempts: %w", p.name, attempt+1, transportError(err))
		}
		backoff = 500 * time.Millisecond << attempt
		if p.status != nil {
			p.status("retry %d/2 for %s in %s", attempt+1, p.name, backoff)
		}
		time.Sleep(backoff)
	}
}

// Neither provider diagnostics (even masked keys) nor transport errors
// containing request URLs are safe to include in user-visible errors.
func statusError(name string, code int) error {
	hint := "check the endpoint URL, model and request settings"
	switch {
	case code == 401 || code == 403:
		hint = "check API key credentials and model permissions"
	case code == 429:
		hint = "rate limited; check quota and retry later"
	case code >= 500:
		hint = "check provider availability and retry later"
	}
	return fmt.Errorf("%s returned HTTP %d: %s", name, code, hint)
}

func transportError(err error) error {
	if errors.Is(err, context.Canceled) {
		return context.Canceled
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return context.DeadlineExceeded
	}
	return errors.New("provider request failed; check endpoint URL and network connectivity")
}

type errorFrame struct {
	Type  string           `json:"type"`
	Error *json.RawMessage `json:"error"`
}

func (f errorFrame) failed() bool { return f.Type == "error" || f.Error != nil }

var (
	errResponse = errors.New("provider response error; check credentials, model and endpoint URL")
	errStream   = errors.New("provider stream error; check credentials, model and endpoint URL")
)

// --- anthropic-compatible ----------------------------------------------

type anthropicProvider struct {
	name, baseURL, apiKey, model string
	headers                      map[string]string
	hc                           *http.Client
	status                       StatusFn
	caching                      bool // FR-1.11: cache_control on the system prompt
}

// NewAnthropic builds an Anthropic-compatible provider.
func NewAnthropic(name, baseURL, apiKey, model string, headers map[string]string, status StatusFn) Provider {
	return &anthropicProvider{name: name, baseURL: strings.TrimRight(baseURL, "/"), apiKey: apiKey, model: model, headers: headers, hc: http.DefaultClient, status: status}
}

// SetCaching enables Anthropic prompt-cache headers on the system prompt.
func (p *anthropicProvider) SetCaching(on bool) { p.caching = on }

func (p *anthropicProvider) Name() string { return p.name }
func (p *anthropicProvider) Type() string { return "anthropic" }

type anReq struct {
	Model     string          `json:"model"`
	System    json.RawMessage `json:"system,omitempty"`
	Messages  []oaMsg         `json:"messages"`
	MaxTokens int             `json:"max_tokens"`
	StopSeqs  []string        `json:"stop_sequences,omitempty"`
	Stream    bool            `json:"stream"`
}

// systemBlock wraps the system prompt with cache_control when caching is on
// so the byte-stable system prompt hits the provider's prompt cache (FR-1.11).
func (p *anthropicProvider) systemBlock(system string) json.RawMessage {
	if system == "" {
		return nil
	}
	if !p.caching {
		b, _ := json.Marshal(system)
		return b
	}
	b, _ := json.Marshal([]map[string]any{{
		"type":          "text",
		"text":          system,
		"cache_control": map[string]string{"type": "ephemeral"},
	}})
	return b
}

func (p *anthropicProvider) Complete(ctx context.Context, req Request, onToken func(string)) (Response, error) {
	body := anReq{Model: p.model, System: p.systemBlock(req.System), StopSeqs: req.Stop, Stream: onToken != nil, MaxTokens: req.MaxTokens}
	if body.MaxTokens == 0 {
		body.MaxTokens = 8192
	}
	for _, m := range req.Messages {
		role := m.Role
		if role == "tool" {
			role = "user"
		}
		if role != "assistant" {
			role = "user"
		}
		body.Messages = append(body.Messages, oaMsg{Role: role, Content: m.Content})
	}
	buf, _ := json.Marshal(body)
	url := p.baseURL + "/v1/messages"
	var resp *http.Response
	var err error
	for attempt := 0; ; attempt++ {
		if p.status != nil && attempt == 0 {
			p.status("connecting to %s", p.name)
		}
		var r *http.Request
		r, err = http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(buf))
		if err != nil {
			return Response{}, transportError(err)
		}
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("anthropic-version", "2023-06-01")
		if p.apiKey != "" {
			r.Header.Set("x-api-key", p.apiKey)
		}
		for k, v := range p.headers {
			r.Header.Set(k, v)
		}
		resp, err = p.hc.Do(r)
		if err == nil && (attempt >= 2 || resp.StatusCode < 500 && resp.StatusCode != 429) {
			break
		}
		if resp != nil {
			resp.Body.Close()
		}
		if attempt >= 2 || ctx.Err() != nil {
			return Response{}, fmt.Errorf("%s request failed after %d attempts: %w", p.name, attempt+1, transportError(err))
		}
		if p.status != nil {
			p.status("retry %d/2 for %s", attempt+1, p.name)
		}
		time.Sleep(500 * time.Millisecond << attempt)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return Response{}, statusError(p.name, resp.StatusCode)
	}
	if onToken == nil {
		var out struct {
			errorFrame
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
			Usage struct {
				Input     int `json:"input_tokens"`
				Output    int `json:"output_tokens"`
				CacheRead int `json:"cache_read_input_tokens"`
			} `json:"usage"`
		}
		if err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&out); err != nil || out.failed() {
			if ctx.Err() != nil {
				return Response{}, ctx.Err()
			}
			return Response{}, errResponse
		}
		var sb strings.Builder
		for _, c := range out.Content {
			sb.WriteString(c.Text)
		}
		return Response{Content: sb.String(), Usage: Usage{Prompt: out.Usage.Input, Completion: out.Usage.Output, CacheRead: out.Usage.CacheRead}}, nil
	}
	var content strings.Builder
	var usage Usage
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 0, 64*1024), 1<<20)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if event, ok := strings.CutPrefix(line, "event:"); ok && strings.TrimSpace(event) == "error" {
			return Response{Content: content.String(), Usage: usage}, errStream
		}
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		payload := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		var ev struct {
			errorFrame

			Delta struct {
				Text string `json:"text"`
			} `json:"delta"`
			Message struct {
				Usage struct {
					Input     int `json:"input_tokens"`
					Output    int `json:"output_tokens"`
					CacheRead int `json:"cache_read_input_tokens"`
				} `json:"usage"`
			} `json:"message"`
			Usage *struct {
				Input     int `json:"input_tokens"`
				Output    int `json:"output_tokens"`
				CacheRead int `json:"cache_read_input_tokens"`
			} `json:"usage"`
		}
		err := json.Unmarshal([]byte(payload), &ev)
		if ev.failed() {
			return Response{Content: content.String(), Usage: usage}, errStream
		}
		if err != nil {
			continue
		}
		switch ev.Type {
		case "content_block_delta":
			if ev.Delta.Text != "" {
				content.WriteString(ev.Delta.Text)
				onToken(ev.Delta.Text)
			}
		case "message_start":
			usage.Prompt = ev.Message.Usage.Input
			usage.CacheRead = ev.Message.Usage.CacheRead
		case "message_delta":
			if ev.Usage != nil {
				usage.Completion = ev.Usage.Output
				if ev.Usage.CacheRead > 0 {
					usage.CacheRead = ev.Usage.CacheRead
				}
			}
		}
	}
	if err := sc.Err(); err != nil {
		return Response{Content: content.String(), Usage: usage}, transportError(err)
	}
	return Response{Content: content.String(), Usage: usage}, nil
}

// --- mock provider ------------------------------------------------------

// MockStep is one scripted provider turn: either a final text or a tool call.
type MockStep struct {
	Text     string          `json:"text,omitempty"`
	Tool     string          `json:"tool,omitempty"`
	Args     json.RawMessage `json:"args,omitempty"`
	Contents string          `json:"-"` // raw <tool> line to emit (built from Tool/Args)
}

// MockProvider replays a script; the last step repeats once exhausted.
type MockProvider struct {
	NameV   string
	ModelV  string
	Steps   []MockStep
	Calls   int
	CallLog []string
}

// NewMock builds a mock provider from scripted steps.
func NewMock(name string, steps []MockStep) *MockProvider {
	for i := range steps {
		s := &steps[i]
		if s.Tool != "" {
			args := s.Args
			if len(args) == 0 {
				args = json.RawMessage("{}")
			}
			s.Contents = `<tool>{"name":"` + s.Tool + `","args":` + string(args) + `}</tool>`
		}
	}
	return &MockProvider{NameV: name, Steps: steps}
}

func (m *MockProvider) Name() string { return m.NameV }
func (m *MockProvider) Type() string { return "mock" }

func (m *MockProvider) Complete(_ context.Context, _ Request, onToken func(string)) (Response, error) {
	if len(m.Steps) == 0 {
		return Response{}, errors.New("mock provider has no scripted steps")
	}
	idx := m.Calls
	if idx >= len(m.Steps) {
		idx = len(m.Steps) - 1
	}
	m.Calls++
	step := m.Steps[idx]
	out := step.Contents
	if step.Text != "" {
		if out != "" {
			out += "\n"
		}
		out += step.Text
	}
	m.CallLog = append(m.CallLog, out)
	if onToken != nil {
		onToken(out)
	}
	return Response{Content: out, Usage: Usage{Prompt: 100, Completion: 20 + len(out)/4}}, nil
}

// --- registry -----------------------------------------------------------

// Registry builds providers from config by name (FR-4.1, C-5).
type Registry struct {
	Cfg       map[string]ProviderCfg
	Active    string // default provider name
	Model     string // default model override
	Keys      KeyResolver
	Status    StatusFn
	MockSteps []MockStep // injected by the eval harness / tests
}

func (r *Registry) cfgFor(name string) (ProviderCfg, bool) {
	c, ok := r.Cfg[name]
	if !ok {
		c, ok = r.Cfg[r.Active]
	}
	return c, ok
}

// Build instantiates the named provider ("" or absent → active default).
func (r *Registry) Build(name string) (Provider, error) {
	if name == "" {
		name = r.Active
	}
	c, ok := r.Cfg[name]
	if !ok {
		return nil, fmt.Errorf("unknown provider %q (configured: %v)", name, keys(r.Cfg))
	}
	key := ""
	if c.APIKeyEnv != "" && r.Keys != nil {
		key = r.Keys(c.APIKeyEnv)
	}
	typ := c.Type
	if typ == "" {
		typ = "openai"
	}
	base := c.endpoint()
	model := c.Model
	if name == r.Active && r.Model != "" {
		model = r.Model
	}
	switch typ {
	case "mock":
		steps := r.MockSteps
		if c.Script != "" {
			if b, err := os.ReadFile(c.Script); err == nil {
				var scripted []MockStep
				if json.Unmarshal(b, &scripted) == nil && len(scripted) > 0 {
					steps = scripted
				}
			}
		}
		return NewMock(name, steps), nil
	case "anthropic", "anthropic-compatible":
		p := NewAnthropic(name, base, key, model, c.Headers, r.Status)
		if c.PromptCache {
			if ap, ok := p.(*anthropicProvider); ok {
				ap.SetCaching(true) // FR-1.11 prompt-cache headers
			}
		}
		return p, nil
	case "openai", "gemini", "openai-compatible":
		return NewOpenAI(name, typ, base, key, model, c.Headers, r.Status), nil
	}
	return nil, fmt.Errorf("provider %q has unsupported type %q", name, typ)
}

func keys(m map[string]ProviderCfg) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

// Models fetches the live model list for a provider (FR-4.4): OpenAI/Anthropic
// shapes, bare-array fallback, optional models_url; keyless for local servers.
func Models(ctx context.Context, c ProviderCfg, modelURL string) ([]string, error) {
	typ := c.Type
	if typ == "" {
		typ = "openai"
	}
	if typ == "mock" {
		return []string{"mock-script"}, nil
	}
	url := modelURL
	if url == "" {
		base := strings.TrimRight(c.BaseURL, "/")
		if typ == "anthropic" || typ == "anthropic-compatible" {
			url = base + "/v1/models"
		} else {
			url = base + "/models"
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, transportError(err)
	}
	if c.APIKeyEnv != "" {
		if k := EnvResolver(c.APIKeyEnv); k != "" {
			if typ == "anthropic" || typ == "anthropic-compatible" {
				req.Header.Set("x-api-key", k)
				req.Header.Set("anthropic-version", "2023-06-01")
			} else {
				req.Header.Set("Authorization", "Bearer "+k)
			}
		}
	}
	for k, v := range c.Headers {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, transportError(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return nil, statusError("model discovery", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, transportError(err)
	}
	return parseModels(b)
}

func parseModels(b []byte) ([]string, error) {
	var bare []any
	if err := json.Unmarshal(b, &bare); err == nil {
		return modelsFromBare(bare), nil
	}
	var shaped struct {
		errorFrame
		Data []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"data"`
	}
	if err := json.Unmarshal(b, &shaped); err != nil {
		return nil, fmt.Errorf("unrecognized /models shape")
	}
	if shaped.failed() {
		return nil, errResponse
	}
	out := make([]string, 0, len(shaped.Data))
	for _, m := range shaped.Data {
		if m.ID != "" {
			out = append(out, m.ID)
		} else if m.Name != "" {
			out = append(out, m.Name)
		}
	}
	return out, nil
}

func modelsFromBare(arr []any) []string {
	out := make([]string, 0, len(arr))
	for _, v := range arr {
		switch t := v.(type) {
		case string:
			out = append(out, t)
		case map[string]any:
			if id, ok := t["id"].(string); ok && id != "" {
				out = append(out, id)
			} else if id, ok := t["name"].(string); ok && id != "" {
				out = append(out, id)
			}
		}
	}
	return out
}
