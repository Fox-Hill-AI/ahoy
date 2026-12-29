// A family sets up its box, from the carton to the first call, the way they do it: in the browser of a parent's cell
// phone, with a home phone in the hall. The box, the server and the sound are real; Tailscale, the Wi-Fi and the telephone
// are pretend ones, see cmd/ahoy/stage_test.go.
import assert from 'node:assert/strict';
import { execFileSync, spawn } from 'node:child_process';
import { mkdtempSync, readFileSync, rmSync } from 'node:fs';
import { createRequire } from 'node:module';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { after, before, test } from 'node:test';
import { connectLine, here, startPBX } from './asterisk/asterisk.mjs';
import { answer, hangUp, hears, live, phone, press, ring, toneShare } from './family.mjs';

const { chromium } = createRequire(import.meta.url)('playwright');
const direct = Object.fromEntries(Object.entries(process.env).filter(([k]) => !/_proxy$/i.test(k)));
const problems = [], dir = mkdtempSync(join(tmpdir(), 'ahoy-first-'));
let p, stage, browser, mom, page, tablet, copy, pbx, log = '';

const does = async (what, q = {}) => (await fetch(`${stage.does}/${what}?${new URLSearchParams(q)}`)).json();
const until = async (what, f, ms = 15000) => { for (const end = Date.now() + ms; Date.now() < end; await new Promise(r => setTimeout(r, 50))) if (await f()) return; throw new Error('waited for ' + what); };
const up = at => until('the box', () => fetch(at + '/state').then(r => r.ok, () => false));
const title = (page, name, ms = 30000) => page.getByRole('heading', { level: 1, name }).waitFor({ timeout: ms });
const listen = (page, who) => {
  page.on('pageerror', e => problems.push(`${who}: ${e.message}`));
  page.on('console', m => { if (['error', 'warning'].includes(m.type())) problems.push(`${who}: ${m.text()}`); });
};
const open = async (who, o = {}) => {
  const c = await browser.newContext({ ...phone, ...o });
  // Chromium's network service crashes when --host-resolver-rules sends a relay to another port. So calls get the port of the
  // door right away. Phones in real life don't have such rules.
  await c.addInitScript(door => {
    const P = RTCPeerConnection;
    window.RTCPeerConnection = class extends P {
      constructor(c) {
        super({ ...c, iceServers: c.iceServers.map(s => ({ ...s, urls: [s.urls].flat().map(u => u.replace(/^(turns:.+):443\b/, `$1:${door}`)) })) });
        window.lastCall = this;
      }
    };
  }, new URL(`tcp://${stage.door}`).port);
  c.on('page', x => listen(x, who));
  return c;
};

before(async () => {
  execFileSync('go', ['test', '-c', '-o', join(dir, 'stage'), './cmd/ahoy'], { cwd: '..', stdio: 'inherit' });
  p = spawn(join(dir, 'stage'), ['-test.run', '^TestStage$', '-test.v', '-test.timeout=10m'], { cwd: '../cmd/ahoy', env: { ...direct, AHOY_STAGE: '1' }, stdio: ['pipe', 'pipe', 'pipe'] });
  stage = await new Promise((ok, no) => {
    const hear = d => { log += d; const m = log.match(/^stage (.*)$/m); if (m) ok(JSON.parse(m[1])); };
    p.stdout.on('data', hear); p.stderr.on('data', hear);
    p.on('exit', c => no(new Error(`no box (${c}): ${log}`)));
  });
  browser = await chromium.launch({ args: ['--use-fake-device-for-media-stream', '--use-fake-ui-for-media-stream', '--autoplay-policy=document-user-activation-required', `--host-resolver-rules=MAP ${stage.name}:443 ${stage.door}, MAP ${stage.name} 127.0.0.1, MAP 4.3.2.1:80 ${stage.own}, MAP captive.apple.com:80 ${stage.own}`, '--ignore-certificate-errors', '--no-proxy-server'], env: direct });
  mom = await open('Mom', { acceptDownloads: true });
  // Mom's screen at Tailscale. We press yes for her.
  await mom.route(u => u.href === stage.allow || u.pathname.startsWith('/auth/'), async r => {
    const u = r.request().url();
    if (u === stage.allow) await does('allow'); else await does('sign-in', { url: u });
    await r.fulfill({ contentType: 'text/html', body: '<title>Tailscale</title><link rel=icon href=data:,><h1>Done</h1>' });
  });
});
after(async () => {
  await browser?.close();
  pbx?.stop();
  p.removeAllListeners('exit');
  const gone = new Promise(r => p.on('exit', r));
  p.stdin.end();
  await gone;
  rmSync(dir, { recursive: true, force: true });
});

const tailscale = async () => { const [t] = await Promise.all([mom.waitForEvent('page'), page.getByRole('link', { name: 'Open Tailscale' }).click()]); await t.getByRole('heading', { name: 'Done' }).waitFor(); await t.close(); };

const says = async words => { await until('the phone in the hall to ring', async () => (await does('bell')).on, 30000); await does('lift'); await until('the words ' + words, () => does('says', { words }), 30000); };

test('0. the box gets onto the Wi-Fi, from Mom’s cell phone', async () => {
  await says('wifi-join');
  await does('hang');
  const shore = await browser.newContext(phone), sheet = await shore.newPage(); // what a cell phone opens by itself on a Wi-Fi
  const sent = [];
  sheet.on('pageerror', e => problems.push(`the sheet: ${e.message}`));
  sheet.on('request', r => r.method() === 'POST' && sent.push(r.postData()));
  await sheet.goto('http://captive.apple.com/hotspot-detect.html');
  assert.equal(sheet.url(), 'http://4.3.2.1/');
  await title(sheet, 'Which Wi-Fi is yours?');
  assert.ok(await sheet.getByRole('button', { name: /^Harbor Master/ }).isDisabled(), 'it offers a Wi-Fi that the box can’t use');
  const connect = async word => {
    await sheet.getByLabel('Its password').fill(word);
    await press(sheet, 'Connect');
  };
  await sheet.getByRole('button', { name: /^Harbor Street/ }).click();
  await title(sheet, 'Harbor Street');
  await connect('short');
  await sheet.getByText(/at least 8 letters/).waitFor();
  await connect('wrong horse');
  await title(sheet, 'Now listen for your home phone');
  await says('wifi-password');
  await does('hang');
  await title(sheet, 'Harbor Street'); // it's back, and so is the page
  await sheet.getByText(/typo in the password/).waitFor();
  await connect('correct horse');
  await title(sheet, 'Now listen for your home phone');
  assert.equal(sent.length, 3);
  assert.ok(!sent.some(x => /horse|short|Harbor/.test(x)), 'everybody near can read the password');
  await says('wifi-on');
  await shore.close();
});

test('1. the phone works, and says where to go on', async () => {
  page = await mom.newPage();
  await up(stage.box);
  await page.goto(stage.box);
  await does('hang');
  await title(page, 'It works!');
  await press(page, 'Next: an address');
});

test('2. a free address, with two visits to Tailscale', async () => {
  await title(page, 'Give it an address');
  await press(page, 'Get our address');
  await title(page, 'Sign in at Tailscale');
  await tailscale();
  await title(page, 'One more yes');
  await tailscale();
  await title(page, 'Ready for its captain');
});

test('3. Mom is the captain, adds a kid and gives the phone to them', async () => {
  const box = page;
  page = await mom.newPage();
  await page.goto(await box.getByRole('link', { name: 'Open it on this phone' }).getAttribute('href'));
  await page.getByLabel('Your first name').fill('Mom');
  await page.getByLabel('What do you call your home?').fill('Harbor Street');
  await press(page, 'Go to the Helm');
  await press(page, 'Switch on');
  await title(box, 'All is well');
  await box.close();
  await page.getByRole('heading', { name: 'Who gets the first phone?' }).waitFor();
  await page.getByRole('button', { name: 'Add a kid' }).click();
  await page.getByLabel('First name').fill('Mia');
  await press(page, 'Add to this home');
  await title(page, 'Mia'); // the phone waits here too, not only on the first page
  await page.getByRole('heading', { name: 'A new home phone is here' }).waitFor();
  await press(page, 'Choose whose phone it is');
  await page.locator('dialog').getByRole('button', { name: /^Mia/ }).click();
  await page.getByRole('heading', { name: 'A new home phone is here' }).waitFor({ state: 'detached' });
  await press(page, 'Settings');
  await page.getByRole('button', { name: /^Manage home phone/ }).click();
  await title(page, 'Home phone');
  await press(page, 'Print a card');
  const keys = page.locator('.key-card li');
  assert.equal(await keys.count(), 9);
  assert.equal(await keys.first().textContent(), '1Mom');
  const labels = page.locator('.key-labels');
  assert.ok(!await labels.isVisible());
  await page.getByRole('switch', { name: 'Include key labels' }).click();
  await page.emulateMedia({ media: 'print' });
  assert.ok(await keys.first().isVisible());
  const squares = labels.locator('span');
  assert.equal(await squares.count(), 9);
  assert.equal(await squares.locator('.flag').count(), 1);
  assert.equal(await labels.locator('div').textContent(), '123456789');
  const { width, height } = await squares.first().boundingBox();
  assert.ok([width, height].every(n => Math.abs(n * 25.4 / 96 - 10) < .1), 'a key label should be 10 mm square');
  assert.equal(await keys.first().evaluate(el => getComputedStyle(el.closest('dialog')).opacity), '1');
  assert.ok(!await page.locator('#app').isVisible(), 'printing the card also printed the Helm');
  if (process.env.SHOTS) await page.pdf({ path: join(process.env.SHOTS, 'key-card.pdf'), format: 'Letter' });
  await page.emulateMedia({ media: 'screen' });
  await press(page, 'Close');
  const edit = page.getByRole('button', { name: 'Edit key 1 Mom Ahoy' });
  await edit.click();
  await page.getByRole('button', { name: /^Add a backup number/ }).click();
  await page.getByRole('dialog', { name: 'How to reach Mom' }).getByText('Connect a phone line').waitFor();
  await press(page, 'Close');
  assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth));
  assert.equal(await page.getByRole('link', { name: 'Open ahoy.local' }).getAttribute('href'), 'http://ahoy.local/');
});

const phoneUp = async () => { await page.goto(`https://${stage.name}/#`); await page.reload(); await press(page, 'Switch on'); await page.locator('.home').waitFor(); };
const calls = async () => {
  await ring(page, 'Mia');
  await until('the phone in the hall to ring', async () => (await does('bell')).who === 'Mom');
  await does('hum', { hz: 600 });
  await does('lift');
  await live(page);
  assert.ok((await hears(page)).packets > 100, 'Mom gets no sound');
  assert.ok(await toneShare(page, 600) > .8, 'Mom doesn’t hear the hall');
  await hangUp(page);
  await does('hang');
};

test('4. the first calls, one each way', async () => {
  await phoneUp();
  await calls();
  await page.locator('.over').waitFor({ state: 'detached' });
  await does('lift');
  await until('the dial tone', async () => await does('hears', { hz: 350 }) > .3);
  await does('dial', { keys: '1' });
  await page.locator('.over.ringing.in').getByText('Mia', { exact: true }).waitFor();
  await answer(page);
  await live(page);
  await does('hang');
  await page.getByText('Bye!').waitFor();
  await page.locator('.over').waitFor({ state: 'detached' });
});

test('5. Mia’s tablet, with a link', async () => {
  await page.goto(`https://${stage.name}/#helm`);
  await page.locator('.kidcard').getByRole('button', { name: /^Mia/ }).first().click();
  const made = page.waitForResponse(r => r.url().endsWith('/api/v1/invites'));
  await page.getByRole('button', { name: /^(Add another phone|Set up a phone)$/ }).first().click();
  tablet = await (await open('Mia')).newPage();
  await tablet.goto(`https://${stage.name}/` + (await (await made).json()).path.slice(1));
  await press(tablet, 'Yes, set it up');
  await press(tablet, 'That’s my flag');
  await tablet.locator('.home').waitFor();
  await page.locator('dialog').waitFor({ state: 'detached' });
  await phoneUp();
  await ring(tablet, 'Mom');
  await answer(page);
  await live(tablet);
  assert.ok((await hears(tablet)).packets > 100, 'Mia gets no sound on the tablet');
  await hangUp(tablet);
  await page.locator('.over').waitFor({ state: 'detached' });
});

const needsLine = { skip: !here && 'needs the package asterisk' };
test('give Mom a backup number before saving a copy', needsLine, async () => {
  pbx = startPBX();
  await connectLine(page, pbx);
  await page.getByRole('button', { name: /^Manage home phone/ }).click();
  await page.getByRole('button', { name: 'Edit key 1 Mom Ahoy', exact: true }).click();
  await page.getByRole('button', { name: /^Add a backup number/ }).click();
  await page.getByLabel('Backup number', { exact: true }).fill('+15055550142');
  await press(page, 'Save backup number');
  await page.getByRole('button', { name: 'Edit key 1 Mom Ahoy, then phone' }).waitFor();
});

test('6. the box breaks, and a new one goes on with the copy', async () => {
  await page.goto(`https://${stage.name}/#helm/home`);
  await page.getByText('Not saved yet').waitFor();
  await press(page, 'Save a copy');
  await page.getByLabel('Choose a password').fill('nine purple boats');
  await press(page, 'Make the copy');
  const [file] = await Promise.all([page.waitForEvent('download'), page.getByRole('link', { name: 'Save it on this phone' }).click()]);
  assert.match(file.suggestedFilename(), /^ahoy-copy-\d{4}-\d\d-\d\d\.ahoy$/);
  copy = join(dir, file.suggestedFilename());
  await file.saveAs(copy);
  assert.ok(!readFileSync(copy).includes('Harbor Street'), 'anybody can read the copy');
  await press(page, 'Close');
  await page.getByText(/^Last saved on/).waitFor();

  const at = await does('new-box'), before = problems.length;
  const box = await mom.newPage();
  await up(at);
  await box.goto(at);
  await title(box, 'Your phone is ringing'); // a new box doesn't know this phone
  await does('lift');
  await title(box, 'It works!');
  await does('hang');
  await press(box, 'Next: an address');
  await press(box, 'I have a copy from my old box');
  await box.getByLabel('The copy').setInputFiles(copy);
  await box.getByLabel('Its password').fill('nine purple boats');
  await press(box, 'Use this copy');
  await title(box, 'All is well');
  await box.getByText('Reachable from everywhere').waitFor({ timeout: 30000 });
  await box.getByText('Home phone: Ready').waitFor({ timeout: 30000 });
  await box.close();
  await phoneUp();
  await tablet.locator('.home').waitFor();
  await calls();
  // Phones and people that were gone since the copy may be back, so a captain has a look.
  await page.goto(`https://${stage.name}/#helm`);
  const back = page.getByRole('heading', { name: /^Your Ahoy is back on / });
  await back.waitFor();
  await press(page, 'I’ve looked at everybody');
  await back.waitFor({ state: 'detached' });
  problems.length = before; // the phones said that their server was gone for a moment
});

test('after a restore, the same key reaches Mom through the line', needsLine, async () => {
  await page.goto(`https://${stage.name}/#helm/home`);
  await page.getByRole('button', { name: /^Manage home phone/ }).click();
  const key = page.getByRole('button', { name: 'Edit key 1 Mom Ahoy, then phone' });
  await key.waitFor();
  await key.click();
  await page.getByRole('button', { name: /^Ahoy, then phone/ }).click();
  assert.equal(await page.getByLabel('Backup number', { exact: true }).inputValue(), '+15055550142');
  assert.equal(await page.getByRole('dialog').getByRole('switch').getAttribute('aria-checked'), 'false');
  await press(page, 'Close');
  await does('lift');
  await until('the dial tone', async () => await does('hears', { hz: 350 }) > .3);
  await does('dial', { keys: '1' });
  await page.locator('.over.ringing.in').getByText('Mia', { exact: true }).waitFor();
  await does('hum', { hz: 600 });
  await page.locator('.over.ringing.in').waitFor({ state: 'detached', timeout: 22000 });
  await until('the phone line echoes the audio', async () => await does('hears', { hz: 600 }) > .8);
  assert.match(pbx.cli('dialplan show globals'), /LAST_STATUS=15055550142/);
  await does('hang');
  await pbx.idle();
  await page.goto(`https://${stage.name}/#helm/log`);
  await page.getByText(/by phone/).first().waitFor();
});

test('nothing went wrong on the way', () => assert.deepEqual(problems, []));
