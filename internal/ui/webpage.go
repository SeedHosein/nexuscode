package ui

// WebIndex is the shared, dependency-free web and desktop conversation workspace.
// The installed editable web asset may override this embedded page.
const WebIndex = `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>NexusCode workspace</title>
<!-- nexuscode dashboard asset compatibility -->
<style>
:root{color-scheme:dark;--bg:#171b1b;--side:#111515;--panel:#1d2222;--line:#323b39;--fg:#e7eeeb;--dim:#a0b1aa;--accent:#8de4c1;--ink:#102b20;--danger:#ffb4ae;--space:24px}
:root[data-theme="light"]{color-scheme:light;--bg:#f8faf8;--side:#edf2ee;--panel:#fff;--line:#cbd5ce;--fg:#1b3027;--dim:#52685c;--accent:#246b50;--ink:#fff;--danger:#a32930}
:root[data-density="compact"]{--space:14px}
*{box-sizing:border-box}body{margin:0;background:var(--bg);color:var(--fg);font:14px/1.55 "Segoe UI",Helvetica,Arial,sans-serif}button,input,textarea,select{font:inherit}button,a,input,select,textarea{touch-action:manipulation}button{cursor:pointer;border:1px solid var(--line);background:transparent;color:var(--fg);border-radius:7px;min-height:36px;padding:6px 10px}button:hover:not(:disabled){background:var(--line)}button:disabled{opacity:.45;cursor:not-allowed}:focus-visible{outline:2px solid var(--accent);outline-offset:3px}input,select,textarea{border:1px solid var(--line);border-radius:6px;background:var(--bg);color:var(--fg);padding:8px;width:100%;min-width:0}label{display:block;font-size:12px;color:var(--dim);margin-bottom:5px}h1,h2,h3,p{margin:0}h1{font-size:15px;letter-spacing:-.3px}h2{font-size:14px}h3,.eyebrow{font-size:10px;letter-spacing:.12em;text-transform:uppercase;color:var(--dim)}.workspace{height:100vh;height:100dvh;display:grid;grid-template-columns:246px minmax(0, 1fr) 298px;grid-template-areas:"sidebar main inspector";overflow:hidden}.sidebar{grid-area:sidebar;background:var(--side);border-right:1px solid var(--line);display:flex;flex-direction:column;min-height:0;padding:18px 14px;gap:20px}.brand{display:flex;align-items:center;gap:10px}.brand-mark{font:700 21px Georgia,serif;color:var(--accent);border:1px solid var(--accent);width:31px;height:31px;display:grid;place-items:center;border-radius:8px}.brand small{font:10px monospace;color:var(--dim)}.project{border-block:1px solid var(--line);padding:15px 0}.project strong{display:block;font-size:13px}.project p{font:11px/1.6 monospace;color:var(--dim);overflow-wrap:anywhere;margin-top:5px}.history{flex:1;min-height:0;overflow:auto}.section-heading{display:flex;justify-content:space-between;align-items:center;margin-bottom:10px}.section-heading button{min-height:28px;font-size:11px}.sidebar footer{border-top:1px solid var(--line);padding-top:12px}.muted,.empty{color:var(--dim);font-size:12px}.sidebar #new-conversation{width:100%;text-align:left;color:var(--accent)}ul{list-style:none;margin:0;padding:0}li{font-size:12px;overflow-wrap:anywhere;padding:8px 0;border-bottom:1px solid var(--line)}.history li{border:0;padding:2px 0}.session-button{display:block;width:100%;text-align:left;border-color:transparent;overflow:hidden}.session-button strong{display:block;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;font-size:12px;font-weight:500}.session-button small{color:var(--dim);font:10px monospace}.session-button[aria-current="true"]{background:var(--panel);border-color:var(--line);color:var(--accent)}
.main{grid-area:main;display:flex;flex-direction:column;min-width:0;min-height:0}.toolbar{height:65px;flex-shrink:0;display:flex;align-items:center;gap:12px;padding:0 20px;border-bottom:1px solid var(--line)}.toolbar-heading{flex:1;min-width:0}.toolbar h2{overflow:hidden;text-overflow:ellipsis;white-space:nowrap}.toolbar small{color:var(--dim);font-size:10px}.icon-button{width:36px;padding:5px}.transcript{flex:1;min-height:0;overflow:auto;padding:var(--space) max(var(--space),calc((100% - 780px)/2));scrollbar-gutter:stable}.welcome{padding:45px 0;max-width:500px}.welcome .eyebrow{color:var(--accent);margin-bottom:16px}.welcome h2{font-size:25px;font-weight:500;letter-spacing:-.6px;margin-bottom:10px}.welcome p{color:var(--dim);line-height:1.8}.message{padding:20px 0;border-bottom:1px solid var(--line)}.message h3{color:var(--accent);margin-bottom:9px}.message.user h3{color:var(--dim)}.message-body{white-space:pre-wrap;overflow-wrap:anywhere;line-height:1.8}.message.user .message-body{font-weight:500}
.tool-event{margin:10px 0;padding:9px 12px;border:1px solid var(--line);border-radius:6px;font:11px/1.7 monospace}.tool-event summary{cursor:pointer;color:var(--dim)}pre{white-space:pre-wrap;overflow-wrap:anywhere;max-width:100%;font:11px/1.7 monospace}#runout{color:var(--dim)}.composer-wrap{padding:12px max(var(--space),calc((100% - 780px)/2)) 16px}.composer{border:1px solid var(--line);background:var(--panel);border-radius:12px;padding:12px}.composer:focus-within{border-color:var(--accent)}.composer label{font-size:10px;letter-spacing:.09em;text-transform:uppercase}.composer textarea{resize:vertical;min-height:72px;max-height:220px;border:0;padding:4px 0;background:transparent;line-height:1.6}.composer textarea:focus{outline:none}.actions{display:flex;align-items:center;gap:8px;margin-top:8px}.actions .hint{flex:1;font-size:10px;color:var(--dim)}#submit{background:var(--accent);color:var(--ink);border-color:var(--accent);font-weight:600}.status-line{display:flex;gap:8px;align-items:center;padding-top:8px;min-height:28px}#run-status{font-size:11px;color:var(--dim)}[data-state="error"]{color:var(--danger)!important}[data-state="running"],[data-state="complete"]{color:var(--accent)!important}
.inspector{grid-area:inspector;background:var(--side);border-left:1px solid var(--line);min-height:0;overflow:auto;padding:20px 16px}.inspector-header{display:flex;align-items:center;justify-content:space-between;margin-bottom:18px}.config-grid{display:grid;grid-template-columns:minmax(0, 1fr) minmax(0, 1fr);gap:12px}.wide{grid-column:1/-1}.note{font-size:11px;color:var(--dim);margin:12px 0 20px}.tabs{display:flex;border-bottom:1px solid var(--line);gap:2px;margin:20px 0 12px}.tabs button{font-size:11px;padding:7px;border-radius:0;border:0;border-bottom:2px solid transparent}.tabs button[aria-selected="true"]{color:var(--accent);border-bottom-color:var(--accent)}[hidden]{display:none!important}.badge{font-size:10px;color:var(--dim)}.badge:before{content:"• ";color:var(--accent)}details>summary{cursor:pointer;color:var(--dim);font-size:12px}.appearance{border-top:1px solid var(--line);padding-top:14px;margin-top:24px}.appearance .config-grid{margin-top:12px}.shell-sidebar-hidden{grid-template-columns:0 minmax(0, 1fr) 298px}.shell-sidebar-hidden .sidebar{visibility:hidden;padding:0;border:0}.shell-inspector-hidden{grid-template-columns:246px minmax(0, 1fr) 0}.shell-inspector-hidden .inspector{visibility:hidden;padding:0;border:0}.shell-sidebar-hidden.shell-inspector-hidden{grid-template-columns:0 minmax(0, 1fr) 0}kbd{font:10px monospace}
@media(max-width:1150px){.workspace{grid-template-columns:220px minmax(0, 1fr) 0}.inspector{display:none}.workspace.inspector-open .inspector{display:block;visibility:visible;position:fixed;right:0;top:65px;bottom:0;width:298px;z-index:5;box-shadow:-20px 0 40px #0003}.shell-sidebar-hidden{grid-template-columns:0 minmax(0, 1fr) 0}}
@media(max-width:700px){.workspace{grid-template-columns:0 minmax(0, 1fr) 0}.sidebar{visibility:hidden}.workspace.mobile-sidebar .sidebar{visibility:visible;position:fixed;inset:65px auto 0 0;width:260px;z-index:6;box-shadow:20px 0 40px #0005;padding:18px 14px;background:var(--side)}.toolbar{padding:0 12px}.transcript{padding:16px}.composer-wrap{padding:10px 12px}.actions .hint{font-size:9px}button{min-height:44px}.welcome{padding:25px 0}.inspector-header button{min-height:36px}}
@media(prefers-reduced-motion:no-preference){button{transition:background .12s ease}}
</style>
</head>
<body>
<div class="workspace" id="workspace">
<aside class="sidebar" id="sidebar" aria-label="Project and conversations">
 <div class="brand"><span class="brand-mark" aria-hidden="true">n</span><div><h1>NexusCode</h1><small>LOCAL CODING WORKSPACE</small></div></div>
 <button id="new-conversation" type="button" title="New conversation (Ctrl/⌘ Shift O)">＋ New conversation</button>
 <div class="project"><h3>Current project</h3><strong id="project-name">Connecting…</strong><p id="project-root">Reading workspace root…</p></div>
 <nav class="history" aria-labelledby="sessions-title"><div class="section-heading"><h3 id="sessions-title">Conversations</h3><button id="refresh-sessions" type="button" aria-label="Refresh conversations">Refresh</button></div><ul id="sessions" aria-live="polite"><li class="empty">Loading sessions…</li></ul></nav>
 <footer><span id="connection" class="badge" role="status">Connecting</span><p id="ver" class="muted">Local server</p></footer>
</aside>
<main class="main" aria-labelledby="conversation-title">
 <header class="toolbar"><button class="icon-button" id="sidebar-toggle" type="button" aria-label="Toggle project sidebar" aria-controls="sidebar" aria-expanded="true" title="Toggle sidebar (Ctrl/⌘ B)">☰</button><div class="toolbar-heading"><h2 id="conversation-title">New conversation</h2><small id="session-label">No session selected</small></div><button id="inspector-toggle" type="button" aria-controls="inspector" aria-expanded="true" title="Toggle inspector (Ctrl/⌘ I)">Inspect</button></header>
 <div id="transcript" class="transcript" role="log" aria-label="Conversation transcript" tabindex="0"><div id="welcome" class="welcome"><p class="eyebrow">Workspace / conversation</p><h2 id="run-title">A clear path from intent to code.</h2><p>Describe the change, ask about your code, or pick up a saved conversation. Your agent's responses and tool activity appear here.</p><p class="note">Runs use the current project. Review permissions in the inspector before sending.</p></div><div id="runout" aria-label="Run diagnostics"></div></div>
 <div class="composer-wrap"><form id="run-form" class="composer"><label for="prompt">Message your agent</label><textarea id="prompt" placeholder="Ask a question or describe a change…" aria-describedby="run-status" required></textarea><div class="actions"><span class="hint"><kbd>Enter</kbd> send · <kbd>Shift Enter</kbd> newline</span><button id="cancel" type="button" disabled>Stop</button><button id="submit" type="submit">Send ↑</button></div></form><div class="status-line"><p id="run-status" role="status" aria-live="polite">Ready when you are.</p></div></div>
</main>
<aside class="inspector" id="inspector" aria-label="Run configuration and resources">
 <div class="inspector-header"><h2>Run inspector</h2><span class="eyebrow">Nexus / local</span></div>
 <div class="config-grid" id="run-config">
 <div class="wide"><label for="agent">Agent persona</label><select id="agent"><option value="">Workspace default</option></select></div>
 <div><label for="mode">Mode</label><select id="mode"><option value="">Default</option><option>planner</option><option>agent</option><option>architect</option><option>coder</option><option>ask</option></select></div>
 <div><label for="permission">Permission</label><select id="permission"><option value="">Default</option><option>default</option><option>acceptEdits</option><option>plan</option><option>auto</option><option>dontAsk</option><option>bypassPermissions</option></select></div>
 <div><label for="provider">Provider override</label><input id="provider" placeholder="Configured name" autocomplete="off" spellcheck="false"></div>
 <div><label for="model">Model override</label><input id="model" placeholder="Provider model ID" autocomplete="off" spellcheck="false"></div>
 <div class="wide"><label for="max-steps">Maximum steps (optional)</label><input id="max-steps" type="number" min="1" max="10000" placeholder="Server default"></div>
 </div><p class="note">Blank overrides inherit workspace defaults. Agent personas may override mode, provider and model. Headless permission asks are denied; no approval dialog is available here.</p>
 <div class="tabs" role="tablist" aria-label="Workspace resources"><button id="tab-agents" role="tab" aria-controls="panel-agents" aria-selected="true" tabindex="0">Agents</button><button id="tab-skills" role="tab" aria-controls="panel-skills" aria-selected="false" tabindex="-1">Skills</button><button id="tab-tools" role="tab" aria-controls="panel-tools" aria-selected="false" tabindex="-1">Tools</button><button id="tab-health" role="tab" aria-controls="panel-health" aria-selected="false" tabindex="-1">Health</button></div>
 <section id="panel-agents" role="tabpanel" aria-labelledby="tab-agents"><ul id="agents"><li class="empty">Loading agents…</li></ul></section>
 <section id="panel-skills" role="tabpanel" aria-labelledby="tab-skills" hidden><ul id="skills"><li class="empty">Loading skills…</li></ul><p class="note">Skills are context resources. Refer to a skill in your prompt; this surface has no separate skill invocation endpoint.</p></section>
 <section id="panel-tools" role="tabpanel" aria-labelledby="tab-tools" hidden><ul id="tools"><li class="empty">Loading tools…</li></ul></section>
 <section id="panel-health" role="tabpanel" aria-labelledby="tab-health" hidden><p id="health-summary" class="note">Checking the local server…</p><details><summary>View health JSON</summary><pre id="health" tabindex="0">Loading health…</pre></details><button id="refresh-health" type="button">Retry health</button></section>
 <details id="appearance" class="appearance"><summary>Personalize workspace</summary><div class="config-grid"><div><label for="theme">Theme</label><select id="theme"><option value="dark">Dark</option><option value="light">Light</option><option value="system">System</option></select></div><div><label for="density">Density</label><select id="density"><option value="comfortable">Comfortable</option><option value="compact">Compact</option></select></div><div class="wide"><label for="accent">Accent</label><select id="accent"><option value="mint">Nexus mint</option><option value="amber">Warm amber</option><option value="blue">Glacier blue</option></select></div></div><p class="note">Only appearance is saved in this browser. Prompts, credentials and run configuration are not stored locally.</p></details>
 <p class="note">Shortcuts: Ctrl/⌘ B sidebar · Ctrl/⌘ I inspector · Ctrl/⌘ Shift O new · Escape stop.</p>
</aside>
</div>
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
let currentSession = '';
let sessionLoad = 0;
function setStatus(text, state) {
  el('run-status').textContent = text;
  el('run-status').dataset.state = state || '';
}
function message(role, content) {
  const row = document.createElement('article');
  row.className = 'message ' + role;
  const heading = document.createElement('h3');
  heading.textContent = role === 'user' ? 'You' : 'Nexus · assistant';
  const body = document.createElement('div');
  body.className = 'message-body';
  body.textContent = content || '';
  row.append(heading, body);
  el('transcript').appendChild(row);
  return body;
}
function selectSession(id, name) {
  currentSession = id || '';
  el('session-label').textContent = id ? 'Session / ' + id : 'No session selected';
  el('conversation-title').textContent = name || 'New conversation';
  for (const button of el('sessions').querySelectorAll('button')) button.setAttribute('aria-current', String(button.dataset.session === currentSession));
}
async function openSession(id) {
  if (activeRun) return;
  const ticket = ++sessionLoad;
  setStatus('Loading conversation…');
  try {
    const saved = await j('/api/sessions/' + encodeURIComponent(id));
    if (ticket !== sessionLoad || activeRun) return;
    if (!saved || !Array.isArray(saved.messages)) throw new Error('Invalid session transcript');
    el('transcript').replaceChildren();
    for (const entry of saved.messages) {
      if (entry.role === 'assistant' && (entry.content || '').includes('<tool>')) {
        const marker = entry.content.indexOf('<tool>');
        const prose = entry.content.slice(0, marker);
        if (prose.trim()) message('assistant', prose);
        toolRow('Saved tool call', entry.content.slice(marker));
      } else if (entry.role === 'user' || entry.role === 'assistant') message(entry.role, entry.content);
      else if (entry.role === 'tool') toolRow('Saved tool result', entry.content);
    }
    selectSession(saved.id, saved.name);
    setStatus('Conversation loaded. Continue below.');
    el('prompt').focus();
  } catch (error) { if (ticket === sessionLoad) setStatus('Unable to open session: ' + error.message, 'error'); }
}
function newConversation() {
  if (activeRun) return;
  ++sessionLoad;
  el('transcript').replaceChildren();
  selectSession('', 'New conversation');
  el('prompt').value = '';
  setStatus('New conversation. Ready when you are.');
  el('prompt').focus();
}
function buildRunRequest(prompt) {
  const request = {prompt};
  for (const key of ['agent','mode','provider','model','permission']) {
    const value = el(key).value.trim();
    if (value) request[key] = value;
  }
  if (el('max-steps').value) request.max_steps = Number(el('max-steps').value);
  if (currentSession) { request.session = currentSession; request.continue = true; }
  return request;
}
async function loadHealth() {
  try {
    const h = await j('/api/health');
    el('ver').textContent = 'v' + h.version + ' · local server';
    el('project-root').textContent = h.root;
    el('project-root').title = h.root;
    el('project-name').textContent = h.root.split(/[\\/]/).filter(Boolean).pop() || h.root;
    el('health').textContent = JSON.stringify(h, null, 2);
    el('connection').textContent = 'Connected';
    el('connection').dataset.state = 'ready';
    el('health-summary').textContent = 'Local server is reachable. Workspace details are available below.';
  } catch (error) {
    el('connection').textContent = 'Unavailable';
    el('connection').dataset.state = 'error';
    el('health-summary').textContent = 'Unable to load health: ' + error.message;
    el('health').textContent = error.message;
  }
}
function renderList(id, list, format) {
  const target = el(id);
  target.replaceChildren();
  for (const value of list.length ? list : [null]) {
    const item = document.createElement('li');
    item.textContent = value === null ? ({sessions:'No sessions yet. Start a conversation.', agents:'No agents available.', skills:'No skills available.', tools:'No tools available.'}[id]) : format(value);
    if (value === null) item.className = 'empty';
    if (id === 'sessions' && value) {
      item.textContent = '';
      const button = document.createElement('button');
      button.type = 'button'; button.className = 'session-button';
      button.dataset.session = value.id;
      button.setAttribute('aria-current', String(value.id === currentSession));
      const name = document.createElement('strong'); name.textContent = value.name || value.id;
      const meta = document.createElement('small'); meta.textContent = (value.mode || 'workspace') + ' · ' + (value.tokens || 0) + ' tokens';
      button.title = value.id;
      button.append(name, meta);
      button.addEventListener('click', () => openSession(value.id));
      item.appendChild(button);
    }
    target.appendChild(item);
  }
}
async function loadList(id, format) {
  try {
    const list = await j('/api/' + id);
    if (list !== null && !Array.isArray(list)) throw new Error('Expected a list');
    renderList(id, list || [], format);
    if (id === 'agents') {
      for (const agent of list || []) {
        const option = document.createElement('option');
        option.value = agent.name;
        option.textContent = agent.name + (agent.read_only ? ' · read-only' : '') + (agent.mode ? ' / ' + agent.mode : '');
        el('agent').appendChild(option);
      }
    }
  } catch (error) { el(id).textContent = 'Unable to load ' + id + ': ' + error.message; }
}
function refreshSessions() { return loadList('sessions', s => s.name || s.id); }
loadHealth();
refreshSessions();
loadList('agents', a => a.name + (a.read_only ? ' · read-only' : '') + ' / ' + (a.mode || 'default') + (a.description ? ' — ' + a.description : ''));
loadList('skills', s => s.name + (s.description ? ' — ' + s.description : ''));
loadList('tools', schema => { try { const t = JSON.parse(schema); return (t.name || 'Tool') + (t.description ? ' — ' + t.description : ''); } catch (_) { return schema; } });
el('new-conversation').addEventListener('click', newConversation);
el('refresh-sessions').addEventListener('click', refreshSessions);
el('refresh-health').addEventListener('click', loadHealth);
let activeRun = null;
function toolRow(title, content) {
  const row = document.createElement('details'); row.className = 'tool-event';
  if (title === 'Run error') row.open = true;
  const summary = document.createElement('summary'); summary.textContent = title;
  const body = document.createElement('pre'); body.textContent = content || '';
  row.append(summary, body); el('transcript').appendChild(row);
  return {row, summary, body};
}
el('cancel').addEventListener('click', () => { if (activeRun) activeRun.abort(); });
el('run-form').addEventListener('submit', event => { event.preventDefault(); run(); });
async function run() {
  if (activeRun) return;
  const prompt = el('prompt').value;
  if (!prompt.trim()) {
    setStatus('Enter a prompt before running.', 'error'); el('prompt').focus(); return;
  }
  if (!el('run-form').reportValidity()) return;
  ++sessionLoad;
  const controller = new AbortController(); activeRun = controller;
  const welcome = el('welcome'); if (welcome) welcome.remove();
  message('user', prompt);
  if (!currentSession) el('conversation-title').textContent = prompt.slice(0, 70);
  let reader, assistant = null, activeTool = null, failed = false, completed = false;
  const tools = new Map();
  el('submit').disabled = true; el('prompt').disabled = true; el('cancel').disabled = false;
  el('new-conversation').disabled = true;
  for (const input of el('run-config').querySelectorAll('input,select')) input.disabled = true;
  el('run-form').setAttribute('aria-busy', 'true'); setStatus('Running…', 'running');
  function follow(action) {
    const target = el('transcript');
    const nearBottom = target.scrollHeight - target.scrollTop - target.clientHeight < 100;
    action(); if (nearBottom) target.scrollTop = target.scrollHeight;
  }
  function frame(text) {
    const data = text.split('\n').filter(line => line.startsWith('data:')).map(line => line.slice(5).trimStart()).join('\n');
    if (!data || data === '[DONE]') return;
    const ev = JSON.parse(data);
    if (ev.data && ev.data.session) selectSession(ev.data.session, el('conversation-title').textContent);
    follow(() => {
      if (ev.type === 'token') {
        if (activeTool) activeTool.body.textContent += ev.content || '';
        else {
          if (!assistant) assistant = message('assistant', '');
          assistant.textContent += ev.content || '';
        }
      } else if (ev.type === 'result') {
        if (!assistant) assistant = message('assistant', '');
        // Engine and HTTP layer both emit result: replace the same final body.
        assistant.textContent = ev.content || assistant.textContent;
        completed = true;
      } else if (ev.type === 'tool_start') {
        if (assistant) {
          // The provider streams its text tool protocol before tool_start.
          const marker = assistant.textContent.indexOf('<tool>');
          if (marker !== -1) assistant.textContent = assistant.textContent.slice(0, marker);
          if (!assistant.textContent.trim()) assistant.parentElement.remove();
        }
        assistant = null;
        const entry = toolRow((ev.tool || 'Tool') + ' · running', JSON.stringify(ev.data && ev.data.args || {}, null, 2));
        activeTool = entry;
        const queue = tools.get(ev.tool) || []; queue.push(entry); tools.set(ev.tool, queue);
      } else if (ev.type === 'tool_end') {
        const queue = tools.get(ev.tool) || [];
        const entry = queue.shift() || toolRow(ev.tool || 'Tool', '');
        entry.summary.textContent = (ev.tool || 'Tool') + ' · ' + (ev.data && ev.data.status || 'complete') + (ev.data && ev.data.ms !== undefined ? ' · ' + ev.data.ms + ' ms' : '');
        entry.body.textContent += '\n\n' + (ev.content || '');
        activeTool = null;
        assistant = null;
      } else if (ev.type === 'error') {
        failed = true; toolRow('Run error', ev.content || 'Unknown error');
      } else if (ev.type === 'step') {
        // Each provider step starts a distinct assistant response.
        assistant = null;
        setStatus('Running · step ' + (ev.data && ev.data.step || '?'), 'running');
      } else if (ev.content) {
        toolRow(ev.type || 'Activity', ev.content);
      }
    });
  }
  try {
    const resp = await fetch('/api/run', {method:'POST', headers:{'Content-Type':'application/json'}, signal:controller.signal, body:JSON.stringify(buildRunRequest(prompt))});
    if (!resp.ok) throw await responseError(resp);
    if (!resp.body) throw new Error('Streaming response is unavailable.');
    reader = resp.body.getReader();
    const dec = new TextDecoder(); let buf = '';
    for (;;) {
      const {done, value} = await reader.read();
      buf += done ? dec.decode() : dec.decode(value, {stream:true});
      // Normalize after buffering so CR/LF and UTF-8 split chunks stay intact.
      buf = buf.replace(/\r\n/g, '\n');
      let end;
      while ((end = buf.indexOf('\n\n')) !== -1) { frame(buf.slice(0, end)); buf = buf.slice(end + 2); }
      if (done) { if (buf.trim()) frame(buf); break; }
    }
    if (!completed && !failed) throw new Error('Stream ended before a result. Partial output is preserved.');
    setStatus(failed ? 'Run failed. See transcript.' : 'Run complete.', failed ? 'error' : 'complete');
    if (completed && !failed) el('prompt').value = '';
  } catch (error) {
    if (controller.signal.aborted) setStatus('Run cancelled. Partial output is preserved.', 'cancelled');
    else { setStatus('Run failed: ' + error.message, 'error'); toolRow('Run error', error.message); }
  } finally {
    if (reader) { try { await reader.cancel(); } catch (_) { /* Already closed. */ } reader.releaseLock(); }
    for (const queue of tools.values()) for (const entry of queue) entry.summary.textContent += ' · interrupted';
    activeRun = null;
    el('submit').disabled = false; el('prompt').disabled = false; el('cancel').disabled = true;
    el('new-conversation').disabled = false;
    for (const input of el('run-config').querySelectorAll('input,select')) input.disabled = false;
    el('run-form').setAttribute('aria-busy', 'false'); el('prompt').focus();
    await refreshSessions();
  }
}
const systemTheme = window.matchMedia('(prefers-color-scheme: light)');
function applyAppearance(persist) {
  const theme = el('theme').value || 'dark';
  const light = theme === 'light' || (theme === 'system' && systemTheme.matches);
  document.documentElement.dataset.theme = light ? 'light' : 'dark';
  document.documentElement.dataset.density = el('density').value || 'comfortable';
  const accents = {mint:light?'#246b50':'#8de4c1',amber:light?'#80570e':'#edcc88',blue:light?'#255f8b':'#9ecfee'};
  document.documentElement.style.setProperty('--accent', accents[el('accent').value] || accents.mint);
  if (persist) {
    try { localStorage.setItem('nexuscode.appearance', JSON.stringify({theme, density:el('density').value, accent:el('accent').value})); } catch (_) { /* Storage may be disabled. */ }
  }
}
try {
  const saved = JSON.parse(localStorage.getItem('nexuscode.appearance') || '{}');
  for (const [key, allowed] of Object.entries({theme:['dark','light','system'],density:['comfortable','compact'],accent:['mint','amber','blue']})) {
    if (allowed.includes(saved[key])) el(key).value = saved[key];
  }
} catch (_) { /* Ignore invalid or unavailable storage. */ }
applyAppearance(false);
for (const id of ['theme','density','accent']) el(id).addEventListener('change', () => applyAppearance(true));
systemTheme.addEventListener('change', () => applyAppearance(false));
function toggleSidebar() {
  const shell = el('workspace');
  const shown = window.innerWidth <= 700 ? shell.classList.toggle('mobile-sidebar') : !shell.classList.toggle('shell-sidebar-hidden');
  el('sidebar-toggle').setAttribute('aria-expanded', String(shown));
}
function toggleInspector() {
  const shell = el('workspace');
  const shown = window.innerWidth <= 1150 ? shell.classList.toggle('inspector-open') : !shell.classList.toggle('shell-inspector-hidden');
  el('inspector-toggle').setAttribute('aria-expanded', String(shown));
}
el('sidebar-toggle').addEventListener('click', toggleSidebar);
el('inspector-toggle').addEventListener('click', toggleInspector);
el('sidebar-toggle').setAttribute('aria-expanded', String(window.innerWidth > 700));
el('inspector-toggle').setAttribute('aria-expanded', String(window.innerWidth > 1150));
const resourceTabs = ['agents','skills','tools','health'];
function selectTab(id) {
  for (const name of resourceTabs) {
    const selected = id === name;
    el('tab-' + name).setAttribute('aria-selected', String(selected));
    el('tab-' + name).setAttribute('tabindex', selected ? '0' : '-1');
    el('panel-' + name).hidden = !selected;
  }
}
for (const [index, name] of resourceTabs.entries()) {
  el('tab-' + name).addEventListener('click', () => selectTab(name));
  el('tab-' + name).addEventListener('keydown', event => {
    let next;
    if (event.key === 'ArrowRight') next = (index + 1) % resourceTabs.length;
    if (event.key === 'ArrowLeft') next = (index + resourceTabs.length - 1) % resourceTabs.length;
    if (event.key === 'Home') next = 0;
    if (event.key === 'End') next = resourceTabs.length - 1;
    if (next !== undefined) { event.preventDefault(); selectTab(resourceTabs[next]); el('tab-' + resourceTabs[next]).focus(); }
  });
}
el('prompt').addEventListener('keydown', event => {
  if (event.key === 'Enter' && !event.shiftKey && !event.isComposing) { event.preventDefault(); run(); }
});
document.addEventListener('keydown', event => {
  if (event.key === 'Escape') {
    if (activeRun) activeRun.abort();
    el('workspace').classList.remove('mobile-sidebar', 'inspector-open');
  }
  if (!(event.ctrlKey || event.metaKey) || event.altKey) return;
  const key = event.key.toLowerCase();
  if (key === 'b') { event.preventDefault(); toggleSidebar(); }
  if (key === 'i') { event.preventDefault(); toggleInspector(); }
  if (key === 'o' && event.shiftKey) { event.preventDefault(); newConversation(); }
});
</script>
</body>
</html>`
