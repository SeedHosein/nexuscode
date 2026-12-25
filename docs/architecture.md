# nexuscode architecture

One static binary, standard library only (C-1), plugin-agnostic core (C-3). All model inference, MCP servers, LSP servers, plugin tools and browsers are external processes or endpoints orchestrated by the core.

## Package map

```
main.go + cmd_*.go            CLI dispatch (FR-13.1): run/ask/orchestrate/team,
                              agent/skill/mcp/plugin/market/auth/stats/worktree,
                              session/config/provider/model, undo/redo/snapshot,
                              serve/acp/tui/init/doctor/eval,
                              installui/uninstallui/ui/web/gui (four-UI model)
internal/
  app/                        shared runtime wiring used by every surface:
                              config load, stores, registries, credential store,
                              engine factory, redaction, stats/cost, workspace
                              bootstrap (.nexuscode vs .nexuscode.hiden), doctor
  ui/                         four-UI model: built-in tui + fullscreen tui;
                              optional web/GUI surfaces via installui|uninstallui
                              (state markers, editable SPA asset, desktop
                              launchers, Chromium --app window helpers)
  engine/                     agentic core loop (FR-1), tool-call protocol
                              parsing (balanced JSON), permission+hook gated
                              execution, system-prompt composition per mode/agent
                              (FR-2), auto-compaction with token-aware sizing
                              (FR-5), orchestration pipeline (FR-7)
  model/                      provider-neutral interface + adapters:
                              openai-compatible & anthropic-compatible with SSE
                              streaming, gemini, offline mock; key resolution,
                              retry/backoff, live model discovery (FR-4)
  tools/                      tool registry with draft-07-subset JSON-Schema
                              validation (FR-3.2): fs tools, bash (context-aware checks),
                              fetch, web_search, apply_patch, todo_write,
                              session/skill/agent/mcp/memory bridges
  permission/                 six-mode engine, op-scoped glob rules and
                              project approvals, protected paths (FR-8)
  session/                    durable JSON sessions + index.json, fork/tag/pin/
                              search/export/import, JSONL history journal (FR-6)
  undo/                       portable before/after snapshot store, undo/redo (FR-9.1)
  gitsnap/                    git-native snapshots: zlib+sha1 blob/tree/commit
                              objects under refs/nexuscode/auto (FR-9.2)
  agent/ skill/               markdown+frontmatter registries with shadowing,
                              inheritance (extends:), {{placeholder}} args (FR-10)
  hooks/                      lifecycle hooks: command (exit 2 blocks) + webhook,
                              8 event points (FR-16)
  mcp/                        JSON-RPC client: stdio + streamable-HTTP/HTTP+SSE,
                              OAuth 2.0 (bearer, client-credentials, auth-code
                              + PKCE), allowlists, spawn hardening (FR-11)
  plugin/                     plugin.json manifests, sha256 payloads, hub search/
                              install/pin/signing, executable plugin tools over
                              JSON-stdio, marketplace + tar/git sources with
                              zip-slip/tar-bomb guards (FR-12)
  server/                     HTTP API + SSE, Basic auth, CORS, SPA dashboard,
                              remote runner job queue (FR-15)
  acp/                        Agent Client Protocol over ndjson stdio (FR-15.3)
  tui/                        classic REPL with the slash suite (FR-14.1/14.2) and
                              fullscreen v2: alternate screen, sidebar panels,
                              menu overlay, raw mode via syscall (unix only) (FR-14.3)
  config/                     layered config (defaults → global → project →
                              $NEXUSCODE_CONFIG → env), typed SetKey (FR-17)
  telemetry/                  opt-in JSONL events + OTLP-style export, DO_NOT_TRACK (FR-19.1)
  eval/                       golden-session harness replaying mock-provider
                              fixtures against tool sequences (FR-20.2)
  pathmatch/ gitignore/ lsp/  shared glob dialect, gitignore engine, LSP stdio client
```

## Data flow of one agent turn

```
prompt ─▶ hooks(user_prompt) ─▶ engine loop (≤ max_steps):
  1. compaction view (summary + eras + recent ≤ 60 messages)
  2. request: byte-stable system prompt + history, Stop ["</tool>"]
  3. provider stream (SSE) ─▶ token events ─▶ transcript
  4. parse <tool>{…}</tool> (balanced JSON; malformed → parse_error result)
  5. per call: JSON-Schema validate → permission engine (mode/rules/protect)
     → hooks(pre_tool) → tool.Exec → hooks(post_tool, injectable context)
     → 24 KB-capped TOOL RESULTS message
  6. Eligible workspace writes/edits/patches also trigger: undo capture (before/after) and
     gitsnap commit under refs/nexuscode/auto. Do not rely on undo for external or sensitive changes.
  7. token usage accrues on the session; session JSON saved atomically each step
final answer ─▶ optional --json-schema validation with bounded retry
             ─▶ session_end hook ─▶ telemetry run_finished
```

## Protocols

- **Tool protocol** (model ↔ engine): `<tool>{"name","args"}</tool>` one per line; results as `TOOL RESULTS for <name>:` messages mapped to the user role for providers.
- **Plugin tool protocol**: `<bin> --nexus-tool`, JSON `{"name","args"}` on stdin, `{"ok","result"|"error"}` on stdout; lazy build from plugin sources.
- **Hooks**: JSON payload on stdin; exit 0 continue, exit 2 block, `post_tool` stdout injected as `HOOK CONTEXT`; webhooks 2xx continue, 403/409 block.
- **HTTP API**: `/api/run` streams engine events as `data: {…}` SSE frames (`token/tool_start/tool_end/step/phase/status/result`); every request builds a fresh engine.
- **ACP**: ndjson stdio `initialize/session/new/session/load/prompt` with streamed `session/update` chunks.
- **gitsnap objects**: `blob`/`tree`/`commit` zlib-deflated, sha1-addressed, git-sorting tree entries; verifiable with `git fsck --strict` and browsable with `git log refs/nexuscode/auto`.

## Extension boundaries (C-3, NFR-10)

Plugins/MCP/agents/skills/hooks are the only sanctioned extension points. The core never imports plugin-specific names; the flagship `agent-browser`-style capability ships entirely inside `plugins/` (hub payload), including its own browser management. Registries reload on access, so installed files take effect without restart.

## Testing layout

Dedicated suites per package (FR-20.1): `model` (SSE shapes, key resolution, failover), `engine` (loop, compaction, budgets, structured-output retry, tool protocol), `tools` (schema validation, fs tools, apply_patch, gitignore), `session` (store suite + journal), `permission` (mode matrix, rules, protected paths), `undo`, `gitsnap` (git fsck cross-validated), `plugin` (checksums, signing, tool protocol, zip-slip), `mcp` (stdio handshake, allowlists, hardened env), `hooks` (block/inject/webhook), `config` (hierarchy, SetKey hints), `app` (wiring, redaction, workspace, credentials), `eval` (fixture pass/fail), `server` (SSE, auth, CORS, dashboard). CI runs `gofmt`/`build`/`vet` in the tag-triggered release workflow; releases cross-compile 11 targets and publish SHA256SUMS on `v*` tags.
