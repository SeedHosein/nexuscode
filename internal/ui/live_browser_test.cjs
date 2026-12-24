// Real-browser regression for live company chat, attribution and Ctrl+O output.
// Run: NEXUS_PLAYWRIGHT=/path/to/playwright node internal/ui/live_browser_test.cjs
const {chromium} = require(process.env.NEXUS_PLAYWRIGHT || 'playwright');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');

(async () => {
  const browser = await chromium.launch();
  const page = await browser.newPage({viewport: {width: 1280, height: 800}});
  const errors = [];
  const calls = [];
  page.on('pageerror', e => errors.push(e.message));
  let snapshot = {
    id: 'co-live', task: 'Launch plan', root: 'root', order: ['root', 'worker'], running: false,
    node_count: 2, active_nodes: [], final: 'Company final report',
    nodes: {
      root: {id: 'root', name: 'Director', status: 'done', agent: 'director', provider: 'mock', model: 'm'},
      worker: {id: 'worker', parent: 'root', name: 'Analyst', status: 'done', agent: 'analyst', provider: 'mock', model: 'm'},
    },
    chats: {
      root: [
        {kind: 'user', text: 'prepare the launch plan', author: 'user', source: 'user'},
        {kind: 'reply', text: 'Launch plan ready.', author: 'Director', source: 'assistant'},
        {kind: 'tool', text: '→ search market data', author: 'search', source: 'tool', detail: 'FULL MARKET DETAIL\nrow two'},
        {kind: 'parent', text: 'verify pricing', author: 'Director', source: 'parent'},
        {kind: 'steer', text: 'Live correction applied.', author: 'Director', source: 'assistant'},
      ],
      worker: [
        {kind: 'user', text: 'research competitors', author: 'user', source: 'user'},
        {kind: 'reply', text: 'Competitor notes.', author: 'Analyst', source: 'assistant'},
      ],
    },
  };
  await page.route('**/*', async route => {
    const url = new URL(route.request().url());
    const pathname = url.pathname, method = route.request().method();
    if (pathname === '/') {
      const html = fs.readFileSync(path.join(__dirname, 'webpage.go'), 'utf8').split('const WebIndex = ' + String.fromCharCode(96))[1].slice(0, -2);
      return route.fulfill({contentType: 'text/html', body: html});
    }
    if (pathname.startsWith('/api/')) calls.push({path: pathname, method, body: route.request().postData()});
    const json = o => route.fulfill({contentType: 'application/json', body: JSON.stringify(o)});
    if (pathname === '/api/workspace') return json({provider: 'mock', model: 'm', permission: 'default', providers: [{name: 'mock', model: 'm'}]});
    if (pathname === '/api/health') return json({version: 'test', root: '/work/nexuscode'});
    if (pathname === '/api/sessions' || pathname === '/api/agents' || pathname === '/api/skills' || pathname === '/api/tools' || pathname === '/api/company/runs') return json([]);
    if (pathname === '/api/company/start' && method === 'POST') {
      const body = [
        {type: 'company_open', data: {run: 'co-live', session: 'co-live'}},
        {type: 'company_done', data: {company: 'co-live', final: 'Company final report'}},
      ].map(ev => 'data: ' + JSON.stringify(ev) + '\n\n').join('');
      return route.fulfill({contentType: 'text/event-stream', body});
    }
    if (pathname === '/api/company/live/co-live') return json(snapshot);
    if (pathname === '/api/company/steer' && method === 'POST') {
      snapshot = {...snapshot, running: false, chats: {...snapshot.chats, root: [...snapshot.chats.root, {kind: 'user', text: JSON.parse(route.request().postData()).text, author: 'user', source: 'steer'}]}};
      return json({accepted: 2});
    }
    return json({});
  });
  await page.goto('http://nexus.test/');
  await page.waitForTimeout(200);
  await page.locator('#mode').selectOption('company');
  await page.locator('#prompt').fill('Launch plan');
  await page.locator('#prompt').press('Enter');
  await page.waitForSelector('#company-composer:not([hidden])');
  await page.waitForFunction(() => document.querySelector('#company-state').textContent.includes('ready for follow-up'));
  assert.equal(await page.locator('#conversation-title').textContent(), 'Company · live');
  assert.equal(await page.locator('#conversation-composer').isVisible(), false);
  assert.equal(await page.locator('#company-composer').isVisible(), true);
  await page.waitForFunction(() => document.querySelector('#company-node option[value="all"]') !== null);
  assert.match(await page.locator('#company-state').textContent(), /ready for follow-up/);
  assert.equal(await page.locator('#company-node').inputValue(), 'all');

  // Source attribution is visible in the live company chat.
  await page.locator('[data-node="root"]').click();
  await page.waitForSelector('#company-messages .message.parent');
  const chat = await page.locator('#company-messages').textContent();
  for (const want of ['steer', 'assistant', 'tool', 'manager', 'Director']) {
    assert.match(chat, new RegExp(want, 'i'), 'missing attribution ' + want + ' in: ' + chat);
  }
  // Ctrl+O opens the latest tool output; Esc closes it and restores chat.
  await page.keyboard.press('Control+o');
  await page.waitForSelector('#output-view:not([hidden])');
  assert.match(await page.locator('#output-content').textContent(), /FULL MARKET DETAIL/);
  await page.keyboard.press('Escape');
  assert.equal(await page.locator('#output-view').isVisible(), false);
  assert.equal(await page.locator('#company-view').isVisible(), true);

  // Broadcast after completion is accepted and stays in the live company UI.
  await page.locator('#company-node').selectOption('all');
  await page.locator('#company-prompt').fill('apply my correction everywhere');
  await page.locator('#company-prompt').press('Enter');
  await page.waitForFunction(() => document.querySelector('#company-state').textContent.includes('Accepted by 2'));
  const steerCall = calls.find(c => c.path === '/api/company/steer');
  assert.ok(steerCall, 'missing company steer call');
  const payload = JSON.parse(steerCall.body);
  assert.equal(payload.company, 'co-live');
  assert.equal(payload.node, 'all');
  assert.equal(payload.all, true);
  assert.equal(payload.text, 'apply my correction everywhere');
  assert.equal(await page.locator('#company-view').isVisible(), true);
  assert.equal(await page.locator('#company-composer').isVisible(), true);
  assert.deepEqual(errors, []);
  console.log('LIVE_COMPANY_BROWSER_OK', {calls: calls.map(c => c.method + ' ' + c.path)});
  await browser.close();
})().catch(e => { console.error(e); process.exit(1); });
