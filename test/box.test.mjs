// The page that sets up a box, in every state it can be in. The box itself is tested in cmd/ahoy.
import { test, before, after } from 'node:test';
import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { mkdtempSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { createRequire } from 'node:module';

const { chromium } = createRequire(import.meta.url)('playwright');
const at = 'http://localhost:8188', name = 'ahoy.tail1234.ts.net', link = `https://${name}/#setup=abcdefghijklmnopqrstuvwxyz012345`;
const phone = (state, ours = false) => ({ name: '0A:0B:0C', state, ours });
const alone = { version: 'test', here: 'http://192.168.1.20', phones: [], waited: 10, where: '', step: 'off', since: 5, home: false };
const mine = { where: 'here', step: 'ready', name, home: true, waited: 0, phones: [phone('quiet', true)] };
const days = n => new Date(Date.now() + n * 864e5).toISOString();

let box, dir, browser, page, now;
const errors = [], posts = [];

before(async () => {
  dir = mkdtempSync(tmpdir() + '/ahoy-box-');
  box = spawn(process.env.AHOY || '../ahoy', ['box', '--data', dir, '--listen', 'localhost:8188'], { stdio: 'ignore' });
  for (let i = 0; i < 100; i++) { if (await fetch(at + '/state').then(r => r.ok, () => false)) break; await new Promise(r => setTimeout(r, 100)); }
  browser = await chromium.launch();
  page = await (await browser.newContext({ viewport: { width: 360, height: 740 } })).newPage();
  page.on('pageerror', e => errors.push(e.message));
  page.on('console', m => m.type() === 'error' && errors.push(m.text()));
  await page.route('**/state', r => r.fulfill({ json: { ...alone, ...now } }));
  await page.route(u => /^\/(ring|look|install|address|there|renew|lost|welcome)$/.test(u.pathname), async r => { posts.push([new URL(r.request().url()).pathname, r.request().postDataJSON()]); await r.fulfill({ json: { say: '' } }); });
  now = {};
  await page.goto(at);
});
after(async () => { await browser?.close(); box?.kill(); await new Promise(r => box?.on('exit', r)); rmSync(dir, { recursive: true }); });

const shows = async (state, title, ...more) => {
  now = state;
  await page.getByRole('heading', { level: 1, name: title }).waitFor({ timeout: 4000 });
  for (const m of more) await page.getByText(m).first().waitFor({ timeout: 2000 });
  assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), `${title} is wider than the phone`);
};

test('a box with a sound board on top', async () => {
  const b = { board: true }, hat = { ...phone('quiet'), name: 'hat' };
  await shows({ ...b, broke: 'there is no sound card' }, 'The sound isn’t working yet', /there is no sound card/);
  await shows(b, 'One moment');
  await shows({ ...b, phones: [hat] }, 'Try the button', 'Try the sound without a call');
  await page.getByRole('button', { name: 'Ring it' }).click();
  assert.equal(posts.at(-1)[0], '/ring');
  await shows({ ...b, phones: [{ ...hat, state: 'ringing' }] }, 'Your box is ringing');
  await shows({ ...b, phones: [{ ...hat, state: 'used' }] }, 'It works!');
  await shows({ ...b, ...mine, phones: [hat] }, 'All is well', 'This box: new', /say whose it is/);
  await shows({ ...b, ...mine, phones: [{ ...hat, ours: true }] }, 'All is well', 'This box: ready');
  await shows({ ...b, ...mine, phones: [], broke: 'there is no sound card' }, 'All is well', 'This box: no sound');
  await shows({ ...b, where: 'there', server: 'https://ahoy.example.org', phones: [hat] }, 'Your phone is on board', 'Press the button on the box');
});

test('the phone', async () => {
  await shows({}, 'Plug the phone in', 'Looking for your phone');
  await shows({ waited: 200 }, 'No phone yet');
  await page.getByRole('button', { name: 'Look again' }).click();
  await shows({ waited: 200, adapters: ['0A:0B:0C'] }, 'We found the adapter', '0A:0B:0C');
  await page.getByLabel('Password on the label').fill('Secret 1');
  await page.getByRole('button', { name: 'Set it up' }).click();
  assert.deepEqual(posts.at(-1), ['/install', { adapter: '0A:0B:0C', password: 'Secret 1' }]);
  await shows({ waited: 200, adapters: ['0A:0B:0C'], install: 'busy' }, 'Setting up the adapter');
  await shows({ waited: 200, adapters: ['0A:0B:0C'], install: 'wrong', left: 1 }, 'We found the adapter', /one more time/, 'The password is right, and it still says no');
  await shows({ waited: 5, install: 'done' }, 'Almost');
  await shows({ phones: [phone('quiet')] }, 'We found your phone');
  await page.getByRole('button', { name: 'Ring it' }).click();
  assert.equal(posts.at(-1)[0], '/ring');
  await shows({ phones: [phone('ringing')] }, 'Your phone is ringing');
  await shows({ phones: [phone('used')] }, 'It works!');
});

test('the address', async () => {
  await page.getByRole('button', { name: 'Next: an address' }).click();
  await shows({ phones: [phone('used')] }, 'Give it an address');
  await page.getByLabel('Address of your Ahoy').fill('https://ahoy.example.org');
  await page.getByRole('button', { name: 'Use it' }).click();
  assert.deepEqual(posts.at(-1), ['/there', { server: 'https://ahoy.example.org' }]);
  await page.getByRole('button', { name: 'Get our address' }).click();
  assert.equal(posts.at(-1)[0], '/address');
  const w = { where: 'here' };
  await shows({ ...w, step: 'starting' }, 'One moment');
  await shows({ ...w, step: 'sign-in', url: 'https://login.tailscale.com/a/1' }, 'Sign in at Tailscale');
  assert.equal(await page.getByRole('link', { name: 'Open Tailscale' }).getAttribute('href'), 'https://login.tailscale.com/a/1');
  await shows({ ...w, step: 'approve', url: 'https://login.tailscale.com/admin/machines' }, 'Let the box in');
  await shows({ ...w, step: 'turn-on', url: 'https://login.tailscale.com/f/funnel' }, 'One more yes');
  await shows({ ...w, step: 'naming', name }, 'Your address is on its way', name);
  await shows({ ...w, step: 'naming', name, since: 1000, why: 'no such host' }, 'Your address is on its way', /longer than usual/);
  await shows({ ...w, step: 'ready', name, link }, 'Ready for its captain');
  await page.getByRole('button', { name: 'I have a copy from my old box' }).click();
  await shows({ ...w, step: 'ready', name, link }, 'Go on where the old box stopped');
  await page.getByRole('button', { name: 'Back' }).click();
  await shows({ ...w, step: 'ready', name, link }, 'Ready for its captain');
  assert.equal(await page.getByRole('link', { name: 'Open it on this phone' }).getAttribute('href'), link);
  assert.ok(await page.locator('svg.qr').isVisible());
});

test('a box that is set up', async () => {
  await shows(mine, 'All is well', 'Home phone: Ready', 'Not saved yet');
  await shows({ ...mine, copied: '2026-12-23T12:00:00Z' }, 'All is well', 'Last saved on December 23, 2026');
  await shows({ ...mine, down: true, moved: true, waited: 400, phones: [phone('gone', true)] }, 'Something needs a look', 'Wake up the adapter', 'Home phone: Unplugged');
  await shows({ ...mine, ends: days(100) }, 'All is well', /lasts until/);
  await shows({ ...mine, wake: true, phones: [phone('gone', true)] }, 'Something needs a look', 'Wake up the adapter', /taken over from the old one/);
  await shows({ ...mine, ends: days(20) }, 'All is well', 'Sign in again soon', /Disable key expiry/);
  await page.getByRole('button', { name: 'Sign in again' }).click();
  assert.equal(posts.at(-1)[0], '/renew');
  await shows({ ...mine, step: 'sign-in', url: 'https://login.tailscale.com/a/2' }, 'Something needs a look', 'Needs you to sign in');
  await shows(mine, 'All is well');
  await page.getByRole('button', { name: 'Add a phone' }).click();
  await shows({ ...mine, phones: [phone('quiet', true), { ...phone('quiet'), name: '1A:1B:1C' }] }, 'Another phone', 'Home phone: new');
  await page.getByRole('button', { name: 'Done' }).click();
  await shows(mine, 'All is well');
  await page.getByRole('button', { name: 'I’ve lost all my phones' }).click();
  assert.equal(posts.at(-1)[0], '/lost');
  await shows({ ...mine, lost: 'sign-in', url: 'https://login.tailscale.com/a/3' }, 'Show that it’s you');
  await shows({ ...mine, lost: 'done', link }, 'Welcome back');
  await shows({ ...mine, taken: true }, 'Something needs a look', 'Somebody has lost all their phones', /don’t sign in there/); // on another screen
  await shows({ wrecked: true }, 'The box can’t read its card', /use the copy you saved/);
});

test('a box for a phone on somebody else’s Ahoy', async () => {
  const there = { where: 'there', server: 'https://ahoy.example.org' };
  await shows({ ...there, phones: [phone('quiet')] }, 'Your phone is on board', 'Give the phone to somebody');
  await page.getByRole('button', { name: 'Use another Ahoy' }).click();
  assert.deepEqual(posts.at(-1), ['/there', { server: '' }]);
  await shows({ ...there, phones: [phone('quiet', true)] }, 'Your phone is on board', 'Home phone: Ready');
});

test('a copy from the old box', async () => {
  await shows({}, 'Give it an address');
  await page.getByRole('button', { name: 'I have a copy from my old box' }).click();
  await shows({}, 'Go on where the old box stopped');
  await page.getByLabel('The copy').setInputFiles({ name: 'ahoy-copy-2026-12-23.ahoy', mimeType: 'application/octet-stream', buffer: Buffer.from('locked') });
  await page.getByLabel('Its password').fill('nine purple boats');
  const use = page.getByRole('button', { name: 'Use this copy' }), said = [];
  let answer = { json: { say: 'That isn’t the password of this copy.' } };
  await page.route('**/restore', r => { said.push(r.request().postDataBuffer().toString()); return r.fulfill(answer); });
  await use.click();
  await page.getByText('That isn’t the password').waitFor();
  answer = { json: { say: '' } };
  await use.click();
  await shows({}, 'Plug the phone in'); // until the box is back with the family
  assert.match(said.at(-1), /name="password"\s+nine purple boats[^]*name="copy"[^]*locked/);
  await page.getByRole('button', { name: 'I have a copy from my old box' }).click();
  await page.getByRole('button', { name: 'Back' }).click();
  await shows({}, 'Plug the phone in');
  // Somebody who went ahead with the adapter or the address still finds the way back to the copy.
  const w = { where: 'here' };
  for (const [state, title] of [[{ waited: 200, adapters: ['0A:0B:0C'] }, 'We found the adapter'], [{ waited: 200 }, 'No phone yet'], [{ ...w, step: 'starting' }, 'One moment'], [{ ...w, step: 'sign-in', url: 'https://login.tailscale.com/a/1' }, 'Sign in at Tailscale'], [{ ...w, step: 'ready', name, link }, 'Ready for its captain']]) {
    await shows(state, title);
    await page.getByRole('button', { name: 'I have a copy from my old box' }).click();
    await shows(state, 'Go on where the old box stopped');
    await page.getByRole('button', { name: 'Back' }).click();
    await shows(state, title);
  }
});

test('nothing went wrong on the way', () => assert.deepEqual(errors, []));
