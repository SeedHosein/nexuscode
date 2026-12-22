# Company mode (FR-21, since v1.8.0)

Company mode is nexuscode's recursive multi-agent hierarchy: one root agent
takes the task, hires its own employees, every employee can hire employees of
its own, and the work divides itself down the tree until it is fully done.
The user watches the whole thing as a live graph, opens any agent's chat,
answers permission requests in a sidebar, and caps how many agents run at
once. This document explains the model, the controls and — importantly — how
company mode differs from the orchestrator.

## 1. The model

- **Everyone can manage.** Every agent in the company has the `hire` and
  `talk` tools. Small work is done inline with the normal tools; anything
  that splits naturally into two or more pieces gets delegated. There is no
  fixed depth: a director can hire a manager, the manager hires builders,
  a builder hires a reviewer — until the work is fully divided
  (`--max-depth` and `--max-agents` are optional safety caps).
- **Per-employee routing.** `hire` requires the hiring agent to pick, per
  employee: a persona (`agent`), a `provider` and a `model`. All three must
  be non-empty; omitted routing is rejected rather than inherited from the
  persona or parent. Planner/architect-style work can go to a read-only
  persona on a strong model while mechanical work goes to a coder persona
  on a fast one.
- **User filters.** The user can restrict what employees may use:
  CLI flags `--allow-provider p1,p2` and `--allow-model m1,m2`. These apply
  to employees, not the root. The REPL `/company` command accepts a task or
  history action only; it does not parse these flags.
  A hire request naming a provider or model outside the filter is rejected
  with the allowed list in the error text, so the agent reroutes itself.
- **Supervision.** `hire` blocks until the employee's whole subtree finishes
  and returns the final report to the hiring agent. The parent reads it
  critically; if the work is wrong or unverified it continues the employee's
  chat with `talk` (the employee keeps its full context) and asks for concrete
  fixes. Employees that are still mid-turn receive the message queued into
  their transcript and read it on their next turn.
- **Denial escalation.** When the user denies a permission request, three
  things happen: the employee's tool call returns "denied by the user"; the
  parent is notified with what the employee has done so far and what it
  wanted to run; and the parent can queue guidance into the employee's chat
  before it resumes (the guidance wait times out after 60 seconds). The parent reacts
  while it waits for its team — waiting parents are not counted as running.

## 2. Parallel capacity (the slot limiter)

`--max-parallel N` caps how many agents are **running** at once (0 or unset =
unlimited). The semantics are precise:

| Activity | Counts as running? |
| --- | --- |
| Generating tokens with the provider (LLM call) | yes |
| Executing a tool: command, file read/write, fetch … | yes |
| Waiting for the user's permission decision | yes |
| Waiting for employees to finish (`hire`/`talk` wait) | **no** |
| Waiting for a free slot | **no** |

Internally `engine.Slots` is a counting semaphore acquired around provider
calls and tool executions; the company coordination tools implement
`SlotSkipper` so a manager blocked on its team releases its slot and its
employees can use the capacity.

## 3. Surfaces

- **Company surface** (`/company "task"` from the REPL or fullscreen;
  `/company` with no task opens the newest saved run read-only):
  an alternate-screen UI with
  - a **graph tab** (permanent, not closable) showing the whole org tree with
    live status icons, routing and token counts — Enter/click opens any agent;
  - **chat tabs** — Enter opens the selected agent; `Tab` cycles open tabs
    (switches pane focus when split), `1`–`9` select a tab, and Backspace
    closes the active chat. `v` toggles **side-by-side** panes; `Esc` exits
    split view or hides the sidebar, not the chat. The mouse wheel scrolls;
  - a **permission sidebar** on the right (Ctrl+P) listing every pending ask
    with the agent, the operation and the target — navigate with ↑/↓ or a
    click, decide with Enter/`a` (approve), `l` (always, for this run) or
    `d` (deny);
  - a status bar with running/waiting/done counts.
- **Classic REPL**: `/company "task"` opens the surface; afterwards the tree
  and the final report are printed into the transcript. `/company list` lists
  saved runs; `/company open [id]` re-opens one (read-only). `/tui company`
  opens the latest saved history instead of an empty company surface.
- **Fullscreen**: `/company "task"` leaves fullscreen and opens the separate
  company surface. Fullscreen automatically loads the newest saved company;
  Ctrl+T cycles the main chat, company graph and agent chats. Tool/user
  summaries in fullscreen remain abbreviated.
- **Headless CLI**: `nexuscode company [flags] "task"` runs without a TTY
  and prints phase events, the tree and the final report. Put flags before
  the task. Permission asks fail closed by default; `--yes`/`-y` explicitly
  approves asks only. It is not a request to bypass explicit deny rules or
  read-only modes. Engine preservation of these restrictions is the intended
  safety contract; its latest regression work is still awaiting verification.
  The task-first mint-styled web/GUI dashboard has a main run panel, sidebar
  and collapsible health details, but no company launcher, graph or permission
  sidebar.

## 4. History

Every run persists to `.nexuscode/company/<id>.json`: the task, the user
filters, the full node graph (persona, provider, model, status, tokens) and
each agent's complete transcript including briefs, guidance and reports.
The graph, briefs and report summaries stay browsable after the run ends via
`/company open` (newest) or `/company open <id>` in the company surface.
The dedicated company history surface renders the saved user/assistant
message stream, not just briefs and final reports. System prompts and raw
tool spans are hidden; the complete underlying transcript remains in JSON.
Fullscreen agent chats still abbreviate tool/user summaries.

## 5. Company vs orchestrator — when to use which

| | **orchestrator** (`/orchestrate`) | **company** (`/company`) |
| --- | --- | --- |
| Shape | fixed 3-phase pipeline: plan → one parallel wave → reviewer gate | recursive org tree; every agent can manage its own team |
| Depth | two levels (orchestrator → subagents) | unlimited (capped only by `--max-depth`/`--max-agents`) |
| Routing | per-subtask provider/model from the plan JSON | per-employee agent+provider+model chosen at hire time, under user filters |
| Follow-up | one reviewer verdict drives a fix loop against the wave output | every parent continuously supervises and coaches its own employees (`talk`) |
| Permissions | none surfaced mid-run (subagents run with the run's mode) | every ask queues into the sidebar for the user, denials escalate up |
| Visibility | phase + tool events in the transcript | live graph, per-agent chat tabs, side-by-side panes, saved history |
| Determinism | high — plan schema, review protocol, verdict gate | emergent — the org organises itself around the task |
| Best for | "fan out, then gate": migrations, sweeps, reviews over a finished wave | open-ended builds that decompose into sub-projects, where steering during the run matters |

Rule of thumb: **orchestrate** when you already know the subtasks and want a
review gate over their output; **company** when you want the agents to
organise, staff and supervise the work themselves while you steer.

## 6. New default agents

- **director** — company top agent: reads the task, staffs the org, routes
  every employee, supervises, integrates the final report.
- **manager** — middle manager: takes a scoped objective, splits it into
  2-4 workstreams, staffs and supervises them, reports upward.
- **supervisor** — read-only observer: audits work in progress, reports what
  is good/missing/wrong; never edits files. Useful as an employee whose sole
  job is quality control.

## 7. Safety caps

`--max-agents` (default 64, including the root) bounds the org size;
`--max-depth` bounds the
delegation chain (root depth is 0; `--max-depth 1` allows direct employees
only); `--max-parallel` bounds concurrency. In the company surface, Ctrl+C
stops the active run and a subsequent Ctrl+C exits; `q` leaves the surface
and stops an active run. In the headless CLI, SIGINT cancels the run,
saves stopped state, prints the saved history ID and exits with status 130.
Permission-ask denials notify the parent, but escalation guidance
can time out; it is not a guarantee against repeated model requests.
