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
:root { color-scheme: dark; --bg:#0d1117; --panel:#161b22; --line:#30363d; --fg:#e6edf3; --dim:#8b949e; --accent:#539bf5; }
* { box-sizing:border-box; }
body { margin:0; font:14px/1.5 ui-sans-serif,system-ui,sans-serif; background:var(--bg); color:var(--fg); }
header { padding:16px 24px; border-bottom:1px solid var(--line); display:flex; gap:12px; align-items:baseline; flex-wrap:wrap; overflow-wrap:anywhere; }
header h1 { font-size:18px; margin:0; } header span { color:var(--dim); min-width:0; }
main { display:grid; grid-template-columns:repeat(auto-fit, minmax(min(100%, 320px), 1fr)); gap:16px; padding:24px; max-width:1200px; margin:0 auto; }
section { min-width:0; background:var(--panel); border:1px solid var(--line); border-radius:8px; padding:16px; overflow-wrap:anywhere; }
section h2 { margin:0 0 12px; font-size:14px; text-transform:uppercase; letter-spacing:.06em; color:var(--dim); }
ul { margin:0; padding-left:18px; } li { margin:4px 0; }
pre { background:#0a0d12; border:1px solid var(--line); border-radius:6px; padding:12px; overflow:auto; max-height:300px; }
button { background:var(--accent); color:#0d1117; border:0; border-radius:6px; padding:8px 14px; font-weight:600; cursor:pointer; }
button:disabled { opacity:.55; cursor:not-allowed; }
:focus-visible { outline:2px solid var(--accent); outline-offset:3px; }
label { display:block; margin-bottom:6px; }
textarea { width:100%; min-height:80px; resize:vertical; background:#0a0d12; color:var(--fg); border:1px solid var(--line); border-radius:6px; padding:8px; }
.actions { display:flex; gap:8px; flex-wrap:wrap; }
@media (max-width:640px){ main { grid-template-columns:1fr; padding:12px; } }
</style>
</head>
<body>
<header><h1>nexuscode</h1><span id="ver"></span><span>web dashboard</span></header>
<main>
<section><h2>Health</h2><pre id="health" role="status">Loading health…</pre></section>
<section><h2>Sessions (this project)</h2><ul id="sessions" aria-live="polite"><li>Loading sessions…</li></ul></section>
<section><h2>Agents &amp; Skills</h2><ul id="agents" aria-live="polite"><li>Loading agents…</li></ul><ul id="skills" aria-live="polite"><li>Loading skills…</li></ul></section>
<section><h2>Quick run</h2>
<form id="run-form">
  <label for="prompt">Prompt</label>
  <textarea id="prompt" placeholder="Describe a task…" aria-describedby="run-status" required></textarea>
  <p class="actions"><button id="submit" type="submit">Run</button><button id="cancel" type="button" disabled>Cancel run</button></p>
</form>
<p id="run-status" role="status" aria-live="polite">Ready.</p>
<pre id="runout" aria-label="Run output" tabindex="0">(stream output)</pre>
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
  el('health').textContent = JSON.stringify(h, null, 2);
}).catch(error => { el('health').textContent = 'Unable to load health: ' + error.message; });
function renderList(id, list, format) {
  const target = el(id);
  target.replaceChildren();
  for (const value of list.length ? list : [null]) {
    const item = document.createElement('li');
    item.textContent = value === null ? 'none' : format(value);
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
  } catch (error) {
    if (controller.signal.aborted) {
      el('run-status').textContent = 'Run cancelled.';
    } else {
      el('run-status').textContent = 'Run failed: ' + error.message;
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
