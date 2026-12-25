// Optional real-browser regression: NEXUS_PLAYWRIGHT=/path/to/playwright node internal/ui/workspace_browser_test.cjs
// API fixtures follow existing server contracts; no live session is mutated.
const {chromium}=require(process.env.NEXUS_PLAYWRIGHT || 'playwright');
const assert=require('node:assert/strict');
const fs=require('node:fs');
(async()=>{
 const browser=await chromium.launch(); const page=await browser.newPage({viewport:{width:1280,height:800}});
 const errors=[]; const calls=[]; page.on('pageerror',e=>errors.push(e.message));
 let promptText='';
 page.on('dialog', async d=>{promptText=d.message();await d.accept()});
 await page.route('**/*',async route=>{
  const url=new URL(route.request().url()); const path=url.pathname, method=route.request().method();
  if(path==='/') return route.fulfill({contentType:'text/html',body:fs.readFileSync(require('node:path').join(__dirname,'webpage.go'),'utf8').split('const WebIndex = '+String.fromCharCode(96))[1].slice(0,-2)});
  if(path.startsWith('/api/')) calls.push({path,method,body:route.request().postData()});
  const json=o=>route.fulfill({contentType:'application/json',body:JSON.stringify(o)});
  if(path==='/api/config/sources') return route.fulfill({contentType:'text/plain',body:'Sources: <em>project</em>'});
  if(path==='/api/workspace') return json({provider:'alpha',model:'effective-model',permission:'plan',providers:[{name:'alpha',model:'base-model',destination:'https://alpha.example'},{name:'beta',model:'other-model',destination:'http://localhost:11434'}]});
  if(path==='/api/company/runs') return json([{id:'run-1',task:'Audit <img>',done:false,node_count:6,created:'today'}]);
  if(path==='/api/company/runs/run-1'||path==='/api/company/live/run-1') return json({id:'run-1',task:'Audit <img>',done:false,node_count:6,created:'today',root:'root',order:['root','team','sub','leaf-a','leaf-b','audit'],final:'Final <script>bad</script>',session:'live-1',chats:{},perms:[],running:false,nodes:{root:{id:'root',name:'Director',provider:'alpha',status:'done',messages:[{role:'assistant',content:'Hello <img src=x onerror=evil>'}]},team:{id:'team',parent:'root',name:'Lead',provider:'beta',status:'done',messages:[{role:'tool',content:'Tool result'}]},sub:{id:'sub',parent:'team',name:'Sub-lead',status:'done',messages:[{role:'assistant',content:'Sub-lead report'}]},'leaf-a':{id:'leaf-a',parent:'sub',name:'Worker A',status:'done',messages:[{role:'assistant',content:'Leaf A finished its own task'}]},'leaf-b':{id:'leaf-b',parent:'sub',name:'Worker B',status:'failed',messages:[{role:'tool',content:'Leaf B failure detail'}]},audit:{id:'audit',parent:'root',name:'Auditor',status:'done',messages:[{role:'assistant',content:'Audit report'}]}}});
  if(path==='/api/health') return json({version:'test',root:'/work/nexuscode'});
  if(path==='/api/sessions') return json([{id:'alpha',name:'Fix parser',mode:'coder',tokens:8},{id:'beta',name:'Review UI',mode:'agent',tokens:4}]);
  if(path==='/api/sessions/alpha') return json({id:'alpha',name:'Fix parser',messages:[{role:'user',content:'Check <img src=x onerror=alert(1)>'},{role:'assistant',content:'Use `x < y`.\n```js\nconst safe = "<img src=x onerror=evil>";\n```'}]});
  if(path==='/api/compact'&&method==='POST') return json({session:'alpha',summarized:2});
  if(path==='/api/agents'||path==='/api/skills'||path==='/api/tools') return json([]);
  return json({});
 });
 await page.goto('http://nexus.test/');
 await page.waitForTimeout(300);
 const sources=page.getByRole('button',{name:'Config sources',exact:true});
 await page.locator('#prompt').fill('unfinished draft');
 await sources.click({timeout:3000});
 await page.locator('#output-content').getByText('Sources: <em>project</em>',{exact:true}).waitFor({timeout:3000});
 assert.equal(await page.locator('#output-content em').count(),0);
 await page.keyboard.press('Escape');
 assert.equal(await sources.evaluate(n=>document.activeElement===n),true);
 assert.equal(await page.locator('#prompt').inputValue(),'unfinished draft');
 await page.locator('#prompt').fill('/config sources');
 await page.locator('#prompt').press('Enter');
 await page.locator('#close-output').click({timeout:3000});
 assert.equal(calls.filter(c=>c.path==='/api/config/sources'&&c.method==='GET').length,2);
 assert.equal(calls.some(c=>c.method==='POST'),false);
 // inspector long model entry is full panel width (one column)
 const widths=await page.locator('#run-config > div').evaluateAll(ns=>ns.map(n=>[n.clientWidth,n.parentElement.clientWidth]));
 assert.equal(widths.every(([w,p])=>w===p),true);
 // resources live in sidebar view and tabs still operate
 await page.locator('#sidebar-resources > summary').click(); await page.locator('#tab-health').click();
 assert.equal(await page.locator('#panel-health').isVisible(),true);
 await page.locator('#session-search').fill('beta'); assert.equal(await page.locator('.session-button').count(),1);
 await page.locator('#session-search').fill('alpha'); await page.locator('.session-button').click();
 await page.waitForSelector('.message.assistant pre');
 assert.equal(await page.locator('.message-body img').count(),0);
 await page.locator('.session-actions summary').click();
 await page.locator('#compact-session').click(); await page.waitForTimeout(50);
 assert.equal(calls.filter(c=>c.path==='/api/compact').length,1);
 assert.match(promptText,/alpha/);
 assert.equal(JSON.parse(calls.find(c=>c.path==='/api/compact').body).session,'alpha');
 // denied delete never reaches server
 page.removeAllListeners('dialog'); page.on('dialog',d=>d.dismiss());
 await page.locator('#delete-session').click(); assert.equal(calls.filter(c=>c.method==='DELETE').length,0);
 // Force denial independently of browser clipboard defaults.
 await page.evaluate(()=>Object.defineProperty(navigator,'clipboard',{configurable:true,value:{writeText:async()=>{throw Error('clipboard denied for test')}}}));
 await page.locator('.message.assistant button').click(); await page.waitForSelector('#copy-fallback:not([hidden])');
 assert.match(await page.locator('#copy-text').inputValue(),/x < y/);
 assert.equal(await page.locator('#workspace').evaluate(n=>n.inert),true);
 await page.keyboard.press('Tab'); await page.keyboard.press('Tab');
 assert.equal(await page.locator('#copy-text').evaluate(n=>document.activeElement===n),true);
 await page.locator('#close-copy').click(); assert.equal(await page.locator('#copy-fallback').isVisible(),false);
 // export download has only conversation, no config
 const [dl]=await Promise.all([page.waitForEvent('download'), page.locator('#export-conversation').click()]);
 const content=JSON.parse(fs.readFileSync(await dl.path(),'utf8'));
 assert.equal(content.session,'alpha'); assert.deepEqual(Object.keys(content),['session','messages']); assert.equal(content.messages.length,2);
 // saved company history is read-only, safely rendered, and preserves conversation
 assert.equal(await page.locator('#provider').getAttribute('placeholder'),'alpha');
 assert.equal(await page.locator('#model').getAttribute('placeholder'),'effective-model');
 assert.equal(await page.locator('#provider').inputValue(),'');
 const target=page.locator('#run-form #provider-destination');
 assert.ok(await target.isVisible());
 assert.ok((await target.innerText()).includes('https://alpha.example'));
 await page.locator('#provider').fill('beta');
 assert.ok((await target.innerText()).includes('http://localhost:11434'));
 assert.equal(await page.locator('#models option').first().getAttribute('value'),'other-model');
 await page.locator('#history-company').click();
 await page.locator('[data-run="run-1"]').click();
 await page.waitForSelector('#company-nodes [role="treeitem"]');
 assert.equal(await page.locator('#conversation-composer').isVisible(),false);
 assert.equal(await page.locator('#conversation-config').isVisible(),false);
 assert.equal(await page.locator('#company-final').textContent(),'Final <script>bad</script>');
 assert.equal(await page.locator('#company-view img, #company-view script').count(),0);
 assert.equal(await page.locator('[data-node="root"]').getAttribute('aria-level'),'1');
 assert.equal(await page.locator('[data-node="team"]').getAttribute('aria-level'),'2');
 assert.equal(await page.locator('[data-node="sub"]').getAttribute('aria-level'),'3');
 assert.equal(await page.locator('[data-node="leaf-a"]').getAttribute('aria-level'),'4');
 assert.equal(await page.locator('#company-graph-edges path').count(),5);
 assert.equal(await page.locator('#company-graph-meta').textContent(),'6 nodes · 5 done · 1 failed');
 assert.deepEqual(await page.locator('#company-graph-levels .graph-level-label').allTextContents(),['Director','Team','Sub-team','Pod 4']);
 assert.equal(await page.locator('#company-legend .legend-chip').count(),2);
 const rootBox=await page.locator('[data-node="root"]').boundingBox(), teamBox=await page.locator('[data-node="team"]').boundingBox(), subBox=await page.locator('[data-node="sub"]').boundingBox(), leafBox=await page.locator('[data-node="leaf-a"]').boundingBox();
 assert.equal(rootBox.x+rootBox.width<=teamBox.x && teamBox.x+teamBox.width<=subBox.x && subBox.x+subBox.width<=leafBox.x,true);
 const companyTarget=page.locator('#company-form #company-destination');
 assert.ok(await companyTarget.isVisible());
 await page.selectOption('#company-node','root');
 assert.ok((await companyTarget.innerText()).includes('https://alpha.example'));
 await page.selectOption('#company-node','all');
 assert.match(await companyTarget.innerText(),/All nodes/i);
 assert.ok((await companyTarget.innerText()).includes('https://alpha.example'));
 assert.ok((await companyTarget.innerText()).includes('http://localhost:11434'));
 await page.locator('[data-node="root"]').focus(); await page.keyboard.press('ArrowDown');
 assert.equal(await page.locator('#company-node-title').textContent(),'Lead · done');
 assert.ok((await companyTarget.innerText()).includes('http://localhost:11434'));
 assert.equal(await page.locator('#company-graph-edges path.active').count(),1);
 assert.equal(await page.locator('#company-messages pre').textContent(),'Tool result');
 await page.locator('[data-node="leaf-a"]').click();
 assert.equal(await page.locator('#company-node-title').textContent(),'Worker A · done');
 assert.match(await companyTarget.innerText(),/unavailable/i);
 assert.equal(await page.locator('#company-graph-edges path.active').count(),3);
 assert.equal(await page.locator('#company-messages').textContent().then(t=>t.includes('Leaf A finished its own task')),true);
 await page.locator('[data-node="leaf-b"]').click();
 assert.equal(await page.locator('#company-node-title').textContent(),'Worker B · failed');
 assert.equal(calls.filter(c=>c.path.startsWith('/api/company/')&&c.method!=='GET').length,0);
 await page.locator('#back-conversations').click();
 assert.equal(await page.locator('#conversation-title').textContent(),'Fix parser');
 assert.equal(await page.locator('.message.assistant pre').count(),1);
 // compact viewport overlay and close escapes
 await page.setViewportSize({width:390,height:844});
 await page.waitForTimeout(100);
 assert.equal(await page.locator('#inspector-toggle').getAttribute('aria-expanded'),'false');
 await page.locator('#inspector-toggle').click(); assert.equal(await page.locator('#inspector').isVisible(),true);
 assert.equal(await page.locator('#panel-backdrop').isVisible(),true);

 await page.locator('#appearance > summary').click();
 await page.locator('#accent').scrollIntoViewIfNeeded();
 assert.equal(await page.locator('#accent').isVisible(),true);
 await page.locator('#close-inspector').click(); assert.equal(await page.locator('#inspector').isVisible(),false);
 await page.locator('#sidebar-toggle').click(); assert.equal(await page.locator('#sidebar').isVisible(),true);

 await page.keyboard.press('Escape'); await page.waitForTimeout(50); assert.equal(await page.locator('#sidebar').isVisible(),false);
 await page.setViewportSize({width:1280,height:800}); await page.waitForTimeout(100);

 assert.deepEqual(errors,[]); console.log('REAL_BROWSER_OK', {calls:calls.map(c=>c.method+' '+c.path), dialog:promptText});
 await browser.close();
})().catch(e=>{console.error(e);process.exit(1)});