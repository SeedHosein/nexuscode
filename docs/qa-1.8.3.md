# v1.8.3 maintenance verification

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
installed dashboard against the real local backend. Those interface checks used
fixtures/local services; the separate live-provider checks below used real inference.

## Executed checks

- `go build ./...`, `go test ./...`, `go test -race ./...`, `go vet ./...`, and `git diff --check`: passed after integrating the fixes.
- Focused company race suite: passed for 20 repetitions; server/session race suite: passed for five repetitions.
- Session regression creates 16,000 concurrent IDs. Company tests exercise isolated snapshots, serialized saves and immediate employee follow-ups. Server tests exercise job snapshots, routing/session persistence and authenticated CORS preflight behavior. Additional failing-first regressions cover concurrent explicit/continued shared sessions and Git-worktree continuation. Runner job lifecycles are deliberately serialized process-wide; this trades runner throughput for safe durable history updates and does not coordinate separate operating-system processes.
- Native agent-terminal executed classic and fullscreen interfaces at 110x34 and 55x20. Actual terminal-buffer screenshots were inspected; wrapping, footer spacing and sidebar resizing have regression tests.
- A real Chromium app window was launched under Xvfb. Baseline empty-prompt error loss was reproduced. The fixed dashboard was browser-tested against an isolated HTTP fixture: 14 behavioral assertions passed, covering plain-text names, HTTP/network/provider/stream errors, CRLF/final-frame parsing, cancellation, and disabled controls. Layout checks at 320/375/640/1024 pixels found no document overflow.
- Parent independently served the rebuilt v1.8.3 installed dashboard and confirmed the health version, persistent prompt label and whitespace validation in a browser.
- `python3 docs-site/validate.py`: 35 HTML pages, zero errors. Documentation browser checks covered navigation, company search, command-builder options/quoting, keyboard tabs and 390px layout.
- `python3 docs-site/check_downloads.py`: all 11 published v1.8.1 fallback assets returned HTTP 200. Development-version download names are intentionally not invented.

## Live OmniRoute QA — 2026-12-22

Real inference through OmniRoute with model `omniroute-free` was exercised in
isolated, constrained tasks, separately from the deterministic checks above.
Private run artifacts were inspected; endpoint details, credentials and local
artifact paths are intentionally not published.

| Surface | Verified outcome | Qualification |
|---|---|---|
| Five built-in modes | 5/5 task checks passed; all exited zero within the harness limits. | Three read-only modes left files unchanged by voluntarily refusing edits. No denied write-tool call was attempted, so this is not a hard-denial probe. The two writable modes produced the expected edits. |
| Eleven built-in agents | 11/11 standalone persona task checks passed, including director and manager. | Standalone personas are not equivalent to company supervision. Initial JSON output had a non-JSON tip preamble, and all responses reported `mode=coder`; task success does not verify persona mode routing. |
| Company | 16/16 persisted-history checks passed for a director and one explore worker, including routing, worker result, transcripts, completion and configured limits. | The director emitted two hire calls despite an exactly-once instruction. One worker was created; the duplicate hire was rejected at the agent cap. This is a model-compliance deviation with observed cap enforcement, not an unqualified clean run. |
| Team and orchestrate | After the prompt-delivery fix, both tiny arithmetic tasks completed with reviewer approval. Orchestrate emitted a first-step message count of 1. | The original runs failed because worker prompts were absent from the transcript. The rerun verifies this narrow regression, not arbitrary orchestration workloads. |

The prompt-delivery defect was fixed by seeding the worker user message in the
session transcript before entering the orchestration subengine loop. The initial
live run had a first-step message count of 0 and workers asked for their task;
the corrected rerun returned the expected answers and approval.

### CLI follow-up regression verification

Follow-up CLI fixes passed the full build/test suite and focused race checks.
Deterministic regressions cover all eleven personas' resolved modes and write
guards, plus custom provider/model routing metadata. A real enforcement gap was
found: the orchestrator persona declared planner mode without its own read-only
flag. Resolving persona mode before constructing the read-only policy fixes
that gap. Session/JSON metadata now uses the resolved persona mode, provider and
model; the first-run tip goes to stderr, and `team --json` emits a structured
object with `session`, `result` and `tokens`. These are regression-tested fixes.
A post-fix live CLI rerun also parsed pristine JSON for an `orchestrator` run
reporting effective mode `planner`, and for a team run returning the requested
arithmetic answer. Both processes exited successfully.

Exit status alone was not used as an approval signal: `changes_requested` and
review exhaustion could exit zero. Request limits were configured, but planning
and review use separate completion paths and subengines have separate counters;
a global HTTP request cap was not independently instrumented. The company run
exercised only a two-node, depth-one graph with parallelism set to one; it was
not a stress test of arbitrary depth, parallelism or limits.

## Reproduction

Run the Go commands above, then follow `docs-site/MAINTAINING.md`. Install or refresh editable web/GUI assets with `nexuscode installui web gui` to receive the embedded dashboard changes. Interface checks require a real terminal/browser; the Go dashboard tests are static contract guards, not a browser runner.

## Limits

The live OmniRoute checks above used constrained tasks, not exhaustive provider or safety assurance; read-only refusals do not prove engine denial. Earlier interface/provider-error checks used deterministic fixtures. Windows/macOS/native desktop integration was not exercised on those operating systems. Linux GUI testing used Xvfb and a scratch-only Chromium wrapper to permit execution as root; production browser sandbox flags were not changed. No exhaustive performance benchmark or full accessibility audit was performed. Passing these checks does not establish that every possible project defect has been eliminated.
