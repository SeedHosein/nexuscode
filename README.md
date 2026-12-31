# nexuscode

**nexuscode** is a portable, single-binary, plugin-extensible AI coding agent that runs in the terminal and behind headless protocol surfaces. One static Go binary embeds the engine, tools, registries and TUI; all model inference, MCP servers, LSP servers, plugin tools and browsers are external processes or endpoints the binary orchestrates. The core is dependency-free and plugin-agnostic: any optional capability lives inside a plugin and disappears when the plugin is removed.

Current source: **v1.8.30** — Company mode no longer drops into raw DSML markup at high context: malformed or single-bar DSML tool calls are recovered, and unreadable markup becomes a retriable parse error instead of the final answer. Company node engines also enforce a floor of 100 steps so employees are not cut off at the configured 10–25 step limit. [Download v1.8.30](https://github.com/SeedHosein/nexuscode/releases/tag/v1.8.30). See [changes](docs/changelog.md) and [QA report](docs/qa-1.8.30.md).

[Documentation](https://seedhosein.github.io/nexuscode/) · [Command reference](https://seedhosein.github.io/nexuscode/docs/cli/commands.html) · [Releases and downloads](https://github.com/SeedHosein/nexuscode/releases) · [MIT license](LICENSE)

## Install

Installers download published release binaries. They check prerequisites and print installation/PATH guidance. Downloads are checked against the release `SHA256SUMS`; the POSIX installer currently warns and continues if the checksum file or a SHA-256 tool is unavailable. For a verified POSIX install, ensure `sha256sum` or `shasum` is available and confirm the installer reports `checksum verified`.

```sh
# macOS / Linux / FreeBSD / OpenBSD
curl -fsSL https://raw.githubusercontent.com/SeedHosein/nexuscode/main/install.sh | sh

# Windows 10+ CMD (pure cmd.exe: curl.exe + certutil.exe)
curl -fsSL https://raw.githubusercontent.com/SeedHosein/nexuscode/main/install.cmd -o install.cmd && install.cmd

# Windows 10+ PowerShell (separate .ps1 installer)
curl.exe -fsSL https://raw.githubusercontent.com/SeedHosein/nexuscode/main/install.ps1 -o install.ps1; powershell -NoProfile -ExecutionPolicy Bypass -File install.ps1
```

Optional UI surfaces install the binary first, then register the UI (`nexuscode installui <kind>`):

| Script | What it does |
|---|---|
| [install-web.sh](install-web.sh) / [install-web.cmd](install-web.cmd) / [install-web.ps1](install-web.ps1) | base install + `installui web` → launch with `nexuscode web` |
| [install-gui.sh](install-gui.sh) / [install-gui.cmd](install-gui.cmd) / [install-gui.ps1](install-gui.ps1) | base install + `installui gui` → launch with `nexuscode gui` |
| [install-all.sh](install-all.sh) / [install-all.cmd](install-all.cmd) / [install-all.ps1](install-all.ps1) | base install + both web and GUI |

Prerequisites: POSIX `sh` + `curl`/`wget` (macOS/Linux scripts); on Windows `install.cmd` is pure cmd.exe (`curl.exe` + `certutil.exe`, both built into Windows 10 1803+) and `install.ps1` is pure PowerShell — everything else is checked at runtime. Overrides: `NEXUSCODE_VERSION` (pin a tag), `NEXUSCODE_INSTALL_DIR` / `--dir` (default `~/.local/bin` on unix, `%LOCALAPPDATA%\Programs\nexuscode` on Windows), and `NEXUSCODE_REPO`. Build from source instead: `go build -trimpath -ldflags "-s -w" -o nexuscode .` (Go ≥ 1.27, no third-party modules). Every external command, slash command and per-UI shortcut is documented in the in-repo command guide (`docs-site/docs/cli/commands.html`, served live at https://seedhosein.github.io/nexuscode/docs/cli/commands.html).

## Update

One command moves the whole installation to the latest release — binary, UI surfaces and hub plugins move together:

```sh
nexuscode update            # confirm, download, verify SHA256, replace, refresh
nexuscode update --check    # report only
nexuscode update --yes      # non-interactive (scripts, CI)
nexuscode update --force    # reinstall the current version
```

`nexuscode update` verifies the downloaded binary against the release `SHA256SUMS` and replaces it atomically (the running process keeps its image; restart REPL sessions afterwards). Because the web/GUI dashboards are assets embedded in the binary, an update re-writes every installed UI surface (`installui web|gui`) so the dashboards match the new version, and updates outdated hub plugins with a registered origin through their lifecycle hooks. Sessions, history, memories and project configs are never touched. The latest tag is resolved through the release redirect, so the updater works even when the GitHub API is rate-limited; `NEXUSCODE_REPO` overrides the repository. Ctrl+C during an agent run only stops the current turn (whole process group, transcript kept) — at an idle input the first press arms a 4-second exit window and a second press confirms.

## Highlights

- **Agentic engine** (FR-1): provider-neutral `<tool>{…}</tool>` text protocol, JSON-Schema validated arguments, hook chain, token accounting, prompt-cache-stable system prompt (+ Anthropic `cache_control` with cache-hit usage), request budgets.
- **Five modes + agents + skills** (FR-2/10): planner/agent/architect/coder/ask, 11 built-in agents, markdown-defined agents/skills/modes with shadowing, inheritance and `{{placeholder}}` skill args.
- **Tool subsystem** (FR-3): bash, read/write/edit, gitignore-aware glob/grep/list, fetch, web_search, LSP bridge, todo_write, apply_patch (multi-file unified diff), memory, plugin/MCP bridges, `--attach` file attachments.
- **Providers** (FR-4): openai, anthropic, gemini, openai/anthropic-compatible, offline mock — SSE streaming, retry/backoff, live model discovery, failover chains, proxy env support, key resolution env → `<NAME>_FILE` → credential store.
- **Context management** (FR-5): auto-compaction with token-aware sizing against the model context window, hierarchical era digests, durable MEMORY.md, history capped at 60 messages, full transcript always on disk.
- **Sessions** (FR-6): durable JSON store with index.json, fork/tag/pin/search/export/import/reindex, per-session JSONL journal, `/rewind`.
- **Orchestration** (FR-7): plan → 1–8 parallel subagents (isolated tool environments, per-subtask provider/model, path-scoped writes) → mandatory reviewer verdict gate → fix loop; fixed `team` runs; dynamic replan; shared scratchpad.
- **Safety** (FR-8): six permission modes, operation-scoped glob rules, protected paths, OS sandbox profiles (Seatbelt/Bubblewrap), secret redaction, deny-by-ask in non-interactive runs.
- **Snapshots** (FR-9): portable before/after snapshots powering undo/redo, and git-native snapshots — real blob/tree/commit objects written with stdlib zlib+sha1 under `refs/nexuscode/auto`.
- **Extensions** (FR-11/12): MCP client (stdio + remote HTTP/SSE, OAuth 2.0 incl. PKCE + refresh grants, allowlists, spawn hardening), plugin hubs with sha256-verified manifests, ed25519 signing/pinning, executable plugin tools over JSON-stdio, self-contained lifecycle (install/remove hooks leave no trace); the official store lives in this repository's `plugins/` dir and is fetched over the network by standalone binaries, so `plugin install agent-browser` installs the CLI and Chrome for Testing together for browser automation (open → snapshot with refs → click/type/fill → screenshot).
- **Surfaces** (FR-13/14/15): four UIs (below), full CLI, HTTP API with SSE + Basic auth/CORS + first-party dashboard + remote runner, ACP over ndjson stdio, headless `--json` / `--stream-json` / `--json-schema`.
- **Ops** (FR-16–20): lifecycle hooks (8 points), layered config with typed `set` and hints, opt-in telemetry honoring `DO_NOT_TRACK` (flushed on every exit path), stats + cost analytics, doctor, first-run wizard, golden-session eval harness, 11-platform release pipeline.

## Tool permissions and host safety

In `acceptEdits`, `auto` and `bypassPermissions`, recognized read-only local shell commands (`pwd`, `ls`, `cat`, `grep`, `find`, `head`, `tail`, `wc`, and simple pipelines or chains of them) run without a prompt when every resolved path operand stays inside the workspace. External paths, writes, redirects, globs, subshells, Docker and unclassified commands prompt by default unless a scoped rule applies. Read ask/deny rules also cover files below a directory scanned by recursive `grep`, `find` or `ls -R`. Opaque commands require one-time approval.

Use `permission_rules.allow`, `permission_rules.ask` and `permission_rules.deny` with operation and target pairs such as `read:src/**`, `write:src/**`, `bash:pwd`, `docker:docker ps`, `plugin:toolname` and `mcp:server/tool`. To allow a shell read outside the workspace, match the path with `read:/absolute/path/**`; a `bash:` rule alone is insufficient.

**Always Allow** saves a fingerprint of the exact operation and target for this project under `nexuscode/approvals` in the user configuration directory. It stores no raw commands and does not grant access to the whole tool. An explicit `ask` overrides a saved approval.

Write exceptions require `bypassPermissions`, even with an allow rule. Full access asks before `write`, `edit` or `apply_patch` can change protected project metadata (`.nexuscode`, `.nexuscode.hiden`, `.git`, `AGENTS.md`), follow an existing symlink or target a destination outside the workspace.

Outside the workspace, `read`, `list`, `glob` and `grep` prompt by default except in `dontAsk`, which denies the request. One-time prompts cannot be approved by `-y` (`--yes`). Explicit deny rules, configured `permissions.protect` paths and credential-file write blocks still apply.

Plan mode and read-only restrictions are hard limits: approval cannot enable writes or execution. `apply_patch` checks permissions for each file.

The shell sandbox is OFF by default: approved commands run directly on the host. If enabled but unavailable, execution fails rather than silently falling back to direct execution. Permission checks do not provide OS confinement. Do not rely on undo for external or sensitive changes. Enable only trusted hooks and use a dedicated low-privilege container.

## Four UI surfaces

Two are built-in defaults; two are optional surfaces that install and uninstall cleanly:

| # | Surface | Availability | Launch |
|---|---|---|---|
| 1 | **TUI** (classic REPL) | built-in default | `nexuscode` / `nexuscode tui` |
| 2 | **Fullscreen TUI** | built-in default | `nexuscode tui --fullscreen` or `/tui fullscreen` |
| 3 | **Web** (HTTP API + SSE + dashboard) | `nexuscode installui web` | `nexuscode web` (opens your browser) |
| 4 | **GUI** (native app window + desktop launcher) | `nexuscode installui gui` | `nexuscode gui` (Chromium-family `--app` frame, isolated profile) |

`nexuscode ui` shows the status; `nexuscode uninstallui web|gui` removes assets, launchers and state markers — a self-contained UI leaves no trace. Installing the web UI writes an editable SPA copy to `.nexuscode/ui/web/index.html`; `serve` prefers it over the embedded page.

The shared web/GUI conversational workspace opens and continues saved sessions, streams assistant replies with collapsible tool details, and provides a run inspector for persona, mode, permission, provider/model and step overrides. Resource tabs list agents, skills, tools and health; skills have no separate invocation endpoint. Theme, density and accent preferences are saved locally; prompts and run settings are not. Enter sends, Shift+Enter inserts a newline, and Stop/Escape cancels while keeping partial output. Company runs can be started, watched on a live graph and steered from the same workspace (single node or all active nodes); completed runs stay open for follow-up messages instead of becoming read-only. Mid-run messages from the user are delivered immediately with the still-running operations noted; `Ctrl+O` opens/closes the latest tool or subagent output. Permission approval dialogs are not exposed in the browser; headless permission asks are denied. TUI chat and company transcripts label user, agent, subagent, tool, parent and system lines distinctly.

The GUI app window requires a Chromium-family browser (Chrome, Edge or Chromium); without one it falls back to your default browser. Both web and GUI bind to `127.0.0.1` by default; `--no-browser` runs without opening a window.

## Company mode

Company mode builds a recursive team rather than a single orchestrated wave: a director hires employees, employees can hire their own teams, and parents supervise through `hire` and `talk`. Each employee can use a different persona, provider and model under user-defined filters.

```sh
# Headless company run: flags must precede the task
nexuscode company --max-parallel 4 --max-agents 16 --max-depth 3 "implement the project plan"
```

In the interactive TUI, `/company "task"` opens the live org graph, per-agent chats and permission sidebar. While running, `i`/`m` sends a message to the selected employee and `b` broadcasts to active nodes; finished companies stay writable for follow-ups. `Ctrl+E` opens/closes the latest tool or subagent output in the fullscreen and company views (`/output` in the classic REPL). `/company list` lists saved runs and `/company open [id]` resumes a saved run. `/tui company` opens the newest run. In fullscreen, `Ctrl+G` cycles chat and Company views, `Ctrl+T` opens a session tab, `Ctrl+W` detaches it without stopping work, and `Ctrl+R` reopens it. Runs persist under `.nexuscode/company/`. Use `--allow-provider` and `--allow-model` to constrain employee routing; `--max-parallel` defaults to unlimited and the default total-agent cap is 64. **Headless permission asks fail closed by default**; `--yes`/`-y` approves ordinary asks only, never mandatory consent or hard denials. SIGINT stops the headless run, saves stopped state, prints the history ID and exits with status 130. See the [company guide](docs/company.md) for supervision, limits and the comparison with `orchestrate`.

## Quickstart

```bash
# build (Go ≥ 1.27, standard library only)
go build -trimpath -ldflags "-s -w" -o nexuscode .

# interactive TUI (built-in default)
./nexuscode

# one-shot run against the offline mock provider
./nexuscode run --provider mock "create hello.txt with a greeting"

# structured output + file attachments
./nexuscode run --json-schema '{"type":"object","properties":{"title":{"type":"string"}}}' \
  "return a JSON object with a title"
./nexuscode run --attach notes.md,screenshot.png "review these"

# multi-agent orchestration with the reviewer gate
./nexuscode orchestrate --reviewer review "refactor the auth module"

# optional UI surfaces
./nexuscode installui web gui
./nexuscode web            # browser UI on a free port
./nexuscode gui            # native app window + backend

# Agent Client Protocol for editor integrations
./nexuscode acp

# plugins from the official GitHub store (also: search / list / info / update / remove)
./nexuscode plugin install agent-terminal         # Linux amd64: terminal tool, agent-terminal skill, terminal-driver agent
./nexuscode plugin remove agent-terminal          # removes private dependencies, not shared or pre-existing tools
./nexuscode plugin install agent-browser          # real browser for the agent — fully self-provisioning:
                                                  #   the CLI and its Chrome for Testing download into the
                                                  #   plugin's own .runtime (scoped HOME), no global install;
                                                  #   plugin remove deletes every downloaded byte
./nexuscode plugin call agent-browser browser open example.com
./nexuscode plugin list

# write your own plugin or publish to the store — full guide in docs/plugins.md
# (manifest, JSON-stdio tools, /commands, agents, skills, hooks, checksums,
#  signing, hub index format, isolated-runtime pattern, publishing checklist)
```

A minimal project config (`.nexuscode/config.json`):

```json
{
  "provider": "openai",
  "providers": {
    "openai": { "type": "openai", "model": "gpt-4o-mini", "api_key_env": "OPENAI_API_KEY" }
  },
  "permission": "default",
  "git_snapshots": true
}
```

See [examples/config.full.json](examples/config.full.json) for every section (MCP servers, hooks, LSP, hubs, pricing, sandbox, …).

## Workspace layout

| Directory | Purpose | Committed |
|---|---|---|
| `.nexuscode/` | portable: config.json, agents/, skills/, modes/, plugins/ | yes |
| `.nexuscode.hiden/` | machine-local: snapshots/, history/, scratch/ | no (gitignored) |
| `~/.config/nexuscode/` | global agents/skills/plugins + config.json | — |
| `~/.local/share/nexuscode/` | sessions store, index.json, credentials, telemetry | — |

## Verification status

The [v1.8.3 QA report](docs/qa-1.8.3.md) records December 22 live OmniRoute
(`omniroute-free`) checks: 5/5 mode tasks, 11/11 standalone agent tasks, and
16/16 company history checks passed. The company director attempted a duplicate
hire, which the agent cap rejected. After fixing missing worker prompts, team
and orchestrate reruns received reviewer approval. These were small constrained
runs, not exhaustive assurance: read-only modes voluntarily refused edits, and
JSON-output/persona-mode fixes have deterministic regression coverage but await
a post-fix live CLI rerun. All 11 v1.8.13 downloads matched SHA256SUMS; the downloaded Linux amd64 binary reports `1.8.13`. See the [v1.8.13 verification scope](docs/qa-1.8.13.md).

See [v1.8.30 QA](docs/qa-1.8.30.md).

## Development

```bash
go build ./...               # build all packages
go test ./...                # CLI and package test suites
go test -race ./...          # race checks (requires CGO and a C compiler)
go vet ./... && gofmt -l .
python3 docs-site/validate.py # offline docs links, navigation, versions
./nexuscode eval run evals    # golden-session regression harness
./nexuscode doctor            # config / connectivity / proxy / plugin report
```

Docs: [docs/architecture.md](docs/architecture.md) · [docs/roadmap.md](docs/roadmap.md) · [docs/reference-coverage.md](docs/reference-coverage.md)

Module: `github.com/SeedHosein/nexuscode` — standard library only. Release binaries use `CGO_ENABLED=0`; the release workflow cross-compiles 11 OS/architecture targets. Browser, sandbox and desktop integration depend on the host platform.

## License

[MIT](LICENSE) — Copyright (c) 2026 SeedHosein. External providers, browsers, servers and other separately obtained components remain subject to their own terms and licenses.