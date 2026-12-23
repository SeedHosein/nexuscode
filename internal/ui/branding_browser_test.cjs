// Optional: NEXUS_PLAYWRIGHT=/path/to/playwright node internal/ui/branding_browser_test.cjs
const {chromium} = require(process.env.NEXUS_PLAYWRIGHT || 'playwright');
const fs = require('node:fs');
const path = require('node:path');
const assert = require('node:assert/strict');
(async () => {
 const browser = await chromium.launch();
 try {
  const page = await browser.newPage({viewport:{width:1280,height:800}});
  const output = process.env.NEXUS_BRANDING_ARTIFACTS || '/data/home/nexuscode-qa/branding';
  fs.mkdirSync(output, {recursive:true});
  const source = fs.readFileSync(path.join(__dirname, 'assets/logo.svg'), 'utf8');
  // Measure actual SVG geometry in Chromium rather than trusting path strings.
  await page.setContent(source);
  assert.deepEqual(await page.locator('path').evaluate(p => {const b=p.getBBox();return [b.x,b.y,b.width,b.height]}), [4,4,56,56]);
  const ui = fs.readFileSync(path.join(__dirname,'webpage.go'),'utf8').split('const WebIndex = `')[1].slice(0,-2);
  await page.context().setOffline(true);
  await page.setContent(ui);
  await page.locator('.brand-mark').evaluate(img => img.decode());
  assert.equal(await page.locator('.brand-mark').evaluate(i => i.complete && i.naturalWidth > 0), true);
  await page.screenshot({path:path.join(output,'offline-workspace.png')});
  await page.context().setOffline(false);
  for (const [name,url,selector] of [
   ['live-workspace',process.env.NEXUS_UI_URL || 'http://127.0.0.1:18787/','.brand-mark'],
   ['docs-home','file://' + path.resolve(__dirname,'../../docs-site/index.html'),'.home-logo'],
   ['nested-docs','file://' + path.resolve(__dirname,'../../docs-site/docs/config/auth.html'),'.docs-logo']
  ]) {
   await page.goto(url);
   const img = page.locator(selector);
   await img.evaluate(i => i.decode());
   const bounds = await img.boundingBox();
   assert.ok(bounds.width >= 31 && bounds.width <= 32 && bounds.height === bounds.width);
   assert.ok(bounds.y < 40 && bounds.x < 100, JSON.stringify(bounds));
   await page.screenshot({path:path.join(output,name+'.png')});
   console.log(name, JSON.stringify(bounds));
  }
  console.log('PASS: geometry [4,4,56,56], offline logo decoded, live UI and both docs headers rendered');
 } finally {await browser.close();}
})().catch(e => {console.error(e);process.exit(1)});
