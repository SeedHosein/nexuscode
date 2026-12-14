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
  employee: a persona (`agent`), a `provider` and a `model`. The fallback
  chain is: explicit hire choice → the persona's own defaults → the parent's
  routing. Planner/architect-style work can go to a read-only persona on a
  strong model while mechanical work goes to a coder persona on a fast one.
- **User filters.** The user can restrict what employees may use:
  `--allow-provider p1,p2` and `--allow-model m1,m2` (or `/company` from the
  REPL — the filter travels in `CompanyOpts.AllowedProviders/AllowedModels`).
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
  wanted to run; and the parent's guidance is queued into the employee's chat
  before it resumes, so the employee continues another way. The parent reacts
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

- **Company surface** (`/company "task"` from the REPL, `/tui company`,
  or `/company` from fullscreen — the surface replaces the current one):
  an alternate-screen UI with
  - a **graph tab** (permanent, not closable) showing the whole org tree with
    live status icons, routing and token counts — Enter/click opens any agent;
  - **chat tabs** — one per agent; `Tab`/number keys cycle, `Esc` closes,
    `v` shows two chats **side-by-side**, the mouse wheel scrolls;
  - a **permission sidebar** on the right (Ctrl+P) listing every pending ask
    with the agent, the operation and the target — navigate with ↑/↓ or a
    click, decide with Enter/`a` (approve), `l` (always, for this run) or
    `d` (deny);
  - a status bar with running/waiting/done counts.
- **Classic REPL**: `/company "task"` opens the surface; afterwards the tree
  and the final report are printed into the transcript. `/company list` lists
  saved runs; `/company open [id]` re-opens one (read-only).
- **Fullscreen**: the same company rides along as tabs over the chat panel —
  `chat / graph / agent…` (Ctrl+T cycles, mouse click selects, Enter opens a
  graph node).
- **Headless / web / GUI**: `nexuscode company "task"` runs the same engine
  without a TTY (phase events on stdout, `--yes` auto-approves). The web/GUI
  surfaces read the same engine events and the persisted state file, so any
  dashboard can render the graph.

## 4. History

Every run persists to `.nexuscode/company/<id>.json`: the task, the user
filters, the full node graph (persona, provider, model, status, tokens) and
each agent's complete transcript including briefs, guidance and reports.
It stays browsable after the run ends — `/company open` (newest) or
`/company open <id>`, in the company surface or in fullscreen's tabs.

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

`--max-agents` (default 64) bounds the org size; `--max-depth` bounds the
delegation chain; `--max-parallel` bounds concurrency; the two-stage Ctrl+C
stops the whole company and keeps every partial report. Denials always reach
the parent — an employee whose permissions are refused cannot silently retry
the same operation forever: the parent must reroute it.
