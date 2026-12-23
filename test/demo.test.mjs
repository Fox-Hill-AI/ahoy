// The try-out page in demo/: the real app with a pretend server. One walk through it, so that a change to the app can't
// break it unseen.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { createServer } from 'node:http';
import { execFileSync } from 'node:child_process';
import { mkdtempSync, readFileSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { extname, join } from 'node:path';
import { createRequire } from 'node:module';
const { chromium } = createRequire(import.meta.url)('playwright');

const types = { '.html': 'text/html', '.js': 'text/javascript', '.css': 'text/css', '.svg': 'image/svg+xml', '.woff2': 'font/woff2', '.png': 'image/png' };

test('the try-out page: a call, a message, hush and a new friend', async t => {
  const dir = mkdtempSync(join(tmpdir(), 'ahoy-demo-'));
  t.after(() => rmSync(dir, { recursive: true, force: true }));
  execFileSync('sh', [new URL('../demo/build.sh', import.meta.url).pathname, dir]);
  const missing = [];
  const web = createServer((q, r) => {
    const at = new URL(q.url, 'http://x').pathname;
    try {
      const body = readFileSync(join(dir, at === '/' ? 'index.html' : at));
      r.setHeader('content-type', types[extname(at)] || 'text/html');
      r.end(body);
    } catch { missing.push(at); r.statusCode = 404; r.end(); }
  }).listen(0);
  await new Promise(ok => web.once('listening', ok));
  t.after(() => web.close());
  const browser = await chromium.launch();
  t.after(() => browser.close());
  const page = await browser.newPage({ viewport: { width: 1440, height: 900 } }), errors = [];
  page.on('pageerror', e => errors.push(e.message));
  await page.goto(`http://localhost:${web.address().port}/`);
  const [juniper, mia, dad] = ['juniper', 'mia', 'dad'].map(k => page.frameLocator(`iframe[name=${k}]`));

  await juniper.locator('.dial').getByRole('button', { name: 'Mia', exact: true }).click();
  await juniper.locator('.act').getByRole('button', { name: 'Call Mia' }).click();
  await mia.getByRole('button', { name: 'Answer' }).click();
  await juniper.locator('.over.live').waitFor();
  await dad.getByText('Juniper is talking with Mia').waitFor();
  await mia.getByRole('button', { name: 'Hang up' }).click();
  await juniper.locator('.over').waitFor({ state: 'detached' });

  await juniper.locator('.dial').getByRole('button', { name: 'Zoe', exact: true }).click();
  await juniper.locator('.act').getByRole('button', { name: 'Call Zoe' }).click();
  await juniper.getByRole('button', { name: 'Leave a message' }).click({ timeout: 20000 });
  await page.waitForTimeout(2500);
  await juniper.getByRole('button', { name: 'Send' }).click();
  await juniper.locator('.over').waitFor({ state: 'detached' });

  await dad.getByRole('button', { name: 'Hush', exact: true }).click();
  await dad.getByRole('button', { name: 'For an hour' }).click();
  await dad.getByRole('button', { name: 'Crew and hours' }).click();
  await dad.getByRole('button', { name: 'Add to the crew' }).click();
  await dad.getByRole('button', { name: /^A friend/ }).click();
  await dad.locator('dialog input').first().fill('Leo');
  await dad.getByRole('button', { name: 'Make the link' }).click();
  await dad.getByRole('button', { name: 'Done' }).click();
  await dad.getByText('Leo', { exact: true }).first().waitFor({ timeout: 20000 });

  assert.deepEqual(errors, []);
  assert.deepEqual(missing.filter(at => at !== '/favicon.ico'), []);
});
