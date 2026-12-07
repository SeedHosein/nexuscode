package tools

import (
	"context"
	"testing"
	"time"
)

// A cancelled context must kill the whole command group (sh + children) and
// unblock Wait, not leave orphaned children holding the output pipes.
func TestBashCancelPropagates(t *testing.T) {
	env := &Env{Root: t.TempDir()}
	bt := bashTool{env: env}
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(300 * time.Millisecond)
		cancel()
	}()
	start := time.Now()
	_, _ = bt.Exec(ctx, map[string]any{"command": "sleep 5 && echo done"}, nil)
	if el := time.Since(start); el > 2*time.Second {
		t.Fatalf("cancel did not propagate: command ran %v", el)
	}
}
