# Requirement reference coverage

Covered release: **v1.8.10** (published). See [current verification scope](qa-1.8.10.md) for the web/GUI Company graph, company continuation, browser approvals, TUI viewer, OmniRoute/DSML and platform limits; requirement-introduction versions remain historical.

Status legend: **implemented** (this tree, with tests where testable) · **partial** (core path works, remainder planned) · **planned** (specified, not in this build).

| FR | Requirement | Status | Where |
|---|---|---|---|
| FR-1.1 | agent loop up to max_steps, TOOL RESULTS feedback, final answer | implemented | `internal/engine/engine.go` (`loop`) |
| FR-1.2 | `<tool>{…}</tool>` single-line protocol, parse_error self-correction | implemented | `engine.go` (`parseToolCalls`, balanced JSON) |
| FR-1.3 | `Stop: ["</tool>"]` on every request | implemented | `engine.go` loop |
| FR-1.4 | token-economical requests (60 msgs, 24 KB tool cap, 6 KB AGENTS.md, depth-2/120 tree) | implemented | `compact.go` (`bounded`), `tools.OutCap`, `modes.go` |
| FR-1.5 | empty prompt rejected; empty response actionable error | implemented | `engine.go` |
| FR-1.6 | streaming when a UI listener is attached; typed events | implemented | `Event` types; TUI/serve/`--stream-json` |
| FR-1.7 | hook chain per run/call | implemented | `engine.go` + `internal/hooks` |
| FR-1.8 | write/edit trigger git snapshots when enabled | implemented | `app.NewEngine` PostSnapshot → `gitsnap` |
| FR-1.9 | token usage accumulated on session + telemetry | implemented | `engine.go`, `internal/telemetry` |
| FR-1.10 | token-aware compaction sizing | implemented | `compact.go` (`contextWindows`, `overBudget`) |
| FR-1.11 | prompt-cache-friendly requests | implemented | byte-stable system prompt + catalog; Anthropic `cache_control` (`prompt_cache: true`) with cache-read usage parsed |
| FR-1.12 | request budget | implemented | `--max-cost` / `--max-requests`, `estimateCost` |
| FR-2.1 | five built-in modes, invalid → coder | implemented | `modes.go` (`builtinModePrompts`, `ResolveMode`) |
| FR-2.2 | system prompt composition order | implemented | `modes.go` (`composeSystem`) |
| FR-2.3 | `--system-prompt(-file)` replace / append | implemented | `engine.Options` |
| FR-2.4 | AGENTS.md auto-injection (6 KB) | implemented | `composeSystem` workspace section |
| FR-2.5 | custom markdown modes shadowing built-ins | implemented | `.nexuscode/modes/*.md` |
| FR-3.1 | builtin tool set incl. lsp/todo_write/snapshot/session_list | implemented | `internal/tools` |
| FR-3.2 | Name/Schema/JSON-Schema validation/Op/Exec | implemented | `tools.go` (`Registry.Validate`) |
| FR-3.3 | gitignore-aware glob/grep/list with negation/anchoring/** | implemented | `internal/gitignore`, `fs.go` |
| FR-3.4 | catalog in every prompt; agent tool allowlists | implemented | `tools.Catalog`, `agent.Tools` filter |
| FR-3.5 | fetch honors proxies, size cap | implemented | `web.go` (default transport honors proxy env) |
| FR-3.6 | apply_patch multi-file unified diff | implemented | `patch.go` |
| FR-3.7 | web_search with allowlisted backend | implemented | `web.go` + `search.backend` config |
| FR-3.8 | multimodal attachments | implemented | `run --attach` (text inlined ≤8 KB, images/oversize as path references); TUI `@file` chips; native provider image blocks planned |
| FR-3.9 | tool-output redaction | implemented | `app/redact.go` |
| FR-4.1 | provider types + keyed `providers{}` | implemented | `model.Registry`, config defaults |
| FR-4.2 | key resolution env → `<NAME>_FILE` → store; never logged | implemented | `model.EnvResolver`, `app.resolveKey` |
| FR-4.3 | SSE streaming + retry/backoff + status events + usage | implemented | `model.go` adapters |
| FR-4.4 | live model discovery (shapes + models_url + keyless) | implemented | `model.Models`; TUI panels async |
| FR-4.5 | proxy env honored everywhere; doctor reports | implemented | default transport; `app.Doctor` |
| FR-4.6 | provider failover chain | implemented | `engine.callProvider` (`FallbackProviders`) |
| FR-4.7 | per-stage model routing | implemented | `OrchestratorOpts` plan/review/fix |
| FR-5.1 | auto-compaction (threshold, keep, phase event, errors never abort) | implemented | `compact.go` |
| FR-5.2 | summarization prompt requirements (<350 words) | implemented | `compact.go` (`runCompaction`) |
| FR-5.3 | compaction disable via config/env; 60-msg cap independent | implemented | `NEXUSCODE_DISABLE_AUTOCOMPACT`, `bounded` |
| FR-5.4 | full transcript on disk; compaction view-only | implemented | session JSON untouched; `transcriptView` |
| FR-5.5 | hierarchical compaction eras | implemented | `compactionCache.eras` |
| FR-5.6 | MEMORY.md + memory_add/list + prompt injection | implemented | `tools/extend.go`, workspace section, TUI `/memory [add <fact>]` |
| FR-5.7 | semantic code index | planned | needs embedding endpoint |
| FR-6.1 | durable JSON sessions in one shared store | implemented | `session.Store` |
| FR-6.2 | index.json powering stats/listings; reindex | implemented | `Store.indexUpdate/Reindex` |
| FR-6.3 | full session management suite incl. search/import | implemented | `session.go`, CLI `cmd_sessions.go` |
| FR-6.4 | auto-titles from first prompt (≤40 runes) | implemented | `session.AutoTitle` |
| FR-6.5 | JSONL journal ≤8,000 runes; /history | implemented | `session/history.go`, TUI |
| FR-6.6 | PartitionByRoot + "+ N other project(s)" row | implemented | `Store.OthersCount`, listings |
| FR-6.7 | /rewind by message with safety snapshot | implemented | `Store.Rewind` |
| FR-6.8 | session sync push/pull | planned | — |
| FR-7.1 | orchestrate pipeline with verdict gate + fix loop | implemented | `engine/orchestrate.go` |
| FR-7.2 | fixed `team` + single review | implemented | `Engine.Team` |
| FR-7.3 | OrchestrationProtocol/ReviewProtocol + balanced JSON | implemented | `modes.go`, `extractJSONObject` |
| FR-7.4 | per-subtask provider/model, isolated env, paths scope | implemented | `runSubtask`, `pathsScope` |
| FR-7.5 | phases tracked on session and exported | implemented | `PHASE …` messages |
| FR-7.6 | TUI `fix <instruction>` rounds | implemented | `Engine.FixRound` |
| FR-7.7 | shared scratchpad hand-off | implemented | `.nexuscode.hiden/scratch/` |
| FR-7.8 | dynamic replan (one gap round) | implemented | `Engine.detectGaps` |
| FR-8.1 | six permission modes + selection paths | implemented | `internal/permission` |
| FR-8.2 | glob rules last-match-wins; y/N; non-interactive deny | implemented | `rules`, `askOrDeny` |
| FR-8.3 | DENIED result to model, never crashes loop | implemented | `gatedExec` |
| FR-8.4 | base rules: no data destruction, no .env, minimal diffs | implemented | system prompt safety rules + `guardWrite` |
| FR-8.5 | OS sandbox profiles, doctor warning on unconfigured | implemented | `tools/shell.go` `sandboxPrefix` |
| FR-8.6 | secret-scanning pre-flight (redact/warn/off) | implemented | `app/redact.go` |
| FR-8.7 | protected paths hard-deny | implemented | `permission.Protect` |
| FR-9.1 | portable snapshots; undo/redo/snapshot/list | implemented | `internal/undo` |
| FR-9.2 | git-native snapshots under refs/nexuscode/auto | implemented | `internal/gitsnap` (fsck-validated) |
| FR-9.3 | worktree isolation (`worktree add/list/remove`, `--worktree`) | implemented | CLI worktree cmds, `resolveRoot` |
| FR-9.4 | snapshot timeline incl. git-native walk | implemented | `gitsnap.Timeline`, `snapshot timeline` |
| FR-10.1 | eight built-in agents | implemented | `agent.builtins` |
| FR-10.2 | markdown agents/skills (project/global, shadowing, resolution) | implemented | `agent`, `skill` registries |
| FR-10.3 | CLI + assistant-side registry tools; name validation | implemented | CLI cmds, `agent_add/skill_add/skill` |
| FR-10.4 | skill names injected into system prompt | implemented | `composeSystem` skills section |
| FR-10.5 | registries reload on access | implemented | fresh `List()` per call |
| FR-10.6 | agent `extends:` inheritance | implemented | `resolveExtends` |
| FR-10.7 | skill args `{{placeholder}}` | implemented | `skill.Fill` |
| FR-11.1 | MCP stdio: initialize/tools/list/tools/call/resources/list; manager | implemented | `internal/mcp` |
| FR-11.2 | remote streamable-HTTP / HTTP+SSE, interchangeable | implemented | `callHTTP` (JSON + SSE parse) |
| FR-11.3 | OAuth 2.0 (auth-code+PKCE, client-credentials, refresh, persistence) | implemented | `mcp.resolveToken` — stored refresh tokens renew access tokens; legacy plain-text token files still load |
| FR-11.4 | mcp_add/mcp_call tools + CLI | implemented | `tools/extend.go`, CLI |
| FR-11.5 | allowed_tools filter + spawn hardening | implemented | `Client.allowed`, `hardenedEnv` |
| FR-12.1 | plugin.json manifests extending registries on install | implemented | `plugin.Install` + `ExtendRegistries` |
| FR-12.2 | executable plugin tools (JSON-stdio, lazy build, collision-safe) | implemented | `toolWrapper`, `RegisterTools` |
| FR-12.3 | lifecycle hooks; remove leaves no trace; core plugin-agnostic | implemented | `Hooks` set, `Remove` |
| FR-12.4 | hub install by name, scopes, plugin commands incl. `plugin call` | implemented | `Manager.Search/Install/Call` |
| FR-12.5 | marketplace + local/tar.gz/git sources with guards | implemented | `InstallSource`, `extractTarGz` |
| FR-12.6 | provenance `.origin`, outdated, update | implemented | `Origin`, `Outdated`, `Update` |
| FR-12.7 | flagship agent-browser plugin pattern | implemented | `plugins/agent-browser` store payload (browser tool + skill + web-driver agent + `/browse` command, checksummed); core never references it |
| FR-12.8 | ed25519 signing, version pinning, min-core constraints | implemented | `verifyTrust`, `Locate(name@v)` |
| FR-12.9 | hub categories/verified/downloads + filters | implemented | `HubEntry`, `Search` filters |
| FR-12.10 | official store served from the GitHub repository when no local hub exists (branch/tag tarball, TTL cache, `NEXUSCODE_PLUGIN_STORE`/`NEXUSCODE_REPO`, exec bits preserved) | implemented | `plugin.Materialize`, `Manager.hubDirs` |
| FR-13.1 | command set + bare-prompt fallthrough | implemented | `main.go` |
| FR-13.2 | run flags incl. `--model m[/model]`, `--worktree`, `--no-session` | implemented | `cmd_run.go` |
| FR-13.3 | `--json` / `--stream-json` / `--json-schema` | implemented | `cmdRun`, engine validation |
| FR-13.4 | structured-output retry loop (default 2) | implemented | `engine.loop` validation branch |
| FR-13.5 | config show/path/set/init; SetKey hints | implemented | `cmd_registry.go`, `config.SetKey` |
| FR-13.6 | auth login/list/logout, provider test/models, stats, init, doctor | implemented | CLI |
| FR-14.1 | classic REPL: slash commands, @file, `!`, streaming, themes/NO_COLOR | implemented | `tui/tui.go` (spinner for non-streaming phases remains cosmetic-only) |
| FR-14.2 | slash command set (orchestrate/fix/copy/cost/export/fork/…) | implemented | `tui.slash` |
| FR-14.3 | fullscreen v2: status bar, sidebar panels, menu, async models | implemented | `tui/fullscreen.go` (unix raw mode; graceful fallback) |
| FR-14.4 | fullscreen command parity | implemented | same `slash` dispatcher |
| FR-14.5 | inline diff viewer | partial | diff surfaced in tool events; per-hunk accept planned |
| FR-14.6 | task queue pane | planned | — |
| FR-15.1 | HTTP route table incl. run SSE, compact, mcp, undo | implemented | `server/routes` |
| FR-15.2 | Basic auth + CORS; fresh engine per request | implemented | `guard`, `handleRun` |
| FR-15.3 | ACP ndjson stdio with session/update streaming | implemented | `internal/acp` |
| FR-15.4 | local web dashboard | implemented | `server/dashboard.go` (compiled-in) |
| FR-15.5 | remote runner daemon | implemented | jobs + per-job worktree + webhooks |
| FR-16.1 | hook points + command/webhook handlers, exit 2 blocks | implemented | `internal/hooks` |
| FR-16.2 | post_tool stdout injection; POST_TOOL BLOCKED | implemented | `gatedExec` |
| FR-16.3 | hooks config keyed by event; hooksFor gating | implemented | `Hooks.For` |
| FR-16.4 | extended points + timeout policy (warn not block) | implemented | on_error/on_compaction/on_approval, timeout_ms |
| FR-17.1 | config hierarchy + contributing files + malformed hints | implemented | `config.Load` |
| FR-17.2 | config sections + examples | implemented | `examples/config*.json` |
| FR-17.3 | credential store env → FILE → store | implemented | `app.AuthLogin` |
| FR-17.4 | schema-validated config | partial | typed SetKey + hints; embedded schema planned |
| FR-18.1 | two-directory layout, first-run creation, migration, gitignore ask | implemented | `app.EnsureWorkspace`, `migrateLegacy` |
| FR-18.2 | init wizard + AGENTS.md scaffolding; doctor | implemented | `ScaffoldAGENTS`, `app.Doctor` |
| FR-18.3 | init --template packs | implemented | hub `template:*` plugins |
| FR-19.1 | opt-in telemetry, DO_NOT_TRACK, flush on exit | implemented | `internal/telemetry` (package-level `FlushDefault` deferred in `main`) |
| FR-19.2 | stats 30-day report | implemented | `app.Stats` |
| FR-19.3 | pricing table + cost analytics | implemented | `pricing` config, `EstimateCost`, `/cost` |
| FR-20.1 | per-package test suites; CI gofmt/build/vet; 11-platform releases | implemented | package test suites; `.github/workflows/release.yml` |
| FR-20.2 | eval harness (fixtures → tool sequence/permission/final diffs) | implemented | `internal/eval` + `evals/` |
| FR-20.3 | pricing/budget plumbing shared by engine + stats | implemented | `estimateCost`, `EstimateCost` |

## FR-21 — Company mode

Recursive hire/talk orchestration, per-employee provider/model routing, permission escalation, saved company state and company graph/chat surfaces are implemented in `internal/engine/company.go`, `internal/tui/company.go` and `cmd_company.go`. Regression tests live in `internal/engine/company_test.go`; this is a source coverage map, not a claim that a particular test run passed. See [company guide](company.md).

## UI surfaces (product requirement, beyond the core FR set)

| Surface | Availability | Implementation |
|---|---|---|
| TUI (classic REPL) | built-in default | `internal/tui` (`nexuscode tui`) |
| Fullscreen TUI | built-in default | `internal/tui/fullscreen.go` (`nexuscode tui --fullscreen`, `/tui fullscreen`) |
| Web UI | optional — `installui web` / `uninstallui web` / `nexuscode web` | `internal/ui` (state markers under `.nexuscode/ui/`, editable SPA asset, desktop launcher) + `internal/server` (prefers the installed page) |
| GUI | optional — `installui gui` / `uninstallui gui` / `nexuscode gui` | `internal/ui/browser.go` (Chromium-family `--app` window, isolated profile under `.nexuscode.hiden/ui/gui-profile`, default-browser fallback, desktop launcher) |

State is plain JSON (C-6); uninstall removes assets, launchers and markers — no trace left. `nexuscode ui` prints the four-surface status.

Constraints: C-1 stdlib-only ✔ (module graph has zero third-party requires) · C-2 single static binary, `-trimpath -ldflags "-s -w"` ✔ · C-3 plugin-agnostic core ✔ · C-4 destructive actions gated ✔ · C-5 provider-neutral ✔ · C-6 plain-file persistence ✔ · C-7 user-language replies ✔ (docs/logs English).
