package tools

// Web tools (FR-3.5, FR-3.7): fetch (HTML→text with size cap, proxy-aware via
// the default transport) and web_search (config-allowlisted HTTP backend).

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

type fetchTool struct{ env *Env }

func (t fetchTool) Name() string { return "fetch" }
func (t fetchTool) Op() string   { return "fetch" }
func (t fetchTool) Schema() string {
	return `fetch(url, [max_chars]) — GET a URL and return extracted readable text (HTML stripped, proxy env honored)`
}

func (t fetchTool) Exec(ctx context.Context, args map[string]any, _ func(string)) (string, error) {
	url := ArgsString(args, "url")
	if !strings.HasPrefix(url, "http://") && !strings.HasPrefix(url, "https://") {
		return "", fmt.Errorf("fetch requires an http(s) URL, got %q", url)
	}
	maxChars := 20000
	if n, ok := ArgsInt(args, "max_chars"); ok && n > 0 {
		maxChars = n
	}
	cctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(cctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "nexuscode-fetch/1.6")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return "", fmt.Errorf("HTTP %d from %s", resp.StatusCode, url)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return "", err
	}
	text := htmlToText(string(body))
	if len(text) > maxChars {
		text = text[:maxChars] + "\n… (truncated)"
	}
	return t.env.Redact(text), nil
}

// RE2 has no backreferences, so each container tag gets its own pattern.
var stripPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?is)<script[^>]*>.*?</script>`),
	regexp.MustCompile(`(?is)<style[^>]*>.*?</style>`),
	regexp.MustCompile(`(?is)<noscript[^>]*>.*?</noscript>`),
	regexp.MustCompile(`(?is)<svg[^>]*>.*?</svg>`),
	regexp.MustCompile(`(?is)<head[^>]*>.*?</head>`),
}
var commentRe = regexp.MustCompile(`(?s)<!--.*?-->`)
var tagRe = regexp.MustCompile(`(?s)<[^>]+>`)
var wsRe = regexp.MustCompile(`\n{3,}`)

func htmlToText(html string) string {
	for _, re := range stripPatterns {
		html = re.ReplaceAllString(html, "")
	}
	html = commentRe.ReplaceAllString(html, "")
	html = strings.ReplaceAll(html, "</p>", "\n\n")
	html = strings.ReplaceAll(html, "<br>", "\n")
	html = strings.ReplaceAll(html, "<br/>", "\n")
	html = strings.ReplaceAll(html, "<li>", "\n- ")
	html = tagRe.ReplaceAllString(html, "")
	html = strings.ReplaceAll(html, "&nbsp;", " ")
	html = strings.ReplaceAll(html, "&amp;", "&")
	html = strings.ReplaceAll(html, "&lt;", "<")
	html = strings.ReplaceAll(html, "&gt;", ">")
	html = strings.ReplaceAll(html, "&quot;", "\"")
	html = strings.ReplaceAll(html, "&#39;", "'")
	html = wsRe.ReplaceAllString(html, "\n\n")
	return strings.TrimSpace(html)
}

type searchTool struct{ env *Env }

func (t searchTool) Name() string { return "web_search" }
func (t searchTool) Op() string   { return "fetch" }
func (t searchTool) Schema() string {
	return `web_search(query, [max_results]) — web search via the configured search backend (search.backend)`
}

func (t searchTool) Exec(ctx context.Context, args map[string]any, _ func(string)) (string, error) {
	query := ArgsString(args, "query")
	if query == "" {
		return "", fmt.Errorf("query is required")
	}
	backend := t.env.Search.Backend
	if backend == "" {
		return "", fmt.Errorf("no search backend configured: set search.backend in config.json to a POST endpoint returning [{title,url,snippet}]")
	}
	maxResults := 5
	if n, ok := ArgsInt(args, "max_results"); ok && n > 0 {
		maxResults = n
	}
	payload, _ := json.Marshal(map[string]any{"query": query, "max_results": maxResults})
	cctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(cctx, http.MethodPost, backend, bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range t.env.Search.Headers {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return "", fmt.Errorf("search backend returned HTTP %d", resp.StatusCode)
	}
	var rows []struct {
		Title   string `json:"title"`
		URL     string `json:"url"`
		Snippet string `json:"snippet"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&rows); err != nil {
		return "", fmt.Errorf("search backend returned malformed JSON: %v", err)
	}
	var b strings.Builder
	for i, r := range rows {
		if i >= maxResults {
			break
		}
		fmt.Fprintf(&b, "%d. %s\n   %s\n   %s\n", i+1, r.Title, r.URL, r.Snippet)
	}
	if b.Len() == 0 {
		return "no results", nil
	}
	return b.String(), nil
}

// lookBrowser is a helper used by the agent-browser plugin era docs; kept
// minimal so the core never links a browser engine (C-3).
func lookBrowser(name string) (string, bool) {
	p, err := exec.LookPath(name)
	return p, err == nil
}
