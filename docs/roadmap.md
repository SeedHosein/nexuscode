# nexuscode roadmap

Current development version: **v1.8.7** (unreleased). Terminal updates add a dedicated fullscreen composer, adaptive selected menus and company split/focus rendering, plus stoppable stdin readers for surface transitions. The canonical lowercase n logo is shared by the offline web workspace and documentation. The shared web/GUI workspace adds session search, confirmed delete/compact actions, assistant copy, transcript JSON export and safe inline/fenced code display. Company history is available through read-only API endpoints for stored runs, graph nodes and messages; execution and approvals remain terminal-only. See [changelog](changelog.md) and [verification scope](qa-1.8.7.md).

## Shipped since v1.6

- v1.7: verified self-update, UI/plugin refresh, interrupt handling and official plugin store.
- v1.8: recursive company-mode orchestration and company UI; session reopening and terminal-width fixes.

## Shipped through v1.5 (implemented in this tree)

v1.0 — engine loop, tool protocol, five modes, providers with SSE, sessions, permission engine, six builtin agents, MCP stdio, orchestration pipeline, TUI/REPL, apply-worthy CLI set.
v1.1 — hooks (5 points), undo/redo, git-native snapshots (gitsnap), worktrees, streaming tool protocol, HTTP serve + SSE + ACP, MCP remote transports + OAuth, plugins with payload checksums, telemetry, credential store, `--json-schema`/`--stream-json`, system-prompt overrides, token-economical requests (60-message cap, 24 KB tool cap, 6 KB AGENTS.md).
v1.2 — fullscreen TUI v2 (sidebar, panels, menu, async model discovery), live `/models`, sessions index + `reindex` + import, history JSONL journal, auto-titles, two-directory workspace layout + first-run wizard, plugin `.origin` + `outdated`/`update`, `config set` with hints, stats.
v1.3 — empty-prompt/response handling, failover groundwork, proxy support in every outbound client, plugin marketplace hardening, SHA256SUMS release pipeline, provider `test`, doctor expansions.
v1.4 — full session management suite (search/export/tag/pin/verbose lists, partitioned cross-project visibility), `session reindex`, TUI command parity.
v1.5 — executable plugin tools over JSON-stdio with lazy builds and collision-safe naming, plugin lifecycle hooks (install/remove leave no trace), `plugin call` passthrough, flagship self-contained hub plugin concept (agent-browser pattern: own WebSocket/CDP client, a11y snapshots, one CLI dialect shared by binary/tool/`plugin call`).

## v1.6 (this tree implements the full spec; status of the proposed set)

| Area | Item | Status |
|---|---|---|
| Engine | FR-1.10 token-aware compaction sizing | implemented |
| Engine | FR-1.11 prompt-cache-friendly requests | implemented (byte-stable system prompt + catalog) |
| Engine | FR-1.12 request budget (`--max-cost`, `--max-requests`) | implemented |
| Tools | FR-3.6 `apply_patch` multi-file diff | implemented |
| Tools | FR-3.7 `web_search` (config-allowlisted backend) | implemented |
| Tools | FR-3.8 multimodal attachments | partial (`@file` path references; native content blocks planned) |
| Tools | FR-3.9 tool-output redaction | implemented |
| Providers | FR-4.6 failover chain | implemented |
| Providers | FR-4.7 per-stage model routing | implemented (plan/review/fix stages) |
| Context | FR-5.5 hierarchical compaction (era digests) | implemented |
| Context | FR-5.6 long-term MEMORY.md + memory tools | implemented |
| Context | FR-5.7 semantic code index (embeddings) | planned (needs embedding endpoint wiring) |
| Sessions | FR-6.7 `/rewind` by message | implemented |
| Sessions | FR-6.8 session sync push/pull | planned |
| Orchestration | FR-7.7 shared scratchpad | implemented |
| Orchestration | FR-7.8 dynamic replan (gap round) | implemented |
| Safety | FR-8.5 sandbox profiles (Seatbelt/Bubblewrap) | implemented |
| Safety | FR-8.6 secret-scanning pre-flight | implemented |
| Safety | FR-8.7 protected paths | implemented |
| Snapshots | FR-9.4 snapshot timeline | implemented |
| Agents/Skills | FR-10.6 `extends:` inheritance | implemented |
| Agents/Skills | FR-10.7 skill `{{args}}` | implemented |
| Modes | FR-2.5 custom markdown modes | implemented |
| CLI | FR-13.4 structured-output retry loop | implemented |
| TUI | FR-14.5 inline diff viewer | partial (colored diff events; per-hunk accept planned) |
| TUI | FR-14.6 task queue pane | planned |
| Server | FR-15.4 first-party dashboard | implemented (compiled-in SPA) |
| Server | FR-15.5 remote runner daemon | implemented (worktree per job + webhooks) |
| Hooks | FR-16.4 on_error / on_compaction / on_approval | implemented |
| Config | FR-17.4 schema-validated config | partial (typed SetKey + hints; embedded JSON Schema planned) |
| Workspace | FR-18.3 `init --template` | implemented |
| Cost | FR-19.3 pricing analytics | implemented (config `pricing` table) |
| Quality | FR-20.2 eval harness | implemented |
| Quality | FR-20.3 pricing/budget plumbing | implemented |
| Plugins | FR-12.8 ed25519 signing + version pinning | implemented |
| Plugins | FR-12.9 hub curation (categories/verified) | implemented |

## Remaining work

- FR-3.8 native multimodal content blocks (provider-shaped image parts).
- FR-5.7 local semantic index with cached embeddings (`.nexuscode.hiden/index/`).
- FR-6.8 team-shared session sync over a git remote branch with `.conflict` copies.
- FR-14.5 per-hunk accept/reject diff interaction in fullscreen mode.
- FR-17.4 embedded JSON Schema for the full config document.
