// Package hooks implements lifecycle hooks (FR-16): command handlers (JSON
// payload on stdin, exit 2 blocks the action) and HTTP webhooks, at the
// points session_start, user_prompt, pre_tool, post_tool, session_end plus
// the v1.6 extensions on_error, on_compaction and on_approval.
package hooks

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"strings"
	"time"

	"github.com/SeedHosein/nexuscode/internal/config"
)

// Hooks is the configured handler set keyed by event name.
type Hooks map[string][]config.HookCfg

// Events enumerates the supported hook points.
var Events = []string{"session_start", "user_prompt", "pre_tool", "post_tool", "session_end", "on_error", "on_compaction", "on_approval"}

// For returns handlers registered for an event.
func (h Hooks) For(event string) []config.HookCfg {
	return h[event]
}

// Fire runs every handler for event. It returns injected context (post_tool
// stdout), whether the action is blocked and the blocking reason.
func (h Hooks) Fire(ctx context.Context, event string, payload map[string]any) (injected string, blocked bool, err error) {
	for _, hc := range h[event] {
		timeout := 10 * time.Second
		if hc.TimeoutMS > 0 {
			timeout = time.Duration(hc.TimeoutMS) * time.Millisecond
		}
		cctx, cancel := context.WithTimeout(ctx, timeout)
		if hc.Type == "webhook" || (hc.Type == "" && hc.URL != "") {
			out, blk, ferr := fireWebhook(cctx, hc, event, payload)
			cancel()
			if ferr != nil {
				return injected, false, ferr // hook errors degrade gracefully (FR-16.4)
			}
			if blk {
				return injected, true, fmt.Errorf("webhook blocked %s: %s", event, out)
			}
			if event == "post_tool" && strings.TrimSpace(out) != "" {
				injected = appendInjected(injected, out)
			}
			continue
		}
		out, blk, ferr := fireCommand(cctx, hc, event, payload)
		cancel()
		if ferr != nil {
			return injected, false, ferr
		}
		if blk {
			return injected, true, fmt.Errorf("hook blocked %s: %s", event, out)
		}
		if event == "post_tool" && strings.TrimSpace(out) != "" {
			injected = appendInjected(injected, out)
		}
	}
	return injected, false, nil
}

func appendInjected(cur, add string) string {
	if cur == "" {
		return strings.TrimSpace(add)
	}
	return cur + "\n" + strings.TrimSpace(add)
}

func fireCommand(ctx context.Context, hc config.HookCfg, event string, payload map[string]any) (string, bool, error) {
	b, _ := json.Marshal(payload)
	cmd := exec.CommandContext(ctx, "sh", "-c", hc.Command)
	cmd.Stdin = bytes.NewReader(b)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	runErr := cmd.Run()
	out := strings.TrimSpace(stdout.String())
	switch {
	case runErr == nil:
		return out, false, nil
	case ctx.Err() != nil:
		return "", false, fmt.Errorf("hook %s timed out after %dms (warn, not block)", event, hc.TimeoutMS)
	default:
		if ee, ok := runErr.(*exec.ExitError); ok && ee.ExitCode() == 2 {
			msg := strings.TrimSpace(stderr.String())
			if msg == "" {
				msg = out
			}
			return msg, true, nil
		}
		return out, false, fmt.Errorf("hook for %s failed: %v (warn, not block)", event, runErr)
	}
}

func fireWebhook(ctx context.Context, hc config.HookCfg, event string, payload map[string]any) (string, bool, error) {
	payload["event"] = event
	b, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, hc.URL, bytes.NewReader(b))
	if err != nil {
		return "", false, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", false, fmt.Errorf("webhook for %s failed: %v", event, err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 8192))
	switch {
	case resp.StatusCode >= 200 && resp.StatusCode < 300:
		return string(body), false, nil
	case resp.StatusCode == 403 || resp.StatusCode == 409:
		return strings.TrimSpace(string(body)), true, nil
	default:
		return "", false, fmt.Errorf("webhook for %s returned %d", event, resp.StatusCode)
	}
}
