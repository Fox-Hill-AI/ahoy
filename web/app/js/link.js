// The connection to the server: small requests, and one open line on which the
// server says everything that happens.
import { toast } from './ui.js';

export class Refused extends Error {
  constructor(status, body) { super(body?.say || 'That didn’t work. Please try again.'); this.status = status; this.why = body?.why || ''; }
}

export async function api(method, path, body) {
  const o = { method, headers: {}, credentials: 'same-origin' };
  if (body instanceof Blob) { o.body = body; o.headers['Content-Type'] = body.type; }
  else if (body !== undefined) { o.body = JSON.stringify(body); o.headers['Content-Type'] = 'application/json'; }
  let r;
  try { r = await fetch('api/v1/' + path, o); } catch { throw new Refused(0, { why: 'offline', say: 'This phone can’t reach its server. Check the Wi-Fi.' }); }
  const j = await r.json().catch(() => null);
  if (!r.ok) throw new Refused(r.status, j);
  return j;
}

// act runs a change for a button: it says what went wrong, and gives false then.
export async function act(work, done) {
  try {
    const r = await (typeof work === 'function' ? work() : work);
    if (done) toast(done);
    return r ?? true;
  } catch (e) {
    toast(e.message, { bad: true });
    return false;
  }
}

/* ---------- news ---------- */

const ears = {};
export const on = (what, f) => { (ears[what] ||= new Set()).add(f); return () => ears[what].delete(f); };
export const tell = (what, x) => { for (const f of [...(ears[what] || [])]) f(x); };

/* ---------- the open line ---------- */

export const state = { phone: null, helm: null, online: false, signedOut: false };
// sos is the number for help in this country.
export const sos = () => state.phone?.emergencyNumber || '911';

const tab = Array.from(crypto.getRandomValues(new Uint8Array(12)), b => b.toString(16).padStart(2, '0')).join('');
let ws, wantHelm = false, tries = 0, timer, beat, heard = 0;

export function send(m) {
  if (ws?.readyState !== WebSocket.OPEN) return false;
  ws.send(JSON.stringify(m));
  return true;
}

export function watchHelm() {
  if (wantHelm) return;
  wantHelm = true;
  send({ type: 'watch' });
}

export function connect() {
  clearTimeout(timer);
  if (ws && ws.readyState <= WebSocket.OPEN) return;
  const mine = ws = new WebSocket(new URL('api/v1/phone', location.href).href.replace(/^http/, 'ws'));
  mine.onopen = () => {
    if (mine !== ws) return;
    heard = Date.now();
    send({ type: 'hello', tab, app: 'web' });
    if (wantHelm) send({ type: 'watch' });
    clearInterval(beat);
    beat = setInterval(() => {
      if (Date.now() - heard > 40000) { mine.close(); lost(mine); } else send({ type: 'ping' });
    }, 15000);
  };
  mine.onmessage = e => {
    if (mine !== ws) return;
    heard = Date.now();
    let m;
    try { m = JSON.parse(e.data); } catch { return; }
    if (!state.online) { state.online = true; tries = 0; tell('online', true); }
    if (m.type === 'phone') { state.build ??= m.phone.build; state.phone = m.phone; tell('phone', m.phone); }
    else if (m.type === 'helm') { state.helm = m.helm; tell('helm', m.helm); }
    else if (m.type === 'unpaired') { state.signedOut = true; tell('unpaired', m); }
    else tell(m.type, m);
  };
  mine.onclose = () => lost(mine);
}

async function lost(which) {
  if (which !== ws) return;
  ws = null;
  clearInterval(beat);
  if (state.online) { state.online = false; tell('online', false); }
  if (state.signedOut) return;
  const wait = Math.min(15000, 400 * 2 ** tries++) * (.7 + Math.random() * .6);
  timer = setTimeout(async () => {
    // A closed line may also mean that this phone was removed while it was away.
    if (tries === 2 || tries % 8 === 0) {
      try { if (!(await api('GET', 'info')).signedIn) { state.signedOut = true; tell('unpaired', {}); return; } } catch { /* no network yet */ }
    }
    connect();
  }, wait);
}

// A phone that wakes up should not sit out the rest of a long wait.
const nudge = () => { if (document.visibilityState === 'visible' && !ws && !state.signedOut && state.phone) { tries = 0; connect(); } };
addEventListener('online', nudge);
document.addEventListener('visibilitychange', nudge);
