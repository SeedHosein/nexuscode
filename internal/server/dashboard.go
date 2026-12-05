package server

// First-party single-page dashboard (FR-15.4): static assets compiled in,
// stdlib-only asset serving, guarded by the same Basic auth as /api/*.

import "net/http"

const dashboardHTML = `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>nexuscode dashboard</title>
<style>
:root { color-scheme: dark; --bg:#0d1117; --panel:#161b22; --line:#30363d; --fg:#e6edf3; --dim:#8b949e; --accent:#539bf5; }
* { box-sizing: border-box; }
body { margin:0; font:14px/1.5 ui-sans-serif,system-ui,sans-serif; background:var(--bg); color:var(--fg); }
header { padding:16px 24px; border-bottom:1px solid var(--line); display:flex; gap:12px; align-items:baseline; }
header h1 { font-size:18px; margin:0; } header span { color:var(--dim); }
main { display:grid; grid-template-columns: repeat(auto-fit, minmax(320px, 1fr)); gap:16px; padding:24px; max-width:1200px; margin:0 auto; }
section { background:var(--panel); border:1px solid var(--line); border-radius:8px; padding:16px; }
section h2 { margin:0 0 12px; font-size:14px; text-transform:uppercase; letter-spacing:.06em; color:var(--dim); }
ul { margin:0; padding-left:18px; } li { margin:4px 0; }
pre { background:#0a0d12; border:1px solid var(--line); border-radius:6px; padding:12px; overflow-x:auto; max-height:300px; }
button { background:var(--accent); color:#0d1117; border:0; border-radius:6px; padding:8px 14px; font-weight:600; cursor:pointer; }
textarea { width:100%; min-height:80px; background:#0a0d12; color:var(--fg); border:1px solid var(--line); border-radius:6px; padding:8px; }
@media (max-width:640px){ main { grid-template-columns: 1fr; padding:12px; } }
</style>
</head>
<body>
<header><h1>nexuscode</h1><span id="ver"></span></header>
<main>
<section><h2>Health</h2><pre id="health">loading…</pre></section>
<section><h2>Sessions (this project)</h2><ul id="sessions"></ul></section>
<section><h2>Agents &amp; Skills</h2><ul id="agents"></ul><ul id="skills"></ul></section>
<section><h2>Quick run</h2>
  <textarea id="prompt" placeholder="prompt…"></textarea>
  <p><button onclick="run()">POST /api/run</button></p>
  <pre id="runout">(stream output)</pre>
</section>
</main>
<script>
const j = (u) => fetch(u).then(r => r.json());
j('/api/health').then(h => { document.getElementById('ver').textContent = 'v' + h.version + ' — ' + h.root;
  document.getElementById('health').textContent = JSON.stringify(h, null, 2); });
j('/api/sessions').then(list => { document.getElementById('sessions').innerHTML =
  (list||[]).slice(0,20).map(s => '<li>' + s.id + ' — ' + (s.name||'') + ' (' + s.tokens + ' tok)</li>').join('') || '<li>none</li>'; });
j('/api/agents').then(list => { document.getElementById('agents').innerHTML =
  (list||[]).map(a => '<li>agent: ' + a.name + ' (' + (a.mode||'') + ')</li>').join(''); });
j('/api/skills').then(list => { document.getElementById('skills').innerHTML =
  (list||[]).map(s => '<li>skill: ' + s.name + '</li>').join(''); });
async function run() {
  const out = document.getElementById('runout');
  out.textContent = '';
  const resp = await fetch('/api/run', {method:'POST', headers:{'Content-Type':'application/json'},
    body: JSON.stringify({prompt: document.getElementById('prompt').value})});
  const reader = resp.body.getReader();
  const dec = new TextDecoder();
  let buf = '';
  for(;;) {
    const {done, value} = await reader.read();
    if (done) break;
    buf += dec.decode(value, {stream:true});
    const parts = buf.split('\n\n');
    buf = parts.pop();
    for (const p of parts) {
      const line = p.split('\n').find(l => l.startsWith('data:'));
      if (!line) continue;
      const ev = JSON.parse(line.slice(5));
      out.textContent += ev.type + ': ' + (ev.content || JSON.stringify(ev.data||'')) + '\n';
      out.scrollTop = out.scrollHeight;
    }
  }
}
</script>
</body>
</html>`

func (s *Server) handleDashboard(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(dashboardHTML))
}
