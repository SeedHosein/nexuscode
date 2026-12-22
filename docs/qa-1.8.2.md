# v1.8.2 maintenance verification

Verified on Linux amd64, 2026-12-22, with Go 1.27.5 and Chromium 158. This is a development maintenance update; the latest published binary release remains v1.8.1 until a release is cut.

## Verification scope

The integrated follow-up was rebuilt and verified with uncached full tests,
the full race suite, vet and documentation validation. Command subprocess regressions
verify default-denied asks, explicit approval, read-only and configured deny
preservation, and SIGINT persistence/exit 130. Engine regressions cover policy
isolation, employee persona retention and joining workers before completion.
Native-terminal company history/graph/transcript views were exercised. The redesigned
dashboard passed 17 browser assertions using deterministic fixtures and responsive
checks at 320/375/640/768/1024/1280 pixels. Fresh captures also used the rebuilt
installed dashboard against the real local backend. No external-model inference
is implied by these checks.

## Executed checks

- `go build ./...`, `go test ./...`, `go test -race ./...`, `go vet ./...`, and `git diff --check`: passed after integrating the fixes.
- Focused company race suite: passed for 20 repetitions; server/session race suite: passed for five repetitions.
- Session regression creates 16,000 concurrent IDs. Company tests exercise isolated snapshots, serialized saves and immediate employee follow-ups. Server tests exercise job snapshots, routing/session persistence and authenticated CORS preflight behavior. Additional failing-first regressions cover concurrent explicit/continued shared sessions and Git-worktree continuation. Runner job lifecycles are deliberately serialized process-wide; this trades runner throughput for safe durable history updates and does not coordinate separate operating-system processes.
- Native agent-terminal executed classic and fullscreen interfaces at 110x34 and 55x20. Actual terminal-buffer screenshots were inspected; wrapping, footer spacing and sidebar resizing have regression tests.
- A real Chromium app window was launched under Xvfb. Baseline empty-prompt error loss was reproduced. The fixed dashboard was browser-tested against an isolated HTTP fixture: 14 behavioral assertions passed, covering plain-text names, HTTP/network/provider/stream errors, CRLF/final-frame parsing, cancellation, and disabled controls. Layout checks at 320/375/640/1024 pixels found no document overflow.
- Parent independently served the rebuilt v1.8.2 installed dashboard and confirmed the health version, persistent prompt label and whitespace validation in a browser.
- `python3 docs-site/validate.py`: 35 HTML pages, zero errors. Documentation browser checks covered navigation, company search, command-builder options/quoting, keyboard tabs and 390px layout.
- `python3 docs-site/check_downloads.py`: all 11 published v1.8.1 fallback assets returned HTTP 200. Development-version download names are intentionally not invented.

## Reproduction

Run the Go commands above, then follow `docs-site/MAINTAINING.md`. Install or refresh editable web/GUI assets with `nexuscode installui web gui` to receive the embedded dashboard changes. Interface checks require a real terminal/browser; the Go dashboard tests are static contract guards, not a browser runner.

## Limits

No live paid-model inference was claimed: provider behavior used deterministic test fixtures and explicit errors. Windows/macOS/native desktop integration was not exercised on those operating systems. Linux GUI testing used Xvfb and a scratch-only Chromium wrapper to permit execution as root; production browser sandbox flags were not changed. No exhaustive performance benchmark or full accessibility audit was performed. Passing these checks does not establish that every possible project defect has been eliminated.
