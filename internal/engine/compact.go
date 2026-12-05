package engine

// Auto-compaction (FR-5): token-aware threshold sizing against the active
// model's context window (FR-1.10), summarize-older + keep-recent verbatim,
// hierarchical re-summarization tiers (FR-5.5), full transcript untouched.

import (
	"context"
	"fmt"
	"strings"

	"github.com/SeedHosein/nexuscode/internal/model"
)

// contextWindows holds known context windows (tokens) for FR-1.10 sizing;
// unknown models fall back to the char heuristic.
var contextWindows = map[string]int{
	"gpt-4o": 128000, "gpt-4o-mini": 128000, "gpt-4.1": 1000000,
	"claude-sonnet-4-5": 200000, "claude-opus-4-1": 200000, "claude-3-5-haiku": 200000,
	"gemini-2.0-flash": 1000000, "gemini-1.5-pro": 2000000, "deepseek-chat": 64000,
}

func windowFor(modelName string) int {
	if w, ok := contextWindows[modelName]; ok {
		return w
	}
	for k, w := range contextWindows {
		if strings.Contains(modelName, k) {
			return w
		}
	}
	return 0
}

const charsPerToken = 4

type compactionState struct {
	summary      string   // rolling digest of compacted older messages
	eras         []string // per-era appendix list (FR-5.5)
	summarizedTo int      // number of session messages folded into the digest
}

// transcriptView returns the request-time transcript: rolling CONTEXT SUMMARY
// digest + era appendix + verbatim recent messages. The session on disk keeps
// the full transcript (FR-5.4).
func (e *Engine) transcriptView(currentPrompt string, validationErrs []string) []model.Message {
	msgs := e.opts.Session.Messages
	if !e.opts.Compaction.Enabled {
		return bounded(msgs)
	}
	keep := e.opts.Compaction.KeepRecent
	if len(msgs) <= keep+2 {
		return bounded(msgs)
	}
	if e.overBudget(msgs) {
		e.runCompaction(msgs[:len(msgs)-keep])
	}
	if e.compactionCache == nil || e.compactionCache.summarizedTo == 0 {
		return bounded(msgs)
	}
	var view []model.Message
	digest := e.compactionCache.summary
	if len(e.compactionCache.eras) > 0 {
		digest += "\n\n# Appendix — earlier eras\n" + strings.Join(eraLines(e.compactionCache.eras), "\n")
	}
	view = append(view, model.Message{Role: "user", Content: "CONTEXT SUMMARY (older messages compacted; full transcript remains on disk):\n\n" + digest})
	view = append(view, msgs[e.compactionCache.summarizedTo:]...)
	return bounded(view)
}

func eraLines(eras []string) []string {
	out := make([]string, len(eras))
	for i, e := range eras {
		out[i] = fmt.Sprintf("[era %d] %s", i+1, e)
	}
	return out
}

// overBudget decides compaction: token-aware when the window is known
// (75% headroom), otherwise the configured char threshold.
func (e *Engine) overBudget(msgs []model.Message) bool {
	total := 0
	for _, m := range msgs {
		total += len(m.Content)
	}
	if w := windowFor(e.Model); w > 0 {
		estimated := total / charsPerToken
		if estimated > w*3/4 {
			return true
		}
	}
	return total > e.opts.Compaction.ThresholdChars
}

// runCompaction summarizes older messages via the provider; errors never
// abort the run (FR-5.1).
func (e *Engine) runCompaction(older []model.Message) {
	var b strings.Builder
	for _, m := range older {
		fmt.Fprintf(&b, "%s: %s\n", m.Role, truncate(m.Content, 1200))
	}
	prompt := `Summarize the transcript below for an AI coding agent. You MUST preserve:
- the original task,
- decisions made so far,
- files created or modified, WITH their paths,
- errors hit and how they were fixed,
- the current next step.
Keep it under 350 words. Transcript:
` + b.String()

	provider := e.Provider
	if len(e.opts.Fallbacks) > 0 {
		if fb, err := e.opts.Reg.Build(e.opts.Fallbacks[0]); err == nil {
			provider = fb
		}
	}
	resp, err := provider.Complete(context.Background(), model.Request{
		System:    "You compress coding-agent transcripts into dense, factual digests.",
		Messages:  []model.Message{{Role: "user", Content: prompt}},
		MaxTokens: 800,
	}, nil)
	if err != nil || strings.TrimSpace(resp.Content) == "" {
		return // compaction errors degrade gracefully
	}
	if e.compactionCache == nil {
		e.compactionCache = &compactionState{}
	}
	// hierarchical tiering (FR-5.5): when a digest already exists, fold it
	// into an era instead of losing detail in a single pass.
	if e.compactionCache.summarizedTo > 0 {
		era := fmt.Sprintf("%s (covered messages 1–%d)", e.compactionCache.summary, e.compactionCache.summarizedTo)
		e.compactionCache.eras = append(e.compactionCache.eras, era)
	}
	e.compactionCache.summary = strings.TrimSpace(resp.Content)
	e.compactionCache.summarizedTo = len(older)
	e.emit(Event{Type: "phase", Content: fmt.Sprintf("auto-compaction: %d summarized, %d kept", len(older), len(e.opts.Session.Messages)-len(older))})
	e.opts.Hooks.Fire(context.Background(), "on_compaction", map[string]any{"summarized": len(older)})
}

// bounded caps request history to the last 60 messages (FR-1.4).
func bounded(msgs []model.Message) []model.Message {
	if len(msgs) > 60 {
		return append([]model.Message{{Role: "user", Content: "[older messages omitted: " + itoa(len(msgs)-60) + "]"}}, msgs[len(msgs)-60:]...)
	}
	return msgs
}

// CompactNow forces a compaction pass and returns the summarized count
// (POST /api/compact).
func (e *Engine) CompactNow() int {
	msgs := e.opts.Session.Messages
	keep := e.opts.Compaction.KeepRecent
	if len(msgs) <= keep+2 {
		return 0
	}
	e.runCompaction(msgs[:len(msgs)-keep])
	if e.compactionCache != nil {
		return e.compactionCache.summarizedTo
	}
	return 0
}
