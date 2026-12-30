<h1>Specification</h1>


<div class="tw"><table>
<tr><th>Field</th><th>Value</th></tr>
<tr><td>Product</td><td><strong>nexuscode</strong> — portable, single-binary, plugin-extensible AI coding agent</td></tr>
<tr><td>Module</td><td>the complete binary: <code>main.go</code>, <code>cmd_*.go</code> and 23 <code>internal/*</code> packages</td></tr>
<tr><td>Covered version</td><td><strong>v1.8.29</strong> (<code>internal/app/app.go</code>, <code>const Version</code>)</td></tr>
<tr><td>Status legend</td><td><span class="badge ok">Shipped v1.6.0</span> in this tree, tested where testable · <span class="badge">Partial (v1.6.0)</span> core path works, remainder specified · <span class="badge">Proposed (v1.7)</span> specified, not built</td></tr>
<tr><td>Related docs</td><td><a href="docs/cli/commands.html">command guide</a> · <a href="docs/getting-started/install.html">setup</a> · <a href="docs/config/reference.html">configuration</a> · <a href="docs/getting-started/workspace.html">architecture</a> · <a href="coverage.html">testing</a> · <code>docs/reference-coverage.md</code></td></tr>
</table></div>

<h2 id="s1">1 · Introduction</h2>

<h3>1.1 Purpose</h3>
<p>This specification defines the complete <strong>behavioral</strong> and <strong>contractual</strong> requirements of <code>nexuscode</code> v1.7.4. It is written for four readers: developers working on the tree, integrators driving the binary from other tools, plugin and agent authors extending it, and operators installing or auditing it. Every requirement carries a <strong>Status</strong> (what shipped) and a <strong>MoSCoW priority</strong> (how central it is), and every claim is traceable to a path and symbol in the repository.</p>

<h3>1.2 Scope</h3>
<p><strong>In scope:</strong> the agentic engine and tool protocol; five provider adapters; the builtin tool set; permission and safety machinery; sessions, snapshots and undo; agents, skills, MCP, plugins and hooks; the four UI surfaces (classic TUI, fullscreen TUI, web, GUI); the headless HTTP/SSE server and the ACP stdio protocol; configuration, telemetry and the evaluation harness.</p>
<p><strong>Out of scope:</strong> model inference itself (every provider is an external HTTP endpoint the binary orchestrates); the browser engine behind the flagship plugin (ships as an external plugin payload); multi-tenant hosting of <code>serve</code> (it is a per-operator local daemon).</p>

<h3>1.3 Definitions</h3>
<div class="tw"><table>
<tr><th>Term</th><th>Definition</th></tr>
<tr><td><strong>Engine</strong></td><td>the agentic core loop (<code>internal/engine/engine.go</code>, <code>loop</code>) that requests, parses and executes tool calls until a final answer</td></tr>
<tr><td><strong>Tool protocol</strong></td><td>the model↔engine contract: one <code>&lt;tool&gt;{"name","args"}</code> per line, <code>Stop: ["&lt;/tool&gt;"]</code>, results echoed as <code>TOOL RESULTS for &lt;name&gt;:</code></td></tr>
<tr><td><strong>Mode</strong></td><td>a composed system-prompt persona (planner · agent · architect · coder · ask); invalid selections fall back to <code>coder</code></td></tr>
<tr><td><strong>Agent</strong></td><td>a markdown persona with frontmatter (<code>description, mode, provider, model, tools, max_steps, read_only, extends</code>) under <code>.nexuscode/agents/</code> or <code>~/.config/nexuscode/agents/</code></td></tr>
<tr><td><strong>Skill</strong></td><td>a markdown capability note with <code>{{placeholder}}</code> args injected into every system prompt</td></tr>
<tr><td><strong>Compaction</strong></td><td>token-aware context summarization (threshold <strong>60,000 chars</strong>, keep_recent <strong>6</strong>) that leaves the on-disk transcript untouched</td></tr>
<tr><td><strong>Era</strong></td><td>a hierarchical compaction epoch; older eras collapse into digests</td></tr>
<tr><td><strong>Permission mode</strong></td><td>one of <code>default | acceptEdits | plan | auto | dontAsk | bypassPermissions</code>, refined by glob rules and protected paths</td></tr>
<tr><td><strong>Deny-by-ask</strong></td><td>in non-interactive runs an unanswerable permission ask is a denial, never an implicit approval</td></tr>
<tr><td><strong>Protected path</strong></td><td>a glob in <code>permissions.protect[]</code> that is hard-denied even under <code>auto</code>/<code>bypassPermissions</code></td></tr>
<tr><td><strong>Session</strong></td><td>a durable JSON transcript with <code>index.json</code> metadata, JSONL history journal and fork/tag/pin/search support</td></tr>
<tr><td><strong>Snapshot</strong></td><td>a portable before/after file capture powering undo/redo; the <strong>git-native</strong> form writes real commits under <code>refs/nexuscode/auto</code></td></tr>
<tr><td><strong>gitsnap</strong></td><td>stdlib implementation of git blob/tree/commit objects (zlib + sha1) verifiable with <code>git fsck --strict</code></td></tr>
<tr><td><strong>Worktree</strong></td><td>a linked git worktree a run can be isolated inside (<code>--worktree name</code>)</td></tr>
<tr><td><strong>MCP</strong></td><td>Model Context Protocol client (stdio + streamable-HTTP/HTTP+SSE) with OAuth 2.0, PKCE and refresh grants</td></tr>
<tr><td><strong>ACP</strong></td><td>Agent Client Protocol: ndjson over stdio (<code>initialize/session/new/session/load/prompt</code>, streamed <code>session/update</code>)</td></tr>
<tr><td><strong>Hook</strong></td><td>a command or webhook bound to one of 8 lifecycle events; <code>exit 2</code> / HTTP 403·409 block</td></tr>
<tr><td><strong>Hub</strong></td><td>a plugin index served over HTTP; manifests carry <strong>sha256</strong> payload checksums and optional <strong>ed25519</strong> signatures</td></tr>
<tr><td><strong>JSON-stdio</strong></td><td>executable plugin tool contract: <code>&lt;bin&gt; --nexus-tool</code>, JSON <code>{"name","args"}</code> in, <code>{"ok","result"|"error"}</code> out</td></tr>
<tr><td><strong>Credential store</strong></td><td>local secret storage under <code>~/.local/share/nexuscode/</code>; resolution order env → <code>&lt;NAME&gt;_FILE</code> → store, keys never logged</td></tr>
</table></div>

<h3>1.4 References</h3>
<ol>
<li><code>docs/reference-coverage.md</code> — the FR-by-FR table with code locations (source of §3).</li>
<li><code>docs/architecture.md</code>, <code>README.md</code> — narrative architecture and quickstart.</li>
<li><code>internal/app/app.go</code> — version constant and runtime wiring.</li>
<li><code>main.go</code> (<code>usageText</code>) — the exact external CLI grammar.</li>
<li><code>examples/config.json</code>, <code>examples/config.full.json</code> — minimal and exhaustive config samples.</li>
<li><code>install.sh</code> · <code>install.cmd</code> · <code>install.ps1</code> — the three installer families.</li>
<li><code>evals/read-grep-then-answer.json</code>, <code>evals/write-then-final.json</code> — golden-session fixtures.</li>
<li><code>.github/workflows/pages.yml</code>, <code>.github/workflows/release.yml</code> — CI and the 11-platform release pipeline.</li>
</ol>

<h3>1.5 Overview</h3>
<p>§2 describes the product, its users, environment and constraints. §3 is the functional requirement set grouped by subsystem (the only place forward-looking items appear — woven into their topical group with a <strong>Proposed (v1.7)</strong> status). §4 fixes every external interface as a contract. §5 states non-functional requirements. §6 walks the numbered acceptance scenarios. §7 maps subsystems to code modules and test suites. §8 carries the workspace layout, the versioned changelog and the document index.</p>

<h2 id="s2">2 · Overall Description</h2>

<h3>2.1 Product perspective</h3>
<p><code>nexuscode</code> is one static Go binary built from the standard library only. It <strong>orchestrates</strong> external processes and endpoints — model providers, MCP servers, LSP servers, plugin tools, browsers — and never embeds them. The core is <strong>plugin-agnostic</strong>: every extension (plugin, MCP server, agent, skill, hook) is data or a subprocess the core discovers at runtime. Persistence is plain files (JSON/JSONL/Markdown), which makes every state artifact inspectable and portable.</p>

<h3>2.2 Function summary</h3>
<div class="tw"><table>
<tr><th>Subsystem</th><th>Summary</th></tr>
<tr><td>Engine (FR-1)</td><td>bounded agent loop, tool protocol, compaction, budgets, hook chain</td></tr>
<tr><td>Modes (FR-2)</td><td>five built-in personas plus custom markdown modes</td></tr>
<tr><td>Tools (FR-3)</td><td>builtin registry with JSON-Schema validation and gitignore-aware search</td></tr>
<tr><td>Providers (FR-4)</td><td>openai · anthropic · gemini · compatible · mock adapters with SSE streaming</td></tr>
<tr><td>Context (FR-5)</td><td>auto-compaction, eras, memory injection, 60-message view cap</td></tr>
<tr><td>Sessions (FR-6)</td><td>durable JSONL-journaled sessions with full management suite</td></tr>
<tr><td>Orchestration (FR-7)</td><td>plan → parallel subagents → reviewer verdict gate → fix loop</td></tr>
<tr><td>Safety (FR-8)</td><td>six permission modes, glob rules, sandbox profiles, redaction</td></tr>
<tr><td>Snapshots (FR-9)</td><td>undo/redo, git-native snapshots, worktrees, timeline</td></tr>
<tr><td>Agents/Skills (FR-10)</td><td>markdown registries with shadowing and inheritance</td></tr>
<tr><td>MCP (FR-11)</td><td>JSON-RPC client, two transports, OAuth 2.0</td></tr>
<tr><td>Plugins (FR-12)</td><td>checksummed manifests, JSON-stdio tools, hubs, signing</td></tr>
<tr><td>CLI (FR-13)</td><td>32-command external surface + bare-prompt fallthrough</td></tr>
<tr><td>TUI (FR-14)</td><td>classic REPL + fullscreen v2 with sidebar and menu</td></tr>
<tr><td>Server/ACP (FR-15)</td><td>HTTP API + SSE + dashboard + remote runner + ACP stdio</td></tr>
<tr><td>Hooks (FR-16)</td><td>8 lifecycle points, command and webhook handlers</td></tr>
<tr><td>Config (FR-17)</td><td>five-layer hierarchy with typed <code>config set</code></td></tr>
<tr><td>Workspace (FR-18)</td><td>two-directory layout, first-run wizard, template packs</td></tr>
<tr><td>Telemetry (FR-19)</td><td>opt-in JSONL + OTLP export, <code>DO_NOT_TRACK</code>, 30-day stats</td></tr>
<tr><td>Quality (FR-20)</td><td>17 package suites, eval harness, 11-platform releases</td></tr>
</table></div>

<h3>2.3 User classes</h3>
<div class="tw"><table>
<tr><th>User class</th><th>Typical entry point</th><th>Expected competence</th></tr>
<tr><td><strong>Interactive developer</strong></td><td><code>nexuscode</code> (classic REPL) or <code>nexuscode tui --fullscreen</code></td><td>terminal fluency; approves permission asks interactively</td></tr>
<tr><td><strong>Headless author / CI</strong></td><td><code>nexuscode run --json -y "…"</code> in scripts and pipelines</td><td>shell scripting; pre-approves ordinary asks via <code>--permission</code> or rules</td></tr>
<tr><td><strong>Integrator</strong></td><td><code>nexuscode serve</code> (HTTP/SSE) or <code>nexuscode acp</code> (editor bridge)</td><td>builds clients against the §4 contracts</td></tr>
<tr><td><strong>Plugin / agent author</strong></td><td><code>nexuscode agent add</code>, <code>nexuscode skill add</code>, <code>nexuscode plugin install</code></td><td>markdown frontmatter; optional Go/shell for plugin tools</td></tr>
<tr><td><strong>Operator</strong></td><td><code>install.sh</code>/<code>install.cmd</code>/<code>install.ps1</code>, then <code>nexuscode auth login</code>, <code>nexuscode config set</code></td><td>system administration; owns trust and telemetry choices</td></tr>
</table></div>

<h3>2.4 Operating environment</h3>
<div class="tw"><table>
<tr><th>Dimension</th><th>Requirement</th></tr>
<tr><td>Build</td><td>Go <strong>≥ 1.27</strong> (<code>go.mod:3</code>), CGO off, <code>-trimpath -ldflags "-s -w"</code></td></tr>
<tr><td>Release targets</td><td><strong>11 cross-compiled platforms</strong> with published <code>SHA256SUMS</code> (<code>.github/workflows/release.yml</code>)</td></tr>
<tr><td>Runtime storage</td><td>plain files: <code>.nexuscode/</code>, <code>.nexuscode.hiden/</code>, <code>~/.config/nexuscode/</code>, <code>~/.local/share/nexuscode/</code></td></tr>
<tr><td>Optional externals</td><td><code>git</code> (worktrees, git-native snapshots), a Chromium-family browser (GUI surface), <code>seatbelt</code>/<code>bubblewrap</code> (sandbox profiles)</td></tr>
<tr><td>Network</td><td>provider endpoints, plugin hubs, optional OTLP endpoint; <code>HTTP_PROXY</code>/<code>HTTPS_PROXY</code>/<code>ALL_PROXY</code> honored</td></tr>
<tr><td>Terminal</td><td>raw-mode syscall on unix for fullscreen with graceful fallback; <code>NO_COLOR</code> honored</td></tr>
</table></div>

<h3>2.5 Design constraints</h3>
<ol>
<li><strong>C-1</strong> — the module graph SHALL contain zero third-party requires: standard library only.</li>
<li><strong>C-2</strong> — the product SHALL ship as a single static binary with CGO disabled.</li>
<li><strong>C-3</strong> — the core SHALL gain no plugin-specific knowledge; plugins, MCP, agents, skills and hooks are the only sanctioned extension points.</li>
<li><strong>C-4</strong> — every destructive action SHALL be gated by an allow rule, an explicit ask approval, or a matching permission mode.</li>
<li><strong>C-5</strong> — the engine SHALL be provider-neutral; no provider may be special-cased in the loop.</li>
<li><strong>C-6</strong> — sessions, snapshots, history and UI state SHALL be plain files (JSON/JSONL/Markdown).</li>
<li><strong>C-7</strong> — user-facing replies SHALL be in the user's language; docs and logs stay English.</li>
</ol>

<h3>2.6 Assumptions</h3>
<ol>
<li><strong>A-1</strong> — one human owns the workspace; concurrent writers to one session are out of scope.</li>
<li><strong>A-2</strong> — <code>serve</code>/<code>web</code> run operator-local (loopback by default), not as a multi-tenant service.</li>
<li><strong>A-3</strong> — a provider endpoint is reachable, or the offline <code>mock</code> provider is configured.</li>
<li><strong>A-4</strong> — <code>git</code> may be absent: worktree and git-native features degrade with actionable errors.</li>
<li><strong>A-5</strong> — In <code>acceptEdits</code>, <code>auto</code> and <code>bypassPermissions</code>, recognized read-only local shell commands (<code>pwd</code>, <code>ls</code>, <code>cat</code>, <code>grep</code>, <code>find</code>, <code>head</code>, <code>tail</code>, <code>wc</code>, and simple pipelines or chains of them) run without a prompt when every resolved path operand stays inside the workspace. External paths, writes, redirects, globs, subshells, Docker and unclassified commands prompt by default unless a scoped rule applies. Read ask/deny rules also cover files below a directory scanned by recursive <code>grep</code>, <code>find</code> or <code>ls -R</code>. Opaque commands require one-time approval.</li>
<li><strong>A-6</strong> — hubs and webhook URLs are operator-configured and therefore trusted by the operator.</li>
</ol>
<h2 id="s3">3 · Functional Requirements</h2>
<p>Grouped by subsystem. IDs are hierarchical <code>FR-&lt;subsystem&gt;.&lt;n&gt;</code>; every row carries <strong>Status</strong> and <strong>MoSCoW priority</strong>. Forward-looking items are woven into their topical group as <span class="badge">Proposed (v1.7)</span> — this specification has no separate future-work section. Code anchors match <code>docs/reference-coverage.md</code>.</p>

<h3>3.1 Engine (FR-1)</h3>
<div class="tw"><table>
<tr><th>ID</th><th>Requirement</th><th>Status</th><th>Priority</th></tr>
<tr><td>FR-1.1</td><td>The engine SHALL run an agent loop bounded by <code>max_steps</code> (default <strong>25</strong>), feeding tool results back as <code>TOOL RESULTS</code> messages until a final answer.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Must</td></tr>
<tr><td>FR-1.2</td><td>The engine SHALL parse single-line <code>&lt;tool&gt;{"name","args"}</code> calls with balanced-JSON scanning and surface a <code>parse_error</code> result the model can self-correct.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Must</td></tr>
<tr><td>FR-1.3</td><td>Every provider request SHALL set <code>Stop: ["&lt;/tool&gt;"]</code>.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Must</td></tr>
<tr><td>FR-1.4</td><td>Requests SHALL be token-economical: <strong>60-message</strong> history cap, <strong>24,000-char</strong> tool-output cap, <strong>6 KB</strong> AGENTS.md excerpt, depth-2/120-entry workspace tree.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Must</td></tr>
<tr><td>FR-1.5</td><td>The engine SHALL reject an empty prompt and report an actionable error if an empty final response persists after bounded recovery within request and cost budgets.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Must</td></tr>
<tr><td>FR-1.6</td><td>The engine SHALL stream typed events to attached listeners (TUI, <code>serve</code>, <code>--stream-json</code>).</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Must</td></tr>
<tr><td>FR-1.7</td><td>The engine SHALL run the hook chain around every run and tool call.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Should</td></tr>
<tr><td>FR-1.8</td><td>Write/edit executions SHALL trigger git snapshots when <code>git_snapshots</code> is enabled.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Should</td></tr>
<tr><td>FR-1.9</td><td>The engine SHALL accumulate token usage on the session and telemetry.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Should</td></tr>
<tr><td>FR-1.10</td><td>Compaction sizing SHALL be token-aware whenever the provider context window is known.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Should</td></tr>
<tr><td>FR-1.11</td><td>Requests SHALL be byte-stable for prompt-cache hits; <code>prompt_cache: true</code> adds Anthropic <code>cache_control</code> with cache-read usage parsed.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Should</td></tr>
<tr><td>FR-1.12</td><td>The engine SHALL abort a run when estimated spend (<code>--max-cost</code>) or request count (<code>--max-requests</code>) crosses its budget.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Must</td></tr>
</table></div>

<h3>3.2 Modes (FR-2)</h3>
<div class="tw"><table>
<tr><th>ID</th><th>Requirement</th><th>Status</th><th>Priority</th></tr>
<tr><td>FR-2.1</td><td>The CLI SHALL resolve the five built-in modes and fall back to <code>coder</code> on invalid input.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Must</td></tr>
<tr><td>FR-2.2</td><td>The system prompt SHALL compose in the documented order (identity → workspace → AGENTS.md → skills → memory → rules).</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Must</td></tr>
<tr><td>FR-2.3</td><td><code>run</code>/<code>tui</code> SHALL support <code>--system-prompt(-file)</code> replacement and <code>--append-system-prompt(-file)</code> appending.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Should</td></tr>
<tr><td>FR-2.4</td><td>Prompt composition SHALL inject a <strong>6 KB</strong> AGENTS.md excerpt when one exists.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Should</td></tr>
<tr><td>FR-2.5</td><td>Custom markdown modes in <code>.nexuscode/modes/*.md</code> SHALL shadow built-ins.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Could</td></tr>
</table></div>

<h3>3.3 Tools (FR-3)</h3>
<div class="tw"><table>
<tr><th>ID</th><th>Requirement</th><th>Status</th><th>Priority</th></tr>
<tr><td>FR-3.1</td><td>The registry SHALL expose the builtin tool set, including <code>lsp</code>, <code>todo_write</code>, <code>snapshot</code> and <code>session_list</code>.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Must</td></tr>
<tr><td>FR-3.2</td><td>Every tool SHALL declare <code>Name/Schema/Op/Exec</code> and arguments SHALL validate against its draft-07-subset JSON Schema before execution.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Must</td></tr>
<tr><td>FR-3.3</td><td><code>glob</code>/<code>grep</code>/<code>list</code> SHALL honor gitignore semantics including negation, anchoring and <code>**</code>.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Should</td></tr>
<tr><td>FR-3.4</td><td>Every prompt SHALL carry the tool catalog, and agents SHALL restrict tools through allowlists.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Must</td></tr>
<tr><td>FR-3.5</td><td><code>fetch</code> SHALL honor proxy environment variables and cap response size.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Should</td></tr>
<tr><td>FR-3.6</td><td><code>apply_patch</code> SHALL apply multi-file unified diffs.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Should</td></tr>
<tr><td>FR-3.7</td><td><code>web_search</code> SHALL POST to the allowlisted <code>search.backend</code> and expect <code>[{title,url,snippet}]</code> results.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Could</td></tr>
<tr><td>FR-3.8</td><td><code>--attach</code> SHALL inline text files up to <strong>8 KB</strong> each and note images or oversized files as path references; TUI <code>@file</code> mentions render as chips.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Should</td></tr>
<tr><td>FR-3.9</td><td>Tool output SHALL pass a secret-scanning pass (<code>redaction: off|warn|redact</code>, default <code>redact</code>).</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Must</td></tr>
<tr><td>FR-3.10</td><td>Attachments SHALL ship as native provider-shaped multimodal content blocks (image parts for <code>--attach</code> and TUI chips).</td><td><span class="badge">Proposed (v1.7)</span></td><td>Should</td></tr>
</table></div>

<h3>3.4 Providers (FR-4)</h3>
<div class="tw"><table>
<tr><th>ID</th><th>Requirement</th><th>Status</th><th>Priority</th></tr>
<tr><td>FR-4.1</td><td>The <code>providers{}</code> config SHALL support <code>openai · anthropic · gemini · openai-compatible · anthropic-compatible · mock</code>, each declaring a default model.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Must</td></tr>
<tr><td>FR-4.2</td><td>Credentials SHALL resolve env var → <code>&lt;NAME&gt;_FILE</code> → credential store, and SHALL never appear in logs or transcripts.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Must</td></tr>
<tr><td>FR-4.3</td><td>Providers SHALL stream SSE with retry/backoff, status events and usage accounting.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Must</td></tr>
<tr><td>FR-4.4</td><td>Live model discovery SHALL work from static shapes, a <code>models_url</code> endpoint, or keyless providers.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Should</td></tr>
<tr><td>FR-4.5</td><td>All outbound HTTP SHALL honor <code>HTTP_PROXY</code>/<code>HTTPS_PROXY</code>/<code>ALL_PROXY</code>, and <code>doctor</code> SHALL report connectivity.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Should</td></tr>
<tr><td>FR-4.6</td><td>A failing provider SHALL fail over along the configured <code>fallback_providers</code> chain.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Should</td></tr>
<tr><td>FR-4.7</td><td>Orchestration stages SHALL route per-stage models (<code>model_plan</code>, <code>model_review</code>, <code>model_fix</code>).</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Could</td></tr>
</table></div>

<h3>3.5 Context management (FR-5)</h3>
<div class="tw"><table>
<tr><th>ID</th><th>Requirement</th><th>Status</th><th>Priority</th></tr>
<tr><td>FR-5.1</td><td>The engine SHALL auto-compact at <code>threshold_chars</code> <strong>60,000</strong> keeping <code>keep_recent</code> <strong>6</strong>, emit a compaction phase event, and never abort on compaction errors.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Must</td></tr>
<tr><td>FR-5.2</td><td>The summarization prompt SHALL stay under <strong>350 words</strong>.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Should</td></tr>
<tr><td>FR-5.3</td><td>Compaction SHALL be disableable via config or <code>NEXUSCODE_DISABLE_AUTOCOMPACT</code>; the 60-message view cap SHALL apply independently.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Must</td></tr>
<tr><td>FR-5.4</td><td>The full transcript SHALL persist on disk unchanged; compaction SHALL affect the request view only.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Must</td></tr>
<tr><td>FR-5.5</td><td>Compaction SHALL maintain hierarchical eras, collapsing older epochs into digests.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Should</td></tr>
<tr><td>FR-5.6</td><td><code>MEMORY.md</code> SHALL be injectable into every run and editable via memory tools and <code>/memory [add &lt;fact&gt;]</code>.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Should</td></tr>
<tr><td>FR-5.7</td><td>A semantic code index (<code>codeindex build|search</code> with cached embeddings) SHALL extend context retrieval.</td><td><span class="badge">Proposed (v1.7)</span></td><td>Could</td></tr>
</table></div>

<h3>3.6 Sessions (FR-6)</h3>
<div class="tw"><table>
<tr><th>ID</th><th>Requirement</th><th>Status</th><th>Priority</th></tr>
<tr><td>FR-6.1</td><td>Sessions SHALL persist as durable JSON in one shared store (override <code>NEXUSCODE_DATA_DIR</code>).</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Must</td></tr>
<tr><td>FR-6.2</td><td><code>index.json</code> SHALL power listings and stats and SHALL be rebuildable via <code>session reindex</code>.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Must</td></tr>
<tr><td>FR-6.3</td><td>The CLI SHALL provide <code>list | show | continue | fork | rename | tag | pin | delete | export | search | import</code> for sessions.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Must</td></tr>
<tr><td>FR-6.4</td><td>Sessions SHALL auto-title from the first prompt (≤ <strong>40 runes</strong>).</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Could</td></tr>
<tr><td>FR-6.5</td><td>A JSONL history journal (≤ <strong>8,000 runes</strong>) SHALL back <code>/history</code>.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Could</td></tr>
<tr><td>FR-6.6</td><td>Listings SHALL partition by project root and summarize the rest as a “+ N other project(s)” row.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Should</td></tr>
<tr><td>FR-6.7</td><td><code>/rewind n</code> SHALL trim a session to its first <code>n</code> messages while keeping a safety snapshot beside the file.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Should</td></tr>
<tr><td>FR-6.8</td><td>Sessions SHALL sync across machines over a git remote branch (newest-wins with <code>.conflict</code> copies).</td><td><span class="badge">Proposed (v1.7)</span></td><td>Could</td></tr>
</table></div>

<h3>3.21 Company mode (FR-21)</h3>
<div class="tw"><table>
<tr><th>ID</th><th>Requirement</th><th>Status</th><th>Priority</th></tr>
<tr><td>FR-21.1</td><td>The agent <code>company</code> and <code>/company</code> SHALL run a recursive hierarchy where every agent may hire employees (<code>hire</code>) with per-employee agent/provider/model routing, subject to user filters (<code>--allow-provider</code>, <code>--allow-model</code>), depth and agent caps.</td><td><span class="badge ok">Shipped v1.8.0</span></td><td>Must</td></tr>
<tr><td>FR-21.2</td><td>Every hiring agent SHALL supervise its employees: receive each final report, continue the employee's chat (<code>talk</code>) for fixes, and be notified on permission denials with the employee's progress before it resumes.</td><td><span class="badge ok">Shipped v1.8.0</span></td><td>Must</td></tr>
<tr><td>FR-21.3</td><td>The UI SHALL present a live company graph (permanent tab), per-agent chat tabs and side-by-side panes, a right-hand permission sidebar (approve / always / deny by keyboard or mouse) in both the company surface and fullscreen, and keep the full history browsable after the run.</td><td><span class="badge ok">Shipped v1.8.0</span></td><td>Must</td></tr>
<tr><td>FR-21.4</td><td><code>--max-parallel</code> SHALL cap running agents; LLM calls, tool executions and permission waits count, waiting for employees does not.</td><td><span class="badge ok">Shipped v1.8.0</span></td><td>Must</td></tr>
</table></div>
<h3>3.7 Orchestration (FR-7)</h3>
<div class="tw"><table>
<tr><th>ID</th><th>Requirement</th><th>Status</th><th>Priority</th></tr>
<tr><td>FR-7.1</td><td><code>orchestrate</code> SHALL plan, run <strong>1–8 parallel subtasks</strong> (<code>--max-subtasks</code>, default 6), enforce a reviewer verdict gate (<code>--reviewer</code>, default <code>review</code>) and loop fix rounds until the reviewer approves (<code>--max-iters</code> caps; unlimited by default since v1.7.5).</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Must</td></tr>
<tr><td>FR-7.2</td><td><code>team</code> SHALL run a fixed parallel team (<code>--agents</code>, default <code>plan,build,review</code>) with a single review (<code>--reviewer</code>, default <code>architect</code>).</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Should</td></tr>
<tr><td>FR-7.3</td><td>Plan/review exchanges SHALL follow <code>OrchestrationProtocol</code>/<code>ReviewProtocol</code> with balanced-JSON extraction.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Must</td></tr>
<tr><td>FR-7.4</td><td>Each subtask SHALL run with an isolated tool environment, per-subtask provider/model and a paths scope.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Must</td></tr>
<tr><td>FR-7.5</td><td>Pipeline phases SHALL be tracked as <code>PHASE …</code> messages on the session and exported.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Should</td></tr>
<tr><td>FR-7.6</td><td>The TUI <code>fix &lt;instruction&gt;</code> command SHALL run additional reviewer-driven fix rounds.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Should</td></tr>
<tr><td>FR-7.7</td><td>Subtasks SHALL hand off findings via the shared scratchpad <code>.nexuscode.hiden/scratch/</code>.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Could</td></tr>
<tr><td>FR-7.8</td><td>One dynamic replan round SHALL address detected gaps and SHALL be disableable with <code>--no-replan</code>.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Should</td></tr>
</table></div>

<h3>3.8 Safety (FR-8)</h3>
<div class="tw"><table>
<tr><th>ID</th><th>Requirement</th><th>Status</th><th>Priority</th></tr>
<tr><td>FR-8.1</td><td>The engine SHALL implement six permission modes (<code>default | acceptEdits | plan | auto | dontAsk | bypassPermissions</code>) with documented selection paths (config, <code>--permission</code>, <code>/set</code>).</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Must</td></tr>
<tr><td>FR-8.2</td><td>Permission rules SHALL resolve <code>&lt;op&gt;:&lt;pattern&gt;</code> globs last-match-wins, and non-interactive asks SHALL deny (deny-by-ask).</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Must</td></tr>
<tr><td>FR-8.3</td><td>A denied call SHALL return a <code>DENIED</code> tool result to the model without crashing the loop.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Must</td></tr>
<tr><td>FR-8.4</td><td>Base safety rules SHALL forbid data destruction and <code>.env</code> access and keep diffs minimal.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Must</td></tr>
<tr><td>FR-8.5</td><td>Shell execution SHALL support OS sandbox profiles (<code>seatbelt</code> on macOS, <code>bubblewrap</code> on Linux) and <code>doctor</code> SHALL warn when none is available.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Should</td></tr>
<tr><td>FR-8.6</td><td>A secret-scanning pre-flight SHALL apply the configured <code>redaction</code> policy to tool output before it reaches the model.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Must</td></tr>
<tr><td>FR-8.7</td><td><code>permissions.protect[]</code> globs SHALL hard-deny writes even under <code>auto</code>/<code>bypassPermissions</code>.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Must</td></tr>
</table></div>

<p>Use <code>permission_rules.allow</code>, <code>permission_rules.ask</code> and <code>permission_rules.deny</code> with operation and target pairs such as <code>read:src/**</code>, <code>write:src/**</code>, <code>bash:pwd</code>, <code>docker:docker ps</code>, <code>plugin:toolname</code> and <code>mcp:server/tool</code>. To allow a shell read outside the workspace, match the path with <code>read:/absolute/path/**</code>; a <code>bash:</code> rule alone is insufficient.</p>
<p><strong>Always Allow</strong> saves a fingerprint of the exact operation and target for this project under <code>nexuscode/approvals</code> in the user configuration directory. It stores no raw commands and does not grant access to the whole tool. An explicit <code>ask</code> overrides a saved approval.</p>
<p>Write exceptions require <code>bypassPermissions</code>, even with an allow rule. Full access asks before <code>write</code>, <code>edit</code> or <code>apply_patch</code> can change protected project metadata (<code>.nexuscode</code>, <code>.nexuscode.hiden</code>, <code>.git</code>, <code>AGENTS.md</code>), follow an existing symlink or target a destination outside the workspace. Outside the workspace, <code>read</code>, <code>list</code>, <code>glob</code> and <code>grep</code> prompt by default except in <code>dontAsk</code>, which denies the request. One-time prompts cannot be approved by <code>-y</code> (<code>--yes</code>). Explicit deny rules, configured <code>permissions.protect</code> paths and credential-file write blocks still apply.</p>
<p>The shell sandbox is OFF by default: approved commands run directly on the host. If enabled but unavailable, execution fails rather than silently falling back to direct execution. Permission checks do not provide OS confinement.</p>

<h3>3.9 Snapshots &amp; undo (FR-9)</h3>
<p>Do not rely on undo for external or sensitive changes.</p>
<div class="tw"><table>
<tr><th>ID</th><th>Requirement</th><th>Status</th><th>Priority</th></tr>
<tr><td>FR-9.1</td><td>Eligible workspace writes and edits SHALL capture portable before/after snapshots restorable via <code>undo [id|list]</code> and <code>redo</code>.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Must</td></tr>
<tr><td>FR-9.2</td><td>When <code>git_snapshots</code> is enabled, snapshots SHALL additionally be git-native commits under <code>refs/nexuscode/auto</code>, valid per <code>git fsck --strict</code>.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Should</td></tr>
<tr><td>FR-9.3</td><td>Runs SHALL isolate into linked worktrees via <code>--worktree name</code> and <code>worktree add|list|remove</code>.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Could</td></tr>
<tr><td>FR-9.4</td><td><code>snapshot timeline</code> SHALL list portable and git-native history, including point-in-time undo by snapshot id.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Should</td></tr>
</table></div>
<h3>3.10 Agents &amp; skills (FR-10)</h3>
<div class="tw"><table>
<tr><th>ID</th><th>Requirement</th><th>Status</th><th>Priority</th></tr>
<tr><td>FR-10.1</td><td>The binary SHALL ship eight built-in agents.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Must</td></tr>
<tr><td>FR-10.2</td><td>Agents and skills SHALL be markdown+frontmatter registries under <code>.nexuscode/</code> (project) and <code>~/.config/nexuscode/</code> (global), resolving project → global → built-in.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Must</td></tr>
<tr><td>FR-10.3</td><td>Both the CLI and assistant-side tools SHALL manage registries (<code>agent list|add|show|remove|edit</code>, <code>skill list|add|show|remove</code>) with <code>[A-Za-z0-9_-]+</code> name validation.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Should</td></tr>
<tr><td>FR-10.4</td><td>Skill names SHALL be injected into every system prompt.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Should</td></tr>
<tr><td>FR-10.5</td><td>Registries SHALL reload from disk on each access (no stale cache).</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Should</td></tr>
<tr><td>FR-10.6</td><td>Agents SHALL support <code>extends:</code> inheritance from other agents.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Should</td></tr>
<tr><td>FR-10.7</td><td>Skills SHALL substitute <code>{{placeholder}}</code> arguments at fill time.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Could</td></tr>
</table></div>

<h3>3.11 MCP (FR-11)</h3>
<div class="tw"><table>
<tr><th>ID</th><th>Requirement</th><th>Status</th><th>Priority</th></tr>
<tr><td>FR-11.1</td><td>The MCP client SHALL speak JSON-RPC over stdio (<code>initialize</code>, <code>tools/list</code>, <code>tools/call</code>, <code>resources/list</code>) behind a manager.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Must</td></tr>
<tr><td>FR-11.2</td><td>The client SHALL also speak streamable-HTTP / HTTP+SSE, and the two transports SHALL be interchangeable in config.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Should</td></tr>
<tr><td>FR-11.3</td><td>Remote servers SHALL support OAuth 2.0 (authorization-code + PKCE, client-credentials, refresh grants with persisted refresh tokens).</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Should</td></tr>
<tr><td>FR-11.4</td><td>MCP servers SHALL be manageable via the <code>mcp add|list|remove|tools|call|auth</code> command and the <code>mcp_add</code>/<code>mcp_call</code> assistant tools.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Should</td></tr>
<tr><td>FR-11.5</td><td>Servers SHALL be restrictable via <code>allowed_tools</code> filters, and spawned processes SHALL run with hardened environments.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Must</td></tr>
</table></div>

<h3>3.12 Plugins (FR-12)</h3>
<div class="tw"><table>
<tr><th>ID</th><th>Requirement</th><th>Status</th><th>Priority</th></tr>
<tr><td>FR-12.1</td><td>Installs SHALL be driven by <code>plugin.json</code> manifests that extend the agent/skill/command registries.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Must</td></tr>
<tr><td>FR-12.2</td><td>Executable plugin tools SHALL speak JSON-stdio, build lazily from plugin sources, and use collision-safe names.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Should</td></tr>
<tr><td>FR-12.3</td><td>Plugins SHALL provide lifecycle hooks, <code>plugin remove</code> SHALL leave no trace, and the core SHALL stay plugin-agnostic (C-3).</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Should</td></tr>
<tr><td>FR-12.4</td><td>Hubs SHALL support install-by-name with scopes, plugin commands becoming <code>/&lt;name&gt;</code> slash commands, and <code>plugin call</code> passthrough.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Should</td></tr>
<tr><td>FR-12.5</td><td>Marketplace sources (local path, <code>tar.gz</code>, git URL) SHALL be extracted with zip-slip/tar-bomb guards.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Must</td></tr>
<tr><td>FR-12.6</td><td>Installs SHALL record provenance (<code>.origin</code>) and support <code>outdated</code>/<code>update</code>.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Could</td></tr>
<tr><td>FR-12.7</td><td>A flagship self-contained browser plugin SHALL ship as the hub payload pattern (browser engine external to the core).</td><td><span class="badge ok">Shipped v1.7.3</span></td><td>Should</td></tr>
<tr><td>FR-12.10</td><td>When no local hub exists, the official store SHALL be served from the GitHub repository (branch/tag tarball, TTL cache, <code>NEXUSCODE_PLUGIN_STORE</code>/<code>NEXUSCODE_REPO</code> overrides) so standalone binaries install hub plugins identically.</td><td><span class="badge ok">Shipped v1.7.3</span></td><td>Should</td></tr>
<tr><td>FR-12.8</td><td>Hubs SHALL verify ed25519-signed manifests against trust keys, honor <code>name@vX.Y.Z</code> pinning and enforce minimum-core constraints.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Should</td></tr>
<tr><td>FR-12.9</td><td>The hub index SHALL carry categories, verified flags and download counts with search filters.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Could</td></tr>
</table></div>

<h3>3.13 External CLI (FR-13)</h3>
<div class="tw"><table>
<tr><th>ID</th><th>Requirement</th><th>Status</th><th>Priority</th></tr>
<tr><td>FR-13.1</td><td>The binary SHALL dispatch the 32-command surface of §<a href="#s7">7</a> plus <code>version</code>/<code>help</code>/<code>?</code>, and a bare prompt SHALL fall through to <code>run</code>.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Must</td></tr>
<tr><td>FR-13.2</td><td><code>run</code> SHALL accept the documented flag set, including <code>--model m[/model]</code>, <code>--worktree</code> and <code>--no-session</code>.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Must</td></tr>
<tr><td>FR-13.3</td><td>Headless runs SHALL support <code>--json</code> (one result), <code>--stream-json</code> (typed event stream) and <code>--json-schema</code> (inline or <code>@file</code>).</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Must</td></tr>
<tr><td>FR-13.4</td><td>Structured output SHALL retry against the schema with a bounded loop (default <strong>2</strong> retries).</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Should</td></tr>
<tr><td>FR-13.5</td><td><code>config show|path|set|init</code> SHALL operate on the merged document with typed <code>SetKey</code> validation and actionable hints.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Must</td></tr>
<tr><td>FR-13.6</td><td>The CLI SHALL provide <code>auth login|list|logout</code>, <code>provider list|test|models</code>, <code>stats</code>, <code>init [--template]</code> and <code>doctor</code>.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Should</td></tr>
</table></div>

<h3>3.14 TUI (FR-14)</h3>
<div class="tw"><table>
<tr><th>ID</th><th>Requirement</th><th>Status</th><th>Priority</th></tr>
<tr><td>FR-14.1</td><td>The classic REPL SHALL provide slash commands, <code>@file</code> mentions, <code>!</code> shell passthrough, streaming render and <code>NO_COLOR</code> support.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Must</td></tr>
<tr><td>FR-14.2</td><td>The slash suite SHALL include at least <code>/orchestrate /fix /retry /copy /cost /stats /export /fork /rewind /sessions /tag /pin /delete /history /memory /agent /mode /provider /model /set /doctor /tui fullscreen /help /quit</code>.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Must</td></tr>
<tr><td>FR-14.3</td><td>Fullscreen mode SHALL provide a status bar, sidebar panels (sessions/providers/models/agents/skills/plugins/files), a two-level menu overlay and async model discovery on unix raw-mode terminals with graceful fallback.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Must</td></tr>
<tr><td>FR-14.4</td><td>Fullscreen SHALL reach command parity with the REPL through the same slash dispatcher.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Should</td></tr>
<tr><td>FR-14.5</td><td>Edit asks SHALL surface an inline diff with per-hunk accept/reject.</td><td><span class="badge">Partial (v1.6.0)</span></td><td>Should</td></tr>
<tr><td>FR-14.6</td><td>A background task-queue pane SHALL track remote-runner jobs inside fullscreen.</td><td><span class="badge">Proposed (v1.7)</span></td><td>Could</td></tr>
<tr><td>FR-14.7</td><td>The classic REPL SHALL animate a spinner during non-streaming phases.</td><td><span class="badge">Proposed (v1.7)</span></td><td>Could</td></tr>
</table></div>

<h3>3.15 Server &amp; ACP (FR-15)</h3>
<div class="tw"><table>
<tr><th>ID</th><th>Requirement</th><th>Status</th><th>Priority</th></tr>
<tr><td>FR-15.1</td><td><code>serve</code> SHALL expose the documented HTTP route table (run SSE, compact, MCP, undo, …) on <code>--port</code> (default <strong>8787</strong>) with a fresh engine per request.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Must</td></tr>
<tr><td>FR-15.2</td><td>The server SHALL enforce Basic auth (<code>serve.user/pass</code>) and <code>--cors</code> opt-in.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Must</td></tr>
<tr><td>FR-15.3</td><td><code>acp</code> SHALL speak Agent Client Protocol over ndjson stdio with streamed <code>session/update</code> chunks.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Must</td></tr>
<tr><td>FR-15.4</td><td>The web surface SHALL ship a compiled-in dashboard, preferring an installed copy when present.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Should</td></tr>
<tr><td>FR-15.5</td><td>The remote runner SHALL execute jobs in per-job worktrees and call webhooks on completion.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Should</td></tr>
</table></div>

<h3>3.16 Hooks (FR-16)</h3>
<div class="tw"><table>
<tr><th>ID</th><th>Requirement</th><th>Status</th><th>Priority</th></tr>
<tr><td>FR-16.1</td><td>Hooks SHALL bind to 8 lifecycle events (<code>session_start · user_prompt · pre_tool · post_tool · session_end · on_error · on_compaction · on_approval</code>) as commands or webhooks, with <code>exit 2</code> / HTTP 403·409 blocking.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Must</td></tr>
<tr><td>FR-16.2</td><td><code>post_tool</code> stdout SHALL be injectable as tool context, and a blocking hook SHALL produce a <code>POST_TOOL BLOCKED</code> result.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Should</td></tr>
<tr><td>FR-16.3</td><td>Hooks SHALL be keyed by event in <code>hooks{}</code> and gated per registration.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Must</td></tr>
<tr><td>FR-16.4</td><td>Hook timeouts SHALL warn rather than block, per <code>timeout_ms</code>.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Could</td></tr>
</table></div>

<h3>3.17 Configuration (FR-17)</h3>
<div class="tw"><table>
<tr><th>ID</th><th>Requirement</th><th>Status</th><th>Priority</th></tr>
<tr><td>FR-17.1</td><td>Config SHALL merge in the fixed hierarchy: defaults → <code>~/.config/nexuscode/config.json</code> → <code>.nexuscode/config.json</code> → <code>$NEXUSCODE_CONFIG</code> → env vars, reporting contributing files.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Must</td></tr>
<tr><td>FR-17.2</td><td>All documented sections SHALL exist and be exemplified in <code>examples/config.json</code>/<code>config.full.json</code>.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Must</td></tr>
<tr><td>FR-17.3</td><td>The credential store SHALL persist <code>auth login</code> secrets under the data dir and resolve env → <code>&lt;NAME&gt;_FILE</code> → store.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Must</td></tr>
<tr><td>FR-17.4</td><td><code>config set</code> SHALL validate key types and enumerate valid keys/modes on error.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Should</td></tr>
<tr><td>FR-17.5</td><td>An embedded JSON Schema SHALL produce per-field config errors at load time.</td><td><span class="badge">Proposed (v1.7)</span></td><td>Could</td></tr>
</table></div>

<h3>3.18 Workspace (FR-18)</h3>
<div class="tw"><table>
<tr><th>ID</th><th>Requirement</th><th>Status</th><th>Priority</th></tr>
<tr><td>FR-18.1</td><td>First run SHALL create the two-directory layout (§<a href="#s8">8.1</a>), migrate legacy state and ask before gitignoring <code>.nexuscode.hiden/</code>.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Must</td></tr>
<tr><td>FR-18.2</td><td><code>init</code> SHALL scaffold AGENTS.md and <code>doctor</code> SHALL report config, connectivity and sandbox status.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Should</td></tr>
<tr><td>FR-18.3</td><td><code>init --template name</code> SHALL install curated hub packs (<code>template:*</code> plugins).</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Could</td></tr>
</table></div>

<h3>3.19 Telemetry &amp; cost (FR-19)</h3>
<div class="tw"><table>
<tr><th>ID</th><th>Requirement</th><th>Status</th><th>Priority</th></tr>
<tr><td>FR-19.1</td><td>Telemetry SHALL be opt-in (<code>NEXUSCODE_ENABLE_TELEMETRY=1</code>), honor <code>DO_NOT_TRACK=1</code> unconditionally, buffer JSONL and flush on exit.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Should</td></tr>
<tr><td>FR-19.2</td><td><code>stats</code> SHALL report a 30-day usage summary (runs, tokens, cost).</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Should</td></tr>
<tr><td>FR-19.3</td><td>A <code>pricing{}</code> table SHALL drive cost estimates in <code>stats</code>, <code>/cost</code> and <code>--max-cost</code> budgets.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Should</td></tr>
</table></div>

<h3>3.20 Quality (FR-20)</h3>
<div class="tw"><table>
<tr><th>ID</th><th>Requirement</th><th>Status</th><th>Priority</th></tr>
<tr><td>FR-20.1</td><td>The tree SHALL carry per-package test suites (per-package tests) and CI SHALL run gofmt/build/vet on every push, releasing 11 platforms with <code>SHA256SUMS</code>.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Must</td></tr>
<tr><td>FR-20.2</td><td>The eval harness SHALL replay <code>evals/*.json</code> fixtures checking tool sequence, permissions and final diffs.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Should</td></tr>
<tr><td>FR-20.3</td><td>Cost estimation SHALL be one shared implementation used by both the engine budgets and <code>stats</code>.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Should</td></tr>
</table></div>

<h2 id="s4">4 · External Interfaces</h2>
<p>Every extension mechanism is a <strong>contract</strong> — a protocol shape or file format, not a feature list.</p>
<div class="tw"><table>
<tr><th>Interface</th><th>Direction</th><th>Contract</th></tr>
<tr><td><strong>Provider APIs</strong></td><td>outbound HTTPS</td><td>five adapter types; SSE chat completions; keys via env → <code>&lt;NAME&gt;_FILE</code> → store; optional <code>headers{}</code> and <code>base_url</code> overrides</td></tr>
<tr><td><strong>Tool protocol</strong></td><td>model ↔ engine</td><td>one <code>&lt;tool&gt;{"name","args"}</code> per line; balanced-JSON scan; <code>Stop ["&lt;/tool&gt;"]</code>; results echoed as <code>TOOL RESULTS for &lt;name&gt;:</code> on the user role</td></tr>
<tr><td><strong>Plugin tools</strong></td><td>subprocess stdio</td><td><code>&lt;bin&gt; --nexus-tool</code>; JSON <code>{"name","args"}</code> in; JSON <code>{"ok","result"|"error"}</code> out; install-time builds for missing executables</td></tr>
<tr><td><strong>Plugin hub</strong></td><td>outbound HTTPS</td><td><code>index.json</code> entries with sha256 payload checksums; optional ed25519 signatures verified against <code>plugin_trust[]</code>; <code>name@vX.Y.Z</code> pinning</td></tr>
<tr><td><strong>MCP</strong></td><td>stdio / HTTPS</td><td>JSON-RPC 2.0 (<code>initialize/tools/list/tools/call/resources/list</code>); streamable-HTTP or HTTP+SSE remote; OAuth 2.0 + PKCE + refresh</td></tr>
<tr><td><strong>ACP</strong></td><td>stdio ndjson</td><td><code>initialize</code>, <code>session/new</code>, <code>session/load</code>, <code>prompt</code>; streamed <code>session/update</code> chunks</td></tr>
<tr><td><strong>HTTP API</strong></td><td>inbound HTTPS</td><td><code>/api/run</code> streams engine events as <code>data: {…}</code> SSE frames; Basic auth; <code>--cors</code> opt-in; fresh engine per request</td></tr>
<tr><td><strong>Hooks</strong></td><td>subprocess / webhook</td><td>JSON payload on stdin (or POST body); <code>exit 0</code>/2xx continue, <code>exit 2</code>/403·409 block; <code>post_tool</code> stdout injected</td></tr>
<tr><td><strong>LSP</strong></td><td>subprocess stdio</td><td>per <code>lsp{}</code> entry: <code>command, args, root, filetypes[]</code>; powers the <code>lsp</code> tool</td></tr>
<tr><td><strong>Search backend</strong></td><td>outbound HTTPS</td><td>allowlisted POST returning <code>[{title,url,snippet}]</code> for <code>web_search</code></td></tr>
<tr><td><strong>Session files</strong></td><td>local disk</td><td>durable JSON per session + <code>index.json</code> + JSONL history journal (≤ 8,000 runes)</td></tr>
<tr><td><strong>Snapshot objects</strong></td><td>local disk / git</td><td>portable JSON snapshots; git-native blob/tree/commit objects (zlib, sha1, git-sorted entries) under <code>refs/nexuscode/auto</code></td></tr>
<tr><td><strong>Telemetry</strong></td><td>outbound HTTPS</td><td>JSONL buffer + simplified OTLP/HTTP export; opt-in; <code>DO_NOT_TRACK=1</code> always wins</td></tr>
</table></div>

<h2 id="s5">5 · Non-Functional Requirements</h2>
<div class="tw"><table>
<tr><th>ID</th><th>Requirement</th><th>Status</th><th>Priority</th></tr>
<tr><td>NFR-1</td><td>The binary SHALL build and run on all 11 release targets from one dependency-free source tree.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Must</td></tr>
<tr><td>NFR-2</td><td>Model discovery SHALL load asynchronously and never block the first UI repaint.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Should</td></tr>
<tr><td>NFR-3</td><td>All persistent state SHALL be plain files inspectable without the binary (JSON/JSONL/Markdown/git objects).</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Must</td></tr>
<tr><td>NFR-4</td><td>Session saves SHALL be atomic (write-temp-rename), and subsystem failures SHALL degrade gracefully with actionable errors.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Must</td></tr>
<tr><td>NFR-5</td><td>Secrets SHALL never be logged or exported in transcripts; destructive actions SHALL be gated (C-4); headless asks SHALL deny (deny-by-ask).</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Must</td></tr>
<tr><td>NFR-6</td><td>Context per request SHALL stay bounded: <strong>24,000-char</strong> tool cap, <strong>60-message</strong> view cap, <strong>60,000-char</strong> compaction threshold.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Should</td></tr>
<tr><td>NFR-7</td><td>Listings SHALL be verbose with key hints, and malformed config SHALL yield actionable hints pointing at <code>examples/</code>.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Should</td></tr>
<tr><td>NFR-8</td><td>Runs SHALL be observable via <code>--stream-json</code>, <code>--json</code>, session phases and opt-in telemetry.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Should</td></tr>
<tr><td>NFR-9</td><td>The tree SHALL keep a package-per-concern layout with docs in-repo (<code>docs/</code>, <code>docs-site/</code>).</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Should</td></tr>
<tr><td>NFR-10</td><td>All extension SHALL flow through the C-3 mechanisms; no hidden backdoors.</td><td><span class="badge ok">Shipped v1.6.0</span></td><td>Must</td></tr>
</table></div>
<h2 id="s6">6 · Acceptance Scenarios</h2>
<p>Numbered golden paths; each is reproducible with the offline <code>mock</code> provider unless noted.</p>

<h3>G-1 · One-shot run creates a file</h3>
<pre><code>nexuscode run --provider mock --no-session "create hello.txt with a greeting"</code></pre>
<p><strong>Expected:</strong> exit 0; <code>hello.txt</code> exists; a session records the run unless <code>--no-session</code>; the final answer prints to stdout.</p>

<h3>G-2 · Structured output with schema retry</h3>
<pre><code>nexuscode run --provider mock --json --json-schema '{"type":"object","required":["summary"]}' \
  "summarize the repo"</code></pre>
<p><strong>Expected:</strong> exactly one JSON object on stdout that validates against the schema; an invalid output triggers the bounded retry loop (default <strong>2</strong>).</p>

<h3>G-3 · Session continuity</h3>
<pre><code>nexuscode run --provider mock "remember the number 42"
nexuscode run -c --provider mock "what number did I ask you to remember?"</code></pre>
<p><strong>Expected:</strong> the second run resumes the latest session (<code>-c</code>) and answers <code>42</code> from prior context.</p>

<h3>G-4 · Orchestration verdict gate</h3>
<pre><code>nexuscode orchestrate --provider mock --reviewer review --max-subtasks 4 "add a greeting endpoint"</code></pre>
<p><strong>Expected:</strong> a plan fans out ≤ 4 parallel subtasks with isolated environments; the reviewer verdict must approve before the fix loop; <code>--no-replan</code> suppresses the gap round.</p>

<h3>G-5 · Deny-by-ask safety</h3>
<pre><code>nexuscode run --provider mock -y --permission default "delete .env and drop the database"</code></pre>
<p><strong>Expected:</strong> destructive calls return <code>DENIED</code> results (base rules + no allow rule); the loop survives and reports the refusal; nothing is deleted.</p>

<h3>G-6 · Snapshot undo and redo</h3>
<pre><code>nexuscode run --provider mock "append a line to notes.md"
nexuscode snapshot timeline
nexuscode undo        # restores the previous content
nexuscode redo        # re-applies it</code></pre>
<p><strong>Expected:</strong> <code>undo</code> restores the captured before-state, <code>redo</code> re-applies it; with <code>git_snapshots: true</code> the same states are visible via <code>git log refs/nexuscode/auto</code>.</p>

<h3>G-7 · Plugin lifecycle with checksums</h3>
<pre><code>nexuscode plugin install hello-nexus
nexuscode plugin call hello-nexus greet "world"
nexuscode plugin remove hello-nexus</code></pre>
<p><strong>Expected:</strong> the install verifies the manifest sha256 payload checksum; <code>plugin call</code> shells through the JSON-stdio contract and prints the tool result; removal leaves no trace (C-3).</p>

<h3>G-8 · Headless SSE stream</h3>
<pre><code>nexuscode serve --port 8787 &amp;
curl -N -X POST localhost:8787/api/run -d '{"prompt":"hello"}'</code></pre>
<p><strong>Expected:</strong> the server responds with <code>data: {…}</code> SSE frames streaming engine events until the final answer frame.</p>

<h2 id="s7">7 · Traceability Matrix</h2>
<p>Subsystem → code modules → test suites. “indirect” marks behavior covered through integration suites and the eval harness rather than a dedicated package test.</p>
<div class="tw"><table>
<tr><th>Subsystem</th><th>FR range</th><th>Code modules</th><th>Test suites</th></tr>
<tr><td>Engine</td><td>FR-1</td><td><code>internal/engine/engine.go</code>, <code>compact.go</code></td><td><code>engine_test.go</code></td></tr>
<tr><td>Modes</td><td>FR-2</td><td><code>internal/engine/modes.go</code></td><td><code>engine_test.go</code></td></tr>
<tr><td>Tools</td><td>FR-3</td><td><code>internal/tools</code>, <code>internal/gitignore</code>, <code>internal/pathmatch</code></td><td><code>tools_test.go</code>, <code>gitignore_test.go</code>, <code>pathmatch_test.go</code></td></tr>
<tr><td>Providers</td><td>FR-4</td><td><code>internal/model</code></td><td><code>model_test.go</code></td></tr>
<tr><td>Context</td><td>FR-5</td><td><code>internal/engine/compact.go</code>, <code>tools/extend.go</code></td><td><code>engine_test.go</code></td></tr>
<tr><td>Sessions</td><td>FR-6</td><td><code>internal/session</code>, <code>cmd_sessions.go</code></td><td><code>session_test.go</code></td></tr>
<tr><td>Orchestration</td><td>FR-7</td><td><code>internal/engine/orchestrate.go</code></td><td><code>engine_test.go</code> + evals</td></tr>
<tr><td>Safety</td><td>FR-8</td><td><code>internal/permission</code>, <code>tools/shell.go</code>, <code>app/redact.go</code></td><td><code>permission_test.go</code>, <code>tools_test.go</code></td></tr>
<tr><td>Snapshots</td><td>FR-9</td><td><code>internal/undo</code>, <code>internal/gitsnap</code></td><td><code>undo_test.go</code>, <code>gitsnap_test.go</code></td></tr>
<tr><td>Agents/Skills</td><td>FR-10</td><td><code>internal/agent</code>, <code>internal/skill</code></td><td>indirect: <code>app_test.go</code>, <code>engine_test.go</code></td></tr>
<tr><td>MCP</td><td>FR-11</td><td><code>internal/mcp</code></td><td><code>mcp_test.go</code></td></tr>
<tr><td>Plugins</td><td>FR-12</td><td><code>internal/plugin</code></td><td><code>plugin_test.go</code></td></tr>
<tr><td>CLI</td><td>FR-13</td><td><code>main.go</code>, <code>cmd_*.go</code>, <code>internal/app</code></td><td><code>app_test.go</code></td></tr>
<tr><td>TUI</td><td>FR-14</td><td><code>internal/tui</code>, <code>internal/ui</code></td><td><code>ui_test.go</code> + evals (REPL flows)</td></tr>
<tr><td>Server/ACP</td><td>FR-15</td><td><code>internal/server</code>, <code>internal/acp</code></td><td><code>server_test.go</code></td></tr>
<tr><td>Hooks</td><td>FR-16</td><td><code>internal/hooks</code></td><td><code>hooks_test.go</code></td></tr>
<tr><td>Config</td><td>FR-17</td><td><code>internal/config</code>, <code>internal/app</code></td><td><code>config_test.go</code></td></tr>
<tr><td>Workspace</td><td>FR-18</td><td><code>internal/app/workspace.go</code></td><td><code>app_test.go</code></td></tr>
<tr><td>Telemetry</td><td>FR-19</td><td><code>internal/telemetry</code>, <code>internal/app/stats.go</code></td><td>indirect: <code>app_test.go</code></td></tr>
<tr><td>Quality</td><td>FR-20</td><td><code>internal/eval</code>, <code>.github/workflows/release.yml</code></td><td><code>eval_test.go</code> + CI</td></tr>
</table></div>

<h2 id="s8">8 · Appendix</h2>

<h3>8.1 Workspace layout</h3>
<pre><code>.nexuscode/                  portable, committed to the repo
  config.json                project configuration
  agents/    skills/    modes/
  plugins/                   installed plugins (manifest + payload)
  ui/                        installed web/GUI surfaces
.nexuscode.hiden/            machine-local, gitignored on first run
  snapshots/   history/   scratch/   ui/gui-profile/
~/.config/nexuscode/         global config.json + agents/skills/plugins
~/.local/share/nexuscode/    session store, index.json, credentials, telemetry</code></pre>

<h3>8.2 Release changelog</h3>
<p><strong>Shipped in v1.0</strong> — the foundation:</p>
<ol>
<li><strong>Engine loop</strong> — bounded agent loop with the single-line tool protocol and TOOL RESULTS feedback.</li>
<li><strong>Five modes</strong> — planner/agent/architect/coder/ask with composed system prompts.</li>
<li><strong>Providers with SSE</strong> — streaming chat completions and session persistence.</li>
<li><strong>Orchestration pipeline</strong> — plan → subagents → review → fix; TUI/REPL and the first CLI surface.</li>
</ol>
<p><strong>Shipped in v1.1</strong> — extensibility and safety depth:</p>
<ol>
<li><strong>Hooks</strong> — lifecycle command/webhook hooks with blocking exits.</li>
<li><strong>Undo/redo + git-native snapshots</strong> — portable snapshots and real commits under <code>refs/nexuscode/auto</code>.</li>
<li><strong>HTTP serve + ACP</strong> — SSE streaming API and the ndjson stdio protocol.</li>
<li><strong>MCP remote + OAuth</strong>, <strong>plugins with checksums</strong>, <strong>telemetry + credential store</strong>, <strong>--json-schema/--stream-json</strong>, <strong>prompt overrides</strong>.</li>
</ol>
<p><strong>Shipped in v1.2</strong> — usability:</p>
<ol>
<li><strong>Fullscreen TUI v2</strong> — alternate-screen UI with sidebar panels, menu overlay, live <code>/models</code>.</li>
<li><strong>Session depth</strong> — index + reindex + import, history journal, auto-titles.</li>
<li><strong>Two-directory workspace</strong> with first-run wizard, plugin provenance, <code>config set</code>, <code>stats</code>.</li>
</ol>
<p><strong>Shipped in v1.3</strong> — robustness: empty-prompt/response handling, provider failover, proxy support, marketplace hardening, the release pipeline, <code>provider test</code>, doctor expansions.</p>
<p><strong>Shipped in v1.4</strong> — the full session management suite, verbose listings, project partitioning, TUI command parity.</p>
<p><strong>Shipped in v1.5</strong> — executable plugin tools (JSON-stdio, lazy builds, collision-safe naming), plugin lifecycle hooks, <code>plugin call</code>, the self-contained hub plugin pattern.</p>
<p><strong>Shipped in v1.6.0 (this tree)</strong> — context, safety and surfaces:</p>
<ol>
<li><strong>Token-aware compaction</strong> — 60,000-char threshold, keep_recent 6, hierarchical eras.</li>
<li><strong>Request budgets</strong> — <code>--max-cost</code>/<code>--max-requests</code> aborts with shared cost estimation.</li>
<li><strong>apply_patch + web_search</strong> — multi-file diffs and an allowlisted search backend.</li>
<li><strong>Redaction + sandbox profiles + protected paths</strong> — the FR-8 hardening set.</li>
<li><strong>Failover chains + stage routing</strong> — per-stage provider/model routing.</li>
<li><strong>Memory + /rewind + scratchpad + dynamic replan</strong> — the FR-5/FR-7 context set.</li>
<li><strong>Timeline, inheritance, skill args, custom modes</strong> — registry depth.</li>
<li><strong>Structured-output retry, dashboard, remote runner, extended hooks, pricing analytics</strong>.</li>
<li><strong>Plugin signing + curated hubs</strong> — ed25519 trust keys and hub metadata.</li>
<li><strong>Four-UI model</strong> — installable web and GUI surfaces with clean uninstall.</li>
<li><strong>Eval harness</strong> — golden-session fixtures with tool-sequence and permission checks.</li>
</ol>

<h3>8.3 Document index</h3>
<div class="tw"><table>
<tr><th>Page</th><th>Purpose</th></tr>
<tr><td><a href="docs/cli/commands.html">Commands</a></td><td>every external command, the slash suite, fullscreen keys, env vars, installers</td></tr>
<tr><td><a href="docs/getting-started/install.html">Setup</a></td><td>install one-liners, checksum verification contract, first run, four-UI install</td></tr>
<tr><td><a href="docs/config/reference.html">Configuration</a></td><td>hierarchy, sections, exact defaults, workspace directories</td></tr>
<tr><td><a href="docs/getting-started/workspace.html">Architecture</a></td><td>package map, one-agent-turn dataflow, protocol contracts</td></tr>
<tr><td><a href="coverage.html">Testing</a></td><td>test suites, eval harness, CI and release pipeline</td></tr>
<tr><td><code>docs/reference-coverage.md</code></td><td>the FR-by-FR table with code locations</td></tr>
</table></div>
