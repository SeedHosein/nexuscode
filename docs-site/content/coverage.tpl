<h1>Testing &amp; verification</h1>


<div class="tw"><table>
<tr><th>Field</th><th>Value</th></tr>
<tr><td>Module</td><td>17 package test suites · eval harness (<code>internal/eval</code>) · CI + release pipeline (<code>.github/workflows/</code>)</td></tr>
<tr><td>Covered version</td><td><strong>v1.8.12</strong> (FR-20.1/20.2)</td></tr>
<tr><td>Related docs</td><td><a href="spec.html#s6">acceptance scenarios</a> · <a href="spec.html#s7">traceability matrix</a> · <code>docs/reference-coverage.md</code></td></tr>
</table></div>

<h2 id="run">Running the suites</h2>
<pre><code>go test ./...                       # run the repository test suites
go test ./internal/engine/... -run TestLoop -v
nexuscode eval run                  # replay evals/ fixtures (default dir: evals)
nexuscode eval report evals         # aggregate a report from a fixture directory</code></pre>

<h2 id="suites">Test suites</h2>
<div class="tw"><table>
<tr><th>Suite</th><th>Verifies</th><th>FR anchors</th></tr>
<tr><td><code>internal/engine/engine_test.go</code></td><td>loop bounds, tool protocol + <code>parse_error</code>, compaction, budgets, prompt composition, orchestration protocols</td><td>FR-1, FR-2, FR-5, FR-7</td></tr>
<tr><td><code>internal/engine/company_test.go</code></td><td>company mode (v1.8.0): recursive hire/talk tree over scripted mock providers, per-employee provider/model routing under user filters, permission-denial escalation to the parent, parallel-slot semantics (waiting for employees ≠ running), saved-state reload</td><td>FR-21</td></tr>
<tr><td><code>internal/tools/tools_test.go</code></td><td>schema validation, fs tools, <code>apply_patch</code>, sandbox prefix, gitignore-aware search</td><td>FR-3, FR-8</td></tr>
<tr><td><code>internal/model/model_test.go</code></td><td>SSE shapes, key resolution, retry/backoff, failover, model discovery</td><td>FR-4</td></tr>
<tr><td><code>internal/session/session_test.go</code></td><td>durable store, index, fork/tag/pin/search/import, journal, rewind</td><td>FR-6</td></tr>
<tr><td><code>internal/permission/permission_test.go</code></td><td>six modes, last-match-wins rules, protected paths, deny-by-ask</td><td>FR-8</td></tr>
<tr><td><code>internal/undo/undo_test.go</code> · <code>internal/gitsnap/gitsnap_test.go</code></td><td>portable snapshots, undo/redo; git-native objects cross-validated with <code>git fsck --strict</code></td><td>FR-9</td></tr>
<tr><td><code>internal/plugin/plugin_test.go</code></td><td>manifests, sha256 checksums, ed25519 signing, zip-slip/tar-bomb guards, provenance</td><td>FR-12</td></tr>
<tr><td><code>internal/mcp/mcp_test.go</code></td><td>handshake, tool filtering, OAuth refresh grants, spawn hardening</td><td>FR-11</td></tr>
<tr><td><code>internal/hooks/hooks_test.go</code></td><td>8 event points, exit-2 blocking, stdout injection, timeout policy</td><td>FR-16</td></tr>
<tr><td><code>internal/config/config_test.go</code></td><td>hierarchy merge, typed <code>SetKey</code>, credential store</td><td>FR-17</td></tr>
<tr><td><code>internal/app/app_test.go</code></td><td>runtime wiring, workspace bootstrap, doctor, stats, CLI paths</td><td>FR-13, FR-18 (+ FR-10/FR-19 indirect)</td></tr>
<tr><td><code>internal/server/server_test.go</code></td><td>route table, SSE framing, Basic auth/CORS, fresh engine per request</td><td>FR-15</td></tr>
<tr><td><code>internal/ui/ui_test.go</code></td><td>four-UI install/uninstall state, launchers, no-trace removal</td><td>FR-14 (surface state)</td></tr>
<tr><td><code>internal/eval/eval_test.go</code></td><td>harness mechanics: fixture replay, tool-sequence/permission/final-diff checks</td><td>FR-20</td></tr>
<tr><td><code>internal/gitignore/gitignore_test.go</code> · <code>internal/pathmatch/pathmatch_test.go</code></td><td>glob dialect: negation, anchoring, <code>**</code>, matching semantics</td><td>FR-3</td></tr>
<tr><td><code>internal/tui</code></td><td>terminal UI sources and package tests; interactive terminal behavior also requires a manual smoke test</td><td>FR-14 (indirect)</td></tr>
</table></div>

<h2 id="evals">Eval harness</h2>
<p>Fixtures are JSON files in <code>evals/</code>; the runner (<code>internal/eval</code>) replays them against a chosen provider (typically <code>mock</code>) and asserts three things:</p>
<ol>
<li><strong>tool sequence</strong> — the exact tool-call chain matches the fixture (e.g. read → grep → answer);</li>
<li><strong>permissions</strong> — denied operations were denied and never executed;</li>
<li><strong>final state</strong> — written files match the expected diff.</li>
</ol>
<pre><code>nexuscode eval run                              # run evals/read-grep-then-answer.json + evals/write-then-final.json
nexuscode eval run path/to/fixtures             # any directory of fixtures</code></pre>

<h2 id="ci">CI &amp; release pipeline</h2>
<div class="tw"><table>
<tr><th>Workflow</th><th>Trigger</th><th>Actions</th></tr>
<tr><td><code>.github/workflows/pages.yml</code></td><td>push to <code>main</code></td><td>publishes <code>docs-site/</code> to GitHub Pages</td></tr>
<tr><td><code>.github/workflows/release.yml</code></td><td>tag</td><td>gofmt/build/vet gates, cross-compiles <strong>11 platforms</strong>, publishes assets + <code>SHA256SUMS</code></td></tr>
</table></div>
<p>Quality gates (FR-20.1): <code>gofmt</code> formatting, <code>go build</code> and <code>go vet</code> in the tag-triggered release workflow; releases attach checksums that the §<a href="docs/getting-started/install.html">installers verify</a> before use.</p>

<h2 id="nfr">NFR verification</h2>
<p>Non-functional requirements (spec §5) are verified as follows: NFR-1 by the 11-target release build; NFR-3/NFR-4 by plain-file assertions in <code>session_test.go</code>/<code>undo_test.go</code>; NFR-5 by <code>permission_test.go</code> + redaction tests in <code>app_test.go</code>; NFR-6 by compaction bounds in <code>engine_test.go</code>; NFR-2/NFR-7 by UI behavior tests in <code>ui_test.go</code> and verbose-listing checks. The full requirement-level mapping lives in <code>docs/reference-coverage.md</code>.</p>
