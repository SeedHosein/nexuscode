package ui

// WebIndex is the compiled-in single-page dashboard served by `nexuscode serve`
// and the asset written by `installui web` (the installed copy may be edited by
// the user; serve prefers it over this embedded page).
const WebIndex = `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>nexuscode dashboard</title>
<style>
:root { color-scheme:dark; --bg:#0c1119; --panel:#141c28; --line:#29364a; --fg:#edf2f8; --dim:#a1afc2; --accent:#83e3c1; }
* { box-sizing:border-box; }
body { margin:0; font:14px/1.6 ui-sans-serif,system-ui,sans-serif; background:var(--bg); color:var(--fg); }
header { border-bottom:1px solid var(--line); background:#101722; }
.header-inner { max-width:1380px; margin:auto; padding:18px 32px; display:flex; gap:16px; align-items:center; min-width:0; }
.brand { display:flex; gap:10px; align-items:center; flex-shrink:0; }
.brand-mark { display:grid; place-items:center; width:32px; height:32px; border:1px solid #407b70; border-radius:9px; color:var(--accent); font:700 18px ui-monospace,monospace; }
h1 { font-size:17px; letter-spacing:-.5px; margin:0; }
#ver { color:var(--dim); font:12px ui-monospace,monospace; overflow:hidden; text-overflow:ellipsis; white-space:nowrap; min-width:0; }
.surface-label { margin-left:auto; color:var(--dim); font-size:12px; white-space:nowrap; }
main { display:grid; grid-template-columns:minmax(0, 1fr) minmax(280px, 360px); grid-template-areas:"intro intro" "run sidebar"; gap:18px; padding:30px 32px 40px; max-width:1380px; margin:0 auto; align-items:start; }
.intro { grid-area:intro; display:flex; align-items:end; justify-content:space-between; gap:16px; margin-bottom:4px; }
.eyebrow { margin:0 0 4px; font-size:11px; letter-spacing:.13em; text-transform:uppercase; color:var(--accent); font-weight:700; }
.intro h2 { font-size:26px; letter-spacing:-.8px; margin:0; font-weight:650; }
.intro p:last-child { margin:4px 0 0; color:var(--dim); }
section { min-width:0; background:var(--panel); border:1px solid var(--line); border-radius:12px; padding:20px; overflow-wrap:anywhere; }
section h2 { margin:0; font-size:15px; font-weight:650; letter-spacing:-.2px; }
.card-heading { display:flex; align-items:center; justify-content:space-between; gap:12px; margin-bottom:14px; }
.card-note { color:var(--dim); margin:4px 0 18px; font-size:13px; }
.sidebar { grid-area:sidebar; display:grid; gap:18px; min-width:0; }
.run-card { grid-area:run; padding:24px; }
.badge { display:inline-flex; align-items:center; gap:6px; border:1px solid var(--line); border-radius:30px; padding:3px 9px; color:var(--dim); font-size:11px; white-space:nowrap; }
.badge[data-state="ready"] { color:var(--accent); border-color:#365c55; background:#162d2a; }
.badge[data-state="error"] { color:#ffb4ae; border-color:#764649; }
ul { list-style:none; margin:0; padding:0; max-height:250px; overflow:auto; }
li { padding:10px 0; border-bottom:1px solid var(--line); font-size:13px; }
li:last-child { border-bottom:0; padding-bottom:0; }
.empty { color:var(--dim); font-size:13px; }
.resources-card h3 { font-size:11px; letter-spacing:.08em; text-transform:uppercase; color:var(--dim); margin:18px 0 0; }
pre { margin:12px 0 0; background:#0b121d; border:1px solid var(--line); border-radius:8px; padding:14px; overflow:auto; max-width:100%; max-height:300px; font:12px/1.7 ui-monospace,SFMono-Regular,Consolas,monospace; tab-size:2; }
#health { white-space:pre-wrap; overflow-wrap:anywhere; max-height:240px; }
details { margin-top:12px; } summary { color:var(--dim); font-size:12px; cursor:pointer; width:fit-content; }
#health-summary { margin:0; color:var(--dim); font-size:13px; }
button { min-height:44px; background:var(--accent); color:#0c211b; border:1px solid transparent; border-radius:7px; padding:10px 18px; font:600 13px ui-sans-serif,system-ui,sans-serif; cursor:pointer; }
button:hover:not(:disabled) { filter:brightness(1.1); }
#cancel { color:var(--dim); background:transparent; border-color:var(--line); }
button:disabled { opacity:.45; cursor:not-allowed; }
:focus-visible { outline:2px solid var(--accent); outline-offset:3px; }
label { display:block; margin-bottom:8px; font-weight:600; font-size:13px; }
textarea { display:block; width:100%; min-height:160px; resize:vertical; background:#0b121d; color:var(--fg); border:1px solid #394a61; border-radius:8px; padding:14px; font:14px/1.6 ui-sans-serif,system-ui,sans-serif; }
textarea::placeholder { color:#8493a9; }
textarea:disabled { opacity:.65; }
.actions { display:flex; gap:8px; flex-wrap:wrap; margin:14px 0 0; }
.output-heading { margin-top:24px; padding-top:20px; border-top:1px solid var(--line); display:flex; gap:12px; align-items:baseline; justify-content:space-between; }
.output-heading h3 { margin:0; font-size:13px; }
#run-status { margin:0; color:var(--dim); font-size:12px; }
#run-status[data-state="error"] { color:#ffb4ae; }
#run-status[data-state="running"], #run-status[data-state="complete"] { color:var(--accent); }
#runout { min-height:240px; max-height:520px; white-space:pre-wrap; overflow-wrap:anywhere; }
@media (min-width:1600px) { main { padding-top:40px; } }
@media (max-width:900px) { main { grid-template-columns:minmax(0, 1fr) minmax(250px, 300px); padding:24px 20px; gap:14px; } .header-inner { padding:16px 20px; } .run-card { padding:20px; } }
@media (max-width:700px) { main { grid-template-columns:minmax(0, 1fr); grid-template-areas:"intro" "run" "sidebar"; padding:20px 14px; } .header-inner { padding:14px; flex-wrap:wrap; gap:8px 12px; } #ver { order:3; flex-basis:100%; font-size:11px; } .surface-label { font-size:11px; } .intro h2 { font-size:23px; } section, .run-card { padding:18px; } .output-heading { display:block; } #run-status { margin-top:5px; } #runout { min-height:180px; } }
</style>
</head>
<body>
<header><div class="header-inner"><div class="brand"><span class="brand-mark" aria-hidden="true">n</span><h1>nexuscode</h1></div><span id="ver">Connecting to workspace…</span><span class="surface-label">WORKSPACE / DASHBOARD</span></div></header>
<main>
<div class="intro"><div><p class="eyebrow">Your coding workspace</p><h2>What will you build next?</h2><p>Start a task and follow your agent's progress in one place.</p></div></div>
<aside class="sidebar" aria-label="Workspace overview">
<section class="health-card" aria-labelledby="health-title"><div class="card-heading"><h2 id="health-title">Workspace health</h2><span id="connection" class="badge" role="status">Connecting</span></div><p id="health-summary">Checking the local server…</p><details><summary>View health JSON</summary><pre id="health" tabindex="0" aria-label="Health JSON">Loading health…</pre></details></section>
<section class="sessions-card" aria-labelledby="sessions-title"><div class="card-heading"><h2 id="sessions-title">Recent sessions</h2><span class="badge">This project</span></div><ul id="sessions" aria-live="polite"><li class="empty">Loading sessions…</li></ul></section>
<section class="resources-card" aria-labelledby="resources-title"><h2 id="resources-title">Agents &amp; skills</h2><h3>Available agents</h3><ul id="agents" aria-live="polite"><li class="empty">Loading agents…</li></ul><h3>Available skills</h3><ul id="skills" aria-live="polite"><li class="empty">Loading skills…</li></ul></section>
</aside>
<section class="run-card" aria-labelledby="run-title">
<div class="card-heading"><h2 id="run-title">New run</h2><span class="badge">Agent workspace</span></div>
<p class="card-note">Describe a goal for the agent. Output streams below as the task runs.</p>
<form id="run-form">
  <label for="prompt">Task prompt</label>
  <textarea id="prompt" placeholder="e.g. Review this project and suggest a focused improvement…" aria-describedby="run-status" required></textarea>
  <div class="actions"><button id="submit" type="submit">Start run</button><button id="cancel" type="button" disabled>Cancel run</button></div>
</form>
<div class="output-heading"><h3>Run output</h3><p id="run-status" role="status" aria-live="polite">Ready when you are.</p></div>
<pre id="runout" aria-label="Run output" tabindex="0">No output yet. Start a run to see progress here.</pre>
</section>
</main>
<script>
const el = id => document.getElementById(id);
async function responseError(response) {
  const detail = (await response.text()).trim();
  return new Error('HTTP ' + response.status + (detail ? ': ' + detail : ' ' + response.statusText));
}
async function j(url) {
  const response = await fetch(url);
  if (!response.ok) throw await responseError(response);
  return response.json();
}
j('/api/health').then(h => {
  el('ver').textContent = 'v' + h.version + ' — ' + h.root;
  el('ver').title = el('ver').textContent;
  el('health').textContent = JSON.stringify(h, null, 2);
  el('connection').textContent = 'Connected';
  el('connection').dataset.state = 'ready';
  el('health-summary').textContent = 'Local server is reachable. Workspace details are available below.';
}).catch(error => {
  el('ver').textContent = 'Workspace unavailable';
  el('connection').textContent = 'Unavailable';
  el('connection').dataset.state = 'error';
  el('health-summary').textContent = 'Unable to load health: ' + error.message;
  el('health').textContent = error.message;
});
function renderList(id, list, format) {
  const target = el(id);
  target.replaceChildren();
  for (const value of list.length ? list : [null]) {
    const item = document.createElement('li');
    item.textContent = value === null ? ({sessions:'No sessions yet. Your project history will appear here.', agents:'No agents available.', skills:'No skills available.'}[id]) : format(value);
    if (value === null) item.className = 'empty';
    target.appendChild(item);
  }
}
function loadList(id, format, limit) {
  j('/api/' + id).then(list => {
    if (list !== null && !Array.isArray(list)) throw new Error('Expected a list');
    renderList(id, (list || []).slice(0, limit), format);
  }).catch(error => { el(id).textContent = 'Unable to load ' + id + ': ' + error.message; });
}
loadList('sessions', s => s.id + ' — ' + (s.name||'') + ' (' + s.tokens + ' tok)', 20);
loadList('agents', a => 'agent: ' + a.name + ' (' + (a.mode||'') + ')');
loadList('skills', s => 'skill: ' + s.name);
let activeRun = null;
el('cancel').addEventListener('click', () => { if (activeRun) activeRun.abort(); });
el('run-form').addEventListener('submit', event => { event.preventDefault(); run(); });
async function run() {
  if (activeRun) return;
  const prompt = el('prompt').value;
  if (!prompt.trim()) {
    el('run-status').textContent = 'Enter a prompt before running.';
    el('run-status').dataset.state = 'error';
    el('prompt').focus();
    return;
  }
  const controller = new AbortController();
  activeRun = controller;
  const out = el('runout');
  let reader;
  let failed = false;
  out.textContent = '';
  el('submit').disabled = true;
  el('prompt').disabled = true;
  el('cancel').disabled = false;
  el('run-form').setAttribute('aria-busy', 'true');
  el('run-status').textContent = 'Running…';
  el('run-status').dataset.state = 'running';
  function frame(text) {
    const data = text.split('\n').filter(line => line.startsWith('data:')).map(line => line.slice(5).trimStart()).join('\n');
    if (!data) return;
    const ev = JSON.parse(data);
    if (ev.type === 'error') failed = true;
    out.textContent += ev.type + ': ' + (ev.content || JSON.stringify(ev.data||'')) + '\n';
    out.scrollTop = out.scrollHeight;
  }
  try {
    const resp = await fetch('/api/run', {method:'POST', headers:{'Content-Type':'application/json'},
      signal:controller.signal, body:JSON.stringify({prompt})});
    if (!resp.ok) throw await responseError(resp);
    if (!resp.body) throw new Error('Streaming response is unavailable.');
    reader = resp.body.getReader();
    const dec = new TextDecoder();
    let buf = '';
    for (;;) {
      const {done, value} = await reader.read();
      buf += done ? dec.decode() : dec.decode(value, {stream:true});
      // Normalize CRLF after buffering so split CR/LF chunks stay intact.
      buf = buf.replace(/\r\n/g, '\n');
      let end;
      while ((end = buf.indexOf('\n\n')) !== -1) {
        frame(buf.slice(0, end));
        buf = buf.slice(end + 2);
      }
      if (done) { if (buf.trim()) frame(buf); break; }
    }
    el('run-status').textContent = failed ? 'Run failed. See output.' : 'Run complete.';
    el('run-status').dataset.state = failed ? 'error' : 'complete';
  } catch (error) {
    if (controller.signal.aborted) {
      el('run-status').textContent = 'Run cancelled.';
      el('run-status').dataset.state = 'cancelled';
    } else {
      el('run-status').textContent = 'Run failed: ' + error.message;
      el('run-status').dataset.state = 'error';
      out.textContent += 'Error: ' + error.message + '\n';
    }
  } finally {
    if (reader) {
      try { await reader.cancel(); } catch (_) { /* Already closed or disconnected. */ }
      reader.releaseLock();
    }
    activeRun = null;
    el('submit').disabled = false;
    el('prompt').disabled = false;
    el('cancel').disabled = true;
    el('run-form').setAttribute('aria-busy', 'false');
    el('prompt').focus();
  }
}
</script>
</body>
</html>`
