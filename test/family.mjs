// A small neighborhood for tests: a server, and families who use it from real
// browsers with a pretend microphone.
import { spawn } from 'node:child_process';
import { mkdtempSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { createRequire } from 'node:module';

const { chromium } = createRequire(import.meta.url)('playwright'); // also finds a global one


export const phone = { viewport: { width: 393, height: 852 }, deviceScaleFactor: 2, isMobile: true, hasTouch: true, timezoneId: 'America/New_York', permissions: ['microphone'] };

export async function start({ port = 0, args = [], bin = process.env.AHOY || './ahoy' } = {}) {
  const dir = mkdtempSync(join(tmpdir(), 'ahoy-test-'));
  const at = port || 20000 + Math.floor(Math.random() * 20000);
  const p = spawn(bin, ['serve', '--data', dir, '--listen', `127.0.0.1:${at}`, ...args], { stdio: ['ignore', 'pipe', 'pipe'] });
  let out = '';
  const link = await new Promise((ok, no) => {
    const hear = d => { out += d; const m = out.match(/#setup=(\w+)/); if (m) ok(m[1]); };
    p.stdout.on('data', hear); p.stderr.on('data', hear);
    p.on('exit', c => no(new Error(`the server stopped (${c}): ${out}`)));
    setTimeout(() => no(new Error('no setup link: ' + out)), 10000).unref();
  });
  const browser = await chromium.launch({ args: ['--use-fake-device-for-media-stream', '--use-fake-ui-for-media-stream', '--autoplay-policy=document-user-activation-required'] });
  const url = `http://localhost:${at}/`, problems = [];
  return {
    url, dir, link, problems, server: p, log: () => out, browser,
    async open(where = '', o = {}) {
      const c = await browser.newContext({ ...phone, ...o }), page = await c.newPage();
      await page.addInitScript(() => { const P = RTCPeerConnection; window.RTCPeerConnection = class extends P { constructor(...a) { super(...a); window.lastCall = this; } }; });
      page.on('pageerror', e => problems.push(`${page.who || 'page'}: ${e.message}`));
      page.on('console', m => { if (m.type() === 'error' || m.type() === 'warning') problems.push(`${page.who || 'page'}: ${m.text()}`); });
      await page.goto(url + where);
      return page;
    },
    async stop() { await browser.close(); const gone = new Promise(r => p.on('exit', r)); p.removeAllListeners('exit'); p.on('exit', () => {}); p.kill('SIGTERM'); await Promise.race([gone, new Promise(r => setTimeout(r, 1500))]); rmSync(dir, { recursive: true, force: true }); },
  };
}

export const press = (page, name) => page.getByRole('button', { name, exact: true }).click();

// setUp makes the first home, with the page as its first captain.
export async function setUp(v, name = 'Dad', home = 'Fox Hill') {
  const page = await v.open('#setup=' + v.link);
  page.who = name;
  await page.getByLabel('Your first name').fill(name);
  await page.getByLabel('What do you call your home?').fill(home);
  await press(page, 'Take the helm');
  await press(page, 'Switch on');
  return page;
}

export async function addChild(captain, name, flag) {
  await captain.goto(new URL('#helm', captain.url()).href);
  await captain.getByRole('button', { name: 'Add a child' }).click();
  await captain.getByLabel('First name').fill(name);
  if (flag) await captain.getByRole('radio', { name: flag, exact: true }).click();
  await press(captain, 'Add to this home');
  await captain.getByRole('heading', { name, level: 1 }).waitFor();
}

// pair signs a new phone in for the child whose page the captain has open.
export async function pair(v, captain, name, o) {
  const page = await v.open('', o);
  page.who = name;
  await press(page, 'This is a new phone');
  await page.locator('.sixnum[aria-label]').waitFor();
  const code = (await page.locator('.sixnum').textContent()).trim();
  await captain.getByRole('button', { name: /^(Add a phone|Set up a phone)$/ }).first().click();
  await captain.getByLabel('The six numbers on the new phone').fill(code);
  await press(captain, 'Next');
  await press(captain, 'Yes, add it');
  await press(page, 'Switch on');
  await page.locator('.home').waitFor();
  return page;
}

// link makes an invite link in the Helm, from the child's page.
export async function link(captain, kind, name) {
  await press(captain, 'Add to the crew');
  await captain.getByRole('button', { name: kind }).click();
  await captain.locator('dialog input').first().fill(name);
  await press(captain, 'Make the link');
  const url = await captain.locator('.linkbox').textContent();
  await press(captain, 'Done');
  return url.slice(url.indexOf('#'));
}

// ring picks somebody on the dial and calls.
export async function ring(page, name) {
  await page.locator('.plate').getByRole('button', { name, exact: true }).click();
  await page.locator('.home').getByRole('button', { name: 'Call', exact: true }).click();
}
export const answer = page => page.locator('.over.ringing.in').getByRole('button', { name: 'Answer' }).click();
export const hangUp = page => page.locator('.over').getByRole('button', { name: 'Hang up' }).click();
export const live = page => page.locator('.over.live').waitFor();

// hears measures what a page really receives for a while: packets, and sound in
// them. The pretend microphone beeps once a second.
export async function hears(page, ms = 2500) {
  const look = () => page.evaluate(async () => {
    for (const s of (await window.lastCall.getStats()).values()) if (s.type === 'inbound-rtp') return { packets: s.packetsReceived, lost: s.packetsLost, energy: s.totalAudioEnergy || 0 };
    return { packets: 0, lost: 0, energy: 0 };
  });
  const a = await look();
  await page.waitForTimeout(ms);
  const b = await look();
  return { packets: b.packets - a.packets, lost: b.lost, energy: b.energy - a.energy };
}
