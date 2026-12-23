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
 constructor(tag='div'){this.tagName=tag;this.children=[];this.dataset={};this.attributes={};this.listeners={};this.value='';this.disabled=false;this.hidden=false;this.textContent='';this.style={setProperty:(k,v)=>this.style[k]=v};this.classList={toggle:()=>false,remove:()=>{},add:()=>{},contains:()=>false};}
 appendChild(n){n.parentElement=this;this.children.push(n);return n} append(...n){for(const child of n)this.appendChild(child)} replaceChildren(...n){this.children=[];for(const child of n)this.appendChild(child);this.textContent=''}
 setAttribute(k,v){this.attributes[k]=String(v)} getAttribute(k){return this.attributes[k]} addEventListener(k,f){this.listeners[k]=f} focus(){} remove(){this.removed=true} querySelectorAll(){return []} reportValidity(){return true}
}
const elements={}; const document={getElementById:id=>elements[id]||(elements[id]=new Element()),createElement:tag=>new Element(tag),documentElement:new Element(),addEventListener(){},querySelectorAll:()=>[]};
const window={matchMedia:()=>({matches:false,addEventListener(){}}),innerWidth:1400}; const matchMedia=window.matchMedia;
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
