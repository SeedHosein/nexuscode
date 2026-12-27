# QA — 1.8.25 (Linux amd64)

Recovery from empty final responses (adaptive recovery).

## What changed

- **Diagnosis from real evidence, not heuristics.** `model.Response` now carries
  `FinishReason` (normalized allowlist), `HasReasoning`, `HasToolCalls` and
  `Incomplete`; stream parsers flag malformed data frames so a damaged stream is
  never treated as a complete reply. Raw provider reasoning text and native tool
  calls are never surfaced as executable content (the `<tool>` text protocol is
  the only path that reaches the tool parser).
- **Adaptive retries.** On an unusable empty final response the engine:
  1. retries without streaming (with optional `reasoning_effort: low` and a
     raised `max_tokens` ceiling after a `length` finish);
  2. retries with a locally compressed context digest (no model call);
  3. tries the configured fallback providers in order until one answers, then
     pauses instead of destroying progress.
- **Budgets hold.** Recovery requests count toward `--max-requests` and
  estimated `--max-cost`; budget exhaustion aborts rather than retrying.
- **Company pause/resume.** A node that cannot recover is marked `paused` with
  its transcript persisted; reopening the company and pressing `i` on the node
  resumes it with a fresh engine (budget counters do not carry over). Resumed
  nodes build a fresh (valid) per-node session ID.
- **Transport failover kept independent.** Connection-level failures still fail
  over to fallback providers regardless of the new recovery policy.

## Tests run (github.com/SeedHosein/nexuscode)

- `go build ./...` — ok
- `go vet ./...` — clean
- `go test ./... -count=1` — all packages ok
- `go test -race ./... -count=1` — all packages ok
- New: `TestAdaptiveRecovery` (10 modes: long, length, budget, cost, disabled,
  filter, partial, fallback, paused, proactive), `TestTransportFailoverUsesFallbackChain`,
  `TestMalformedStreamFrameIsIncomplete`, and the layer tests for metadata,
  reasoning effort and JSON.

## TUI verification (native agent-terminal, fixture provider)

Deterministic OpenAI-compatible loopback server returning consecutive blank
responses, run through the real fullscreen TUI:

- Company correctly shows `paused 1`; reopening the saved company still shows it
  paused; no "checkpoint failed" warning is emitted.
- Pressing `i` + follow-up resumes the node and completes with `RECOVERY_OK`.
- Request sequence observed: `SSE "" → JSON "" → JSON ""` (paused), then
  `SSE "RECOVERY_OK"` after resume — exactly the recovery path, once.

## Scope limits

- Live provider confidence is unchanged from earlier releases; runtime was
  exercised against the deterministic fixture and the Go unit/race suites, not
  `omniroute-free` or other live backends.
- Windows/macOS/other-platform binaries are built and checksum-verified but not
  run here.
