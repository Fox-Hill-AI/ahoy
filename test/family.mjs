// A small neighborhood for tests: a server, and families who use it from real
// browsers with a pretend microphone.
import { execFileSync, spawn } from 'node:child_process';
import { copyFileSync, mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { createRequire } from 'node:module';

const { chromium } = createRequire(import.meta.url)('playwright'); // also finds a global one


// A proxy from the surroundings must not get between the phones and the server.
const direct = Object.fromEntries(Object.entries(process.env).filter(([k]) => !/_proxy$/i.test(k)));

// The tests live where it is between three and four in the afternoon right now,
// because the hours a home starts with let friends call at that time every day.
const ahead = 15 - new Date().getUTCHours(), zone = ahead > 14 ? 'Etc/GMT+9' : `Etc/GMT${ahead > 0 ? '-' : '+'}${Math.abs(ahead)}`;
export const phone = { viewport: { width: 393, height: 852 }, deviceScaleFactor: 2, isMobile: true, hasTouch: true, timezoneId: zone, permissions: ['microphone'] };

// certificate makes a certificate for ahoy.test and a home folder for a browser
// that trusts it. authority is a folder with one that something else trusts already.
function certificate(dir, authority) {
  const run = (c, ...a) => execFileSync(c, a, { cwd: dir, stdio: 'pipe' }), db = join(dir, 'home/.pki/nssdb');
  mkdirSync(db, { recursive: true });
  writeFileSync(join(dir, 'san'), 'subjectAltName=DNS:ahoy.test');
  if (authority) for (const f of ['ca.key', 'ca.pem']) copyFileSync(join(authority, f), join(dir, f));
  else run('openssl', 'req', '-x509', '-newkey', 'ec', '-pkeyopt', 'ec_paramgen_curve:P-256', '-nodes', '-keyout', 'ca.key', '-out', 'ca.pem', '-subj', '/CN=Test', '-days', '2');
  run('openssl', 'req', '-newkey', 'ec', '-pkeyopt', 'ec_paramgen_curve:P-256', '-nodes', '-keyout', 'key.pem', '-out', 'req.pem', '-subj', '/CN=ahoy.test');
  run('openssl', 'x509', '-req', '-in', 'req.pem', '-CA', 'ca.pem', '-CAkey', 'ca.key', '-out', 'cert.pem', '-days', '2', '-extfile', 'san');
  run('certutil', '-d', 'sql:' + db, '-N', '--empty-password');
  run('certutil', '-d', 'sql:' + db, '-A', '-t', 'C,,', '-n', 'test', '-i', 'ca.pem');
  return ['--cert', join(dir, 'cert.pem'), '--key', join(dir, 'key.pem')];
}

export async function start({ tls = false, authority, args = [], bin = process.env.AHOY || './ahoy' } = {}) {
  const dir = mkdtempSync(join(tmpdir(), 'ahoy-test-'));
  const at = 20000 + Math.floor(Math.random() * 20000), url = tls ? `https://ahoy.test:${at}/` : `http://localhost:${at}/`;
  if (tls) args = [...args, ...certificate(dir, authority)];
  const p = spawn(bin, ['serve', '--data', dir, '--listen', `127.0.0.1:${at}`, '--url', url, '--relay-port', at, ...args], { stdio: ['ignore', 'pipe', 'pipe'] });
  let out = '';
  const link = await new Promise((ok, no) => {
    const hear = d => { out += d; const m = out.match(/#setup=(\w+)/); if (m) ok(m[1]); };
    p.stdout.on('data', hear); p.stderr.on('data', hear);
    p.on('exit', c => no(new Error(`the server stopped (${c}): ${out}`)));
    setTimeout(() => no(new Error('no setup link: ' + out)), 10000).unref();
  });
  const browser = await chromium.launch({ args: ['--use-fake-device-for-media-stream', '--use-fake-ui-for-media-stream', '--autoplay-policy=document-user-activation-required', '--host-resolver-rules=MAP ahoy.test 127.0.0.1', '--no-proxy-server'], env: { ...direct, HOME: tls ? join(dir, 'home') : process.env.HOME } });
  const problems = [];
  return {
    url, dir, link, problems, server: p, log: () => out, browser,
    // only: 'udp' or 'tls' leaves a phone nothing but that relay.
    async open(where = '', { only, ...o } = {}) {
      const c = await browser.newContext({ ...phone, ...o }), page = await c.newPage();
      await page.addInitScript(only => {
        const P = RTCPeerConnection;
        window.RTCPeerConnection = class extends P {
          constructor(c) {
            if (only) c = { ...c, iceTransportPolicy: 'relay', iceServers: c.iceServers.map(s => ({ ...s, urls: s.urls.filter(u => u.startsWith(only === 'tls' ? 'turns:' : 'turn:')) })).filter(s => s.urls.length) };
            super(c);
            window.lastCall = this;
          }
        };
      }, only);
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
export async function setUp(v, name = 'Dad', home = 'Harbor Street', o) {
  const page = await v.open('#setup=' + v.link, o);
  page.who = name;
  await page.getByLabel('Your first name').fill(name);
  await page.getByLabel('What do you call your home?').fill(home);
  await press(page, 'Go to the Helm');
  await press(page, 'Switch on');
  return page;
}

export async function addKid(captain, name) {
  await captain.goto(new URL('#helm', captain.url()).href);
  await captain.getByRole('button', { name: 'Add a kid' }).click();
  await captain.getByLabel('First name').fill(name);
  await press(captain, 'Add to this home');
  await captain.getByRole('heading', { name, level: 1 }).waitFor();
}

// pair signs a new phone in for the kid whose page the captain has open. A kid's
// first phone asks for a flag before anything else.
export async function pair(v, captain, name, { flag, first = true, ...o } = {}) {
  const page = await v.open('', o);
  page.who = name;
  await press(page, 'Show the numbers');
  await page.locator('.sixnum[aria-label]').waitFor();
  const code = (await page.locator('.sixnum').textContent()).trim();
  await captain.getByRole('button', { name: /^(Add another phone|Set up a phone)$/ }).first().click();
  await captain.getByRole('radio', { name: 'Six numbers' }).click();
  await captain.getByLabel('The six numbers on the new phone').fill(code);
  await press(captain, 'Next');
  await press(captain, 'Yes, add it');
  await captain.locator('dialog').waitFor({ state: 'detached' }); // it closes when the phone has arrived
  if (flag) await page.getByRole('radio', { name: flag, exact: true }).click();
  await press(page, first ? 'That’s my flag' : 'Switch on');
  await page.locator('.home').waitFor();
  return page;
}

// link makes an invite link in the Helm, from the child's page.
export async function link(captain, kind, name) {
  await press(captain, 'Add somebody');
  await captain.getByRole('button', { name: kind }).click();
  await captain.locator('dialog input').first().fill(name);
  await press(captain, 'Make the link');
  const url = await captain.locator('.linkbox').textContent();
  await press(captain, 'Done');
  return url.slice(url.indexOf('#join='));
}

// met gives the last yes: it really was the friend's family who opened the link.
export async function met(captain) {
  await captain.goto(new URL('#helm', captain.url()).href);
  await press(captain, 'Yes, that’s them');
}

// ring picks somebody on the dial and calls.
export async function ring(page, name) {
  await page.locator('.dial').getByRole('button', { name, exact: true }).click();
  await page.locator('.act').getByRole('button', { name: 'Call ' + name }).click();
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

// toneShare is how much of what a page receives sits at one pitch, from 0 to 1.
export const toneShare = (page, hz) => page.evaluate(async hz => {
  const c = new AudioContext(), a = c.createAnalyser(), track = window.lastCall.getReceivers()[0].track;
  a.fftSize = 8192;
  c.createMediaStreamSource(new MediaStream([track])).connect(a);
  await new Promise(ok => setTimeout(ok, 700));
  const x = new Float32Array(a.frequencyBinCount);
  a.getFloatFrequencyData(x);
  let all = 0, near = 0;
  x.forEach((db, i) => { const p = 10 ** (db / 10), f = i * c.sampleRate / a.fftSize; if (f > 100) all += p; if (Math.abs(f - hz) < 30) near += p; });
  await c.close();
  return near / all;
}, hz);

// oldPhone runs the box software with a pretend telephone.
export function oldPhone(v, { bin = process.env.AHOY || './ahoy', id = 'bridge' } = {}) {
  const p = spawn(bin, ['bridge', '--pretend', '--server', v.url, '--data', join(v.dir, id)], { stdio: ['pipe', 'pipe', 'pipe'] });
  let out = '';
  const hear = d => { out += d; };
  p.stdout.on('data', hear); p.stderr.on('data', hear);
  const wait = ms => new Promise(ok => setTimeout(ok, ms));
  const box = {
    type: s => p.stdin.write(s + '\n'),
    log: () => out,
    // says waits for something new in what it prints.
    async says(what, ms = 10000) {
      for (const end = Date.now() + ms; Date.now() < end; await wait(20)) {
        const m = out.match(what);
        if (m) { out = out.slice(m.index + m[0].length); return m; }
      }
      throw new Error(`the old telephone never said ${what}: ${out}`);
    },
    async hear(hz) { box.type('hear ' + hz); return +(await box.says(/heard (-?\d+)%/))[1]; },
    // tone waits until a good part of what it hears is this pitch.
    async tone(hz, what) {
      let n = 0;
      for (const end = Date.now() + 12000; Date.now() < end; await wait(100)) if ((n = await box.hear(hz)) > 35 && n < 120) return;
      throw new Error(`${what}: only ${n}% is ${hz} Hz`);
    },
    // sound says whether the voice of the pretend microphone comes through.
    async sound() {
      let n = 0;
      for (const end = Date.now() + 4000; Date.now() < end; await wait(100)) { box.type('loud'); if ((n = +(await box.says(/loud (\d+)%/))[1]) > 3) return true; }
      return false;
    },
    stop: () => p.kill('SIGTERM'),
  };
  return box;
}
