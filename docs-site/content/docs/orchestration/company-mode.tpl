<h1 class="text-2xl md:text-3xl font-bold tracking-tight">Company mode (FR-21, since v1.8.0)</h1>
<p class="text-zinc-300 text-sm leading-7">Company mode lets agents organise a task as a recursive tree rather than a fixed
pipeline. A root agent can work directly, hire employees with their own routing,
review their reports and request fixes. Employees can do the same. Delegation
and review are model-driven: the tree is not a predetermined staffing plan or a
guarantee that work is correct.</p>
<h2 class="text-xl font-bold tracking-tight mt-6">Quick start and entry points</h2>
<p class="text-zinc-300 text-sm leading-7">Run these slash commands inside the classic REPL or fullscreen terminal UI:</p>
<pre class="rounded-lg border border-zinc-800 bg-zinc-950 p-3 text-[13px] overflow-x-auto" dir="ltr"><code class="language-text">/company &quot;inspect this project and propose a migration plan&quot;
/company list
/company open
/company open &lt;id&gt;
/company
/tui company
</code></pre>
<ul class="list-disc pl-6 space-y-2 text-zinc-300 text-sm leading-7 marker:text-emerald-500">
<li><code>/company "task"</code> starts a new run in the dedicated company surface.</li>
<li><code>/company list</code> lists this workspace's saved runs, newest first, with IDs,
  task summaries and agent counts. Its check mark means the run ended, not
  necessarily that it succeeded; inspect node errors and the final report.</li>
<li><code>/company open [id]</code> reopens a saved or interrupted run as a live, continuable company; omitting the ID opens the newest run. Previous chats are hydrated and any root or employee can receive follow-up work.</li>
<li>The interactive root is the current agent selection, or <code>director</code> if none
  is selected. Current session settings supply the base engine configuration.</li>
<li>The slash command accepts a task or history action, <strong>not CLI flags</strong>.
  <code>open</code> and <code>list</code> are history actions, not task examples.</li>
</ul>
<p class="text-zinc-300 text-sm leading-7">For unattended execution, use the headless CLI from the project directory:</p>
<pre class="rounded-lg border border-zinc-800 bg-zinc-950 p-3 text-[13px] overflow-x-auto" dir="ltr"><code class="language-sh">nexuscode company --max-parallel 2 --max-agents 8 --max-depth 2 &quot;inspect the project and report risks&quot;
nexuscode company --agent director --allow-provider openai --max-agents 4 --yes &quot;implement the scoped change and verify it&quot;
</code></pre>
<p class="text-zinc-300 text-sm leading-7">Use providers and models configured in your workspace. The second example
explicitly approves permission asks; review your policy before using it. Put
<strong>all flags before the task</strong>: parsing stops at the first positional argument,
so a flag after the task becomes task text, not a safety setting. The CLI prints
phase events, the tree, the final report and the saved history ID; it does not
open the interactive surface. An empty task prints usage and exits with status 2.</p>
<h2 class="text-xl font-bold tracking-tight mt-6">CLI flags and defaults</h2>
<h3 class="text-lg font-bold tracking-tight mt-4">Company-specific controls</h3>
<div class="tw"><table>
<thead>
<tr>
<th>Flag</th>
<th>Default</th>
<th>Effect</th>
</tr>
</thead>
<tbody>
<tr>
<td><code>--max-parallel N</code></td>
<td><code>0</code> (unlimited)</td>
<td>Limit simultaneous working agents, not the number hired. Non-positive values are unlimited.</td>
</tr>
<tr>
<td><code>--max-agents N</code></td>
<td>effective <code>64</code></td>
<td>Limit total nodes <strong>including the root</strong>. <code>0</code> or negative uses 64; <code>1</code> allows only the root. Completed and failed nodes still count.</td>
</tr>
<tr>
<td><code>--max-depth N</code></td>
<td><code>0</code> (unlimited)</td>
<td>Bound delegation depth. Root is depth 0; <code>1</code> allows direct employees but no grandchildren. Non-positive values are unlimited.</td>
</tr>
<tr>
<td><code>--allow-provider p1,p2</code></td>
<td>empty (any)</td>
<td>Exact provider-name allowlist for employees at every depth, not the root.</td>
</tr>
<tr>
<td><code>--allow-model m1,m2</code></td>
<td>empty (any)</td>
<td>Exact model-name allowlist for employees at every depth, not the root; no glob or provider/model pair matching.</td>
</tr>
<tr>
<td><code>--yes</code>, <code>-y</code></td>
<td><code>false</code></td>
<td>Approve ordinary permission <strong>asks</strong> without a sidebar; does not override explicit denies, protected paths or read-only guards.</td>
</tr>
</tbody>
</table></div>
<p class="text-zinc-300 text-sm leading-7">Allowlist entries are comma-separated, trimmed and case-sensitive. Empty entries
are ignored. Leaving filters empty does not install providers or credentials;
normal routing configuration must still work. Caps are headless CLI controls;
the interactive launcher uses unlimited parallelism/depth, the default 64-node
cap and no employee routing filters. There is no in-surface cap editor.</p>
<h3 class="text-lg font-bold tracking-tight mt-4">Shared run options that company uses</h3>
<div class="tw"><table>
<thead>
<tr>
<th>Flag</th>
<th>Default / scope</th>
</tr>
</thead>
<tbody>
<tr>
<td><code>--agent NAME</code></td>
<td>Root persona, <code>director</code> when omitted. Does not force employees to use that persona.</td>
</tr>
<tr>
<td><code>--provider NAME</code>, <code>--model NAME</code></td>
<td>Base/root routing from normal configuration when unset; <code>--model</code> accepts the normal provider/model shorthand. Employee routing is explicit at hire time.</td>
</tr>
<tr>
<td><code>--mode NAME</code></td>
<td>Base interaction mode from configuration when unset. Personas can override mode; <code>director</code> and <code>manager</code> use <code>agent</code>. This is not the permission mode.</td>
</tr>
<tr>
<td><code>--permission MODE</code></td>
<td>Configured permission mode when unset. Accepted modes: <code>default</code>, <code>acceptEdits</code>, <code>plan</code>, <code>auto</code>, <code>dontAsk</code>, <code>bypassPermissions</code>.</td>
</tr>
<tr>
<td><code>--max-steps N</code>, <code>--max-turns N</code></td>
<td>Base per-agent loop limit; shared parser defaults to 0 (normal config/engine resolution, engine fallback 25). If both are supplied their maximum is used. A persona's own positive step limit takes precedence in its node engine. Company node engines enforce a minimum limit of 100 loop steps so employees are not cut off at 10–25 steps. Not a company-wide turn quota.</td>
</tr>
<tr>
<td><code>--effort low|medium|high</code></td>
<td>Reasoning effort sent with node requests unless the node&#x27;s agent sets its own. Unset means the provider/config default.</td>
</tr>
<tr>
<td><code>--max-cost USD</code>, <code>--max-requests N</code></td>
<td>Default 0 (no such limit). Copied to node engines; counters are per engine, <strong>not an aggregate company budget</strong>. Estimated cost depends on configured pricing.</td>
</tr>
<tr>
<td><code>--system-prompt TEXT</code>, <code>--system-prompt-file PATH</code></td>
<td>Replace the normal composed prompt; unset by default.</td>
</tr>
<tr>
<td><code>--append-system-prompt TEXT</code>, <code>--append-system-prompt-file PATH</code></td>
<td>Append instructions; unset by default. Inline text wins over the matching file option. The company protocol is appended to node prompts.</td>
</tr>
<tr>
<td><code>--json-schema SCHEMA</code></td>
<td>Unset by default; normal engine final-output schema validation (inline JSON or <code>@file</code>), not a company JSON export option.</td>
</tr>
<tr>
<td><code>--session ID</code>, <code>--continue</code>, <code>-c</code>, <code>--no-session</code></td>
<td>Select/reuse or avoid persisting the <strong>base session</strong> using normal session plumbing; all unset/false by default. They do not resume a saved company graph or disable company JSON history.</td>
</tr>
</tbody>
</table></div>
<p class="text-zinc-300 text-sm leading-7"><strong>Parser compatibility is not feature support.</strong> Company also accepts the shared
<code>--json</code>, <code>--stream-json</code>, <code>--attach</code>, <code>--worktree</code> and <code>-w</code> flags, but its command
handler does not implement their run-command behaviors: output remains plain
text, attachment material is not added, and no worktree is created/switched.
Do not rely on them for structured company output or workspace isolation. There
are no <code>nexuscode company list</code>, <code>open</code>, <code>resume</code>, <code>--root-agent</code> or <code>--read-only</code>
company controls; use the documented slash history commands and supported
persona/mode/permission settings instead.</p>
<h2 class="text-xl font-bold tracking-tight mt-6">Roles, tree and hiring policy</h2>
<p class="text-zinc-300 text-sm leading-7">A possible organisation (illustration, not fixed output) is:</p>
<pre class="rounded-lg border border-zinc-800 bg-zinc-950 p-3 text-[13px] overflow-x-auto" dir="ltr"><code class="language-text">director (root, depth 0)
├─ manager: implementation (depth 1)
│  ├─ lead-api: API change (depth 2)
│  │  └─ build: endpoint + handler (depth 3)
│  └─ test: verification (depth 2)
└─ supervisor: read-only audit (depth 1)
</code></pre>
<ul class="list-disc pl-6 space-y-2 text-zinc-300 text-sm leading-7 marker:text-emerald-500">
<li><strong>director</strong> staffs the organisation, supervises employees and integrates the
  result. <strong>manager</strong> splits a scoped objective into workstreams and reports
  upward. <strong>supervisor</strong> is an <code>ask</code>-mode, read-only observer that audits results.
  Other available personas, including project-defined ones, can be hired.</li>
<li>Delegation is recursive and open-ended: every node, including employees
  several levels deep, may hire zero or more employees of its own; a node with
  no employees does the work directly with its tools. There is no built-in
  one-layer limit. <code>--max-depth</code> and <code>--max-agents</code> are optional caps, and the
  root can also do the work alone.</li>
<li><code>hire</code> is an <strong>agent tool</strong>, not a slash command. It requires non-empty
  <code>name</code>, <code>task</code>, <code>agent</code>, <code>provider</code> and <code>model</code>. Each brief should name the
  goal, paths, expected artefact and verification. Missing provider/model is
  rejected, not silently inherited.</li>
<li>Every hire is checked against the total-node cap, parent depth and employee
  allowlists. Rejection returns an explanation to the hiring agent so it can
  reroute or do the work itself; it does not automatically raise the cap.</li>
<li>Unknown personas fall back to <code>build</code> (including an unknown company root).
  A non-empty typo is therefore not a reliable way to reject a hire. Check the
  recorded persona and routing in the graph/history. Persona tool allowlists
  can remove tools, so not every custom persona can necessarily delegate.</li>
<li>The company protocol encourages delegation into two or more independent
  pieces when useful, but a single hire is allowed. Small jobs can stay in the
  root. Actual concurrency depends on the model's tool calls and provider.</li>
<li><code>hire</code> waits for the employee's report; the hiring agent reviews it. <code>talk</code>
  requires an employee <code>id</code> and <code>message</code>, and can address only the caller's
  <strong>direct employees</strong>. Guidance to a working/waiting employee is queued; a
  done/failed employee can be continued with retained chat context during the
  live run. This is not a resume mechanism for stopped nodes or saved history.</li>
</ul>
<p class="text-zinc-300 text-sm leading-7">Each node has an isolated transcript but works in the <strong>same project workspace</strong>.
There is no automatic per-employee branch/worktree, file lock, merge or conflict
resolution. Give non-overlapping file ownership in the task and review the diff.
A manager's confidence or a <code>done</code> node is not independent verification.</p>
<h2 class="text-xl font-bold tracking-tight mt-6">Capacity and permissions</h2>
<p>In Company mode, <code>hire</code> no longer prompts for approval by default, including in <code>acceptEdits</code>. Explicit <code>company</code> rules for <code>ask</code> and <code>deny</code> still apply. Employee tool permissions are unchanged.</p>
<div class="tw"><table>
<thead>
<tr>
<th>Activity</th>
<th>Holds a parallel-work slot?</th>
</tr>
</thead>
<tbody>
<tr>
<td>Provider generation</td>
<td>Yes</td>
</tr>
<tr>
<td>Ordinary tool execution (read, edit, shell, fetch, etc.)</td>
<td>Yes</td>
</tr>
<tr>
<td>Waiting for an interactive permission decision</td>
<td>Yes</td>
</tr>
<tr>
<td>Company coordination waiting for employees (<code>hire</code> / <code>talk</code>)</td>
<td>No</td>
</tr>
<tr>
<td>Waiting to acquire a free slot</td>
<td>No</td>
</tr>
</tbody>
</table></div>
<p class="text-zinc-300 text-sm leading-7">Thus <code>--max-parallel 1</code> still permits a manager to hire: waiting releases capacity
for its employee. A small parallel cap can make an unanswered permission ask
block other work. <code>working</code> status can include queueing for a slot; graph counts
are not a precise measurement of simultaneous provider calls.</p>
<p class="text-zinc-300 text-sm leading-7">Node engines preserve the base permission policy (allow/ask/deny rules and
protected paths), while keeping node callbacks/guards separate. Read-only base
settings remain inherited; a child's editable persona cannot remove them. An
employee's own read-only persona adds restrictions. <code>ask</code>, <code>planner</code> and
<code>architect</code> modes are read-only; shell/code execution as well as file mutations
is restricted by the engine's write-operation guards. A persona can override a
base mode, so use a documented read-only persona such as <code>supervisor</code> for a root
review and check the effective configuration rather than treating <code>--mode</code> as a
universal override.</p>
<ul class="list-disc pl-6 space-y-2 text-zinc-300 text-sm leading-7 marker:text-emerald-500">
<li>In <code>acceptEdits</code>, <code>auto</code> and <code>bypassPermissions</code>, recognized read-only local shell commands (<code>pwd</code>, <code>ls</code>, <code>cat</code>, <code>grep</code>, <code>find</code>, <code>head</code>, <code>tail</code>, <code>wc</code>, and simple pipelines or chains of them) run without a prompt when every resolved path operand stays inside the workspace. External paths, writes, redirects, globs, subshells, Docker and unclassified commands prompt by default unless a scoped rule applies. Read ask/deny rules also cover files below a directory scanned by recursive <code>grep</code>, <code>find</code> or <code>ls -R</code>. Opaque commands require one-time approval.</li>
<li>Write exceptions require <code>bypassPermissions</code>, even with an allow rule. Full access asks before <code>write</code>, <code>edit</code> or <code>apply_patch</code> can change protected project metadata (<code>.nexuscode</code>, <code>.nexuscode.hiden</code>, <code>.git</code>, <code>AGENTS.md</code>), follow an existing symlink or target a destination outside the workspace. Outside the workspace, <code>read</code>, <code>list</code>, <code>glob</code> and <code>grep</code> prompt by default except in <code>dontAsk</code>, which denies the request. One-time prompts cannot be approved by <code>-y</code> (<code>--yes</code>). Explicit deny rules, configured <code>permissions.protect</code> paths and credential-file write blocks still apply.</li>
<li><strong>Ordinary interactive asks:</strong> the sidebar identifies agent, operation and target.
  <strong>Always Allow</strong> saves a fingerprint of the exact operation and target for this project under <code>nexuscode/approvals</code> in the user configuration directory. It stores no raw commands and does not grant access to the whole tool. An explicit <code>ask</code> overrides a saved approval.</li>
<li><strong>Headless asks:</strong> without <code>--yes</code>/<code>-y</code>, asks immediately resolve to denial;
  there is no stdin approval dialogue. With either flag, only ordinary asks are approved.
  Already-allowed operations do not need the flag; hard-denied operations never
  reach that callback. <code>--yes</code> is not <code>bypassPermissions</code>.</li>
<li><strong>Denial escalation:</strong> a rejected ask can notify the employee's parent with
  recent progress and request guidance through <code>talk</code>. The employee waits for
  guidance for up to 60 seconds, or until cancellation. There is no parent above
  the root. Hard policy denies do not necessarily travel through the ask path.
  Escalation is best-effort, not a guarantee against repeated requests.</li>
</ul>
<p class="text-zinc-300 text-sm leading-7">These controls are not an OS sandbox. Choose a narrow permission policy, inspect
custom tools/MCP integrations and keep secrets out of the project/task material.</p>
<h2 class="text-xl font-bold tracking-tight mt-6">Terminal surfaces and controls</h2>
<p class="text-zinc-300 text-sm leading-7">For example, <code>nexuscode tui --max-steps 40</code> passes 40 to the engine for normal turns and when you start or reopen a Company run. Without the flag, the TUI uses the configured limit (default: 25). In Company mode each node engine enforces a floor of 100 loop steps (a custom agent’s own positive step limit still takes precedence).</p>

<p class="text-zinc-300 text-sm leading-7">In v1.8.7 company identity, navigation, task, counters and control hints use separate rows. Graph scrolling keeps the selected node in view rather than always showing the tail. Press <code>v</code> for split chats: narrow terminals show only the focused pane, <code>Tab</code> changes pane focus, and widening restores side-by-side panes. Selection and per-pane scroll offsets are retained. Leaving the company surface stops and joins its input reader before classic input resumes. Linux native-terminal checks cover this transition; Windows and Darwin runtime behavior has not been tested.</p>
<p class="text-zinc-300 text-sm leading-7">The dedicated company surface opens on the permanent graph tab, with the root
chat available. Follow the tree to see which agent hired each employee. The
summary counts done, failed and stopped agents separately. On wide screens,
select a node to inspect its brief, report and any error alongside the tree.
Press Enter to open its chat. The header stays pinned while you scroll.
Errors appear in the chat, and messages retain their original agent attribution.
Statuses include pending, working, waiting, paused, done, failed and stopped. You can steer
a working node or continue a finished chat. The <code>talk</code> tool is for parent agents.</p>
<div class="tw"><table>
<thead>
<tr>
<th>Control</th>
<th>Action in the dedicated company surface</th>
</tr>
</thead>
<tbody>
<tr>
<td>Up / Down</td>
<td>Select graph nodes, scroll chats or select permission rows in the focused sidebar.</td>
</tr>
<tr>
<td>Enter / graph click</td>
<td>Open the selected node’s chat.</td>
</tr>
<tr>
<td><code>g</code></td>
<td>Return to the graph.</td>
</tr>
<tr>
<td>Left / Right, <code>1</code>–<code>9</code></td>
<td>Switch tabs or select one by position (graph first).</td>
</tr>
<tr>
<td>Ctrl+W / Backspace</td>
<td>Close the focused chat tab without stopping work. The graph stays open.</td>
</tr>
<tr>
<td>Ctrl+S / <code>v</code></td>
<td>Split or merge panes. Narrow terminals show only the focused pane.</td>
</tr>
<tr>
<td>Ctrl+F / Tab</td>
<td>Switch panes when split, otherwise cycle tabs. From the sidebar, return to the previous pane.</td>
</tr>
<tr>
<td><code>i</code> / <code>m</code>, <code>b</code></td>
<td>Message the selected node or broadcast to active nodes. Press Enter to send; confirm a broadcast with <code>y</code>.</td>
</tr>
<tr>
<td>Ctrl+B / Ctrl+P</td>
<td>Focus the permission sidebar or hide it if focused.</td>
</tr>
<tr>
<td>Enter / <code>a</code>, <code>l</code>, <code>d</code></td>
<td>In the sidebar, approve once, save an eligible approval, or deny.</td>
</tr>
<tr>
<td>Ctrl+E</td>
<td>Toggle the output viewer. Up / Down selects entries; PgUp / PgDn or Ctrl+U / Ctrl+D scroll the text.</td>
</tr>
<tr>
<td>Esc</td>
<td>Save a draft, close the viewer or return from the sidebar. In normal navigation, merge split panes or hide the sidebar.</td>
</tr>
<tr>
<td>Mouse</td>
<td>Click tabs, nodes or permission rows; use the wheel to scroll.</td>
</tr>
<tr>
<td>Ctrl+C</td>
<td>Stop the selected node and its descendants, not siblings. While composing, save the draft instead; in the viewer, close it.</td>
</tr>
<tr>
<td>Ctrl+Q / <code>q</code></td>
<td>Confirm with <code>y</code> to quit and stop the whole company. Use Ctrl+Q while composing.</td>
</tr>
</tbody>
</table></div>
<p class="text-zinc-300 text-sm leading-7">Stop all fullscreen tasks, including detached ones, before using <code>/company "task"</code>
to enter the dedicated surface. Fullscreen loads the newest saved company when
no live run is available. Ctrl+G cycles main chat, graph and agent chats within
the session. Ctrl+T opens a new session tab.</p>
<p class="text-zinc-300 text-sm leading-7">The web/GUI workspace can start and follow live company runs, poll graph and per-node chats, steer one node or active nodes, and reopen saved runs as live continuable companies through <code>GET /api/company/live</code>, <code>GET /api/company/live/{id}</code> and <code>POST /api/company/steer</code>. The stored-history routes <code>GET /api/company/runs</code> and <code>GET /api/company/runs/{id}</code> remain read-only snapshots with graph and transcript data. Browser permission asks appear in a modal (Allow once / Always Allow when available / Deny) and post to <code>POST /api/permission</code> or <code>POST /api/company/permission</code>; headless permission asks remain denied by default.</p>
<p class="text-zinc-300 text-sm leading-7">The Company view draws the run as a node-and-edge tree: director, team,
sub-team and further pod levels are laid out in depth columns with SVG connectors and child ports, each card shows its status icon, role, tokens and model, and the header counts nodes and statuses with a colour legend. Selecting a card highlights the path to the director and opens that node's chat; arrow keys, Home and End move between nodes. The stage is centred when it fits and scrolls inside its frame when it does not, and the session header shows the company run id.</p>
<h3 class="text-lg font-bold tracking-tight mt-4">Empty final responses</h3>
<p>When a provider returns an empty final response, the engine retries once without streaming, then once with locally compressed context. If the reply is still empty, it tries the configured fallback providers in order until one answers. Recovery requests count toward <code>--max-requests</code> and estimated <code>--max-cost</code>. The engine does not retain provider reasoning text.</p>
<p>If recovery fails, select the <code>paused</code> Company node, press <code>i</code>, type a follow-up and press Enter. Check the workspace and tool results first: a resumed agent may repeat an action. See <a href="../config/providers.html#recovery">provider recovery settings</a>.</p>

<h2 class="text-xl font-bold tracking-tight mt-6">Persistence, history and interruption</h2>
<p class="text-zinc-300 text-sm leading-7">Runs are saved under the project root at <code>.nexuscode/company/&lt;id&gt;.json</code> as state
changes and at termination. Saved state includes the task, root, parallel setting,
employee routing filters, ordered node graph, briefs, routing, status, errors,
tokens, reports, per-node transcripts and interactive permission decisions/run
allowances. The saved state also records max-depth and max-agents, and reopened
runs inherit those caps. Treat these files as sensitive: prompts, tool results and
project content may be present. This is local history, not a remote audit service.</p>
<p class="text-zinc-300 text-sm leading-7"><code>/company open [id]</code> uses <code>ResumeCompany</code> to reopen the graph as a live company, not a read-only viewer. It hydrates each node's transcript, restarts nodes left working/waiting by an interrupted process, and lets the root or any employee continue; stale unanswered asks from the previous process are marked denied. Interrupted work is not replayed automatically.</p>
<p class="text-zinc-300 text-sm leading-7">To stop one branch of a live Company run, select the node and use the subtree stop action. This requests cancellation for that node and its descendants, not its siblings. Use whole-run cancellation to stop all branches.</p>

<p class="text-zinc-300 text-sm leading-7">In headless mode, SIGINT cancels the run, prints the tree and
<code>company interrupted — history saved: &lt;id&gt;</code>, and exits <strong>130</strong>. Cancelled nodes
are marked stopped where cancellation is processed; partial reports/history
remain available. Terminal exit controls cancel rather than detach a live run.
Abrupt process termination, machine failure or filesystem errors cannot promise
a complete final snapshot. Saving is best-effort: the CLI's “history saved”
message is not a filesystem write-verification check.</p>
<h2 class="text-xl font-bold tracking-tight mt-6">Troubleshooting and known limitations</h2>
<div class="tw"><table>
<thead>
<tr>
<th>Symptom</th>
<th>Check / response</th>
</tr>
</thead>
<tbody>
<tr>
<td>Caps or filters seem ignored</td>
<td>Put flags before the CLI task; do not paste them into <code>/company</code>. Filters exclude the root. Inspect recorded node routing.</td>
</tr>
<tr>
<td>“provider/model required” or “not allowed”</td>
<td>Supply explicit employee routing in the brief; check exact configured names and the CLI allowlists. Filters do not establish credentials.</td>
</tr>
<tr>
<td>Depth/agent cap reached</td>
<td>Root counts toward total; finished/failed nodes are not removed. Ask the agent to finish inline or start a new run with deliberate caps.</td>
</tr>
<tr>
<td>Wrong persona appears</td>
<td>Unknown names fall back to <code>build</code>; check persona availability and spelling.</td>
</tr>
<tr>
<td>Work appears stuck</td>
<td>Press Ctrl+B to check for asks; permission waits hold capacity. Check provider connectivity, node errors and the possible 60-second denial-guidance wait.</td>
</tr>
<tr>
<td><code>--yes</code> still cannot edit/run commands</td>
<td>Mandatory consent is unavailable headlessly. Inspect explicit denies, protected paths, effective mode and inherited/persona read-only settings. Do not loosen policy just to suppress an error.</td>
</tr>
<tr>
<td>No saved runs / ID not found</td>
<td>Use the same project root; check <code>.nexuscode/company/</code>, file permissions and JSON validity. Listing skips unreadable/invalid entries.</td>
</tr>
<tr>
<td>“raw mode unavailable”</td>
<td>Run the interactive surface in a real TTY, or use <code>nexuscode company [flags] "task"</code> headlessly.</td>
</tr>
<tr>
<td>JSON output or attachments/worktree missing</td>
<td>Shared flags are parsed but those command-handler behaviors are not implemented for company; see CLI compatibility note.</td>
</tr>
<tr>
<td>Final report looks successful despite a child failure</td>
<td>Inspect every failed/stopped node and verify artefacts yourself. A successful CLI exit/report is not a guarantee that every employee or verification succeeded.</td>
</tr>
</tbody>
</table></div>
<p class="text-zinc-300 text-sm leading-7">Saved-run continuation is provided through <code>/company open [id]</code>, <code>ResumeCompany</code> and the web workspace; automatic replay of interrupted work, a company-wide spend/request budget, automatic rollback, an interactive cap/filter editor and a persistent browser permission sidebar are not. Browser approvals use a modal. Model-driven decomposition, review quality, retries and repeated denied requests remain provider-dependent. Deterministic regressions cover permission preservation and lifecycle/history behavior; they are not exhaustive validation of arbitrary providers, operating systems or custom tools.</p>
<h2 class="text-xl font-bold tracking-tight mt-6">Company vs orchestrator</h2>
<div class="tw"><table>
<thead>
<tr>
<th></th>
<th><code>/orchestrate</code></th>
<th><code>/company</code></th>
</tr>
</thead>
<tbody>
<tr>
<td>Shape</td>
<td>Planner → parallel wave → reviewer gate</td>
<td>Recursive, model-organised employee tree</td>
</tr>
<tr>
<td>Routing</td>
<td>Per-subtask routing from the plan</td>
<td>Explicit persona/provider/model for each hire, under employee filters</td>
</tr>
<tr>
<td>Follow-up</td>
<td>Reviewer-driven fix loop</td>
<td>Parent supervision through retained-context <code>talk</code></td>
</tr>
<tr>
<td>Visibility</td>
<td>Phase/tool events</td>
<td>Graph, per-agent chats, split panes, permission sidebar and saved company history</td>
</tr>
<tr>
<td>Choose it for</td>
<td>A known fan-out task with a review gate</td>
<td>Work that may decompose into sub-projects during execution</td>
</tr>
</tbody>
</table></div>
<p class="text-zinc-300 text-sm leading-7">Company mode does not replace tests or human review. Start with a small tree,
restrict routing and permissions, assign clear ownership, then inspect reports
and verify the shared workspace before accepting the result.</p>
<h2 class="text-xl font-bold tracking-tight mt-6">Mid-run steering and writable follow-ups (v1.8.8)</h2>
<p class="text-zinc-300 text-sm leading-7">A completed company is no longer read-only: continue the conversation with the CEO/root or send work to any employee from the web workspace composer or the TUI Company view. While employees are working, press <code>i</code> or <code>m</code> in the TUI to message the selected node, or <code>b</code> to broadcast to every active node; the web composer offers the same single-node/all-active selection. Messages sent mid-run are delivered immediately even if a tool is still running, and carry a note that operations remain in progress. <code>Ctrl+E</code> opens and closes the latest tool or subagent output overlay; chat rows label user, agent, tool and parent/manager messages.</p>
<h2 class="text-xl font-bold tracking-tight mt-6">Live continuation and browser approvals (v1.8.9)</h2>
<p class="text-zinc-300 text-sm leading-7">Saved or interrupted companies reopen as live continuable runs; every root or employee can receive follow-up messages, saved transcripts are hydrated, stale unanswered permission asks become denied, and max-depth/max-agents caps are preserved. The web workspace shares this continuation path and shows a browser permission modal with Allow once, Always Allow when available and Deny for both ordinary runs and Company employees.</p>
<h2 class="text-xl font-bold tracking-tight mt-6">Implementation references</h2>
<p class="text-zinc-300 text-sm leading-7">This guide follows <code>cmd_run.go</code> (<code>cmdCompany</code> / <code>parseRunFlags</code>),
<code>internal/engine/company*.go</code>, <code>internal/tui/company.go</code>,
<code>internal/tui/company_launch.go</code> and the <code>/company</code> dispatch in
<code>internal/tui/tui.go</code>. These are the source of truth for supported flags and
controls; a shared parser accepting a flag does not establish end-to-end support.</p>
