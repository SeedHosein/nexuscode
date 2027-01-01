# Company mode (FR-21, since v1.8.0)

Company mode lets agents organise a task as a recursive tree rather than a fixed
pipeline. A root agent can work directly, hire employees with their own routing,
review their reports and request fixes. Employees can do the same. Delegation
and review are model-driven: the tree is not a predetermined staffing plan or a
guarantee that work is correct.

## Quick start and entry points

Run these slash commands inside the classic REPL or fullscreen terminal UI:

```text
/company "inspect this project and propose a migration plan"
/company list
/company open
/company open <id>
/company
/tui company
```

- `/company "task"` starts a new run in the dedicated company surface.
- `/company list` lists this workspace's saved runs, newest first, with IDs,
  task summaries and agent counts. Its check mark means the run ended, not
  necessarily that it succeeded; inspect node errors and the final report.
- `/company open [id]` reopens a saved or interrupted run as a live, continuable
  company; omitting the ID opens the newest run. Bare `/company` and
  `/tui company` also open the newest run. Previous node chats are hydrated and
  every root or employee chat can receive follow-up work.
- The interactive root is the current agent selection, or `director` if none
  is selected. Current session settings supply the base engine configuration.
- The slash command accepts a task or history action, **not CLI flags**.
  `open` and `list` are history actions, not task examples.

For unattended execution, use the headless CLI from the project directory:

```sh
nexuscode company --max-parallel 2 --max-agents 8 --max-depth 2 "inspect the project and report risks"
nexuscode company --agent director --allow-provider openai --max-agents 4 --yes "implement the scoped change and verify it"
```

Use providers and models configured in your workspace. The second example
explicitly approves permission asks; review your policy before using it. Put
**all flags before the task**: parsing stops at the first positional argument,
so a flag after the task becomes task text, not a safety setting. The CLI prints
phase events, the tree, the final report and the saved history ID; it does not
open the interactive surface. An empty task prints usage and exits with status 2.

## CLI flags and defaults

### Company-specific controls

| Flag | Default | Effect |
| --- | --- | --- |
| `--max-parallel N` | `0` (unlimited) | Limit simultaneous working agents, not the number hired. Non-positive values are unlimited. |
| `--max-agents N` | effective `64` | Limit total nodes **including the root**. `0` or negative uses 64; `1` allows only the root. Completed and failed nodes still count. |
| `--max-depth N` | `0` (unlimited) | Bound delegation depth. Root is depth 0; `1` allows direct employees but no grandchildren. Non-positive values are unlimited. |
| `--allow-provider p1,p2` | empty (any) | Exact provider-name allowlist for employees at every depth, not the root. |
| `--allow-model m1,m2` | empty (any) | Exact model-name allowlist for employees at every depth, not the root; no glob or provider/model pair matching. |
| `--yes`, `-y` | `false` | Approve ordinary permission **asks** without a sidebar; does not override explicit denies, protected paths or read-only guards. |

Allowlist entries are comma-separated, trimmed and case-sensitive. Empty entries
are ignored. Leaving filters empty does not install providers or credentials;
normal routing configuration must still work. Caps are headless CLI controls;
the interactive launcher uses unlimited parallelism/depth, the default 64-node
cap and no employee routing filters. There is no in-surface cap editor.

### Shared run options that company uses

| Flag | Default / scope |
| --- | --- |
| `--agent NAME` | Root persona, `director` when omitted. Does not force employees to use that persona. |
| `--provider NAME`, `--model NAME` | Base/root routing from normal configuration when unset; `--model` accepts the normal provider/model shorthand. Employee routing is explicit at hire time. |
| `--mode NAME` | Base interaction mode from configuration when unset. Personas can override mode; `director` and `manager` use `agent`. This is not the permission mode. |
| `--permission MODE` | Configured permission mode when unset. Accepted modes: `default`, `acceptEdits`, `plan`, `auto`, `dontAsk`, `bypassPermissions`. |
| `--max-steps N`, `--max-turns N` | Base per-agent loop limit; shared parser defaults to 0 (normal config/engine resolution, engine fallback 25). If both are supplied their maximum is used. A persona's own positive step limit takes precedence in its node engine. Company node engines enforce a minimum limit of 100 loop steps so employees are not cut off at 10–25 steps. Not a company-wide turn quota. |
| `--effort low|medium|high` | Reasoning effort sent with node requests unless the node's agent sets its own; unset means the provider/config default. |
| `--max-cost USD`, `--max-requests N` | Default 0 (no such limit). Copied to node engines; counters are per engine, **not an aggregate company budget**. Estimated cost depends on configured pricing. |
| `--system-prompt TEXT`, `--system-prompt-file PATH` | Replace the normal composed prompt; unset by default. |
| `--append-system-prompt TEXT`, `--append-system-prompt-file PATH` | Append instructions; unset by default. Inline text wins over the matching file option. The company protocol is appended to node prompts. |
| `--json-schema SCHEMA` | Unset by default; normal engine final-output schema validation (inline JSON or `@file`), not a company JSON export option. |
| `--session ID`, `--continue`, `-c`, `--no-session` | Select/reuse or avoid persisting the **base session** using normal session plumbing; all unset/false by default. They do not resume a saved company graph or disable company JSON history. |

**Parser compatibility is not feature support.** Company also accepts the shared
`--json`, `--stream-json`, `--attach`, `--worktree` and `-w` flags, but its command
handler does not implement their run-command behaviors: output remains plain
text, attachment material is not added, and no worktree is created/switched.
Do not rely on them for structured company output or workspace isolation. There
are no `nexuscode company list`, `open`, `resume`, `--root-agent` or `--read-only`
company controls; use the documented slash history commands and supported
persona/mode/permission settings instead.

## Roles, tree and hiring policy

A possible organisation (illustration, not fixed output) is:

```text
director (root, depth 0)
├─ manager: implementation (depth 1)
│  ├─ lead-api: API change (depth 2)
│  │  └─ build: endpoint + handler (depth 3)
│  └─ test: verification (depth 2)
└─ supervisor: read-only audit (depth 1)
```

- **director** staffs the organisation, supervises employees and integrates the
  result. **manager** splits a scoped objective into workstreams and reports
  upward. **supervisor** is an `ask`-mode, read-only observer that audits results.
  Other available personas, including project-defined ones, can be hired.
- Delegation is recursive and open-ended: every node, including employees
  several levels deep, may hire zero or more employees of its own; a node with
  no employees does the work directly with its tools. There is no built-in
  one-layer limit. `--max-depth` and `--max-agents` are optional caps, and the
  root can also do the work alone.
- `hire` is an **agent tool**, not a slash command. It requires non-empty
  `name`, `task`, `agent`, `provider` and `model`. Each brief should name the
  goal, paths, expected artefact and verification. Missing provider/model is
  rejected, not silently inherited.
- Every hire is checked against the total-node cap, parent depth and employee
  allowlists. Rejection returns an explanation to the hiring agent so it can
  reroute or do the work itself; it does not automatically raise the cap.
- Unknown personas fall back to `build` (including an unknown company root).
  A non-empty typo is therefore not a reliable way to reject a hire. Check the
  recorded persona and routing in the graph/history. Persona tool allowlists
  can remove tools, so not every custom persona can necessarily delegate.
- The company protocol encourages delegation into two or more independent
  pieces when useful, but a single hire is allowed. Small jobs can stay in the
  root. Actual concurrency depends on the model's tool calls and provider.
- `hire` waits for the employee's report; the hiring agent reviews it. `talk`
  requires an employee `id` and `message`, and can address only the caller's
  **direct employees**. Guidance to a working/waiting employee is queued; a
  done/failed employee can be continued with retained chat context during the
  live run. This is not a resume mechanism for stopped nodes or saved history.

Each node has an isolated transcript but works in the **same project workspace**.
There is no automatic per-employee branch/worktree, file lock, merge or conflict
resolution. Give non-overlapping file ownership in the task and review the diff.
A manager's confidence or a `done` node is not independent verification.

## Capacity and permissions

In Company mode, `hire` no longer prompts for approval by default, including in `acceptEdits`. Explicit `company` rules for `ask` and `deny` still apply. Employee tool permissions are unchanged.

| Activity | Holds a parallel-work slot? |
| --- | --- |
| Provider generation | Yes |
| Ordinary tool execution (read, edit, shell, fetch, etc.) | Yes |
| Waiting for an interactive permission decision | Yes |
| Company coordination waiting for employees (`hire` / `talk`) | No |
| Waiting to acquire a free slot | No |

Thus `--max-parallel 1` still permits a manager to hire: waiting releases capacity
for its employee. A small parallel cap can make an unanswered permission ask
block other work. `working` status can include queueing for a slot; graph counts
are not a precise measurement of simultaneous provider calls.

Node engines preserve the base permission policy (allow/ask/deny rules and
protected paths), while keeping node callbacks/guards separate. Read-only base
settings remain inherited; a child's editable persona cannot remove them. An
employee's own read-only persona adds restrictions. `ask`, `planner` and
`architect` modes are read-only; shell/code execution as well as file mutations
is restricted by the engine's write-operation guards. A persona can override a
base mode, so use a documented read-only persona such as `supervisor` for a root
review and check the effective configuration rather than treating `--mode` as a
universal override.

- In `acceptEdits`, `auto` and `bypassPermissions`, recognized read-only local shell commands (`pwd`, `ls`, `cat`, `grep`, `find`, `head`, `tail`, `wc`, and simple pipelines or chains of them) run without a prompt when every resolved path operand stays inside the workspace. External paths, writes, redirects, globs, subshells, Docker and unclassified commands prompt by default unless a scoped rule applies. Read ask/deny rules also cover files below a directory scanned by recursive `grep`, `find` or `ls -R`. An allow rule that matches the whole command runs even an unclassified (opaque) command without a prompt; deny and ask rules, protected paths and outside-workspace checks still apply first. Otherwise opaque commands require one-time approval.
- Write exceptions require `bypassPermissions`, even with an allow rule. Full access asks before `write`, `edit` or `apply_patch` can change protected project metadata (`.nexuscode`, `.nexuscode.hiden`, `.git`, `AGENTS.md`), follow an existing symlink or target a destination outside the workspace. Outside the workspace, `read`, `list`, `glob` and `grep` prompt by default except in `dontAsk`, which denies the request. One-time prompts cannot be approved by `-y` (`--yes`). Explicit deny rules, configured `permissions.protect` paths and credential-file write blocks still apply.
- **Ordinary interactive asks:** the sidebar identifies agent, operation and target.
  **Always Allow** saves a fingerprint of the exact operation and target for this project under `nexuscode/approvals` in the user configuration directory. It stores no raw commands and does not grant access to the whole tool. An explicit `ask` overrides a saved approval.
- **Headless asks:** without `--yes`/`-y`, asks immediately resolve to denial;
  there is no stdin approval dialogue. With either flag, only ordinary asks are approved.
  Already-allowed operations do not need the flag; hard-denied operations never
  reach that callback. `--yes` is not `bypassPermissions`.
- **Denial escalation:** a rejected ask can notify the employee's parent with
  recent progress and request guidance through `talk`. The employee waits for
  guidance for up to 60 seconds, or until cancellation. There is no parent above
  the root. Hard policy denies do not necessarily travel through the ask path.
  Escalation is best-effort, not a guarantee against repeated requests.

These controls are not an OS sandbox. Choose a narrow permission policy, inspect
custom tools/MCP integrations and keep secrets out of the project/task material.

## Terminal surfaces and controls

For example, `nexuscode tui --max-steps 40` passes 40 to the engine for normal turns and when you start or reopen a Company run. Without the flag, the TUI uses the configured limit (default: 25). In Company mode each node engine enforces a floor of 100 loop steps (a custom agent’s own positive step limit still takes precedence).

The dedicated company surface opens on the permanent graph tab, with the root
chat available. Follow the tree to see which agent hired each employee. The
summary counts done, failed and stopped agents separately. On wide screens,
select a node to inspect its brief, report and any error alongside the tree.
Press Enter to open its chat. The header stays pinned while you scroll.
Errors appear in the chat, and messages retain their original agent attribution.
Statuses include pending, working, waiting, paused, done, failed and stopped. You can steer
a working node or continue a finished chat. The `talk` tool is for parent agents.

| Control | Action in the dedicated company surface |
| --- | --- |
| Up / Down | Select graph nodes, scroll chats or select permission rows in the focused sidebar. |
| Enter / graph click | Open the selected node’s chat. |
| `g` | Return to the graph. |
| Left / Right, `1`–`9` | Switch tabs or select one by position (graph first). |
| Ctrl+W / Backspace | Close the focused chat tab without stopping work. The graph stays open. |
| Ctrl+S / `v` | Split or merge panes. Narrow terminals show only the focused pane. |
| Ctrl+F / Tab | Switch panes when split, otherwise cycle tabs. From the sidebar, return to the previous pane. |
| `i` / `m`, `b` | Message the selected node or broadcast to active nodes. Press Enter to send; confirm a broadcast with `y`. |
| Ctrl+B / Ctrl+P | Focus the permission sidebar or hide it if focused. |
| Enter / `a`, `l`, `d` | In the sidebar, approve once, save an eligible approval, or deny. |
| Ctrl+E | Toggle the output viewer. Up / Down selects entries; PgUp / PgDn or Ctrl+U / Ctrl+D scroll the text. |
| Esc | Save a draft, close the viewer or return from the sidebar. In normal navigation, merge split panes or hide the sidebar. |
| Mouse | Click tabs, nodes or permission rows; use the wheel to scroll. |
| Ctrl+C | Stop the selected node and its descendants, not siblings. While composing, save the draft instead; in the viewer, close it. |
| Ctrl+Q / `q` | Confirm with `y` to quit and stop the whole company. Use Ctrl+Q while composing. |

Stop all fullscreen tasks, including detached ones, before using `/company "task"`
to enter the dedicated surface. Fullscreen loads the newest saved company when
no live run is available. Ctrl+G cycles main chat, graph and agent chats within
the session. Ctrl+T opens a new session tab.
The web/GUI dashboard can start, follow and steer company runs, continue a finished
company with follow-ups to the CEO/root or any employee, and toggle the latest
tool/subagent output with **Ctrl+O**. Saved company runs reopen as live,
continuable runs when followed from the workspace. Interactive permission asks
appear in a browser modal (Allow once, Always Allow when available, Deny) for ordinary
runs and Company employees; the modal posts to the guarded approval endpoint.
The Company view draws the run as a node-and-edge tree: director, team,
sub-team and further pod levels are laid out in depth columns with SVG connectors and child
ports, each card shows its status icon, role, tokens and model, and the header
counts nodes and statuses with a colour legend. Selecting a card highlights the
path to the director and opens that node's chat; arrow keys, Home and End move
between nodes. The stage is centred when it fits and scrolls inside its frame
when it does not, and the session header shows the company run id.

### Empty final responses

When a provider returns an empty final response, the engine retries once without streaming, then once with locally compressed context. If the reply is still empty, it tries the configured fallback providers in order until one answers. Recovery requests count toward `--max-requests` and estimated `--max-cost`. The engine does not retain provider reasoning text.

If recovery fails, select the `paused` Company node, press `i`, type a follow-up and press Enter. Check the workspace and tool results first: a resumed agent may repeat an action.

In `providers.<name>.recovery`, set `disabled` to `true` to turn off empty-response recovery. `low_effort: true` forces low reasoning effort on recovery retries only for OpenAI-compatible models that support it; outside recovery the effort comes from the agent, `--effort`/`/effort`, the provider/config `reasoning_effort` key, or the provider default when unset. `max_output_tokens` sets a ceiling for a retry after a `length` finish, not a default for every request. `context_chars` sets the character threshold for proactive local compression before sending a long request.

## Persistence, history and interruption

Runs are saved under the project root at `.nexuscode/company/<id>.json` as state
changes and at termination. Saved state includes the task, root, parallel setting,
employee routing filters, ordered node graph, briefs, routing, status, errors,
tokens, reports, per-node transcripts and interactive permission decisions/run
allowances. The saved state also records max-depth and max-agents, and reopened
runs inherit those caps. Treat these files as sensitive: prompts, tool results and
project content may be present. This is local history, not a remote audit service.

`/company open [id]` uses `ResumeCompany` to reopen the graph as a live company
rather than a read-only viewer. It hydrates each node's transcript from saved
messages, restarts nodes that were left working/waiting by an interrupted process,
and lets the root or any employee continue the conversation; stale unanswered
permission asks from the previous process are marked denied. It does not
automatically replay interrupted work. The surface renders saved user/assistant
messages while hiding system prompts and raw tool spans; inspect JSON for the
underlying stored transcript.

To stop one branch of a live Company run, select the node and use the subtree stop action. This requests cancellation for that node and its descendants, not its siblings. Use whole-run cancellation to stop all branches.

In headless mode, SIGINT cancels the run, prints the tree and
`company interrupted — history saved: <id>`, and exits **130**. Cancelled nodes
are marked stopped where cancellation is processed; partial reports/history
remain available. Terminal exit controls cancel rather than detach a live run.
Abrupt process termination, machine failure or filesystem errors cannot promise
a complete final snapshot. Saving is best-effort: the CLI's “history saved”
message is not a filesystem write-verification check.

## Troubleshooting and known limitations

| Symptom | Check / response |
| --- | --- |
| Caps or filters seem ignored | Put flags before the CLI task; do not paste them into `/company`. Filters exclude the root. Inspect recorded node routing. |
| “provider/model required” or “not allowed” | Supply explicit employee routing in the brief; check exact configured names and the CLI allowlists. Filters do not establish credentials. |
| Depth/agent cap reached | Root counts toward total; finished/failed nodes are not removed. Ask the agent to finish inline or start a new run with deliberate caps. |
| Wrong persona appears | Unknown names fall back to `build`; check persona availability and spelling. |
| Work appears stuck | Press Ctrl+B to check for asks; permission waits hold capacity. Check provider connectivity, node errors and the possible 60-second denial-guidance wait. |
| `--yes` still cannot edit/run commands | Mandatory consent is unavailable headlessly. Inspect explicit denies, protected paths, effective mode and inherited/persona read-only settings. Do not loosen policy just to suppress an error. |
| No saved runs / ID not found | Use the same project root; check `.nexuscode/company/`, file permissions and JSON validity. Listing skips unreadable/invalid entries. |
| “raw mode unavailable” | Run the interactive surface in a real TTY, or use `nexuscode company [flags] "task"` headlessly. |
| JSON output or attachments/worktree missing | Shared flags are parsed but those command-handler behaviors are not implemented for company; see CLI compatibility note. |
| Final report looks successful despite a child failure | Inspect every failed/stopped node and verify artefacts yourself. A successful CLI exit/report is not a guarantee that every employee or verification succeeded. |

Saved-run continuation is provided through `/company open [id]`, `ResumeCompany` and
the web workspace; automatic restart of interrupted work, a company-wide
spend/request budget, automatic rollback, interactive cap/filter editor and a
persistent browser permission sidebar are not. Browser approvals use a modal
instead of the TUI sidebar. Model-driven decomposition, review quality, retries
and repeated denied requests remain provider-dependent. Deterministic regressions
cover permission preservation and lifecycle/history behavior; they are not
exhaustive validation of arbitrary providers, operating systems or custom tools.

## Company vs orchestrator

| | `/orchestrate` | `/company` |
| --- | --- | --- |
| Shape | Planner → parallel wave → reviewer gate | Recursive, model-organised employee tree |
| Routing | Per-subtask routing from the plan | Explicit persona/provider/model for each hire, under employee filters |
| Follow-up | Reviewer-driven fix loop | Parent supervision through retained-context `talk` |
| Visibility | Phase/tool events | Graph, per-agent chats, split panes, permission sidebar and saved company history |
| Choose it for | A known fan-out task with a review gate | Work that may decompose into sub-projects during execution |

Company mode does not replace tests or human review. Start with a small tree,
restrict routing and permissions, assign clear ownership, then inspect reports
and verify the shared workspace before accepting the result.

## Implementation references

This guide follows `cmd_run.go` (`cmdCompany` / `parseRunFlags`),
`internal/engine/company*.go`, `internal/tui/company.go`,
`internal/tui/company_launch.go` and the `/company` dispatch in
`internal/tui/tui.go`. These are the source of truth for supported flags and
controls; a shared parser accepting a flag does not establish end-to-end support.
