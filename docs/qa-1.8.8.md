# v1.8.8 verification scope

Date: 2026-12-24. Status: **verified locally and published** as tag/release `v1.8.8` with 11 platform binaries plus `SHA256SUMS` (see the [release page](https://github.com/SeedHosein/nexuscode/releases/tag/v1.8.8)).

## Changes and acceptance scope

- **Immediate mid-run steering:** the engine accepts user text while a turn is active. A long-running tool executes in a goroutine while the main loop selects on completion and incoming steering; the message is emitted beside the pending operation with a note that the work is still in progress, and the model receives it without waiting for that tool to finish. Steering is wired in classic/fullscreen TUI turns, orchestrated subagent loops (`parent` guidance) and Company nodes.
- **Writable Company:** `Company.Steer(node, text)` and `Company.Broadcast(text)` deliver to active employees or resume finished nodes without entering read-only mode. The web workspace keeps a live company composer and destination selector (one node, root/CEO, or all active nodes); `POST /api/company/steer` accepts messages after a run completes and routes them to the root by default. The TUI Company view uses `i`/`m` for a selected employee and `b` to broadcast, including after completion.
- **Message attribution:** classic REPL, fullscreen TUI, Company TUI history/feed and web transcripts label `[user]`/`[you · steering]`, `[agent]`/`[subagent]`/`[agent · steering]`, `[tool]`, `[parent]`, and `[system]` lines with distinct styling. Browser rows carry `user`, `steering`, `assistant`, `tool`, `parent` or `system` classes and badges.
- **Expandable output:** `Ctrl+E` toggles the latest tool or subagent output overlay in fullscreen and Company TUI and closes back to the chat; `/output` (or `/details`) prints it in the classic REPL; `Ctrl+O` opens/closes the output panel in the web workspace, and `Esc` closes it. Web Company tool rows remain expanded across live polls.

## Test evidence gathered for this release

- `go test -race ./... -count=1` — all packages pass; includes `internal/engine/steer_test.go` (steering delivered while a slow tool is still running and beside the pending tool result), `internal/server/live_test.go` (`TestSteerRequiresLiveRun`, `TestLiveCompanyContinuesAfterRun`) and `internal/tui/steering_test.go` (classic labels and `/output`, fullscreen `Ctrl+E` toggle and steering/parent events, company attribution, inline typing and detail toggle).
- `go vet ./...` — clean.
- The embedded web workspace JavaScript passes `node --check` after extracting it from `internal/ui/webpage.go`.
- Browser checks with real Chromium via Playwright against intercepted API fixtures:
  - `internal/ui/workspace_browser_test.cjs` — existing offline workspace checks pass.
  - `internal/ui/live_browser_test.cjs` — starts a company, checks the live company composer remains available after `company_done`, renders attributed user/steer/reply/tool/parent rows, opens and closes the tool output with `Ctrl+O`/`Escape`, broadcasts a follow-up to `all` and verifies the `POST /api/company/steer` payload.
- Rendered TUI tests use deterministic frame assertions in `internal/tui` (`steering_test.go` and the existing layout/viewport suites).
- Published assets were verified after the release workflow: the Linux amd64 download matches its `SHA256SUMS` entry (`2c0fcf976f1b0a20a61419a6bfa5dd1302fb2b9d956333daa7f22c6de014c762`) and reports `nexuscode 1.8.8 (linux/amd64, go1.27.5)`.

## Limits and non-claims

- Engine/server/TUI tests use deterministic mock providers; no live provider credentials or network inference were used for this verification. A real multi-node company run with live models was not exercised.
- The browser suite intercepts `/api/*` fixtures; it verifies client rendering and requests, not live model inference, provider latency, or server persistence beyond the Go server tests.
- Windows and Darwin TUI targets are cross-compiled only; native console runtime, mouse capture with a real PTY, and platform clipboard behavior are not claimed.
- Browser company permission approval dialogs are not exposed; headless permission asks remain fail-closed by default. Steering messages do not override permission or read-only rules.
- TUI hint text truncates on very narrow terminals; the 28-column layout is covered by regression tests but long hints are not expected to fit in full.
