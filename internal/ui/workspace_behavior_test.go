package ui

import (
	"os/exec"
	"strings"
	"testing"
)

// Execute the shipped script with a tiny DOM adapter, not a reimplementation of
// workspace logic. Real-browser verification complements these deterministic
// transport edge cases without introducing a runtime or Go dependency.
func workspaceJS(t *testing.T, assertions string) {
	t.Helper()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node required for embedded JavaScript behavior tests")
	}
	script := strings.Split(strings.Split(WebIndex, "<script>")[1], "</script>")[0]
	harness := `
const assert = require('node:assert/strict');
class Element {
 constructor(tag='div'){this.tagName=tag;this.children=[];this.options=[];this.dataset={};this.attributes={};this.listeners={};this.value='';this.disabled=false;this.hidden=false;this.textContent='';this.style={setProperty:(k,v)=>this.style[k]=v};this.classList={toggle:()=>false,remove:()=>{},add:()=>{},contains:()=>false};}
 appendChild(n){n.parentElement=this;this.children.push(n);return n} append(...n){for(const child of n)this.appendChild(child)} replaceChildren(...n){this.children=[];for(const child of n)this.appendChild(child);this.textContent=''}
 setAttribute(k,v){this.attributes[k]=String(v)} getAttribute(k){return this.attributes[k]} addEventListener(k,f){this.listeners[k]=f} focus(){} select(){} remove(){this.removed=true} querySelectorAll(){return []} reportValidity(){return true}
}
const elements={}; const document={getElementById:id=>elements[id]||(elements[id]=new Element()),createElement:tag=>new Element(tag),documentElement:new Element(),addEventListener(){},querySelectorAll:()=>[]};
const window={addEventListener(){},matchMedia:()=>({matches:false,addEventListener(){}}),innerWidth:1400}; const matchMedia=window.matchMedia;
const localStorage={getItem:()=>null,setItem(){}};
let requests=[];
let respond=async url=>({ok:true,json:async()=>url.includes('health')?{version:'test',root:'/project'}:[]});
const fetch=async(url,opts)=>{requests.push({url,opts});return respond(url,opts)};
const tick=()=>new Promise(resolve=>setTimeout(resolve,0));
`
	cmd := exec.Command(node, "--unhandled-rejections=strict", "-e", harness+"\n"+script+"\n;(async()=>{await tick();"+assertions+"\n})().catch(e=>{console.error(e);process.exitCode=1});")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("workspace JavaScript: %v\n%s", err, out)
	}
}

func TestWorkspaceConfigSourcesLocal(t *testing.T) {
	workspaceJS(t, `
requests=[];
const report='Config sources\n<em>project</em>';
respond=async()=>({ok:true,text:async()=>report});
el('mode').value='company';
el('prompt').value='  /config sources  ';
await sendPrompt(); await tick();
assert.deepEqual(requests.map(r=>r.url),['/api/config/sources']);
assert.equal(el('prompt').value,'');
assert.equal(el('output-view').hidden,false);
assert.equal(el('output-content').textContent,report);
setOutputOpen(false);
activeRun={runId:'running'};
el('prompt').value='/config sources';
respond=async()=>({ok:false,text:async()=>'private error'});
await sendPrompt(); await tick();
assert.match(el('output-content').textContent,/Unable to load config sources/);
assert.equal(activeRun.runId,'running');
el('prompt').value='draft';
await el('config-sources').listeners.click();
assert.equal(el('prompt').value,'draft');
el('company-prompt').value='/config sources';
await sendCompanyMessage(); await tick();
assert.equal(el('company-prompt').value,'');
assert.equal(requests.length,4);
assert.ok(requests.every(r=>r.url==='/api/config/sources' && (!r.opts || !r.opts.method || r.opts.method==='GET')));
`)
}

func TestWorkspacePermissionModalRoutesRunAndCompanyApprovals(t *testing.T) {
	workspaceJS(t, `
let calls=[];
respond=async(url,opts)=>{ if(url==='/api/permission'||url==='/api/company/permission'){calls.push({url,body:JSON.parse(opts.body)}); return {ok:true,json:async()=>({ok:true})};} return {ok:true,json:async()=>({})}; };
syncCompanyPermissions({perms:[{id:'p1',op:'write',target:'notes/a.txt',agent:'director',can_remember:true}]},{id:'run-9'});
assert.equal(el('permission-always').hidden,false);
assert.equal(el('permission-modal').hidden,false);
assert.match(el('permission-detail').textContent,/notes\/a\.txt/);
el('permission-always').listeners.click();
await tick(); await tick();
assert.equal(calls.length,1);
assert.equal(calls[0].url,'/api/company/permission');
assert.deepEqual(calls[0].body,{company:'run-9',id:'p1',decision:'always'});
assert.equal(el('permission-modal').hidden,true);
enqueuePermission({id:'r1',op:'bash',target:'ls',run:'run-1'});
assert.equal(el('permission-always').hidden,true);
await answerPermission('always');
assert.equal(calls.length,1);
assert.equal(el('permission-modal').hidden,false);
el('permission-allow').listeners.click();
await tick(); await tick();
assert.equal(calls.length,2);
assert.equal(calls[1].url,'/api/permission');
assert.deepEqual(calls[1].body,{id:'r1',decision:'allow'});
assert.equal(el('permission-modal').hidden,true);
// A resolved SSE event closes the dialog and advances to the next queued ask.
enqueuePermission({id:'a1',op:'write',target:'one'});
enqueuePermission({id:'a2',op:'write',target:'two'});
assert.match(el('permission-detail').textContent,/one/);
resolvePermissionEvent('a1');
assert.match(el('permission-detail').textContent,/two/);
assert.equal(el('permission-modal').hidden,false);
`)
}

func TestWorkspaceDefaultsAreSuggestionsNotOverrides(t *testing.T) {
	workspaceJS(t, `
respond=async()=>({ok:true,json:async()=>({provider:'alpha',model:'effective',permission:'plan',providers:[{name:'alpha',model:'base',destination:'https://api.alpha.example'},{name:'beta',model:'other',destination:'https://api.beta.example'}],api_key:'NEVER'})});
await loadWorkspace();
assert.deepEqual(el('providers').children.map(x=>x.value),['alpha','beta']);
const target=()=>el('provider-destination').textContent;
assert.ok(target().includes('https://api.alpha.example'));
assert.equal(el('provider').placeholder,'alpha');
assert.equal(el('model').placeholder,'effective');
assert.match(el('workspace-defaults').textContent,/plan/);
assert.equal(el('workspace-defaults').textContent.includes('NEVER'),false);
assert.equal(el('provider').value,''); assert.equal(el('model').value,'');
el('provider').value='beta'; el('provider').listeners.input();
assert.deepEqual(el('models').children.map(x=>x.value),['other']);
assert.equal(el('model').placeholder,'other');
assert.ok(target().includes('https://api.beta.example'));
el('provider').value=''; el('provider').listeners.input();
assert.ok(target().includes('https://api.alpha.example'));
el('provider').value='custom'; el('provider').listeners.input();
assert.equal(el('models').children.length,0);
assert.match(target(),/unavailable/i); assert.doesNotMatch(target(),/https:/);
el('provider').value=''; el('provider').listeners.input();
respond=async()=>({ok:false,status:503,text:async()=>'offline'}); await loadWorkspace();
assert.match(el('workspace-defaults').textContent,/Unable.*503/);
assert.doesNotMatch(target(),/https:/);
for(const destination of [undefined,42,'https://user@alpha.example/private?test#frag','file:///private']) {
 respond=async()=>({ok:true,json:async()=>({provider:'alpha',providers:[{name:'alpha',destination}]})});
 await loadWorkspace(); assert.match(target(),/unavailable/i); assert.doesNotMatch(target(),/private|user/);
}
`)
}

func TestWorkspaceCompanyDestinations(t *testing.T) {
	workspaceJS(t, `
respond=async()=>({ok:true,json:async()=>({providers:[{name:'a',destination:'https://a.example'},{name:'b',destination:'https://b.example'}]})});
await loadWorkspace();
const snap={root:'one',running:true,active_nodes:['one','two'],nodes:{one:{id:'one',provider:'a'},two:{id:'two',provider:'b'}}};
liveCompany={snapshot:snap};
el('company-node').value='all';
const target=()=>el('company-destination').textContent;
el('company-node').listeners.change();
assert.ok(target().includes('https://a.example') && target().includes('https://b.example'));
el('company-node').value='two'; el('company-node').listeners.change();
assert.ok(target().includes('https://b.example')); assert.doesNotMatch(target(),/a\.example/);
snap.nodes.two.provider='unknown'; await loadWorkspace();
assert.match(target(),/unavailable/i);
`)
}

func TestWorkspaceCompanyHistoryReadOnlyAndNavigation(t *testing.T) {
	workspaceJS(t, `
const runData={id:'run-1',task:'Audit <img>',created:'today',done:false,root:'root',root_agent:'director',node_count:2,final:'Final <script>bad</script>',order:['root','child'],nodes:{root:{id:'root',name:'Director',status:'done',summary:'Summary',messages:[{role:'assistant',content:'Hello <img>'}]},child:{id:'child',parent:'root',name:'Worker',status:'failed',instruction:'Check',messages:[{role:'tool',content:'Tool result'}]}}};
respond=async url=>({ok:true,json:async()=>url==='/api/company/runs'?[runData]:url.startsWith('/api/company/live/')?Object.assign({},runData,{session:'live-1',chats:{},perms:[],running:false}):runData});
selectSession('saved','Saved conversation');
await loadCompanyRuns();
assert.equal(el('company-runs').children[0].children[0].dataset.run,'run-1');
await openCompanyRun('run-1');
assert.equal(historyMode,true); assert.equal(currentSession,'saved');
assert.equal(el('transcript').hidden,true); assert.equal(el('conversation-composer').hidden,true);
assert.equal(el('conversation-config').hidden,true); assert.match(el('company-heading').textContent,/Audit <img>/, el('company-state').textContent);
assert.equal(el('company-final').textContent,runData.final);
assert.equal(el('company-nodes').children.length,2);
assert.equal(el('company-nodes').children[1].children[0].getAttribute('aria-level'),'2');
assert.equal(el('company-nodes').children[0].children[0].dataset.status,'done');
assert.equal(el('company-nodes').children[1].children[0].dataset.status,'failed');
assert.equal(el('company-graph-meta').textContent,'2 nodes · 1 done · 1 failed');
assert.equal(el('company-legend').children.length,2);
assert.equal(el('company-graph-stage').style.width,'582px');
assert.equal(el('company-graph-stage').style.height,'142px');
assert.equal(el('company-nodes').children[1].children[0].dataset.x,'324');
assert.equal(el('company-nodes').children[1].children[0].dataset.y,'54');
assert.equal(el('company-messages').children[0].children[1].textContent,'Hello <img>');
selectCompanyNode('child'); assert.equal(el('company-node-title').textContent,'Worker · failed');
assert.equal(el('company-nodes').children[1].children[0].getAttribute('aria-selected'),'true');
assert.equal(el('company-nodes').children[0].children[0].getAttribute('aria-selected'),'false');
assert.equal(el('company-messages').children[0].children[1].textContent,'Tool result');
requests=[]; el('prompt').value='Not a company command'; await run(); await mutateSession('delete'); assert.equal(requests.length,0);
showConversations(); assert.equal(historyMode,false); assert.equal(el('transcript').hidden,false); assert.equal(el('conversation-title').textContent,'Saved conversation');
await openCompanyRun('run-1'); newConversation(); assert.equal(historyMode,false); assert.equal(currentSession,'');
`)
}

func TestWorkspaceCompanyGraphLayoutCentersParents(t *testing.T) {
	workspaceJS(t, `
const saved={root:'root',order:['root','a','b','c'],nodes:{root:{id:'root'},a:{id:'a',parent:'root'},b:{id:'b',parent:'root'},c:{id:'c',parent:'root'}}};
const ordered=companyOrder(saved), layout=companyGraphLayout(saved,ordered);
assert.equal(layout.pos.get('root').row,1);
assert.equal(layout.pos.get('a').row,0);
assert.equal(layout.pos.get('c').row,2);
assert.equal(layout.stageW,582);
assert.equal(layout.stageH,298);
`)
}

func TestWorkspaceCompanyGraphSupportsDeepTrees(t *testing.T) {
	workspaceJS(t, `
const saved={root:'root',order:['root','team','sub','leaf-a','leaf-b','audit'],nodes:{
 root:{id:'root'},
 team:{id:'team',parent:'root'},
 sub:{id:'sub',parent:'team'},
 'leaf-a':{id:'leaf-a',parent:'sub'},
 'leaf-b':{id:'leaf-b',parent:'sub'},
 audit:{id:'audit',parent:'root'}
}};
const ordered=companyOrder(saved), byId=Object.fromEntries(ordered.map(x=>[x.id,x.level]));
assert.deepEqual([byId.root,byId.team,byId.sub,byId['leaf-a'],byId['leaf-b'],byId.audit],[1,2,3,4,4,2]);
assert.deepEqual([1,2,3,4,5].map(companyLevelName),['Director','Team','Sub-team','Pod 4','Pod 5']);
const layout=companyGraphLayout(saved,ordered);
assert.equal(layout.pos.get('root').col,0);
assert.equal(layout.pos.get('team').col,1);
assert.equal(layout.pos.get('sub').col,2);
assert.equal(layout.pos.get('leaf-a').col,3);
assert.equal(layout.pos.get('audit').col,1);
assert.equal(layout.stageW,1186);
assert.equal(layout.stageH,298);
`)
}

func TestWorkspaceCompanyHistoryFailuresAndStaleResponses(t *testing.T) {
	workspaceJS(t, `
selectSession('saved','Keep title'); showConversations();
assert.equal(el('conversation-title').textContent,'Keep title');
respond=async()=>({ok:true,json:async()=>[]}); await loadCompanyRuns();
assert.match(el('company-runs').textContent,/No saved company runs/);
let release;
respond=async()=>new Promise(resolve=>release=()=>resolve({ok:true,json:async()=>({id:'late',task:'STALE',nodes:{},order:[]})}));
const pending=openCompanyRun('late'); showConversations(); release(); await pending;
assert.equal(historyMode,false); assert.notEqual(el('company-heading').textContent,'STALE');
respond=async()=>({ok:false,status:404,text:async()=>'Not found'});
await openCompanyRun('missing'); assert.match(el('company-state').textContent,/404/);
assert.equal(el('company-nodes').children.length,0);
showConversations();
activeRun=new AbortController(); requests=[];
await openCompanyRun('blocked'); assert.equal(requests.length,0); assert.equal(historyMode,false);
activeRun=null;
`)
}

func TestWorkspaceReadableSafeMarkdownCopyAndExport(t *testing.T) {
	workspaceJS(t, "\nconst source='Use `x < y` now.\\n```js\\n<img onerror=evil>\\n```';\nconst body=message('assistant',source);\nassert.equal(body.children[0].children[1].tagName,'code');\nassert.equal(body.children[1].tagName,'pre');\nassert.equal(body.children[1].children[0].textContent,'<img onerror=evil>');\nlet copied; window.navigator={clipboard:{writeText:async text=>{copied=text}}};\nawait body.parentElement.children[2].listeners.click();\nassert.equal(copied,source);\nwindow.navigator.clipboard.writeText=async()=>{throw Error('blocked')};\nawait body.parentElement.children[2].listeners.click();\nassert.equal(el('copy-fallback').hidden,false);\nassert.equal(el('workspace').inert,true);\nassert.equal(el('copy-text').value,source);\ncloseCopy(); assert.equal(el('workspace').inert,false);\nconst exported=conversationExport();\nassert.deepEqual(exported.messages,[{role:'assistant',content:source}]);\nassert.equal(exported.provider,undefined);\nassert.equal(JSON.stringify(exported).includes('appearance'),false);\n")
}

func TestWorkspacePanelsSynchronizeResponsiveCloseState(t *testing.T) {
	workspaceJS(t, `
window.innerWidth=600; syncPanels();
assert.equal(el('sidebar-toggle').getAttribute('aria-expanded'),'false');
toggleInspector();
assert.equal(el('inspector-toggle').getAttribute('aria-expanded'),'true');
assert.equal(el('inspector').inert,false);
el('close-inspector').listeners.click();
assert.equal(el('inspector-toggle').getAttribute('aria-expanded'),'false');
assert.equal(el('inspector').inert,true);
toggleSidebar(); assert.equal(el('sidebar-toggle').getAttribute('aria-expanded'),'true');
closeOverlays(); assert.equal(el('sidebar-toggle').getAttribute('aria-expanded'),'false');
window.innerWidth=1400; syncPanels();
assert.equal(el('inspector-toggle').getAttribute('aria-expanded'),'true');
`)
}

func TestWorkspaceSessionMutationsRequireConfirmationAndLock(t *testing.T) {
	workspaceJS(t, `
selectSession('saved/1','Important'); requests=[];
window.confirm=()=>false;
await mutateSession('delete'); await mutateSession('compact');
assert.equal(requests.length,0);
let release; let confirmations=[];
window.confirm=text=>{confirmations.push(text);return true};
respond=async(url,opts)=>{if(opts)return new Promise(resolve=>release=()=>resolve({ok:true,json:async()=>({summarized:3})}));return {ok:true,json:async()=>[]}};
const pending=mutateSession('compact');
await mutateSession('delete'); run();
assert.equal(requests.length,1);
assert.equal(requests[0].url,'/api/compact');
assert.deepEqual(JSON.parse(requests[0].opts.body),{session:'saved/1'});
release(); await pending;
assert.match(el('run-status').textContent,/3/);
assert.match(confirmations[0],/saved\/1/);
respond=async()=>({ok:false,status:403,text:async()=>'Denied'});
await mutateSession('delete'); assert.equal(currentSession,'saved/1');
assert.match(el('run-status').textContent,/403/);
respond=async()=>({ok:true,json:async()=>[]});
await mutateSession('delete');
assert.equal(requests.filter(x=>x.opts?.method==='DELETE').at(-1).url,'/api/sessions/saved%2F1');
assert.equal(currentSession,'');
assert.equal(el('delete-session').disabled,true);
`)
}

func TestWorkspaceFencedCodePreservesBlankLines(t *testing.T) {
	workspaceJS(t, "\nconst body=message('assistant','```txt\\n\\nfirst\\n\\nlast\\n```');\nassert.equal(body.children[0].children[0].textContent,'\\nfirst\\n\\nlast');\n")
}

func TestWorkspaceSessionSearchFiltersNamesAndIDs(t *testing.T) {
	workspaceJS(t, `
respond=async()=>({ok:true,json:async()=>[{id:'alpha',name:'Fix parser'},{id:'beta',name:'Review UI'}]});
await refreshSessions();
el('session-search').value='PARSER'; el('session-search').listeners.input();
assert.equal(el('sessions').children.length,1);
assert.equal(el('sessions').children[0].children[0].dataset.session,'alpha');
el('session-search').value='beta'; el('session-search').listeners.input();
assert.equal(el('sessions').children[0].children[0].dataset.session,'beta');
el('session-search').value='absent'; el('session-search').listeners.input();
assert.match(el('sessions').children[0].textContent,/No matching/);
`)
}

func TestWorkspaceToolProtocolIsNotAssistantProse(t *testing.T) {
	workspaceJS(t, `
el('prompt').value='Read';
const frames=[{type:'token',content:'Checking. <tool>{"name":"read"}'},{type:'tool_start',tool:'read',data:{args:{path:'x'}}},{type:'token',content:'tool progress'},{type:'tool_end',tool:'read',content:'OK'},{type:'result',content:'Done',data:{session:'tool-session'}}];
let done=false;
respond=async url=>url==='/api/run'?{ok:true,body:{getReader:()=>({async read(){if(done)return {done:true};done=true;return {done:false,value:new TextEncoder().encode(frames.map(x=>'data: '+JSON.stringify(x)+'\n\n').join(''))}},async cancel(){},releaseLock(){}})}}:{ok:true,json:async()=>[]};
await run();
const bodies=el('transcript').children.filter(x=>x.tagName==='article'&&!x.removed).map(x=>x.children[1].textContent);
assert.deepEqual(bodies,['Read','Checking. ','Done']);
assert.equal(bodies.some(x=>x.includes('tool progress')),false);
`)
}

func TestWorkspaceHTTPAndStreamFailuresRecoverControls(t *testing.T) {
	workspaceJS(t, `
el('prompt').value='Keep draft';
respond=async()=>({ok:false,status:401,statusText:'Unauthorized',text:async()=>'<b>unauthorized</b>'});
await run();
assert.match(el('run-status').textContent,/HTTP 401: <b>unauthorized<\/b>/);
assert.equal(el('prompt').value,'Keep draft'); assert.equal(el('submit').disabled,false); assert.equal(activeRun,null);
assert.equal(el('transcript').children.filter(x=>x.tagName==='details').at(-1).open,true);
let released=false;
respond=async url=>url==='/api/run'?{ok:true,body:{getReader:()=>({async read(){return {done:true}},async cancel(){},releaseLock(){released=true}})}}:{ok:true,json:async()=>[]};
await run();
assert.match(el('run-status').textContent,/before a result/);assert.equal(released,true);
respond=async(url,opts)=>{if(url!='/api/run')return {ok:true,json:async()=>[]};activeRun.abort();throw new Error('aborted')};
await run();
assert.equal(el('run-status').dataset.state,'cancelled'); assert.equal(el('cancel').disabled,true);
`)
}

func TestWorkspacePersonalizationAndKeyboardControls(t *testing.T) {
	workspaceJS(t, `
el('theme').value='light'; el('density').value='compact'; el('accent').value='amber';
let stored; localStorage.setItem=(key,value)=>{stored={key,value:JSON.parse(value)}};
applyAppearance(true);
assert.equal(document.documentElement.dataset.theme,'light');
assert.equal(document.documentElement.dataset.density,'compact');
assert.deepEqual(Object.keys(stored.value).sort(),['accent','density','theme']);
assert.equal(stored.value.accent,'amber');
let prevented=false;el('prompt').value='';
el('prompt').listeners.keydown({key:'Enter',shiftKey:false,isComposing:true,preventDefault(){prevented=true}});
assert.equal(prevented,false);
assert.equal(typeof el('sidebar-toggle').listeners.click,'function');
assert.equal(typeof el('tab-health').listeners.click,'function');
el('tab-health').listeners.click();
assert.equal(el('panel-health').hidden,false);
assert.equal(el('panel-agents').hidden,true);
`)
}

func TestWorkspaceStreamsTokensOnceAndCapturesSession(t *testing.T) {
	workspaceJS(t, `
el('prompt').value='Build it'; el('mode').value='coder'; el('provider').value='mock'; el('permission').value='plan';
const frames=[{type:'token',content:'Hel'},{type:'token',content:'lo'},{type:'tool_start',tool:'read',data:{args:{path:'<img onerror=evil>'}}},{type:'tool_end',tool:'read',content:'safe output',data:{status:'ok',ms:2}},{type:'token',content:'Final'},{type:'result',content:'Final',data:{tokens:12}},{type:'result',content:'Final',data:{session:'new-session',tokens:12}}];
const bytes=new TextEncoder().encode(frames.map(x=>'data: '+JSON.stringify(x)+'\r\n\r\n').join(''));
let i=0; const reader={async read(){if(i>=bytes.length)return {done:true};const value=bytes.slice(i,i+7);i+=7;return {value,done:false}},async cancel(){},releaseLock(){this.released=true}};
respond=async(url,opts)=>url==='/api/run'?{ok:true,body:{getReader:()=>reader}}:{ok:true,json:async()=>[]};
await run();
assert.equal(currentSession,'new-session');
assert.equal(el('prompt').value,'');
assert.equal(el('submit').disabled,false);
assert.equal(reader.released,true);
const articles=el('transcript').children.filter(x=>x.tagName==='article');
assert.deepEqual(articles.map(x=>x.children[1].textContent),['Build it','Hello','Final']);
assert.equal(el('transcript').children.filter(x=>x.tagName==='details').length,1);
const req=JSON.parse(requests.find(x=>x.url==='/api/run').opts.body);
assert.equal(req.mode,'coder'); assert.equal(req.provider,'mock'); assert.equal(req.permission,'plan');
assert.ok(requests.filter(x=>x.url==='/api/sessions').length>=2);
`)
}

func TestWorkspaceSavedToolCallsAreExpandableNotAssistantMessages(t *testing.T) {
	workspaceJS(t, `
respond=async()=>({ok:true,json:async()=>({id:'saved',messages:[{role:'assistant',content:'Inspecting. <tool>{"name":"read"}</tool>'},{role:'tool',content:'TOOL RESULTS for read:\nfile contents'},{role:'assistant',content:'Done'}]})});
await openSession('saved');
assert.deepEqual(el('transcript').children.filter(x=>x.tagName==='article').map(x=>x.children[1].textContent),['Inspecting. ','Done']);
assert.equal(el('transcript').children.filter(x=>x.tagName==='details').length,2);
`)
}

func TestWorkspaceLoadsSavedSessionAndContinues(t *testing.T) {
	workspaceJS(t, `
respond=async url=>({ok:true,json:async()=>({id:'saved/1',name:'Saved task',messages:[{role:'system',content:'PRIVATE'},{role:'user',content:'Hi'},{role:'assistant',content:'Hello'}]})});
await openSession('saved/1');
assert.equal(requests.at(-1).url,'/api/sessions/saved%2F1');
assert.equal(currentSession,'saved/1');
assert.equal(el('conversation-title').textContent,'Saved task');
assert.equal(el('transcript').children.length,2);
assert.equal(buildRunRequest('Next').session,'saved/1');
assert.equal(buildRunRequest('Next').continue,true);
newConversation();
assert.equal(currentSession,'');
assert.equal(buildRunRequest('Fresh').session,undefined);
`)
}
