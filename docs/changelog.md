# Changelog

## v1.8.31 (2027-01-01)

- An explicit `allow` rule that matches the whole shell command now runs it without an approval prompt even when the shell analyzer cannot classify the command. Previously any command whose analysis was not provably stable was forced back into a prompt regardless of the allowlist, so ordinary work such as `pnpm -r typecheck && pnpm -r test`, chained `cd <dir> && …`, `node -e '…'`, `npx tsx --test …`, recursive `grep`, or scripts invoked through a wrapper kept asking for approval in Company workspaces even with `bash:**` allowed and `permission: auto`.
- The relaxation is limited to commands that already matched an allow rule in full. `deny` and `ask` rules, protected paths, writes, and reads above or outside the workspace are still evaluated first and still prompt or block exactly as before; the `bypassPermissions` mode keeps its existing safety checks unchanged.

## v1.8.30 (2026-12-31)

- Company agents no longer drop into raw DSML markup at high context (around 200k tokens). The DSML tool-call parser now recovers the malformed variants seen in real runs: single-bar or missing-leading-bar markers (`<DSML｜ …>`, `<DSML｜｜…>`), missing spaces, closing tags with attributes, inline JSON arguments (`name="args":{"path":…}` or `name="read","args":{…}}`), and tags truncated before `>`. If markup is still unreadable, the reply becomes a `parse_error` tool result with correction guidance and the model gets another step, instead of pinning DSML text as the final answer. Company node summaries and chat history also strip DSML/tool spans.
- Company node engines now enforce a minimum loop limit of 100 steps. Previously a node inherited the global `max_steps` (or the engine fallback of 25), so employees could stop after roughly 10–27 steps even when the run needed more work. An agent persona's own positive `max_steps` still takes precedence.

## v1.8.29 (2026-12-30)

- HTTP 400 responses from a provider are now retried with the same exponential backoff as 429 and 5xx (0.5s, 1s, 2s, …), for both OpenAI-compatible and Anthropic adapters. Some gateways (for example OmniRoute's `omniroute-free`) return `400 content-blocked` for otherwise valid requests; retrying lets a transient block recover without failing the run.
- Once retries for an HTTP 400 are exhausted, the error is treated as a transport failure so the configured `fallback_providers` chain runs instead of ending the turn. Other client errors (401, 403, 404, 422) still fail immediately without retries or failover.

## v1.8.28 (2026-12-29)

- In `acceptEdits` (as well as `auto` and `bypassPermissions`), the shell policy now actually analyzes recognized read-only local commands — `pwd`, `ls`, `cat`, `grep`, `find`, `head`, `tail`, `wc` and local `cd` — including their supported flags and simple pipelines or `&&`/`;` chains. If every resolved path operand stays inside the workspace and no read ask/deny rule applies, the command runs without a prompt. Paths outside the workspace, writes, redirects, globbing, subshells, unknown commands or flags, and Docker commands still ask; external reads can be allowed with a `read:` rule. Recursive `grep -r`, `find` and `ls -R` also respect read ask/deny rules aimed at files below the directory they scan. Unsupported syntax fails closed.
- `acceptEdits` now matches its intended behavior for inspection commands while keeping every mutating or unclassified shell call behind approval. Existing scoped `read:`, `bash:`, `ask` and `deny` rules still take precedence.

## v1.8.27 (2026-12-29)

- Failed provider calls (stream errors, transport errors, HTTP 429/5xx and malformed provider responses) are now retried instead of failing the run immediately. Delays grow exponentially between attempts: 0.5s, 1s, 2s, and so on. The default is 3 retries (4 attempts total); set `retries` in config or run `nexuscode config set retries N` to change it (`0` disables retries). Retries never repeat a streaming attempt that already emitted visible tokens, and non-transient errors such as invalid credentials are not retried.

## v1.8.26 (2026-12-29)

- Reasoning effort is now configurable instead of fixed at the provider default. Set it per run with `--effort low|medium|high` (alias `--reasoning-effort`), in the TUI with `/effort` (`/effort default` clears it), at the top level with `config set reasoning_effort low|medium|high`, per provider with `providers.<name>.reasoning_effort`, or per agent with `reasoning_effort` in the agent frontmatter. Precedence: agent persona, then `--effort`, then provider, then global; empty sends no `reasoning_effort` field. Parent agents, orchestrated subagents and Company nodes inherit the resolved effort. `recovery.low_effort` still forces low only on recovery retries.

## v1.8.25 (2026-12-27)

- When a provider returns an empty final response, the engine retries once without streaming, then once with locally compressed context. If the reply is still empty, it tries the configured fallback providers in order until one answers. Recovery requests count toward `--max-requests` and estimated `--max-cost`. The engine does not retain provider reasoning text.
- If recovery fails, select the `paused` Company node, press `i`, type a follow-up and press Enter. Check the workspace and tool results first: a resumed agent may repeat an action.

## v1.8.24 (2026-12-27)

- The TUI now forwards `--max-steps` to the engine for normal turns and when you start or reopen a Company run. Previously, the TUI silently used the configured limit (default: 25) even when you supplied the flag. Custom agents can still set their own limits.

## v1.8.23 (2026-12-26)

- The Company TUI shows agents in a tree and counts done, failed and stopped agents separately. On wide screens, an inspector shows the selected agent’s brief, report and any error.
- The chat header stays visible while you scroll. Errors appear in chat, and messages keep their original agent attribution.

## v1.8.22 (2026-12-26)

- In Company mode, `hire` no longer prompts for approval by default, including in `acceptEdits`. Explicit `company` rules for `ask` and `deny` still apply. Employee tool permissions are unchanged.

## v1.8.21 (2026-12-26)

- The official `agent-terminal` plugin for Linux amd64 provides the `terminal` tool, `agent-terminal` skill and `terminal-driver` agent. Use `nexuscode plugin install agent-terminal` and `nexuscode plugin remove agent-terminal`.
- Install hook errors fail installation. `agent-browser` installs its CLI and Chrome for Testing up front. Removal deletes private dependencies but preserves shared and pre-existing ones.

## v1.8.20 (unreleased)

- The orchestrator produces a structured plan. Each worker gets a self-contained brief and reports its work instead of returning another plan.
- Standalone code review inspects the code directly. The orchestrator’s team review weighs worker reports as evidence, not instructions, and returns a verdict.
- The team command runs fixed assignments in parallel without a planner or a mandatory review gate.

## v1.8.19 (unreleased)

- Shorten agent, tool, Company and skill instructions. Show available capabilities and final JSON requirements up front. Respect worker tool scopes and read-only roles.
- Apply planning and review model overrides independently. Summarize new history incrementally before the message limit drops context.

## v1.8.18 (2026-12-26)

- Set `permissions.disable_always` to ignore existing grants and disable saving new approvals without changing explicit rules.
- Wait for the resumed Company turn to finish saving before test cleanup.

## v1.8.17 (unreleased)

- In `auto` and `bypassPermissions`, recognized simple read-only local commands such as `pwd` can run without a prompt. External operations, Docker and unclassified commands prompt by default unless a scoped rule applies. Opaque commands require one-time approval.
- Use `permission_rules.allow`, `permission_rules.ask` and `permission_rules.deny` with operation and target pairs such as `read:src/**`, `write:src/**`, `bash:pwd`, `docker:docker ps`, `plugin:toolname` and `mcp:server/tool`. To allow a shell read outside the workspace, match the path with `read:/absolute/path/**`; a `bash:` rule alone is insufficient.
- **Always Allow** saves a fingerprint of the exact operation and target for this project under `nexuscode/approvals` in the user configuration directory. It stores no raw commands and does not grant access to the whole tool. An explicit `ask` overrides a saved approval.
- Write exceptions require `bypassPermissions`, even with an allow rule. Configured `permissions.protect` paths remain blocked.

## v1.8.16 (unreleased)

- Doctor now checks the same sandbox profiles and binaries as the shell executor and reports blocked execution instead of a direct fallback.

- Full access (`bypassPermissions`) asks once per request before `write`, `edit` or `apply_patch` can change protected project metadata (`.nexuscode`, `.nexuscode.hiden`, `.git`, `AGENTS.md`), follow an existing symlink or target a destination outside the workspace.
- Outside the workspace, `read`, `list`, `glob` and `grep` ask in every mode except `dontAsk`, which denies the request.
- These approvals cannot be remembered or supplied by `-y` (`--yes`). Explicit deny rules, configured `permissions.protect` paths and credential-file write blocks still apply.
- Unchanged from v1.8.15: every `bash`, plugin, MCP, `lsp`, `agent_add`, `skill_add` and `mcp_add` call requires fresh interactive consent, even in `auto` or `bypassPermissions`. Neither `-y` (`--yes`) nor “always” can approve these calls. Non-interactive runs deny them.
- The shell sandbox is OFF by default: approved commands run directly on the host. If enabled but unavailable, execution fails rather than silently falling back to direct execution. Permission checks do not provide OS confinement. Do not rely on undo for external or sensitive changes.
- [Verification scope](qa-1.8.16.md).

## v1.8.15 (2026-12-25)

- Every `bash`, plugin, MCP, `lsp`, `agent_add`, `skill_add` and `mcp_add` call requires fresh interactive consent, even in `auto` or `bypassPermissions`. Neither `-y` (`--yes`) nor “always” can approve these calls. Non-interactive runs deny them.
- Plan mode and read-only restrictions are hard limits: approval cannot enable writes or execution. `apply_patch` checks permissions for each file. Built-in file tools cannot write to project metadata: `.nexuscode`, `.nexuscode.hiden`, `.git` or `AGENTS.md`.
- These checks are not an OS sandbox. Approved commands can affect the host, including files outside the workspace. Enable only trusted hooks and run NexusCode in a dedicated low-privilege container.
- Shell commands inherit only selected environment variables. Output buffering is bounded. A requested but unavailable sandbox stops execution.
- [Linux QA results](qa-1.8.15.md).

## v1.8.14 (2026-12-25)

- Keep sessions running independently in background tabs. Use the keyboard or mouse to switch tabs and focus either pane in split view.
- Stop a selected Company node and its descendants without cancelling sibling branches.
- Reduce terminal flicker during live updates.
- Downloads remain at v1.8.13 pending publication. See the [QA checklist](qa-1.8.14.md).

## v1.8.13 (2026-12-25)

- Report configuration source provenance per configured provider, including environment, `_FILE`, credential store and missing-key outcomes; expose model and base-URL provenance without revealing values.
- Show the request destination origin (not a full URL) in human-readable CLI runs, classic and fullscreen terminals, and the shared web/GUI workspace; suppress provider HTTP error bodies to avoid surfacing potentially sensitive response content.
- Synchronize source documentation to v1.8.13. Published downloads remain v1.8.12 until release publication. See [verification scope](qa-1.8.13.md); planned checks are not recorded as completed.

## v1.8.12 (2026-12-25)

- Publish the terminal and config fixes below with the corrected documentation version check. The v1.8.11 tag did not produce binaries.

## v1.8.11 (2026-12-25)

- Scroll through all command and argument matches with ↑/↓. Tab accepts the selection. Classic shows four rows and fullscreen shows seven. Use terminal width for descriptions.
- With suggestions closed, Tab focuses the visible sidebar. Ctrl+B toggles it. Use ←/→ for panels, ↑/↓ for items, Enter for the displayed action and Esc to return to input. Show contextual hints once.
- Inspect file and environment origins with `nexuscode config sources` or `/config sources` in all four UIs.

## v1.8.10 (2026-12-25 — rebuilt Company graph for web and GUI)

- Rebuild the Company graph in the shared web/GUI workspace as a real node-and-edge tree, taking the TUI Company view as the design reference: Director, Team, Sub-team and Pod columns, an SVG connector layer with child port dots, node cards carrying status icon, role, tokens and model, a distinct root card, and a header with node/status counts.
- Make the graph usable as well as readable: selecting a card highlights its path to the director with glowing edges and opens that node's chat, node cards stay keyboard navigable (arrow keys, Home/End), the stage is centred when it fits and scrolls horizontally/vertically when it does not, and the session header shows the company run id instead of "No session selected".
- Verify the layout with deterministic layout tests (2-node and 4-node trees), script-level behavior assertions for status/meta/legend/stage geometry/selection, a real Chromium fixture render with 8 nodes checked for visible graph elements, and screenshots in the web and desktop GUI surfaces. Company execution and API semantics are unchanged.
- Synchronize application and documentation versions to v1.8.10. See [verification scope](qa-1.8.10.md).

## v1.8.9 (2026-12-24 — continuable companies, browser approvals and OmniRoute)

- Reopen saved or interrupted Company runs as live, continuable companies. Any root or employee can receive follow-up work, saved transcripts hydrate their chats, stale unanswered permission asks become denied, and the graph keeps its max-depth and max-agents caps. `/company open [id]`, the TUI and the web workspace share this resume path instead of a read-only history viewer.
- Add interactive browser permission approval for ordinary runs and Company employees: a modal offers Allow once, Always for this run and Deny, queued over SSE and posted to guarded `POST /api/permission` and `POST /api/company/permission` routes. Headless asks remain denied by default.
- Add a selectable per-pane output viewer to the TUI. The fullscreen and Company panes open their own latest tool or subagent output in place, cycle entries, scroll long output with PgUp/PgDn, and restore the previous pane on close; narrow terminals switch to a compact rendering with guarded minimum sizes.
- Connect OpenAI-compatible providers that emit raw DSML tool markup by parsing DSML invocation/parameter blocks alongside the existing tool protocol, stripping markup from streamed chats, and composing tool-aware systems for orchestrator subtasks.
- Synchronize application and documentation versions to v1.8.9. OmniRoute with `omniroute-free` was exercised across the CLI modes, all bundled agents, team, orchestrate and company flows, plus a real Chromium check of the permission modal and TUI pty checks at narrow widths. See [verification scope](qa-1.8.9.md).

## v1.8.8 (2026-12-24 — mid-run steering, writable companies and attributed output)

- Add immediate mid-run user steering across classic and fullscreen TUI chat, orchestration subagents and Company employees. Messages are drained while a tool call is still running, emitted beside the pending operation with a note that work is still in progress, and never wait for a long tool to finish. Company supports steering a selected node or broadcasting to every active node in TUI and web.
- Keep company runs writable after completion in the web workspace and TUI: the composer, graph selection and `POST /api/company/steer` continue a finished company (defaulting to the root/CEO) instead of locking the conversation read-only.
- Attribute messages consistently in every UI: user, user steering, agent, subagent, tool and parent/manager lines carry distinct labels in the classic REPL, fullscreen TUI, Company view and web workspace.
- Add expandable output: `Ctrl+E` toggles the latest tool or subagent output overlay in fullscreen and Company TUI, `/output` expands it in the classic REPL, and `Ctrl+O` toggles the output panel in the web workspace. Closing the overlay restores the normal chat.
- Synchronize application and documentation versions to v1.8.8, publish the 11 verified platform binaries and promote those downloads, and add [verification scope](qa-1.8.8.md). Coverage uses deterministic providers and browser API fixtures; live provider credentials, Windows/macOS TUI runtime and browser permission dialogs are not claimed.

## v1.8.7 (2026-12-23 — published terminal design and shared branding)

- Share one canonical lowercase **n** vector across the installed offline web/GUI workspace, documentation headers and favicons. The 64×64 mark has centered geometry and equal four-unit margins; generated raster assets do not require network fonts or a CDN.
- Refresh the classic terminal banner with session/model context and compact command hints. Fullscreen separates identity, transcript, status and composer; long input keeps its editing tail visible, completions remain above the composer, and adaptive menus keep the selected action visible through resize.
- Give company history quieter headers, separate task/status/hint rows, selected-node graph scrolling and adaptive split chats: narrow terminals show the focused pane and restore side-by-side layout when widened.
- Stop and join each fullscreen/company input reader on exit so a retired surface cannot consume the next surface's keystrokes. Linux native-terminal transition checks exercise classic → company → classic; Windows and Darwin are cross-compiled only, not runtime verified.
- Synchronize current application and documentation stamps to v1.8.7. Promote published downloads to verified v1.8.7 binaries and retain historical notes behind the homepage's closed Show more disclosure. See [verification scope and limitations](qa-1.8.7.md).

## v1.8.6 (2026-12-23 — published workspace refinement)

- Search saved sessions by name or ID; confirm deletion and compaction before sending requests. Add assistant-response copy with clipboard fallback, transcript-only JSON export, and text-safe inline/fenced code display (not a full Markdown renderer).
- Move resource tabs into the sidebar; give long model IDs a single-column inspector, clearer permission help, responsive panel dismissal and existing local appearance personalization.
- Add read-only company history APIs for stored runs, graph nodes and user/assistant/tool messages, plus projected workspace provider/model/permission metadata without credentials. Company execution and permission approval are not exposed through these endpoints.
- Confine session file operations to the session store, validate IDs and reject escaping symlinks; coordinate HTTP session transactions with runner jobs to prevent lost turns and deletion resurrection within one process. Different sessions are serialized too; separate processes are not coordinated.
- Advance current source/docs stamps to v1.8.6; retain historical notes and pinned v1.8.4 downloads. See [verification scope](qa-1.8.6.md); browser API fixtures are not real-provider or server integration tests.

## v1.8.5 (2026-12-23 — unreleased conversational workspace)

- Replace the shared web/GUI task panel with a conversational workspace: project/session sidebar, saved-session continuation, streamed assistant messages and collapsible tool activity, and Stop with partial-output preservation.
- Add a run inspector for agent, mode, permission, provider/model and maximum-step overrides; agent/skill/tool/health tabs; responsive panels, keyboard shortcuts, and local theme/density/accent preferences. Skills remain listed resources, not a new invocation endpoint.
- Company mode remains CLI/TUI-only: no web company endpoints or approval dialogs; headless permission asks are denied. No live-provider or Windows/macOS testing is claimed. See [verification scope](qa-1.8.5.md).
- Synchronize source and documentation stamps to v1.8.5; keep published binary downloads pinned to v1.8.4.

- Show only the latest Version changes card on the homepage by default; use the keyboard-accessible Show more / Show less disclosure to browse older releases, including without JavaScript.

## v1.8.4 (2026-12-23 — published release-gate repair)

- Restore the missing final newline in `internal/ui/webpage.go`; the exact release formatting gate previously failed before compilation. Embedded dashboard content is unchanged.
- Synchronize current application and documentation versions, including authored shared-shell content templates; preserve historical QA; after successful release publication, promote homepage downloads to verified v1.8.4 assets.
- Add `bash scripts/check-release.sh v1.8.4` for formatting, tag/source/docs agreement, generated drift, build, vet and internal tests. Remove the ineffective `main.version` linker override; runtime version comes from `app.Version`.
- Use a new v1.8.4 tag on the corrected commit; do not force-move historical v1.8.2/v1.8.3 tags. See [local verification and limitations](qa-1.8.4.md).

## v1.8.3 (unreleased maintenance update)

- Expand the Company mode guides with source-checked launch/history commands, flag defaults and shared-parser limitations, recursive hiring/routing rules, caps, permission/read-only behavior, terminal controls, persistence, interrupts and troubleshooting. Clarify that saved history is read-only, workers share a workspace, and per-engine request/cost limits are not a company-wide budget.

- Refresh homepage feature cards and company-mode documentation routes; improve responsive download cards/table and distinguish v1.8.3 source from the latest verified published binaries (v1.8.1 at the 23 December check; v1.8.2/v1.8.3 release APIs returned 404). All eleven platform asset URLs returned HTTP 200.

- Make headless company permission asks fail closed by default; `--yes`/`-y` approves asks only. Deterministic command/engine regressions verify explicit-deny and read-only preservation; live mode refusals alone do not exercise engine denial.
- Seed orchestration workers' user prompts in their session transcripts before entering the subengine loop. Real OmniRoute team/orchestrate reruns completed tiny tasks with reviewer approval after the original prompt-delivery failures.
- Resolve persona mode before applying read-only policy, closing the orchestrator/planner write-policy gap; use resolved persona mode/provider/model in session and JSON metadata. Deterministic tests cover all eleven persona modes/write guards and custom routing metadata.
- Keep first-run tips and legacy-session migration notices on stderr so upgrades preserve pristine `--json` stdout; regression tests cover both legacy session layouts. Emit structured `team --json` output (`session`, `result`, `tokens`). CLI fixes passed build/full tests and focused race checks, with a post-fix live CLI rerun confirming pristine JSON and effective persona mode.
- Record December 22 real OmniRoute (`omniroute-free`) QA: 5/5 mode tasks, 11/11 standalone agent tasks and 16/16 company history checks passed. The duplicate company hire was rejected at the agent cap; read-only modes voluntarily refused edits. See [verification scope and limitations](qa-1.8.3.md); these constrained runs are not exhaustive assurance.
- Handle headless company SIGINT by cancelling, saving stopped state, printing the history ID and exiting with status 130.
- Open the latest saved history with `/tui company`; render full user/assistant company transcripts while hiding system prompts and raw tool spans.
- Automatically load the newest saved company in fullscreen; Ctrl+T cycles main chat, graph and agent chats. Fullscreen tool/user summaries remain abbreviated.
- Redesign the shared web/GUI dashboard around a task-first main run panel with mint styling, a sidebar and collapsible health details. Company visualization is not available in the web/GUI.
- Add the MIT license, copyright 2026 SeedHosein.
- Fix races in company-mode employee execution and saved state.
- Allocate session IDs safely under concurrent creation.
- Fix remote runner state races and provider/model routing. Runner jobs serialize session lifecycles to preserve shared histories; continuation resolves against the original project before entering a Git worktree.
- Handle CORS preflight requests before Basic authentication.
- Remove the unsupported `--open` argument from GUI desktop launchers.
- Harden dashboard HTML rendering and error reporting; improve keyboard accessibility, labels and mobile layouts.
- Fix fullscreen word wrapping and wide-character measurement, prevent footer collisions, and collapse the sidebar automatically on narrow terminals.
- Validate documentation links and current-version synchronization before GitHub Pages deployment.
- Repair documentation download links, navigation/search, CLI reference and examples, command-builder quoting and current-version stamps.

This entry describes the coordinated maintenance fixes, not a test-run report. Run the repository tests and `python3 docs-site/validate.py` to validate your checkout. Historical release notes remain in the website's Version changes section.