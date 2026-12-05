package hooks

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/SeedHosein/nexuscode/internal/config"
)

func TestCommandHandlerBlocksOnExit2(t *testing.T) {
	h := Hooks{"pre_tool": []config.HookCfg{{Type: "command", Command: `grep -q block && exit 2 || exit 0`, TimeoutMS: 1000}}}
	_, blocked, _ := h.Fire(context.Background(), "pre_tool", map[string]any{"tool": "bash", "target": "block me"})
	if !blocked {
		t.Fatal("exit 2 must block the action (FR-16.1)")
	}
	_, blocked, _ = h.Fire(context.Background(), "pre_tool", map[string]any{"tool": "bash", "target": "safe"})
	if blocked {
		t.Fatal("exit 0 must continue")
	}
}

func TestPostToolStdoutInjectable(t *testing.T) {
	h := Hooks{"post_tool": []config.HookCfg{{Type: "command", Command: `echo "HOOK CONTEXT injected"`, TimeoutMS: 1000}}}
	out, blocked, err := h.Fire(context.Background(), "post_tool", map[string]any{"output": "tool output"})
	if err != nil || blocked {
		t.Fatalf("post_tool hook: %v %v", err, blocked)
	}
	if !strings.Contains(out, "injected") {
		t.Fatalf("stdout must be injectable as HOOK CONTEXT: %q", out)
	}
}

func TestFailingHookWarnsNotBlocks(t *testing.T) {
	h := Hooks{"user_prompt": []config.HookCfg{{Type: "command", Command: `exit 3`, TimeoutMS: 1000}}}
	_, blocked, err := h.Fire(context.Background(), "user_prompt", nil)
	if blocked {
		t.Fatal("exit codes other than 2 must not block")
	}
	if err == nil {
		t.Fatal("failing hook surfaces a warning error")
	}
}

func TestWebhook403Blocks(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload map[string]any
		if err := jsonDecode(r, &payload); err != nil || payload["event"] != "pre_tool" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusForbidden)
		w.Write([]byte("denied by policy"))
	}))
	defer srv.Close()
	h := Hooks{"pre_tool": []config.HookCfg{{Type: "webhook", URL: srv.URL, TimeoutMS: 2000}}}
	out, blocked, reason := h.Fire(context.Background(), "pre_tool", map[string]any{"tool": "bash"})
	if !blocked {
		t.Fatal("403 must block")
	}
	// the reason travels on the error return; webhook 403 body also lands in out
	if reason == nil || !(strings.Contains(reason.Error(), "denied by policy") || strings.Contains(out, "denied by policy")) {
		t.Fatalf("block reason missing: %v / %q", reason, out)
	}
}

func jsonDecode(r *http.Request, v any) error {
	return jsonDecodeHelper(r, v)
}
