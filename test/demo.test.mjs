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

test('the try-out page: every step it suggests', async t => {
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
  await juniper.getByRole('group', { name: 'Sounds you both hear' }).getByRole('button').first().click();
  await mia.getByRole('button', { name: 'Hang up' }).click();
  await juniper.locator('.over').waitFor({ state: 'detached' });

  await juniper.locator('.dial').getByRole('button', { name: 'Zoe', exact: true }).click();
  await juniper.locator('.act').getByRole('button', { name: 'Call Zoe' }).click();
  await juniper.getByRole('button', { name: 'Leave a message' }).click({ timeout: 20000 });
  await page.waitForTimeout(2500);
  await juniper.getByRole('button', { name: 'Send' }).click();
  await juniper.locator('.over').waitFor({ state: 'detached' });

  await dad.getByRole('button', { name: 'Hush', exact: true }).click();
  await dad.getByRole('button', { name: /^For an hour/ }).click();
  await juniper.getByText(/^Dad hushed your phone until/).waitFor();
  await dad.getByRole('button', { name: 'Let it ring' }).click();

  // At night friends have to wait, unless Dad opens the phone.
  await page.getByLabel('Time of day').selectOption('Night');
  await dad.getByText(/^Night until \d/).waitFor(); // 7 or later, because a weekend starts later
  await juniper.locator('.dial').getByRole('button', { name: /^Theo/ }).click();
  await juniper.getByRole('button', { name: 'Ask to call Theo' }).click();
  await dad.getByRole('heading', { name: 'Juniper would like to call Theo now' }).waitFor();
  await dad.getByRole('button', { name: 'Yes, open it' }).click();
  await dad.getByRole('button', { name: /Half an hour/ }).click();
  await juniper.locator('.act').getByRole('button', { name: 'Call Theo', exact: true }).click();
  await juniper.locator('.over.live').waitFor();
  await juniper.getByRole('button', { name: 'Hang up' }).click();
  await juniper.locator('.over').waitFor({ state: 'detached' });

  // A new friend: the kid asks, the parent makes a link, the other family says yes, and the parent has the last word.
  await juniper.getByRole('button', { name: 'You', exact: true }).click();
  await juniper.getByRole('button', { name: 'Somebody new' }).click();
  await juniper.locator('dialog input').fill('Leo');
  await juniper.locator('dialog').getByRole('button', { name: 'Ask' }).click();
  await dad.getByRole('button', { name: 'Say yes' }).click();
  await dad.getByRole('button', { name: 'Done' }).click();
  await dad.getByRole('heading', { name: 'Was it really Leo’s family?' }).waitFor({ timeout: 20000 });
  await dad.getByRole('button', { name: 'Yes, that’s them' }).click();
  await juniper.getByText('Leo is in your crew now. You can call each other.').waitFor();

  // The guide to a real phone number, to its end.
  await dad.getByRole('button', { name: 'Settings', exact: true }).click();
  await dad.getByRole('button', { name: 'Get a phone number' }).click();
  await dad.getByRole('button', { name: /I bring my own/ }).click();
  await dad.getByRole('button', { name: 'I have one that fits' }).click();
  await dad.getByRole('button', { name: 'I have them' }).click();
  await dad.getByLabel('Server').fill('sip.example.com');
  await dad.getByLabel('User name').fill('ahoy');
  await dad.getByLabel('Password').fill('anything');
  await dad.getByRole('button', { name: 'Connect', exact: true }).click();
  await dad.getByLabel('Your phone number').fill('6465550123');
  await dad.getByRole('button', { name: 'Save', exact: true }).click();
  await dad.getByLabel('Your address').fill('12 Harbor Street, Brooklyn NY 11231');
  await dad.getByRole('button', { name: 'Make the test call' }).click();
  await dad.locator('.over.live').waitFor();
  await dad.getByRole('button', { name: 'Hang up' }).click();
  await dad.getByRole('button', { name: 'Yes, it did' }).click();
  await dad.getByText('It works, and it can call 911.').waitFor();
  await juniper.getByText('(646) 555-0123').waitFor();
  await page.getByText('All done').waitFor();

  assert.deepEqual(errors, []);
  assert.deepEqual(missing.filter(at => at !== '/favicon.ico'), []);
});
