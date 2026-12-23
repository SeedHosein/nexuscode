<h1 class="text-2xl md:text-3xl font-bold tracking-tight">Company mode</h1>
<p class="text-zinc-400 text-sm leading-7 max-w-3xl">A recursive organisation of agents: the root hires employees, every employee can hire its own team, work divides itself down the tree until it is done — while you watch the graph, browse every agent's chat in tabs or side-by-side panes, answer permission requests in a sidebar and cap how many agents run at once. Added in <code class="inline-code">v1.8.0</code>.</p>

<div class="rounded-xl border border-zinc-800 bg-zinc-900/60 p-5 text-sm text-zinc-300 leading-7">
<p class="font-bold text-zinc-100 mb-2">Quick start</p>
<pre class="rounded-lg border border-zinc-800 bg-zinc-950 p-3 text-[13px] overflow-x-auto" dir="ltr">/company "migrate the ORM to v2 and update the tests"   # REPL — opens the company surface
/company open                                          # newest saved run (read-only)
nexuscode company --max-parallel 4 --allow-provider openai,mock --yes "task"</pre>
<p class="text-zinc-500 text-xs mt-2">The root persona defaults to <code class="inline-code">director</code>; <code class="inline-code">--agent manager</code> starts with a middle manager instead. Exiting the surface while the run is active stops it (every partial report is kept); the graph, briefs and report summaries stay browsable via <code class="inline-code">/company open [id]</code>.</p>
</div>

<h2 class="text-xl font-bold tracking-tight mt-2">CLI safety and limits (v1.8.3)</h2>
<p class="text-zinc-300 text-sm leading-7">Put flags before the task. The headless CLI prints phase events, the tree and the final report. Permission asks fail closed by default; <code class="inline-code">--yes</code>/<code class="inline-code">-y</code> explicitly approves asks only. Preserving explicit denies and read-only restrictions is the intended engine safety contract; the latest engine regression work is still awaiting verification. The task-first mint-styled web/GUI dashboard has a main run panel, sidebar and collapsible health details, but no company launcher, graph or permission sidebar.</p>
<p class="text-zinc-400 text-sm leading-7"><code class="inline-code">--max-agents</code> defaults to 64 total nodes, including the root. <code class="inline-code">--max-depth</code> defaults to unlimited; the root is depth 0, so 1 allows direct employees only. The REPL does not accept these CLI caps. In the company surface, Ctrl+C stops an active run; another Ctrl+C exits, while <code class="inline-code">q</code> exits and stops an active run. SIGINT in the headless CLI cancels the run, saves stopped state, prints the history ID and exits with status 130.</p>

<h2 class="text-xl font-bold tracking-tight mt-2">The model</h2>
<ul class="list-disc pl-6 space-y-2 text-zinc-300 text-sm leading-7 marker:text-emerald-500">
<li><strong>Everyone can manage.</strong> Every agent gets the <code class="inline-code">hire</code> and <code class="inline-code">talk</code> tools. Small work is done inline; anything that splits naturally into two or more pieces is delegated. Depth is unbounded by default (<code class="inline-code">--max-depth</code>, <code class="inline-code">--max-agents</code> cap it) — a director can hire managers who hire builders who hire reviewers.</li>
<li><strong>Per-employee routing.</strong> <code class="inline-code">hire</code> demands a non-empty persona, provider and model for each employee; omitted routing is rejected, not inherited. Planner-style briefs can ride a strong model while mechanical work rides a fast one.</li>
<li><strong>User filters.</strong> <code class="inline-code">--allow-provider p1,p2</code> and <code class="inline-code">--allow-model m1,m2</code> are headless CLI flags restricting employees, not the root. The REPL <code class="inline-code">/company</code> command does not parse these flags; out-of-filter hires are rejected with the allowed list, so the agent reroutes itself.</li>
<li><strong>Supervision.</strong> <code class="inline-code">hire</code> returns the employee's final report; the parent reviews it and continues the employee's chat with <code class="inline-code">talk</code> until the work is accepted — employees keep their full context between rounds.</li>
<li><strong>Denial escalation.</strong> A denied permission ask notifies the parent with the employee's progress so far; the parent can queue guidance before the employee resumes. The guidance wait times out after 60 seconds, so this is not a guarantee against repeated model requests.</li>
</ul>

<h2 class="text-xl font-bold tracking-tight mt-2">Parallel capacity</h2>
<p class="text-zinc-400 text-sm leading-7 max-w-3xl"><code class="inline-code">--max-parallel N</code> caps how many agents are <em>running</em>. Provider calls, tool executions (commands, file reads/writes) and permission waits hold a slot; <em>waiting for your employees does not</em> — a manager blocked on its team frees its slot for the rest of the org. <code class="inline-code">0</code> (default) is unlimited.</p>

<h2 class="text-xl font-bold tracking-tight mt-2">The surface</h2>
<ul class="list-disc pl-6 space-y-2 text-zinc-300 text-sm leading-7 marker:text-emerald-500">
<li><strong>Graph tab</strong> — permanent, shows the whole org tree with live status icons, routing and tokens; Enter or a click opens any agent.</li>
<li><strong>Chat tabs</strong> — one per agent; Enter opens a selected agent, <code class="inline-code">Tab</code> cycles open tabs (switches pane focus when split), <code class="inline-code">1</code>–<code class="inline-code">9</code> select a tab, Backspace closes the active chat. <code class="inline-code">v</code> toggles split panes; <code class="inline-code">Esc</code> exits split view or hides the sidebar, not the chat. The mouse wheel scrolls.</li>
<li><strong>Permission sidebar</strong> — right-hand (Ctrl+P): every pending ask with agent, operation and target; ↑/↓ or click to pick, Enter/<code class="inline-code">a</code> approve, <code class="inline-code">l</code> always (this run, for the same operation and target), <code class="inline-code">d</code> deny.</li>
<li><strong>Fullscreen</strong> — <code class="inline-code">/company "task"</code> leaves fullscreen for the separate company surface. Fullscreen automatically loads the newest saved company; Ctrl+T cycles main chat, company graph and agent chats. Tool/user summaries remain abbreviated.</li>
<li><strong>History</strong> — every run persists graph + full transcripts to <code class="inline-code">.nexuscode/company/&lt;id&gt;.json</code>; <code class="inline-code">/company list</code> and <code class="inline-code">/company open [id]</code> browse history read-only. <code class="inline-code">/tui company</code> opens the latest saved run. The dedicated company surface renders full user/assistant transcripts, hiding system prompts and raw tool spans; complete underlying transcripts remain in saved JSON.</li>
</ul>

<h2 class="text-xl font-bold tracking-tight mt-2">Company vs orchestrator</h2>
<div class="tw"><table>
<tr><th></th><th>orchestrator (/orchestrate)</th><th>company (/company)</th></tr>
<tr><td class="text-zinc-400">Shape</td><td>fixed pipeline: plan → one parallel wave → reviewer gate</td><td>recursive org tree; every agent can manage its own team</td></tr>
<tr><td class="text-zinc-400">Depth</td><td>two levels</td><td>unlimited (capped only by flags)</td></tr>
<tr><td class="text-zinc-400">Routing</td><td>per-subtask provider/model from the plan JSON</td><td>per-employee agent+provider+model chosen at hire time, under user filters</td></tr>
<tr><td class="text-zinc-400">Follow-up</td><td>reviewer verdict drives a fix loop over the wave output</td><td>every parent continuously coaches its own employees (talk)</td></tr>
<tr><td class="text-zinc-400">Permissions</td><td>none surfaced mid-run</td><td>every ask queues into the sidebar; denials escalate up</td></tr>
<tr><td class="text-zinc-400">Visibility</td><td>phase + tool events in the transcript</td><td>live graph, per-agent chat tabs, split panes, saved history</td></tr>
<tr><td class="text-zinc-400">Best for</td><td>fan out, then gate (migrations, sweeps, reviews)</td><td>open-ended builds that decompose into sub-projects while you steer</td></tr>
</table></div>
<p class="text-zinc-400 text-sm leading-7 max-w-3xl">Rule of thumb: <strong>orchestrate</strong> when you already know the subtasks and want a review gate over their output; <strong>company</strong> when you want agents to organise, staff and supervise the work themselves while you steer.</p>

<h2 class="text-xl font-bold tracking-tight mt-2">New default agents</h2>
<ul class="list-disc pl-6 space-y-2 text-zinc-300 text-sm leading-7 marker:text-emerald-500">
<li><code class="inline-code">director</code> — company top agent: staffs the org, routes every employee, supervises, integrates the report.</li>
<li><code class="inline-code">manager</code> — middle manager: splits a scoped objective into 2-4 workstreams, staffs and supervises them, reports upward.</li>
<li><code class="inline-code">supervisor</code> — read-only observer: audits work in progress and reports what is good, missing or wrong; never edits.</li>
</ul>
