package ui

// WebIndex is the shared, dependency-free web and desktop conversation workspace.
// The installed editable web asset may override this embedded page.
const WebIndex = `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>NexusCode workspace</title>
<link rel="icon" type="image/svg+xml" href="data:image/svg+xml;base64,PHN2ZyB4bWxucz0iaHR0cDovL3d3dy53My5vcmcvMjAwMC9zdmciIHZpZXdCb3g9IjAgMCA2NCA2NCIgZmlsbD0iIzZlZTdiNyI+PHBhdGggZD0iTTQgNEgxNlYxMkMyMSA2IDI3IDQgMzUgNEM1MSA0IDYwIDE0IDYwIDMxVjYwSDQ4VjMxQzQ4IDIxIDQzIDE2IDM1IDE2QzI0IDE2IDE2IDI0IDE2IDM1VjYwSDRaIi8+PC9zdmc+Cg==">
<!-- nexuscode dashboard asset compatibility -->
<style>
:root{color-scheme:dark;--bg:#171b1b;--side:#111515;--panel:#1d2222;--line:#323b39;--fg:#e7eeeb;--dim:#a0b1aa;--accent:#8de4c1;--ink:#102b20;--danger:#ffb4ae;--space:24px}
:root[data-theme="light"]{color-scheme:light;--bg:#f8faf8;--side:#edf2ee;--panel:#fff;--line:#cbd5ce;--fg:#1b3027;--dim:#52685c;--accent:#246b50;--ink:#fff;--danger:#a32930}
:root[data-density="compact"]{--space:14px}
*{box-sizing:border-box}body{margin:0;background:var(--bg);color:var(--fg);font:14px/1.55 "Segoe UI",Helvetica,Arial,sans-serif}button,input,textarea,select{font:inherit}button,a,input,select,textarea{touch-action:manipulation}button{cursor:pointer;border:1px solid var(--line);background:transparent;color:var(--fg);border-radius:7px;min-height:36px;padding:6px 10px}button:hover:not(:disabled){background:var(--line)}button:disabled{opacity:.45;cursor:not-allowed}:focus-visible{outline:2px solid var(--accent);outline-offset:3px}input,select,textarea{border:1px solid var(--line);border-radius:6px;background:var(--bg);color:var(--fg);padding:8px;width:100%;min-width:0}label{display:block;font-size:12px;color:var(--dim);margin-bottom:5px}h1,h2,h3,p{margin:0}h1{font-size:15px;letter-spacing:-.3px}h2{font-size:14px}h3,.eyebrow{font-size:10px;letter-spacing:.12em;text-transform:uppercase;color:var(--dim)}.workspace{height:100vh;height:100dvh;display:grid;grid-template-columns:246px minmax(0, 1fr) 298px;grid-template-areas:"sidebar main inspector";overflow:hidden}.sidebar{grid-area:sidebar;background:var(--side);border-right:1px solid var(--line);display:flex;flex-direction:column;min-height:0;padding:18px 14px;gap:20px}.brand{display:flex;align-items:center;gap:10px}.brand-mark{display:block;width:31px;height:31px;flex-shrink:0}.brand small{font:10px monospace;color:var(--dim)}.project{border-block:1px solid var(--line);padding:15px 0}.project strong{display:block;font-size:13px}.project p{font:11px/1.6 monospace;color:var(--dim);overflow-wrap:anywhere;margin-top:5px}.history{flex:1;min-height:0;overflow:auto}.section-heading{display:flex;justify-content:space-between;align-items:center;margin-bottom:10px}.section-heading button{min-height:28px;font-size:11px}.sidebar footer{border-top:1px solid var(--line);padding-top:12px}.muted,.empty{color:var(--dim);font-size:12px}.sidebar #new-conversation{width:100%;text-align:left;color:var(--accent)}ul{list-style:none;margin:0;padding:0}li{font-size:12px;overflow-wrap:anywhere;padding:8px 0;border-bottom:1px solid var(--line)}.history li{border:0;padding:2px 0}.session-button{display:block;width:100%;text-align:left;border-color:transparent;overflow:hidden}.session-button strong{display:block;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;font-size:12px;font-weight:500}.session-button small{color:var(--dim);font:10px monospace}.session-button[aria-current="true"]{background:var(--panel);border-color:var(--line);color:var(--accent)}
.main{grid-area:main;display:flex;flex-direction:column;min-width:0;min-height:0}.toolbar{height:65px;flex-shrink:0;display:flex;align-items:center;gap:12px;padding:0 20px;border-bottom:1px solid var(--line)}.toolbar-heading{flex:1;min-width:0}.toolbar h2{overflow:hidden;text-overflow:ellipsis;white-space:nowrap}.toolbar small{color:var(--dim);font-size:10px}.icon-button{width:36px;padding:5px}.transcript{flex:1;min-height:0;overflow:auto;padding:var(--space) max(var(--space),calc((100% - 780px)/2));scrollbar-gutter:stable}.welcome{padding:45px 0;max-width:500px}.welcome .eyebrow{color:var(--accent);margin-bottom:16px}.welcome h2{font-size:25px;font-weight:500;letter-spacing:-.6px;margin-bottom:10px}.welcome p{color:var(--dim);line-height:1.8}.message{padding:20px 0;border-bottom:1px solid var(--line)}.message h3{color:var(--accent);margin-bottom:9px}.message.user h3{color:var(--dim)}.message-body{white-space:pre-wrap;overflow-wrap:anywhere;line-height:1.8}.message.user .message-body{font-weight:500}
.tool-event{margin:10px 0;padding:9px 12px;border:1px solid var(--line);border-radius:6px;font:11px/1.7 monospace}.tool-event summary{cursor:pointer;color:var(--dim)}pre{white-space:pre-wrap;overflow-wrap:anywhere;max-width:100%;font:11px/1.7 monospace}#runout{color:var(--dim)}.composer-wrap{padding:12px max(var(--space),calc((100% - 780px)/2)) 16px}.composer{border:1px solid var(--line);background:var(--panel);border-radius:12px;padding:12px}.composer:focus-within{border-color:var(--accent)}.composer label{font-size:10px;letter-spacing:.09em;text-transform:uppercase}.composer textarea{resize:vertical;min-height:72px;max-height:220px;border:0;padding:4px 0;background:transparent;line-height:1.6}.composer textarea:focus{outline:none}.actions{display:flex;align-items:center;gap:8px;margin-top:8px}.actions .hint{flex:1;font-size:10px;color:var(--dim)}#submit{background:var(--accent);color:var(--ink);border-color:var(--accent);font-weight:600}.status-line{display:flex;gap:8px;align-items:center;padding-top:8px;min-height:28px}#run-status{font-size:11px;color:var(--dim)}[data-state="error"]{color:var(--danger)!important}[data-state="running"],[data-state="complete"]{color:var(--accent)!important}
.inspector{grid-area:inspector;background:var(--side);border-left:1px solid var(--line);min-height:0;overflow:auto;padding:16px}.inspector-header{display:flex;align-items:center;justify-content:space-between;margin-bottom:18px}.config-grid{display:grid;grid-template-columns:minmax(0, 1fr) minmax(0, 1fr);gap:12px}.wide{grid-column:1/-1}.note{font-size:11px;color:var(--dim);margin:12px 0 20px}.tabs{display:flex;border-bottom:1px solid var(--line);gap:2px;margin:20px 0 12px}.tabs button{font-size:11px;padding:7px;border-radius:0;border:0;border-bottom:2px solid transparent}.tabs button[aria-selected="true"]{color:var(--accent);border-bottom-color:var(--accent)}[hidden]{display:none!important}.badge{font-size:10px;color:var(--dim)}.badge:before{content:"• ";color:var(--accent)}details>summary{cursor:pointer;color:var(--dim);font-size:12px}.appearance{border-top:1px solid var(--line);padding-top:14px;margin-top:24px}.appearance .config-grid{margin-top:12px}.shell-sidebar-hidden{grid-template-columns:0 minmax(0, 1fr) 298px}.shell-sidebar-hidden .sidebar{visibility:hidden;padding:0;border:0}.shell-inspector-hidden{grid-template-columns:246px minmax(0, 1fr) 0}.shell-inspector-hidden .inspector{visibility:hidden;padding:0;border:0}.shell-sidebar-hidden.shell-inspector-hidden{grid-template-columns:0 minmax(0, 1fr) 0}kbd{font:10px monospace}
@media(max-width:1150px){.workspace{grid-template-columns:220px minmax(0, 1fr) 0}.inspector{display:none}.workspace.inspector-open .inspector{display:block;visibility:visible;position:fixed;right:0;top:65px;bottom:0;width:298px;z-index:5;box-shadow:-20px 0 40px #0003}.shell-sidebar-hidden{grid-template-columns:0 minmax(0, 1fr) 0}}
@media(max-width:700px){.workspace{grid-template-columns:0 minmax(0, 1fr) 0}.sidebar{visibility:hidden}.workspace.mobile-sidebar .sidebar{visibility:visible;position:fixed;inset:65px auto 0 0;width:260px;z-index:6;box-shadow:20px 0 40px #0005;padding:18px 14px;background:var(--side)}.toolbar{padding:0 12px}.transcript{padding:16px}.composer-wrap{padding:10px 12px}.composer .actions{flex-wrap:wrap;justify-content:flex-end}.actions .hint{font-size:9px;flex-basis:100%}button{min-height:44px}.welcome{padding:25px 0}.inspector-header button{min-height:36px}}
@media(prefers-reduced-motion:no-preference){button{transition:background .12s ease}}
/* Compact, single-column inspector overrides: long model IDs stay readable. */
.config-grid>div{grid-column:1/-1}.inspector{padding:16px;--space:16px}.inspector-header{margin-bottom:12px}.session-actions{padding-bottom:16px;margin-bottom:16px;border-bottom:1px solid var(--line)}.session-actions button{margin-top:8px}#delete-session{color:var(--danger)}
.message-body p{min-height:1.1em}.message-body code{font:12px/1.7 ui-monospace,SFMono-Regular,Consolas,monospace;background:var(--side);border:1px solid var(--line);border-radius:4px;padding:1px 4px}.message-body pre{white-space:pre;overflow:auto;overflow-wrap:normal;background:var(--side);border:1px solid var(--line);padding:14px;border-radius:6px;margin:12px 0}.message-body pre code{border:0;padding:0;background:none}.message>button{font-size:11px;margin-top:10px;min-height:30px}.history input{margin-bottom:8px}#sidebar-resources{max-height:42%;overflow:auto;border-top:1px solid var(--line);padding-top:12px}#sidebar-resources .tabs{margin-top:10px;flex-wrap:wrap}#sidebar-resources ul{padding-left:16px;font-size:12px}#close-sidebar{display:none}
#panel-backdrop{position:fixed;inset:65px 0 0;background:#0007;border:0;border-radius:0;z-index:4;width:100%}#copy-fallback,#permission-modal{position:fixed;inset:50% auto auto 50%;transform:translate(-50%,-50%);width:min(600px,calc(100% - 32px));padding:24px;background:var(--panel);border:1px solid var(--line);border-radius:10px;z-index:20;box-shadow:0 0 0 100vmax #0009}#permission-modal{width:min(560px,calc(100% - 32px))}#permission-detail{display:block;margin:12px 0 16px;padding:10px 12px;border:1px solid var(--line);border-radius:6px;background:var(--bg);white-space:pre-wrap;overflow-wrap:anywhere}#permission-modal .actions{flex-wrap:wrap}#permission-modal #permission-deny{color:var(--danger)}#copy-text{height:240px;margin-bottom:12px}
@media(max-width:1150px){.workspace.inspector-open .inspector{width:min(340px,100vw);padding:16px}.shell-inspector-hidden{grid-template-columns:220px minmax(0,1fr) 0}.shell-sidebar-hidden.shell-inspector-hidden{grid-template-columns:0 minmax(0,1fr) 0}}
@media(max-width:700px){.workspace,.shell-inspector-hidden{grid-template-columns:0 minmax(0,1fr) 0}.workspace.mobile-sidebar .sidebar{width:min(300px,100vw);overflow:auto}#close-sidebar{display:block}.toolbar{gap:6px}.toolbar button{font-size:12px;padding:6px}.toolbar-heading{min-width:40px}.toolbar small{display:block;max-width:100px;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}.message>button,.inspector-header button{min-height:44px}.sidebar{gap:12px}.actions .hint{display:none}}
.source-badge{display:inline-block;font-size:9px;line-height:1.5;letter-spacing:.08em;text-transform:uppercase;padding:1px 6px;border-radius:999px;margin-right:7px;border:1px solid currentColor;color:var(--dim);vertical-align:middle}.badge-user{color:#7fb2ff}.badge-steer{color:#f0b45e}.badge-agent{color:var(--accent)}.badge-subagent{color:#68d8c4}.badge-tool{color:#b9a7ff}.badge-manager{color:#d5a8ff}.badge-system{color:var(--dim)}
.message{border-left:3px solid transparent;padding-left:14px;border-radius:2px}.message.user{border-left-color:#7fb2ff}.message.steer-user{border-left-color:#f0b45e;background:color-mix(in srgb,#f0b45e 6%,transparent)}.message.parent{border-left-color:#d5a8ff}.message.subagent{border-left-color:#68d8c4}.message.steer{border-left-color:#f0b45e;background:color-mix(in srgb,#f0b45e 4%,transparent)}.message.system{border-left-color:var(--line);color:var(--dim)}.message.system h3{color:var(--dim)}.message.steer-failed{border-left-color:var(--danger)}.message h3{display:flex;align-items:center;gap:0;flex-wrap:wrap}
.tool-event.source-subagent{border-left:3px solid #68d8c4}.tool-event.source-parent{border-left:3px solid #d5a8ff}.tool-event.source-tool{border-left:3px solid #b9a7ff}.tool-event.source-system{border-left:3px solid var(--line)}.tool-event summary .source-badge{margin-right:6px}
.company-composer{margin-top:16px;border:1px solid var(--line);background:var(--panel);border-radius:10px;padding:12px}.company-composer label{font-size:10px;letter-spacing:.09em;text-transform:uppercase}.company-composer textarea{min-height:82px;margin-top:4px;line-height:1.6}.company-composer .actions{margin-top:8px}.company-composer select{margin-bottom:8px}.company-meta{display:flex;gap:8px;align-items:center;flex-wrap:wrap}.company-meta .note{margin:6px 0 12px}
.company-graph-shell{margin:18px 0 22px;border:1px solid var(--line);border-radius:14px;background:linear-gradient(180deg,color-mix(in srgb,var(--panel) 78%,transparent),var(--side));box-shadow:0 18px 50px #0002;overflow:hidden}
.company-graph-head{display:flex;align-items:center;justify-content:space-between;gap:12px;flex-wrap:wrap;padding:12px 16px;border-bottom:1px solid var(--line);background:color-mix(in srgb,var(--panel) 72%,transparent)}
.company-graph-head h3{margin:0;color:var(--fg);font-size:11px;letter-spacing:.14em}
.company-graph-meta{font:10px/1.5 monospace;color:var(--dim);margin-top:4px}
.company-legend{display:flex;gap:6px;flex-wrap:wrap;align-items:center}
.legend-chip{display:inline-flex;align-items:center;gap:6px;padding:3px 8px;border:1px solid var(--line);border-radius:999px;font:10px/1.4 monospace;color:var(--dim);background:var(--bg)}
.legend-dot{width:7px;height:7px;border-radius:50%;background:var(--node-color,var(--dim));box-shadow:0 0 8px color-mix(in srgb,var(--node-color,var(--dim)) 55%,transparent)}
.company-graph-scroll{position:relative;overflow:auto;max-height:min(70vh,700px);background:radial-gradient(circle at 1px 1px,color-mix(in srgb,var(--line) 72%,transparent) 1px,transparent 1.4px) 0 0/22px 22px,linear-gradient(135deg,color-mix(in srgb,var(--side) 72%,transparent),transparent 55%);scrollbar-gutter:stable}
.company-graph-scroll:focus-visible{outline-offset:-3px}
.company-graph-stage{position:relative;margin:0 auto}
#company-graph-edges{position:absolute;inset:0;overflow:visible;pointer-events:none}
.graph-edge{fill:none;stroke:color-mix(in srgb,var(--line) 56%,var(--accent) 44%);stroke-width:1.6;vector-effect:non-scaling-stroke;stroke-linecap:round;opacity:.88;transition:stroke .15s,opacity .15s,stroke-width .15s}
.graph-edge.active{stroke:var(--accent);stroke-width:2.3;opacity:1;filter:drop-shadow(0 0 5px color-mix(in srgb,var(--accent) 45%,transparent))}
.graph-port{fill:var(--panel);stroke:color-mix(in srgb,var(--accent) 46%,var(--line));stroke-width:1.3;transition:fill .15s,stroke .15s}
.graph-port.active{fill:var(--accent);stroke:var(--accent)}
.graph-levels{position:absolute;inset:0;pointer-events:none}
.graph-level-label{position:absolute;top:7px;font:9px/1 monospace;letter-spacing:.14em;text-transform:uppercase;color:var(--dim);white-space:nowrap}
.graph-level-label:before{content:"";display:inline-block;width:14px;height:1px;background:var(--line);vertical-align:middle;margin-right:7px}
#company-nodes{list-style:none;margin:0;padding:0;position:absolute;inset:0}
.company-graph-node{position:absolute;margin:0}
.company-graph-node>button{position:absolute;inset:0;display:flex;flex-direction:column;align-items:stretch;justify-content:center;gap:3px;width:auto;height:auto;min-height:0;padding:8px 11px 8px 14px;text-align:left;border:1px solid var(--line);border-left:0;border-radius:11px;background:linear-gradient(180deg,color-mix(in srgb,var(--panel) 94%,white 4%),var(--panel));box-shadow:0 6px 18px #0002;overflow:hidden;transition:border-color .15s,box-shadow .15s,transform .15s,background .15s}
.company-graph-node>button:before{content:"";position:absolute;left:0;top:0;bottom:0;width:3px;background:var(--node-color,var(--dim));box-shadow:0 0 14px color-mix(in srgb,var(--node-color,var(--dim)) 45%,transparent)}
.company-graph-node>button:hover{border-color:color-mix(in srgb,var(--accent) 55%,var(--line));transform:translateY(-1px);box-shadow:0 10px 24px #0004}
.company-graph-node>button[aria-selected="true"]{border-color:var(--accent);box-shadow:0 0 0 1px color-mix(in srgb,var(--accent) 70%,transparent),0 12px 28px #0005}
.company-graph-node>button[aria-selected="true"] .node-name{color:var(--accent)}
.company-graph-node>button[data-root="true"]{background:linear-gradient(135deg,color-mix(in srgb,var(--accent) 11%,var(--panel)),var(--panel) 65%);border-color:color-mix(in srgb,var(--accent) 38%,var(--line))}
.company-graph-node>button[data-status="done"]{--node-color:var(--accent)}
.company-graph-node>button[data-status="working"]{--node-color:#7fb2ff}
.company-graph-node>button[data-status="waiting"]{--node-color:#f0b45e}
.company-graph-node>button[data-status="failed"]{--node-color:var(--danger)}
.company-graph-node>button[data-status="stopped"],.company-graph-node>button[data-status="pending"]{--node-color:var(--dim)}
.node-top{display:flex;align-items:center;gap:6px;min-width:0}
.node-icon{display:inline-flex;align-items:center;justify-content:center;width:16px;height:16px;flex:0 0 16px;border-radius:50%;background:color-mix(in srgb,var(--node-color) 16%,transparent);color:var(--node-color);font-size:10px;font-weight:700}
.node-name{font-size:12px;font-weight:650;letter-spacing:-.1px;color:var(--fg);white-space:nowrap;overflow:hidden;text-overflow:ellipsis;flex:1;min-width:0}
.node-status{font:9px/1.4 monospace;letter-spacing:.04em;color:var(--node-color);text-transform:uppercase}
.node-sub{font:10px/1.35 monospace;color:var(--dim);white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
.node-foot{display:flex;align-items:center;justify-content:space-between;gap:8px;font:9px/1.3 monospace;color:var(--dim)}
.node-role{color:color-mix(in srgb,var(--fg) 62%,var(--dim));white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
.node-tokens{white-space:nowrap;color:var(--node-color)}
.graph-empty{margin:0;padding:24px 18px;color:var(--dim);font-size:12px}
#output-view{position:fixed;inset:65px 0 0;z-index:9;background:var(--bg);padding:var(--space) max(var(--space),calc((100% - 900px)/2));overflow:auto}.output-header{display:flex;align-items:center;justify-content:space-between;gap:12px;margin-bottom:8px}.output-header h2{font-size:13px;letter-spacing:.04em}.output-view pre{background:var(--panel);border:1px solid var(--line);border-radius:8px;padding:14px;margin-top:10px;max-height:none}#output-view .source-badge{margin-right:4px}
@media(max-width:700px){#output-view{inset:65px 0 0;padding:14px}.company-composer{padding:10px}}.destination{font-size:12px;overflow-wrap:anywhere;margin:4px 0 8px}
</style>
</head>
<body>
<button id="panel-backdrop" type="button" aria-label="Close navigation panels" hidden></button>
<div class="workspace" id="workspace">
<aside class="sidebar" id="sidebar" aria-label="Project and conversations">
 <button id="close-sidebar" type="button" aria-label="Close sidebar">Close sidebar</button><div class="brand"><img class="brand-mark" src="data:image/svg+xml;base64,PHN2ZyB4bWxucz0iaHR0cDovL3d3dy53My5vcmcvMjAwMC9zdmciIHZpZXdCb3g9IjAgMCA2NCA2NCIgZmlsbD0iIzZlZTdiNyI+PHBhdGggZD0iTTQgNEgxNlYxMkMyMSA2IDI3IDQgMzUgNEM1MSA0IDYwIDE0IDYwIDMxVjYwSDQ4VjMxQzQ4IDIxIDQzIDE2IDM1IDE2QzI0IDE2IDE2IDI0IDE2IDM1VjYwSDRaIi8+PC9zdmc+Cg==" alt="" aria-hidden="true" width="31" height="31"><div><h1>NexusCode</h1><small>LOCAL CODING WORKSPACE</small></div></div>
 <button id="new-conversation" type="button" title="New conversation (Ctrl/⌘ Shift O)">＋ New conversation</button>
 <div class="project"><h3>Current project</h3><strong id="project-name">Connecting…</strong><p id="project-root">Reading workspace root…</p></div>
 <div class="tabs" role="tablist" aria-label="Workspace history"><button id="history-conversations" role="tab" aria-controls="conversation-history" aria-selected="true">Conversations</button><button id="history-company" role="tab" aria-controls="company-history" aria-selected="false" tabindex="-1">Company history</button></div>
 <nav id="conversation-history" class="history" role="tabpanel" aria-labelledby="history-conversations"><div class="section-heading"><h3 id="sessions-title">Conversations</h3><button id="refresh-sessions" type="button" aria-label="Refresh conversations">Refresh</button></div><label for="session-search">Find conversation</label><input id="session-search" type="search" placeholder="Search name or ID" autocomplete="off"><ul id="sessions" aria-live="polite"><li class="empty">Loading sessions…</li></ul></nav>
 <section id="company-history" class="history" role="tabpanel" aria-labelledby="history-company" hidden><div class="section-heading"><h3>Saved company runs</h3><button id="refresh-company" type="button">Refresh</button></div><p class="note">Saved snapshots stay available. Start live company runs from the conversation composer with mode <strong>company</strong>, then continue any node's chat there.</p><ul id="company-runs" aria-live="polite"><li>Loading company history…</li></ul></section>
 <details id="sidebar-resources"><summary>Workspace resources</summary> <div class="tabs" role="tablist" aria-label="Workspace resources"><button id="tab-agents" role="tab" aria-controls="panel-agents" aria-selected="true" tabindex="0">Agents</button><button id="tab-skills" role="tab" aria-controls="panel-skills" aria-selected="false" tabindex="-1">Skills</button><button id="tab-tools" role="tab" aria-controls="panel-tools" aria-selected="false" tabindex="-1">Tools</button><button id="tab-health" role="tab" aria-controls="panel-health" aria-selected="false" tabindex="-1">Health</button></div>
 <section id="panel-agents" role="tabpanel" aria-labelledby="tab-agents"><ul id="agents"><li class="empty">Loading agents…</li></ul></section>
 <section id="panel-skills" role="tabpanel" aria-labelledby="tab-skills" hidden><ul id="skills"><li class="empty">Loading skills…</li></ul><p class="note">Skills are context resources. Refer to a skill in your prompt; this surface has no separate skill invocation endpoint.</p></section>
 <section id="panel-tools" role="tabpanel" aria-labelledby="tab-tools" hidden><ul id="tools"><li class="empty">Loading tools…</li></ul></section>
 <section id="panel-health" role="tabpanel" aria-labelledby="tab-health" hidden><p id="health-summary" class="note">Checking the local server…</p><details><summary>View health JSON</summary><pre id="health" tabindex="0">Loading health…</pre></details><button id="refresh-health" type="button">Retry health</button></section>
</details>
 <footer><span id="connection" class="badge" role="status">Connecting</span><p id="ver" class="muted">Local server</p></footer>
</aside>
<main class="main" aria-labelledby="conversation-title">
 <header class="toolbar"><button class="icon-button" id="sidebar-toggle" type="button" aria-label="Toggle project sidebar" aria-controls="sidebar" aria-expanded="true" title="Toggle sidebar (Ctrl/⌘ B)">☰</button><div class="toolbar-heading"><h2 id="conversation-title">New conversation</h2><small id="session-label">No session selected</small></div><button id="export-conversation" type="button">Export JSON</button><button id="output-toggle" type="button" aria-controls="output-view" aria-expanded="false" title="Toggle expanded tool/subagent output (Ctrl/⌘ O)">Output</button><button id="inspector-toggle" type="button" aria-controls="inspector" aria-expanded="true" title="Toggle inspector (Ctrl/⌘ I)">Inspect</button></header>
 <div id="transcript" class="transcript" role="log" aria-label="Conversation transcript" tabindex="0"><div id="welcome" class="welcome"><p class="eyebrow">Workspace / conversation</p><h2 id="run-title">A clear path from intent to code.</h2><p>Describe the change, ask about your code, or pick up a saved conversation. Your agent's responses and tool activity appear here.</p><p class="note">Runs use the current project. Review permissions in the inspector before sending.</p></div><div id="runout" aria-label="Run diagnostics"></div></div>
 <section id="company-view" class="transcript" aria-label="Company workspace" hidden><p class="eyebrow" id="company-eyebrow">Company workspace · Continuable</p><p class="note" id="company-note">Saved runs reopen as live companies: every node chat can be continued and approvals are answered here.</p><button id="back-conversations" type="button">Back to conversations</button><h2 id="company-heading" tabindex="-1">Select a company run</h2><p id="company-state" role="status" aria-live="polite">Choose a run from Company history.</p><section class="company-graph-shell" aria-labelledby="company-graph-title"><div class="company-graph-head"><div><h3 id="company-graph-title">Company graph</h3><p class="company-graph-meta" id="company-graph-meta">No nodes yet</p></div><div class="company-legend" id="company-legend" aria-label="Node status legend"></div></div><div class="company-graph-scroll" id="company-graph-scroll" tabindex="0" aria-label="Company hierarchy graph, scrollable"><div class="company-graph-stage" id="company-graph-stage"><svg id="company-graph-edges" aria-hidden="true"></svg><div class="graph-levels" id="company-graph-levels" aria-hidden="true"></div><ul id="company-nodes" role="tree" aria-label="Agent tree"></ul></div></div><p class="graph-empty" id="company-graph-empty" hidden>No company nodes yet.</p></section><section aria-labelledby="company-node-title"><h2 id="company-node-title">Node details</h2><pre id="company-node-info"></pre><div id="company-messages"></div></section><div id="company-composer" class="company-composer" hidden><form id="company-form"><label for="company-prompt">Continue a company chat</label><select id="company-node" aria-label="Company node destination"><option value="all">All active nodes</option></select><p class="destination" id="company-destination" role="status">Destination unavailable</p><textarea id="company-prompt" placeholder="Send steering or a follow-up to the selected node, or broadcast to active nodes…" aria-describedby="company-state company-destination" required></textarea><div class="actions"><span class="hint">Live steering / continuation · Enter send · Shift Enter newline · approvals open here when an agent asks</span><button id="company-send" type="submit">Steer ↑</button></div></form></div><h2>Final report</h2><pre id="company-final"></pre></section>
 <section id="output-view" class="output-view" role="region" aria-labelledby="output-title" hidden><div class="output-header"><h2 id="output-title">Expanded output</h2><button id="close-output" type="button">Close output</button></div><p id="output-meta" class="note"></p><pre id="output-content" tabindex="0"></pre></section>
 <div class="composer-wrap" id="conversation-composer"><form id="run-form" class="composer"><label for="prompt">Message your agent</label><p class="destination" id="provider-destination" role="status">Destination unavailable</p><textarea id="prompt" placeholder="Ask a question or describe a change…" aria-describedby="run-status provider-destination" required></textarea><div class="actions"><span class="hint"><kbd>Enter</kbd> send · <kbd>Shift Enter</kbd> newline</span><button id="config-sources" type="button" aria-controls="output-view" title="Show config sources (/config sources)">Config sources</button><button id="cancel" type="button" disabled>Stop</button><button id="submit" type="submit">Send ↑</button></div></form><div class="status-line"><p id="run-status" role="status" aria-live="polite">Ready when you are.</p></div></div>
</main>
<aside class="inspector" id="inspector" aria-label="Run configuration and resources">
 <div class="inspector-header"><h2>Run inspector</h2><button id="close-inspector" type="button" aria-label="Close inspector">Close</button></div>
 <section id="conversation-config"><details class="session-actions"><summary>Conversation actions</summary><p class="note">Compaction summarizes saved history. Deletion permanently removes this session. Both require confirmation.</p><button id="compact-session" type="button" disabled>Compact history…</button> <button id="delete-session" type="button" disabled>Delete session…</button></details>
 <div class="config-grid" id="run-config">
 <div class="wide"><label for="agent">Agent persona</label><select id="agent"><option value="">Workspace default</option></select></div>
 <div><label for="mode">Mode</label><select id="mode"><option value="">Default</option><option>planner</option><option>agent</option><option>architect</option><option>coder</option><option>ask</option><option value="company">company (live hierarchy)</option></select></div>
 <div><label for="permission">Permission</label><select id="permission" aria-describedby="permission-help"><option value="">Default</option><option>default</option><option>acceptEdits</option><option>plan</option><option>auto</option><option>dontAsk</option><option>bypassPermissions</option></select></div>
 <div><label for="provider">Provider override</label><input id="provider" list="providers" placeholder="Configured name" autocomplete="off" spellcheck="false"><datalist id="providers"></datalist></div>
 <div><label for="model">Model override</label><input id="model" list="models" placeholder="Provider model ID" autocomplete="off" spellcheck="false"><datalist id="models"></datalist></div>
 <div class="wide"><label for="max-steps">Maximum steps (optional)</label><input id="max-steps" type="number" min="1" max="10000" placeholder="Server default"></div>
 </div><p id="workspace-defaults" class="note" role="status">Loading workspace defaults…</p><button id="refresh-workspace" type="button">Refresh defaults</button><p id="permission-help" class="note">Default: edits and commands ask for approval in the permission dialog. Accept edits: file changes allowed; commands still need rules. Plan: write operations denied. Don’t ask: denies writes, fetch and MCP unless rules allow. Auto / bypass: broad automatic access; protected paths and deny rules still apply. Workspace rules and agent constraints remain authoritative.</p><p class="note">Blank overrides inherit workspace defaults. Agent personas may override mode, provider and model. Approval requests appear as a dialog and expire if left unanswered.</p>
 </section><details id="appearance" class="appearance"><summary>Personalize workspace</summary><div class="config-grid"><div><label for="theme">Theme</label><select id="theme"><option value="dark">Dark</option><option value="light">Light</option><option value="system">System</option></select></div><div><label for="density">Density</label><select id="density"><option value="comfortable">Comfortable</option><option value="compact">Compact</option></select></div><div class="wide"><label for="accent">Accent</label><select id="accent"><option value="mint">Nexus mint</option><option value="amber">Warm amber</option><option value="blue">Glacier blue</option></select></div></div><p class="note">Only appearance is saved in this browser. Prompts, credentials and run configuration are not stored locally.</p></details>
 <p class="note">Shortcuts: Ctrl/⌘ B sidebar · Ctrl/⌘ I inspector · Ctrl/⌘ O expanded output · Ctrl/⌘ Shift O new · Escape stop/close.</p>
</aside>
</div>
<section id="copy-fallback" role="dialog" aria-modal="true" aria-labelledby="copy-title" hidden><h2 id="copy-title">Copy assistant response</h2><p class="note">Clipboard access was blocked. Select and copy the text below.</p><textarea id="copy-text" readonly aria-label="Assistant text to copy"></textarea><button id="close-copy" type="button">Close</button></section>
<section id="permission-modal" role="dialog" aria-modal="true" aria-labelledby="permission-title" hidden><h2 id="permission-title">Permission required</h2><p class="note" id="permission-meta">An agent wants to run a tool. Choose how to answer.</p><pre id="permission-detail" tabindex="0"></pre><div class="actions"><button id="permission-allow" type="button">Allow once</button><button id="permission-always" type="button">Always allow</button><button id="permission-deny" type="button">Deny</button></div></section>
<script>
const el = id => document.getElementById(id);
const permissionState = {queue:[], current:null, busy:false};
function enqueuePermission(req) {
  if (!req || !req.id) return;
  if (permissionState.current && permissionState.current.id === req.id) return;
  if (permissionState.queue.some(p => p.id === req.id)) return;
  permissionState.queue.push(req);
  showNextPermission();
}
function hidePermission() {
  el('permission-modal').hidden = true;
  permissionState.current = null;
}
function showNextPermission() {
  if (permissionState.current || !permissionState.queue.length) return;
  const req = permissionState.queue.shift();
  permissionState.current = req;
  el('permission-always').hidden = req.can_remember !== true;
  el('permission-meta').textContent = (req.source === 'company' ? 'Company agent' : 'Agent') + (req.agent ? ' · ' + req.agent : '') + ' requests approval for one tool action.';
  el('permission-detail').textContent = (req.op || 'tool') + (req.target ? '  ' + req.target : '');
  el('permission-modal').hidden = false;
  el('permission-allow').disabled = false; el('permission-always').disabled = false; el('permission-deny').disabled = false;
  el('permission-allow').focus();
}
async function answerPermission(decision) {
  const req = permissionState.current;
  if (!req || permissionState.busy || (decision === 'always' && req.can_remember !== true)) return;
  permissionState.busy = true;
  el('permission-allow').disabled = true; el('permission-always').disabled = true; el('permission-deny').disabled = true;
  try {
    const url = req.source === 'company' ? '/api/company/permission' : '/api/permission';
    const body = req.source === 'company' ? {company:req.ref || '', id:req.id, decision} : {id:req.id, decision};
    const response = await fetch(url, {method:'POST', headers:{'Content-Type':'application/json'}, body:JSON.stringify(body)});
    if (!response.ok) throw await responseError(response);
    hidePermission(); showNextPermission();
  } catch (error) {
    // The request may have expired or been answered elsewhere; do not wedge the dialog.
    el('permission-meta').textContent = 'Approval not delivered: ' + error.message;
    el('permission-allow').disabled = false; el('permission-always').disabled = false; el('permission-deny').disabled = false;
  } finally { permissionState.busy = false; }
}
el('permission-allow').addEventListener('click', () => answerPermission('allow'));
el('permission-always').addEventListener('click', () => answerPermission('always'));
el('permission-deny').addEventListener('click', () => answerPermission('deny'));
function resolvePermissionEvent(id) {
  permissionState.queue = permissionState.queue.filter(p => p.id !== id);
  if (permissionState.current && permissionState.current.id === id) { hidePermission(); showNextPermission(); }
}
function syncCompanyPermissions(snap, live) {
  if (!snap || !Array.isArray(snap.perms)) return;
  for (const p of snap.perms) {
    if (p.answer) { resolvePermissionEvent(p.id); continue; }
    enqueuePermission({id:p.id, op:p.op, target:p.target, can_remember:p.can_remember, agent:p.agent, source:'company', ref:(live.id || live.ref || '')});
  }
}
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
let sessionList = [];
function filterSessions() {
  const query = el('session-search').value.trim().toLowerCase();
  const matches = sessionList.filter(s => ((s.name || '') + ' ' + s.id).toLowerCase().includes(query));
  renderList('sessions', matches, s => s.name || s.id);
  if (query && !matches.length) el('sessions').children[0].textContent = 'No matching conversations.';
}
el('session-search').addEventListener('input', filterSessions);
let sessionLoad = 0;
let sessionBusy = false;
function updateSessionActions() {
  for (const id of ['compact-session','delete-session']) el(id).disabled = !currentSession || !!activeRun || sessionBusy;
}
async function mutateSession(action) {
  if (historyMode || activeRun || sessionBusy || !currentSession || !['delete','compact'].includes(action)) return;
  const id = currentSession;
  const warning = action === 'delete' ? 'Permanently delete session ' + id + '? This cannot be undone.' : 'Compact session ' + id + '? Older saved history may be replaced by a summary.';
  if (!window.confirm(warning)) return;
  ++sessionLoad;
  sessionBusy = true; updateSessionActions();
  el('submit').disabled = true; el('new-conversation').disabled = true;
  try {
    const response = await fetch(action === 'delete' ? '/api/sessions/' + encodeURIComponent(id) : '/api/compact', {
      method:action === 'delete' ? 'DELETE' : 'POST',
      headers:{'Content-Type':'application/json'},
      ...(action === 'compact' ? {body:JSON.stringify({session:id})} : {})
    });
    if (!response.ok) throw await responseError(response);
    const result = await response.json();
    if (action === 'delete') {
      sessionBusy = false; newConversation();
      setStatus('Session deleted.');
    } else setStatus('Server reported ' + result.summarized + ' messages summarized. Reload the conversation to inspect saved history.');
    await refreshSessions();
  } catch (error) { setStatus('Unable to ' + action + ' session: ' + error.message, 'error'); }
  finally {
    sessionBusy = false; updateSessionActions();
    el('submit').disabled = false; el('new-conversation').disabled = false;
  }
}
el('delete-session').addEventListener('click', () => mutateSession('delete'));
el('compact-session').addEventListener('click', () => mutateSession('compact'));
function setStatus(text, state) {
  el('run-status').textContent = text;
  el('run-status').dataset.state = state || '';
}
function setMessage(body, text, formatted = true) {
  body.dataset.source = text || '';
  body.textContent = text || '';
  if (!formatted || !text || !text.includes(String.fromCharCode(96))) return;
  body.replaceChildren();
  const tick = String.fromCharCode(96), fence = tick.repeat(3);
  let code = null;
  for (const line of text.split('\n')) {
    if (line.trimStart().startsWith(fence)) {
      if (code) code = null;
      else {
        const pre = document.createElement('pre'); code = document.createElement('code');
        pre.appendChild(code); body.appendChild(pre);
      }
    } else if (code) {
      code.textContent += (code.dataset.hasLine ? '\n' : '') + line;
      code.dataset.hasLine = 'true';
    }
    else {
      const paragraph = document.createElement('p');
      const pieces = line.split(tick);
      pieces.forEach((piece, index) => {
        const span = document.createElement(index % 2 && index < pieces.length - 1 ? 'code' : 'span');
        span.textContent = piece; paragraph.appendChild(span);
      });
      body.appendChild(paragraph);
    }
  }
}
let copyTrigger = null;
async function copyMessage(body, button) {
  try {
    await window.navigator.clipboard.writeText(body.dataset.source || body.textContent);
    setStatus('Assistant response copied.');
  } catch (_) {
    copyTrigger = button; el('copy-fallback').hidden = false; el('workspace').inert = true;
    el('copy-text').value = body.dataset.source || body.textContent;
    el('copy-text').focus(); el('copy-text').select();
  }
}
function closeCopy() { el('copy-fallback').hidden = true; el('workspace').inert = false; if (copyTrigger) copyTrigger.focus(); }
el('close-copy').addEventListener('click', closeCopy);
el('copy-fallback').addEventListener('keydown', event => {
  if (event.key !== 'Tab') return;
  if (event.shiftKey && document.activeElement === el('copy-text')) { event.preventDefault(); el('close-copy').focus(); }
  else if (!event.shiftKey && document.activeElement === el('close-copy')) { event.preventDefault(); el('copy-text').focus(); }
});
function conversationExport() {
  const messages = [];
  for (const row of Array.from(el('transcript').children)) {
    const classes = String(row.className || '').split(/\s+/);
    if (!classes.includes('message') || classes.includes('system')) continue;
    const role = classes.includes('user') ? 'user' : classes.includes('steer-user') ? 'steer-user'
      : classes.includes('parent') ? 'parent' : classes.includes('subagent') ? 'assistant'
      : classes.includes('steer') ? 'assistant' : 'assistant';
    if (!classes.includes('assistant') && !classes.includes('user') && !classes.includes('steer-user') && !classes.includes('parent') && !classes.includes('subagent') && !classes.includes('steer')) continue;
    messages.push({role, content:row.children[1].dataset.source || row.children[1].textContent});
  }
  return {session:currentSession || null, messages};
}
el('export-conversation').addEventListener('click', () => {
  const url = URL.createObjectURL(new Blob([JSON.stringify(conversationExport(), null, 2)], {type:'application/json'}));
  const link = document.createElement('a'); link.href = url; link.download = 'nexuscode-conversation.json';
  document.body.appendChild(link); link.click(); link.remove(); setTimeout(() => URL.revokeObjectURL(url), 1000);
  setStatus('Conversation exported. Downloads may contain sensitive conversation text.');
});
function sourceMeta(role, options = {}) {
  const agent = options.agent || '';
  const suffix = agent && agent !== 'assistant' && agent !== 'user' ? ' · ' + agent : '';
  if (role === 'steer-user' || options.origin === 'steer' && role === 'user') return {cls:'steer-user', source:'steer', badge:'steer', label:'You · steering', outputSource:'steer'};
  if (role === 'user') return {cls:'user', source:'user', badge:'user', label:'You', outputSource:'user'};
  if (role === 'parent' || options.origin === 'parent') return {cls:'parent', source:'parent', badge:'manager', label:'Manager' + suffix, outputSource:'parent'};
  if (role === 'subagent' || options.origin === 'subagent') return {cls:'subagent', source:'subagent', badge:'subagent', label:'Subagent · ' + (agent || 'subagent'), outputSource:'subagent'};
  if (role === 'tool' || options.origin === 'tool') return {cls:'tool', source:'tool', badge:'tool', label:'Tool' + suffix, outputSource:'tool'};
  if (role === 'system' || options.origin === 'system' || options.source === 'system') return {cls:'system', source:'system', badge:'system', label:'System', outputSource:'system'};
  if (role === 'steer') return {cls:'steer', source:'assistant', badge:'steer', label:'(Agent steering)' + suffix, outputSource:'steer'};
  return {cls:'assistant', source:'assistant', badge:'agent', label:'Nexus · assistant' + suffix, outputSource:'assistant'};
}
function messageRow(role, content, options = {}) {
  const meta = sourceMeta(role, options);
  const row = document.createElement('article');
  row.className = 'message ' + meta.cls;
  row.dataset.source = meta.source;
  const heading = document.createElement('h3');
  const badge = document.createElement('span');
  badge.className = 'source-badge badge-' + meta.badge;
  badge.textContent = meta.badge;
  const label = document.createElement('span');
  label.textContent = meta.label;
  heading.append(badge, label);
  const body = document.createElement('div');
  body.className = 'message-body';
  setMessage(body, content || '', role === 'assistant' || role === 'subagent');
  row.append(heading, body);
  if (role === 'assistant' || role === 'subagent' || role === 'steer') {
    const copy = document.createElement('button');
    copy.type = 'button'; copy.textContent = 'Copy response';
    copy.addEventListener('click', () => copyMessage(body, copy)); row.appendChild(copy);
  }
  return {row, heading, body, label, badge, meta};
}
function message(role, content, options = {}) {
  const entry = messageRow(role, content, options);
  el('transcript').appendChild(entry.row);
  return entry.body;
}
function selectSession(id, name) {
  currentSession = id || '';
  updateSessionActions();
  el('session-label').textContent = id ? 'Session / ' + id : 'No session selected';
  el('conversation-title').textContent = name || 'New conversation';
  for (const button of el('sessions').querySelectorAll('button')) button.setAttribute('aria-current', String(button.dataset.session === currentSession));
}
async function openSession(id) {
  if (activeRun || sessionBusy) return;
  showConversations();
  const ticket = ++sessionLoad;
  setStatus('Loading conversation…');
  try {
    const saved = await j('/api/sessions/' + encodeURIComponent(id));
    if (ticket !== sessionLoad || activeRun) return;
    if (!saved || !Array.isArray(saved.messages)) throw new Error('Invalid session transcript');
    el('transcript').replaceChildren();
    for (const entry of saved.messages) {
      const origin = entry.origin || '';
      if (entry.role === 'assistant' && (entry.content || '').includes('<tool>')) {
        const marker = entry.content.indexOf('<tool>');
        const prose = entry.content.slice(0, marker);
        if (prose.trim()) message(origin === 'subagent' ? 'subagent' : 'assistant', prose, {origin, agent:entry.agent});
        toolRow('Saved tool call', entry.content.slice(marker), {source:origin === 'subagent' ? 'subagent' : 'tool', origin, agent:entry.agent});
      } else if (entry.role === 'user') {
        message(origin === 'steer' ? 'steer-user' : origin === 'parent' ? 'parent' : 'user', entry.content, {origin, agent:entry.agent});
      } else if (entry.role === 'assistant') {
        message(origin === 'subagent' ? 'subagent' : 'assistant', entry.content, {origin, agent:entry.agent});
      } else if (entry.role === 'tool') {
        toolRow('Saved tool result', entry.content, {origin, agent:entry.agent});
      }
    }
    selectSession(saved.id, saved.name);
    setStatus('Conversation loaded. Continue below.');
    el('prompt').focus();
  } catch (error) { if (ticket === sessionLoad) setStatus('Unable to open session: ' + error.message, 'error'); }
}
function newConversation() {
  if (activeRun || sessionBusy) return;
  showConversations();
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
    if (id === 'sessions') { sessionList = list || []; filterSessions(); }
    else renderList(id, list || [], format);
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
let historyMode = false;
let companyLoad = 0, companyListLoad = 0;
let companySnapshot = null;
let companySelected = '';
let companyMessagesFor = '';
let liveCompany = null;
let companyPollTicket = 0;
let conversationHeading = 'New conversation';
function stopLiveCompany() {
  if (liveCompany && liveCompany.timer) clearTimeout(liveCompany.timer);
  if (liveCompany) liveCompany.stopped = true;
  liveCompany = null; companyPollTicket++;
  el('company-composer').hidden = true;
}
function showHistory(company) {
  if (activeRun || sessionBusy) return false;
  if (!company && !historyMode) return true;
  if (company && !historyMode) conversationHeading = el('conversation-title').textContent;
  historyMode = company;
  if (company) ++sessionLoad;
  for (const id of ['transcript','conversation-composer','conversation-config','export-conversation']) el(id).hidden = company;
  el('company-view').hidden = !company;
  el('conversation-history').hidden = company;
  el('company-history').hidden = !company;
  for (const [id, selected] of [['history-conversations',!company],['history-company',company]]) {
    el(id).setAttribute('aria-selected', String(selected)); el(id).tabIndex = selected ? 0 : -1;
  }
  el('conversation-title').textContent = company ? 'Company workspace · continuable' : conversationHeading;
  updateSessionActions();
  return true;
}
function showConversations() {
  ++companyLoad;
  if (showHistory(false)) stopLiveCompany();
}
async function loadCompanyRuns() {
  const ticket = ++companyListLoad;
  el('company-runs').textContent = 'Loading company history…';
  try {
    const runs = await j('/api/company/runs');
    if (ticket !== companyListLoad) return;
    if (!Array.isArray(runs)) throw new Error('Invalid company history');
    el('company-runs').replaceChildren();
    if (!runs.length) el('company-runs').textContent = 'No saved company runs in this workspace.';
    for (const saved of runs) {
      const item = document.createElement('li'), button = document.createElement('button');
      button.type = 'button'; button.className = 'session-button'; button.dataset.run = saved.id;
      const title = document.createElement('strong'); title.textContent = saved.task || saved.id;
      const meta = document.createElement('small');
      meta.textContent = saved.id + ' · ' + (saved.done ? 'complete' : 'incomplete') + ' · ' + saved.node_count + ' nodes · ' + saved.created;
      button.append(title, meta); button.addEventListener('click', () => openCompanyRun(saved.id));
      item.appendChild(button); el('company-runs').appendChild(item);
    }
  } catch (error) {
    if (ticket === companyListLoad) el('company-runs').textContent = 'Unable to load company history: ' + error.message;
  }
}
function companyEntryRow(entry) {
  const kind = String(entry.kind || entry.Kind || entry.role || '').toLowerCase();
  const text = entry.text ?? entry.Text ?? entry.content ?? '';
  const detail = entry.detail ?? entry.Detail ?? '';
  const author = entry.author ?? entry.Author ?? entry.agent ?? entry.Agent ?? '';
  const source = entry.source ?? entry.Source ?? entry.origin ?? entry.Origin ?? '';
  if (kind === 'tool') {
    const item = toolDetails(text || ('Tool · ' + author), detail || text, {source:'tool', agent:author, origin:'tool'});
    item.row.open = false;
    return item.row;
  }
  let role = 'assistant', options = {agent:author, origin:source};
  if (kind === 'user') { role = source === 'steer' ? 'steer-user' : 'user'; options.origin = source === 'steer' ? 'steer' : 'user'; }
  else if (kind === 'steer') { role = 'steer'; options.agent = author; }
  else if (kind === 'parent') { role = 'parent'; options.agent = author; options.origin = 'parent'; }
  else if (kind === 'note') { role = 'system'; options.origin = 'system'; }
  else if (kind === 'reply') { role = source === 'subagent' ? 'subagent' : 'assistant'; options.agent = author; options.origin = source; }
  const item = messageRow(role, text, options);
  return item.row;
}
const COMPANY_STATUS={pending:{icon:'◌',color:'var(--dim)'},working:{icon:'▶',color:'#7fb2ff'},waiting:{icon:'⏳',color:'#f0b45e'},done:{icon:'✓',color:'var(--accent)'},failed:{icon:'✗',color:'var(--danger)'},stopped:{icon:'⏹',color:'var(--dim)'}};
function companyStatus(node){const s=String(node?.status||'pending').toLowerCase();return COMPANY_STATUS[s]?s:'pending'}
function companyLevelName(level){if(level<=1)return 'Director';if(level===2)return 'Team';if(level===3)return 'Sub-team';return 'Pod '+level}
function companyGraphLayout(saved,ordered){
 const nodes=saved.nodes||{},g={cardW:236,cardH:66,colGap:66,rowGap:12,pad:22,top:32};
 const kids=new Map(ordered.map(({id})=>[id,[]]));
 ordered.forEach(({id})=>{const parent=nodes[id]?.parent;if(parent&&kids.has(parent))kids.get(parent).push(id)});
 const depths=new Map(ordered.map(({id,level})=>[id,Math.max(0,(level||1)-1)]));
 const pos=new Map();let nextRow=0;
 const place=(id,seen)=>{if(pos.has(id))return pos.get(id);const children=kids.get(id)||[];let row;if(!children.length){row=nextRow++}else{const placed=children.map(child=>place(child,seen));row=(placed[0].row+placed[placed.length-1].row)/2}const point={row,col:depths.get(id)||0};pos.set(id,point);return point};
 for(const {id} of ordered){const parent=nodes[id]?.parent;if(!parent||!nodes[parent])place(id,new Set())}
 for(const {id} of ordered)if(!pos.has(id))place(id,new Set());
 let maxRow=0,maxCol=0;pos.forEach(point=>{maxRow=Math.max(maxRow,point.row);maxCol=Math.max(maxCol,point.col)});
 return {pos,...g,maxRow,maxCol,stageW:g.pad*2+(maxCol+1)*g.cardW+maxCol*g.colGap,stageH:g.top+g.pad*2+(maxRow+1)*g.cardH+maxRow*g.rowGap};
}
function selectCompanyNode(id) {
  const node = companySnapshot?.nodes[id];
  if (!node) return;
  const previous = companySelected;
  companySelected = id;
  el('company-node-title').textContent = (node.name || node.id) + ' · ' + node.status;
  el('company-node-info').textContent = 'Agent: ' + (node.agent || '') + '\nProvider: ' + (node.provider || '') + '\nModel: ' + (node.model || '') + '\nInstruction: ' + (node.instruction || '') + '\nSummary: ' + (node.summary || '') + '\nTokens: ' + (node.tokens || 0) + '\nStarted: ' + (node.started_at || '') + '\nEnded: ' + (node.ended_at || '');
  const openRows = new Set(companyMessagesFor === id ? [...el('company-messages').children].flatMap((row, index) => row.open ? [index] : []) : []);
  companyMessagesFor = id;
  el('company-messages').replaceChildren();
  const chats = companySnapshot?.chats?.[id];
  const entries = Array.isArray(chats) ? chats : (node.messages || []);
  entries.forEach((entry, index) => {
    const row = companyEntryRow(entry);
    if (!row) return;
    if (openRows.has(index)) row.open = true;
    el('company-messages').appendChild(row);
  });
  if (!entries.length) el('company-messages').textContent = liveCompany ? 'No messages for this node yet.' : 'No saved messages for this node.';
  const destination = el('company-node');
  if (liveCompany) { destination.value = id; updateCompanyDestination(); }
  for (const item of el('company-nodes').children) {
    const button = item.children[0];
    if (!button) continue;
    const selected = button.dataset.node === id;
    button.setAttribute('aria-selected', String(selected)); button.tabIndex = selected ? 0 : -1;
    if (selected && previous !== id && button.scrollIntoView) button.scrollIntoView({block:'nearest',inline:'nearest'});
  }
  const chain = new Set();
  for (let cur = id; cur && !chain.has(cur); cur = companySnapshot?.nodes?.[cur]?.parent) chain.add(cur);
  const edgeLayer = el('company-graph-edges');
  for (const edge of edgeLayer?.children || []) {
    const active = chain.has(edge.dataset?.to) && chain.has(edge.dataset?.from);
    edge.classList.toggle('active', !!active);
  }
}
function companyOrder(saved) {
  const nodes = saved.nodes, seen = new Set(), ordered = [];
  const ids = [...new Set([saved.root, ...(saved.order || []), ...Object.keys(nodes)])].filter(id => Object.hasOwn(nodes, id));
  function visit(id, level) {
    if (seen.has(id)) return;
    seen.add(id); ordered.push({id,level});
    for (const child of ids) if (nodes[child].parent === id) visit(child, level + 1);
  }
  for (const id of ids) if (!nodes[id].parent || !Object.hasOwn(nodes, nodes[id].parent)) visit(id, 1);
  for (const id of ids) visit(id, 1);
  return ordered;
}
function renderCompanyGraphMeta(ordered, nodes) {
  const counts = {};
  ordered.forEach(({id}) => { const status = companyStatus(nodes[id]); counts[status] = (counts[status] || 0) + 1; });
  const parts = [ordered.length + ' nodes'];
  for (const status of ['working','waiting','done','failed','stopped','pending']) if (counts[status]) parts.push(counts[status] + ' ' + status);
  el('company-graph-meta').textContent = parts.join(' · ');
  const legend = el('company-legend');
  if (legend) {
    legend.replaceChildren();
    for (const status of ['working','waiting','done','failed','stopped','pending']) {
      if (!counts[status]) continue;
      const chip = document.createElement('span'); chip.className = 'legend-chip';
      chip.style.setProperty('--node-color', COMPANY_STATUS[status].color);
      const dot = document.createElement('span'); dot.className = 'legend-dot';
      const label = document.createElement('span'); label.textContent = status;
      chip.append(dot, label); legend.appendChild(chip);
    }
  }
}
function renderCompanyTree(saved) {
  const nodes = saved?.nodes || {}, ordered = companyOrder(saved);
  const destination = el('company-node');
  if (liveCompany) {
    destination.replaceChildren();
    const all = document.createElement('option'); all.value = 'all';
    all.textContent = saved.active_nodes?.length ? 'All active nodes' : 'All nodes';
    destination.appendChild(all);
    for (const {id} of ordered) {
      const option = document.createElement('option'); option.value = id;
      option.textContent = (nodes[id].name || id) + ' · ' + nodes[id].status;
      destination.appendChild(option);
    }
  }
  const list = el('company-nodes');
  list.replaceChildren();
  const edges = el('company-graph-edges'), stage = el('company-graph-stage'), levels = el('company-graph-levels');
  if (edges && edges.replaceChildren) edges.replaceChildren();
  if (levels) levels.replaceChildren();
  const empty = el('company-graph-empty');
  if (empty) empty.hidden = ordered.length > 0;
  if (!ordered.length) {
    el('company-graph-meta').textContent = 'No nodes yet';
    el('company-legend').replaceChildren();
    if (stage) { stage.style.width = '0'; stage.style.height = '0'; }
    el('company-node-info').textContent = 'No nodes yet.';
    return;
  }
  const layout = companyGraphLayout(saved, ordered);
  if (stage) { stage.style.width = layout.stageW + 'px'; stage.style.height = layout.stageH + 'px'; }
  if (edges) {
    edges.setAttribute('viewBox', '0 0 ' + layout.stageW + ' ' + layout.stageH);
    edges.setAttribute('width', String(layout.stageW)); edges.setAttribute('height', String(layout.stageH));
    if (document.createElementNS) {
      for (const {id} of ordered) {
        const parent = nodes[id]?.parent;
        if (!parent || !layout.pos.has(parent)) continue;
        const p = layout.pos.get(parent), c = layout.pos.get(id);
        const x1 = layout.pad + p.col * (layout.cardW + layout.colGap) + layout.cardW;
        const y1 = layout.top + layout.pad + p.row * (layout.cardH + layout.rowGap) + layout.cardH / 2;
        const x2 = layout.pad + c.col * (layout.cardW + layout.colGap);
        const y2 = layout.top + layout.pad + c.row * (layout.cardH + layout.rowGap) + layout.cardH / 2;
        const dx = Math.max(28, (x2 - x1) * 0.5);
        const path = document.createElementNS('http://www.w3.org/2000/svg', 'path');
        path.setAttribute('class', 'graph-edge');
        path.setAttribute('d', 'M ' + x1 + ' ' + y1 + ' C ' + (x1 + dx) + ' ' + y1 + ', ' + (x2 - dx) + ' ' + y2 + ', ' + x2 + ' ' + y2);
        path.dataset.from = parent; path.dataset.to = id;
        edges.appendChild(path);
        const port = document.createElementNS('http://www.w3.org/2000/svg', 'circle');
        port.setAttribute('class', 'graph-port'); port.setAttribute('cx', x2); port.setAttribute('cy', y2); port.setAttribute('r', '3');
        port.dataset.from = parent; port.dataset.to = id;
        edges.appendChild(port);
      }
    }
  }
  if (levels) {
    for (let col = 0; col <= layout.maxCol; col++) {
      const label = document.createElement('div'); label.className = 'graph-level-label';
      label.textContent = companyLevelName(col + 1);
      label.style.left = (layout.pad + col * (layout.cardW + layout.colGap)) + 'px';
      levels.appendChild(label);
    }
  }
  renderCompanyGraphMeta(ordered, nodes);
  for (const {id,level} of ordered) {
    const node = nodes[id], status = companyStatus(node), meta = COMPANY_STATUS[status];
    const item = document.createElement('li'), button = document.createElement('button');
    item.setAttribute('role','none'); item.className = 'company-graph-node';
    const point = layout.pos.get(id) || {row:0,col:0};
    const x = layout.pad + point.col * (layout.cardW + layout.colGap);
    const y = layout.top + layout.pad + point.row * (layout.cardH + layout.rowGap);
    item.style.left = x + 'px'; item.style.top = y + 'px';
    item.style.width = layout.cardW + 'px'; item.style.height = layout.cardH + 'px';
    button.type = 'button'; button.dataset.node = id; button.dataset.status = status;
    button.dataset.root = String(!node.parent || !nodes[node.parent]);
    button.dataset.x = String(x); button.dataset.y = String(y);
    button.setAttribute('role','treeitem'); button.setAttribute('aria-level', String(level));
    const top = document.createElement('span'); top.className = 'node-top';
    const icon = document.createElement('span'); icon.className = 'node-icon'; icon.textContent = meta.icon;
    const name = document.createElement('span'); name.className = 'node-name'; name.textContent = node.name || id;
    const state = document.createElement('span'); state.className = 'node-status'; state.textContent = status;
    top.append(icon, name, state);
    const sub = document.createElement('span'); sub.className = 'node-sub';
    const provider = (node.provider || '') + (node.model ? '/' + node.model : '');
    sub.textContent = [node.agent, provider].filter(Boolean).join(' · ');
    const foot = document.createElement('span'); foot.className = 'node-foot';
    const role = document.createElement('span'); role.className = 'node-role'; role.textContent = node.role || node.id || '';
    const tokens = document.createElement('span'); tokens.className = 'node-tokens'; tokens.textContent = (node.tokens || 0).toLocaleString() + ' tok';
    foot.append(role, tokens);
    button.append(top, sub, foot);
    button.title = (node.name || id) + ' · ' + status + (node.summary ? ' · ' + node.summary : '');
    button.addEventListener('click', () => selectCompanyNode(id));
    button.addEventListener('keydown', event => {
      const index = ordered.findIndex(n => n.id === id);
      const next = event.key === 'ArrowDown' ? Math.min(index + 1, ordered.length - 1) : event.key === 'ArrowUp' ? Math.max(index - 1, 0) : event.key === 'Home' ? 0 : event.key === 'End' ? ordered.length - 1 : -1;
      if (next < 0) return;
      event.preventDefault(); selectCompanyNode(ordered[next].id); list.children[next].children[0].focus();
    });
    item.appendChild(button); list.appendChild(item);
  }
  const selected = companySelected && nodes[companySelected] ? companySelected : (ordered[0]?.id || '');
  if (selected) selectCompanyNode(selected);
  else el('company-node-info').textContent = 'No nodes yet.';
}
async function openCompanyRun(id) {
  if (!showHistory(true)) return;
  stopLiveCompany();
  companySelected = '';
  const ticket = ++companyLoad;
  companySnapshot = null;
  el('company-eyebrow').textContent = 'Company history · Reopening…';
  el('company-note').textContent = 'Reopening this company so every node chat can be continued. Read-only snapshots are no longer used.';
  el('company-heading').textContent = 'Loading saved run…';
  el('company-state').textContent = 'Reopening company as live…';
  for (const name of ['company-nodes','company-node-info','company-messages','company-final','company-graph-edges','company-graph-levels','company-legend']) el(name).replaceChildren();
  el('company-graph-meta').textContent = 'Loading graph…';
  el('company-graph-empty').hidden = true;
  el('company-graph-stage').style.width = '0'; el('company-graph-stage').style.height = '0';
  el('company-node-title').textContent = 'Node details';
  try {
    const snap = await j('/api/company/live/' + encodeURIComponent(id));
    if (ticket !== companyLoad || !historyMode) return;
    if (!snap || !snap.nodes || typeof snap.nodes !== 'object' || Array.isArray(snap.nodes)) throw new Error('Invalid company snapshot');
    liveCompany = {ref:id, id:snap.id || id, runId:'', session:snap.session || '', running:!!snap.running, snapshot:snap, timer:null, stopped:false};
    el('company-note').textContent = 'Reopened company. Continue any node chat, broadcast to every agent, and answer approvals here.';
    el('company-composer').hidden = false;
    el('company-state').textContent = 'Company reopened · ready for follow-up';
    updateSessionActions();
    renderLiveCompany(); closeOverlays(); el('company-heading').focus();
    kickLivePoll();
  } catch (error) {
    if (ticket === companyLoad && historyMode) { el('company-heading').textContent = 'Saved run unavailable'; el('company-state').textContent = 'Unable to select company run: ' + error.message; }
  }
}
function enterLiveCompanyUI() {
  if (!historyMode) conversationHeading = el('conversation-title').textContent;
  ++sessionLoad; ++companyLoad;
  historyMode = true;
  for (const id of ['transcript','conversation-composer','conversation-config','export-conversation']) el(id).hidden = true;
  el('company-view').hidden = false;
  el('conversation-history').hidden = true;
  el('company-history').hidden = false;
  for (const [id, selected] of [['history-conversations',false],['history-company',true]]) {
    el(id).setAttribute('aria-selected', String(selected)); el(id).tabIndex = selected ? 0 : -1;
  }
  el('conversation-title').textContent = 'Company · live';
  el('company-eyebrow').textContent = 'Company · live hierarchy';
  el('company-note').textContent = 'Live company run. Continue chatting with any node, or broadcast to all agents even after the run finishes. Approval asks open in a dialog.';
  el('company-composer').hidden = false;
  el('company-node').replaceChildren();
  updateCompanyDestination();
  el('company-state').textContent = 'Starting live company…';
  updateSessionActions();
}
function renderLiveCompany() {
  const live = liveCompany;
  if (!live || !live.snapshot) return;
  const snap = live.snapshot;
  const destination = el('company-node').value || 'all';
  companySnapshot = snap;
  el('session-label').textContent = 'Company / ' + (snap.id || live.ref || 'live');
  el('company-heading').textContent = snap.task || 'Live company';
  const state = snap.running ? 'running' : 'ready for follow-up';
  el('company-state').textContent = (snap.id || live.ref) + ' · live · ' + state + ' · ' + snap.node_count + ' nodes' + (snap.active_nodes?.length ? ' · active: ' + snap.active_nodes.length : '');
  el('company-eyebrow').textContent = 'Company · live hierarchy';
  el('company-final').textContent = snap.final || 'No final report yet.';
  syncCompanyPermissions(snap, live);
  renderCompanyTree(snap);
  if ([...el('company-node').options].some(option => option.value === destination)) el('company-node').value = destination;
  updateCompanyDestination();
}
async function pollLiveCompany() {
  const live = liveCompany;
  if (!live || live.stopped || !live.ref) return;
  if (live.timer) { clearTimeout(live.timer); live.timer = null; }
  const ticket = ++companyPollTicket;
  try {
    const snap = await j('/api/company/live/' + encodeURIComponent(live.ref));
    if (liveCompany !== live || ticket !== companyPollTicket || live.stopped) return;
    live.snapshot = snap;
    live.running = !!snap.running;
    if (snap.id) live.id = snap.id;
    renderLiveCompany();
  } catch (error) {
    if (liveCompany !== live || ticket !== companyPollTicket) return;
    el('company-state').textContent = 'Live company update failed: ' + error.message;
  }
  if (liveCompany === live && !live.stopped) live.timer = setTimeout(pollLiveCompany, live.running ? 600 : 2000);
}
function kickLivePoll() {
  if (!liveCompany) return;
  if (liveCompany.timer) { clearTimeout(liveCompany.timer); liveCompany.timer = null; }
  pollLiveCompany();
}
async function sendCompanyMessage(event) {
  if (event) event.preventDefault();
  if (configSourcesCommand(el('company-prompt'))) return;
  const live = liveCompany;
  if (!live || !live.ref) { el('company-state').textContent = 'Company is still starting. Wait for the first live snapshot.'; return; }
  const text = el('company-prompt').value;
  if (!text.trim()) { el('company-state').textContent = 'Type a message for the company first.'; el('company-prompt').focus(); return; }
  const destination = el('company-node').value || 'all';
  el('company-send').disabled = true;
  el('company-state').textContent = 'Delivering message to ' + (destination === 'all' ? 'all active nodes' : destination) + '…';
  try {
    const response = await fetch('/api/company/steer', {method:'POST', headers:{'Content-Type':'application/json'}, body:JSON.stringify({company:live.ref, node:destination, all:destination === 'all', text})});
    if (!response.ok) throw await responseError(response);
    const result = await response.json();
    el('company-prompt').value = '';
    el('company-state').textContent = 'Accepted by ' + (result.accepted || 0) + ' agent' + ((result.accepted || 0) === 1 ? '' : 's') + '. Live update follows.';
    live.running = true;
    kickLivePoll();
  } catch (error) {
    el('company-state').textContent = 'Not delivered: ' + error.message;
  } finally { el('company-send').disabled = false; el('company-prompt').focus(); }
}
el('company-form').addEventListener('submit', sendCompanyMessage);
el('company-prompt').addEventListener('keydown', event => {
  if (event.key === 'Enter' && !event.shiftKey && !event.isComposing) { event.preventDefault(); sendCompanyMessage(); }
});
async function runCompany() {
  if (historyMode || activeRun || sessionBusy) return;
  const prompt = el('prompt').value;
  if (!prompt.trim()) { setStatus('Enter a prompt before running a company.', 'error'); el('prompt').focus(); return; }
  if (!el('run-form').reportValidity()) return;
  const controller = new AbortController();
  activeRun = controller; controller.kind = 'company'; controller.runId = ''; controller.session = '';
  stopLiveCompany();
  enterLiveCompanyUI();
  liveCompany = {ref:'', runId:'', session:'', running:true, snapshot:null, timer:null, stopped:false};
  el('new-conversation').disabled = true; el('cancel').disabled = false;
  el('run-form').setAttribute('aria-busy', 'true');
  let reader, completed = false, failed = false;
  const frame = text => {
    const data = text.split('\n').filter(line => line.startsWith('data:')).map(line => line.slice(5).trimStart()).join('\n');
    if (!data || data === '[DONE]') return;
    const ev = JSON.parse(data), meta = ev.data || {};
    if (ev.type === 'company_open') {
      const live = liveCompany; if (!live) return;
      live.ref = meta.run || meta.session || ''; live.runId = meta.run || ''; live.session = meta.session || '';
      controller.runId = live.runId; controller.session = live.session;
      el('company-state').textContent = 'Live company starting · ' + (live.runId || live.session);
      kickLivePoll();
    } else if (ev.type === 'company_done') {
      completed = true;
      if (liveCompany) { liveCompany.running = false; if (meta.company) liveCompany.id = meta.company; }
      if (meta.final) el('company-final').textContent = meta.final;
      el('company-state').textContent = 'Live · ready for follow-up — keep chatting with root, managers or employees.';
      el('prompt').value = '';
      if (liveCompany) kickLivePoll();
    } else if (ev.type === 'error') {
      failed = true;
      el('company-state').textContent = 'Company error: ' + (ev.content || 'unknown error');
    } else if (ev.content && (ev.type === 'phase' || ev.type === 'info')) {
      el('company-state').textContent = ev.content;
    }
  };
  try {
    const request = buildRunRequest(prompt);
    delete request.session; delete request.continue;
    request.task = prompt; request.prompt = prompt; request.mode = 'company';
    const resp = await fetch('/api/company/start', {method:'POST', headers:{'Content-Type':'application/json'}, signal:controller.signal, body:JSON.stringify(request)});
    if (!resp.ok) throw await responseError(resp);
    if (!resp.body) throw new Error('Streaming response is unavailable.');
    reader = resp.body.getReader();
    const dec = new TextDecoder(); let buf = '';
    for (;;) {
      const {done, value} = await reader.read();
      buf += done ? dec.decode() : dec.decode(value, {stream:true});
      buf = buf.replace(/\r\n/g, '\n');
      let end;
      while ((end = buf.indexOf('\n\n')) !== -1) { frame(buf.slice(0, end)); buf = buf.slice(end + 2); }
      if (done) { if (buf.trim()) frame(buf); break; }
    }
    if (!completed && !failed) throw new Error('Stream ended before the company finished. Partial progress is preserved.');
  } catch (error) {
    if (controller.signal.aborted) el('company-state').textContent = 'Company run stopped. Partial progress is preserved.';
    else { failed = true; el('company-state').textContent = 'Company run failed: ' + error.message; }
  } finally {
    if (reader) { try { await reader.cancel(); } catch (_) { /* Already closed. */ } reader.releaseLock(); }
    activeRun = null; updateSessionActions();
    el('new-conversation').disabled = false; el('cancel').disabled = true;
    el('run-form').setAttribute('aria-busy', 'false');
    if (liveCompany) { liveCompany.running = false; kickLivePoll(); }
    await refreshSessions();
  }
}
el('history-company').addEventListener('click', () => { if (showHistory(true)) loadCompanyRuns(); });
el('history-conversations').addEventListener('click', showConversations);
el('back-conversations').addEventListener('click', () => { showConversations(); el('prompt').focus(); });
el('refresh-company').addEventListener('click', loadCompanyRuns);
for (const id of ['history-company','history-conversations']) el(id).addEventListener('keydown', event => {
  if (!['ArrowLeft','ArrowRight','Home','End'].includes(event.key)) return;
  event.preventDefault();
  const company = event.key === 'Home' ? false : event.key === 'End' ? true : !historyMode;
  if (showHistory(company)) { el(company ? 'history-company' : 'history-conversations').focus(); if (company) loadCompanyRuns(); else ++companyLoad; }
});
let workspaceDefaults = null;
function safeDestination(value) {
  if (typeof value !== 'string' || !/^https?:\/\/[^/?#@\\\s]+\/?$/i.test(value)) return '';
  try { return new URL(value).origin; } catch (_) { return ''; }
}
function providerTarget(name) {
  const provider = workspaceDefaults?.providers.find(p => p.name === name);
  return provider?.destination ? provider.name + ' → ' + provider.destination : 'unavailable';
}
function updateCompanyDestination() {
  const snap = liveCompany?.snapshot;
  const selected = el('company-node').value || 'all';
  const target = id => providerTarget(snap?.nodes?.[id]?.provider);
  let text;
  if (selected !== 'all') text = target(selected);
  else {
    // With no active nodes, a broadcast continues every node session.
    const active = snap?.active_nodes;
    const ids = active?.length ? active : Object.keys(snap?.nodes || {});
    const targets = [...new Set(ids.map(target))];
    text = (active?.length ? 'Active nodes: ' : 'All nodes: ') + (targets.join(', ') || 'unavailable');
  }
  el('company-destination').textContent = 'Destination · ' + text;
}
el('company-node').addEventListener('change', updateCompanyDestination);
function suggestModels() {
  const selected = el('provider').value.trim() || workspaceDefaults?.provider;
  const provider = workspaceDefaults?.providers.find(p => p.name === selected);
  const route = (el('model').value.trim() || workspaceDefaults?.model || '').split('/');
  const target = route.length > 1 && !/[. _-]/.test(route[0]) && workspaceDefaults?.providers.some(p => p.name === route[0]) ? route[0] : selected;
  el('provider-destination').textContent = 'Selected destination: ' + providerTarget(target) + ' · Agents may override this.';
  const model = selected === workspaceDefaults?.provider ? workspaceDefaults?.model : provider?.model;
  el('models').replaceChildren();
  for (const value of [...new Set([model, provider?.model].filter(Boolean))]) {
    const option = document.createElement('option'); option.value = value; el('models').appendChild(option);
  }
  el('model').placeholder = model || 'Provider model ID';
}
async function loadWorkspace() {
  workspaceDefaults = null;
  updateCompanyDestination();
  suggestModels();
  el('workspace-defaults').textContent = 'Loading workspace defaults…';
  try {
    const data = await j('/api/workspace');
    if (!Array.isArray(data.providers)) throw new Error('Invalid workspace defaults');
    workspaceDefaults = {provider:data.provider, model:data.model, permission:data.permission, providers:data.providers.map(p => ({name:p.name,model:p.model,destination:safeDestination(p.destination)}))};
    el('providers').replaceChildren();
    for (const provider of workspaceDefaults.providers) {
      const option = document.createElement('option'); option.value = provider.name; el('providers').appendChild(option);
    }
    el('provider').placeholder = data.provider || 'Configured name';
    suggestModels();
    updateCompanyDestination();
    el('workspace-defaults').textContent = 'Workspace defaults · provider: ' + (data.provider || 'none') + ' · model: ' + (data.model || 'none') + ' · permission: ' + (data.permission || 'default');
  } catch (error) { el('workspace-defaults').textContent = 'Unable to load workspace defaults: ' + error.message; }
}
el('provider').addEventListener('input', suggestModels);
el('model').addEventListener('input', suggestModels);
el('refresh-workspace').addEventListener('click', loadWorkspace);
loadWorkspace();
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
let outputSeq = 0, outputOpen = false, selectedOutputId = '', outputTrigger = null;
const outputs = new Map(), outputOrder = [];
function registerOutput(id, title, content, meta = {}) {
  const key = id || 'output-' + (++outputSeq);
  if (!outputs.has(key)) outputOrder.push(key);
  outputs.set(key, {id:key, title:title || 'Output', content:content || '', meta});
  if (outputOpen) renderOutputView();
  return key;
}
function selectOutput(id) {
  if (!id || !outputs.has(id)) return;
  selectedOutputId = id;
  if (outputOpen) renderOutputView();
}
function currentOutput() {
  const id = selectedOutputId && outputs.has(selectedOutputId) ? selectedOutputId : outputOrder[outputOrder.length - 1];
  return id ? outputs.get(id) : null;
}
function renderOutputView() {
  const item = currentOutput();
  if (!item) {
    el('output-title').textContent = 'Expanded output';
    el('output-meta').textContent = 'No tool or subagent output yet. Run a tool or subagent to inspect its full output here.';
    el('output-content').textContent = '';
    return;
  }
  el('output-title').textContent = item.title;
  const parts = ['Source: ' + ((item.meta && item.meta.source) || 'tool')];
  if (item.meta && item.meta.agent) parts.push('Agent: ' + item.meta.agent);
  parts.push('Full output');
  el('output-meta').textContent = parts.join(' · ');
  el('output-content').textContent = item.content;
}
function setOutputOpen(open) {
  outputOpen = !!open;
  el('output-view').hidden = !outputOpen;
  el('output-toggle').setAttribute('aria-expanded', String(outputOpen));
  if (outputOpen) {
    const active = document.activeElement;
    outputTrigger = active && typeof active.focus === 'function' ? active : el('output-toggle');
    renderOutputView();
    el('close-output').focus();
  } else {
    const target = outputTrigger || el('output-toggle');
    outputTrigger = null;
    if (target && typeof target.focus === 'function') target.focus();
  }
}
function toggleOutputView() { setOutputOpen(!outputOpen); }
el('output-toggle').addEventListener('click', toggleOutputView);
el('close-output').addEventListener('click', () => setOutputOpen(false));
function toolDetails(title, content, options = {}) {
  const origin = options.origin || '';
  const source = options.source || (origin === 'subagent' ? 'subagent' : origin === 'parent' ? 'parent' : origin === 'system' ? 'system' : 'tool');
  const row = document.createElement('details');
  row.className = 'tool-event source-' + source;
  row.dataset.source = source;
  if (title === 'Run error') row.open = true;
  const summary = document.createElement('summary');
  const badge = document.createElement('span');
  badge.className = 'source-badge badge-' + (source === 'subagent' ? 'subagent' : source === 'parent' ? 'manager' : source === 'system' ? 'system' : 'tool');
  badge.textContent = source === 'parent' ? 'manager' : source === 'system' ? 'system' : source;
  const label = document.createElement('span');
  label.textContent = title || 'Tool';
  summary.append(badge, label);
  const body = document.createElement('pre');
  body.textContent = content || '';
  row.append(summary, body);
  const entry = {row, summary, body, label, badge, source, agent: options.agent || '', id: 'tool-' + (++outputSeq)};
  row.dataset.outputId = entry.id;
  summary.addEventListener('click', () => selectOutput(entry.id));
  entry.setTitle = next => {
    label.textContent = next || 'Tool';
    registerOutput(entry.id, label.textContent, body.textContent, {source, agent:entry.agent, origin});
  };
  entry.setContent = (next, append = false) => {
    body.textContent = append ? (body.textContent ? body.textContent + '\n\n' + (next || '') : (next || '')) : (next || '');
    registerOutput(entry.id, label.textContent, body.textContent, {source, agent:entry.agent, origin});
  };
  entry.appendRaw = next => {
    body.textContent += next || '';
    registerOutput(entry.id, label.textContent, body.textContent, {source, agent:entry.agent, origin});
  };
  registerOutput(entry.id, label.textContent, body.textContent, {source, agent:entry.agent, origin});
  return entry;
}
function toolRow(title, content, options = {}) {
  const entry = toolDetails(title, content, options);
  el('transcript').appendChild(entry.row);
  return entry;
}
el('cancel').addEventListener('click', () => { if (activeRun) activeRun.abort(); });
el('run-form').addEventListener('submit', event => { event.preventDefault(); sendPrompt(); });
let pendingSteers = [];
function consumePendingSteer(content) {
  const index = pendingSteers.findIndex(p => !p.used && p.text === content);
  if (index === -1) return null;
  const pending = pendingSteers.splice(index, 1)[0];
  pending.used = true;
  return pending.row;
}
function appendSteerBubble(text, row) {
  let target = row;
  if (!target) target = messageRow('steer-user', text, {source:'steer'}).row;
  el('transcript').appendChild(target);
  return target;
}
async function steer() {
  if (!activeRun) return;
  const text = el('prompt').value;
  if (!text.trim()) { setStatus('Type a steering message first.', 'error'); el('prompt').focus(); return; }
  const ref = {run: activeRun.runId || '', session: activeRun.session || currentSession || ''};
  if (!ref.run && !ref.session) { setStatus('Steering is unavailable until the run stream starts.', 'error'); return; }
  const pending = {text, row: appendSteerBubble(text), used:false};
  pendingSteers.push(pending);
  el('prompt').value = '';
  setStatus('Delivering steering to the active run…', 'running');
  try {
    const response = await fetch('/api/steer', {method:'POST', headers:{'Content-Type':'application/json'}, body:JSON.stringify({...ref, text})});
    if (!response.ok) throw await responseError(response);
    await response.json().catch(() => ({}));
    if (!pending.used) setStatus('Steering accepted. It appears as a separate agent acknowledgement.', 'running');
  } catch (error) {
    pending.used = true;
    pendingSteers = pendingSteers.filter(p => p !== pending);
    if (pending.row.classList) pending.row.classList.add('steer-failed');
    if (!el('prompt').value.trim()) el('prompt').value = text;
    setStatus('Steering not delivered: ' + error.message, 'error');
  }
}
async function showConfigSources() {
  const button = el('config-sources');
  if (button.disabled) return;
  const display = text => registerOutput('config-sources', 'Config sources', text, {source:'workspace'});
  selectOutput(display('Loading config sources…'));
  setOutputOpen(true);
  button.disabled = true;
  try {
    const response = await fetch('/api/config/sources');
    if (!response.ok) throw new Error();
    display(await response.text());
  } catch {
    display('Unable to load config sources. Try again.');
  } finally {
    button.disabled = false;
  }
}
el('config-sources').addEventListener('click', showConfigSources);
function configSourcesCommand(input) {
  if (input.value.trim() !== '/config sources') return false;
  input.value = '';
  showConfigSources();
  return true;
}
function sendPrompt() {
  if (configSourcesCommand(el('prompt'))) return;
  if (activeRun) { steer(); return; }
  run();
}
async function run() {
  if (historyMode || activeRun || sessionBusy) return;
  if (el('mode').value === 'company') return runCompany();
  const prompt = el('prompt').value;
  if (!prompt.trim()) {
    setStatus('Enter a prompt before running.', 'error'); el('prompt').focus(); return;
  }
  if (!el('run-form').reportValidity()) return;
  ++sessionLoad;
  const controller = new AbortController(); activeRun = controller; updateSessionActions();
  controller.session = currentSession || ''; controller.runId = '';
  const welcome = el('welcome'); if (welcome) welcome.remove();
  message('user', prompt);
  if (!currentSession) el('conversation-title').textContent = prompt.slice(0, 70);
  let reader, assistant = null, assistantSteer = null, activeTool = null, failed = false, completed = false;
  const tools = new Map(), subagents = new Map();
  el('submit').disabled = false; el('submit').textContent = 'Steer ↑';
  el('prompt').disabled = false; el('cancel').disabled = false;
  el('new-conversation').disabled = true;
  el('run-form').setAttribute('aria-busy', 'true'); setStatus('Running… Enter in the composer steers the active run.', 'running');
  function follow(action) {
    const target = el('transcript');
    const nearBottom = target.scrollHeight - target.scrollTop - target.clientHeight < 100;
    action(); if (nearBottom) target.scrollTop = target.scrollHeight;
  }
  function ensureAssistant() {
    if (!assistant) assistant = message('assistant', '');
    return assistant;
  }
  function appendAssistant(text) {
    const body = ensureAssistant();
    setMessage(body, (body.dataset.source || '') + (text || ''), false);
    return body;
  }
  function ensureSteer(agent) {
    if (!assistantSteer) assistantSteer = message('steer', '', {agent: agent || ''});
    return assistantSteer;
  }
  function ensureSubagent(agent) {
    const key = agent || 'subagent';
    let body = subagents.get(key);
    if (!body) { body = message('subagent', '', {agent:key}); subagents.set(key, body); }
    return body;
  }
  function frame(text) {
    const data = text.split('\n').filter(line => line.startsWith('data:')).map(line => line.slice(5).trimStart()).join('\n');
    if (!data || data === '[DONE]') return;
    const ev = JSON.parse(data);
    const meta = ev.data || {};
    if (meta.session) { controller.session = meta.session; selectSession(meta.session, el('conversation-title').textContent); }
    if (meta.run) controller.runId = meta.run;
    const agent = meta.agent || meta.parent_agent || '';
    follow(() => {
      if (ev.type === 'permission') {
        enqueuePermission({id: meta.permission_id || '', op: meta.op || '', target: meta.target || '', can_remember: meta.can_remember, source: 'run', ref: meta.run || ''});
        return;
      } else if (ev.type === 'permission_resolved') {
        resolvePermissionEvent(meta.permission_id || '');
        return;
      } else if (ev.type === 'run') {
        return;
      } else if (ev.type === 'user_steer') {
        const steerText = ev.content || meta.text || '';
        const existing = consumePendingSteer(steerText);
        appendSteerBubble(steerText, existing);
      } else if (ev.type === 'steer_start') {
        assistantSteer = message('steer', '', {agent});
      } else if (ev.type === 'steer_token') {
        const body = ensureSteer(agent);
        setMessage(body, (body.dataset.source || '') + (ev.content || ''), false);
      } else if (ev.type === 'steer_result') {
        const body = ensureSteer(agent);
        const reply = ev.content || body.dataset.source || '';
        setMessage(body, reply);
        registerOutput(undefined, '(Agent steering) reply' + (agent ? ' · ' + agent : ''), reply, {source:'steer', agent});
        assistantSteer = null;
      } else if (ev.type === 'steer_error') {
        const body = ensureSteer(agent);
        const textError = 'Steering failed: ' + (ev.content || 'unknown error');
        setMessage(body, textError);
        registerOutput(undefined, 'Steering error', textError, {source:'system', agent});
        assistantSteer = null;
      } else if (ev.type === 'parent_guidance') {
        const manager = meta.parent_agent || meta.agent || '';
        const body = message('parent', ev.content || '', {agent:manager, origin:'parent'});
        registerOutput(undefined, 'Manager guidance' + (manager ? ' · ' + manager : ''), ev.content || body.dataset.source || '', {source:'parent', agent:manager});
      } else if (ev.type === 'token') {
        if (activeTool) activeTool.appendRaw ? activeTool.appendRaw(ev.content || '') : activeTool.body.textContent += ev.content || '';
        else appendAssistant(ev.content || '');
      } else if (ev.type === 'result') {
        const body = ensureAssistant();
        // Engine and HTTP layer both emit result: replace the same final body.
        setMessage(body, ev.content || body.dataset.source || '');
        completed = true;
      } else if (ev.type === 'tool_start') {
        if (assistant) {
          // The provider streams its text tool protocol before tool_start.
          const marker = assistant.textContent.indexOf('<tool>');
          if (marker !== -1) setMessage(assistant, assistant.textContent.slice(0, marker));
          if (!assistant.textContent.trim()) assistant.parentElement.remove();
        }
        assistant = null;
        const entry = toolRow((ev.tool || 'Tool') + ' · running', JSON.stringify(meta.args || {}, null, 2), {source: meta.source === 'subagent' ? 'subagent' : 'tool', agent, origin: meta.source || ''});
        entry.streaming = false;
        activeTool = entry;
        const queue = tools.get(ev.tool) || []; queue.push(entry); tools.set(ev.tool, queue);
      } else if (ev.type === 'tool_token') {
        if (activeTool) {
          activeTool.streaming = true;
          if (activeTool.appendRaw) activeTool.appendRaw(ev.content || '');
          else activeTool.body.textContent += ev.content || '';
        }
      } else if (ev.type === 'tool_end') {
        const queue = tools.get(ev.tool) || [];
        const entry = queue.shift() || toolRow(ev.tool || 'Tool', '', {source: meta.source === 'subagent' ? 'subagent' : 'tool', agent, origin: meta.source || ''});
        entry.setTitle((ev.tool || 'Tool') + ' · ' + (meta.status || 'complete') + (meta.ms !== undefined ? ' · ' + meta.ms + ' ms' : ''));
        entry.setContent(ev.content || '', !entry.streaming);
        activeTool = null;
        assistant = null;
      } else if (ev.type === 'subagent_start') {
        ensureSubagent(meta.agent || agent);
      } else if (ev.type === 'subagent_token') {
        const body = ensureSubagent(meta.agent || agent);
        setMessage(body, (body.dataset.source || '') + (ev.content || ''), false);
      } else if (ev.type === 'subagent_result') {
        const subAgent = meta.agent || agent || 'subagent';
        const body = ensureSubagent(subAgent);
        const subText = ev.content || body.dataset.source || '';
        setMessage(body, subText);
        registerOutput(undefined, 'Subagent · ' + subAgent, subText, {source:'subagent', agent:subAgent});
      } else if (ev.type === 'error') {
        failed = true; toolRow('Run error', ev.content || 'Unknown error', {source:'system'});
      } else if (ev.type === 'step') {
        // Each provider step starts a distinct assistant response.
        assistant = null;
        setStatus('Running · step ' + (meta.step || '?'), 'running');
      } else if (ev.content) {
        if (meta.source === 'parent') message('parent', ev.content, {agent: meta.parent_agent || meta.agent || '', origin:'parent'});
        else if (meta.source === 'subagent') message('subagent', ev.content, {agent: meta.agent || '', origin:'subagent'});
        else toolRow(ev.type || 'Activity', ev.content, {source: meta.source === 'system' ? 'system' : 'tool', agent, origin: meta.source || ''});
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
    else { setStatus('Run failed: ' + error.message, 'error'); toolRow('Run error', error.message, {source:'system'}); }
  } finally {
    if (reader) { try { await reader.cancel(); } catch (_) { /* Already closed. */ } reader.releaseLock(); }
    for (const queue of tools.values()) for (const entry of queue) entry.setTitle((entry.label ? entry.label.textContent : 'Tool') + ' · interrupted');
    pendingSteers = [];
    activeRun = null; updateSessionActions();
    el('submit').disabled = false; el('submit').textContent = 'Run ↑'; el('prompt').disabled = false; el('cancel').disabled = true;
    el('new-conversation').disabled = false;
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
let sidebarShown = window.innerWidth > 700, inspectorShown = window.innerWidth > 1150;
let panelWidth = window.innerWidth;
function syncPanels() {
  if ((panelWidth > 700) !== (window.innerWidth > 700)) sidebarShown = window.innerWidth > 700;
  if ((panelWidth > 1150) !== (window.innerWidth > 1150)) inspectorShown = window.innerWidth > 1150;
  panelWidth = window.innerWidth;
  const shell = el('workspace');
  shell.classList.toggle('mobile-sidebar', sidebarShown && panelWidth <= 700);
  shell.classList.toggle('inspector-open', inspectorShown && panelWidth <= 1150);
  shell.classList.toggle('shell-sidebar-hidden', !sidebarShown);
  shell.classList.toggle('shell-inspector-hidden', !inspectorShown);
  for (const [name, shown] of [['sidebar',sidebarShown],['inspector',inspectorShown]]) {
    el(name + '-toggle').setAttribute('aria-expanded', String(shown));
    el(name).setAttribute('aria-hidden', String(!shown)); el(name).inert = !shown;
  }
  el('panel-backdrop').hidden = !(sidebarShown && panelWidth <= 700 || inspectorShown && panelWidth <= 1150);
}
function toggleSidebar() {
  sidebarShown = !sidebarShown;
  if (sidebarShown && window.innerWidth <= 700) inspectorShown = false;
  syncPanels(); if (sidebarShown) el('close-sidebar').focus();
}
function toggleInspector() {
  inspectorShown = !inspectorShown;
  if (inspectorShown && window.innerWidth <= 700) sidebarShown = false;
  syncPanels(); if (inspectorShown) el('close-inspector').focus();
}
function closeOverlays() {
  if (window.innerWidth <= 700) sidebarShown = false;
  if (window.innerWidth <= 1150) inspectorShown = false;
  syncPanels();
}
el('close-sidebar').addEventListener('click', () => { sidebarShown = false; syncPanels(); el('sidebar-toggle').focus(); });
el('close-inspector').addEventListener('click', () => { inspectorShown = false; syncPanels(); el('inspector-toggle').focus(); });
el('panel-backdrop').addEventListener('click', closeOverlays);
window.addEventListener('resize', syncPanels);
syncPanels();
el('sidebar-toggle').addEventListener('click', toggleSidebar);
el('inspector-toggle').addEventListener('click', toggleInspector);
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
  if (event.key === 'Enter' && !event.shiftKey && !event.isComposing) { event.preventDefault(); sendPrompt(); }
});
document.addEventListener('keydown', event => {
  if (event.key === 'Escape') {
    if (!el('copy-fallback').hidden) { closeCopy(); return; }
    if (outputOpen) { setOutputOpen(false); return; }
    if (!el('panel-backdrop').hidden) { closeOverlays(); el('prompt').focus(); return; }
    if (activeRun) activeRun.abort();
  }
  if (!(event.ctrlKey || event.metaKey) || event.altKey) return;
  const key = event.key.toLowerCase();
  if (key === 'b') { event.preventDefault(); toggleSidebar(); }
  if (key === 'i') { event.preventDefault(); toggleInspector(); }
  if (key === 'o' && event.shiftKey) { event.preventDefault(); newConversation(); }
  else if (key === 'o') { event.preventDefault(); toggleOutputView(); }
});
</script>
</body>
</html>`
