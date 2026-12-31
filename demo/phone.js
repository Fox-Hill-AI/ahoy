// Runs in each phone's frame before the app. The app itself is the real one: only
// what a page inside a page can't have is replaced here, which is a server, a
// microphone, and a connection to another phone.
{
const page = window.parent, waiting = {}, socks = new Set();
let n = 0;
const post = m => page.postMessage({ ahoy: true, ...m }, '*');
const request = (method, path, body) => new Promise(ok => { waiting[++n] = ok; post({ n, method, path, body }); });
addEventListener('message', e => {
  if (e.source !== page || !e.data?.ahoy) return;
  if (e.data.n) { waiting[e.data.n]?.(e.data); delete waiting[e.data.n]; }
  else if (e.data.down) for (const s of socks) s.onmessage?.({ data: JSON.stringify(e.data.down) });
});

const net = window.fetch;
window.fetch = async (at, o = {}) => {
  if (!String(at).startsWith('api/v1/')) return net(at, o);
  const r = await request(o.method || 'GET', at.slice(7), typeof o.body === 'string' ? JSON.parse(o.body) : o.body);
  return new Response(JSON.stringify(r.json ?? null), { status: r.status });
};
window.WebSocket = class {
  static OPEN = 1;
  readyState = 0;
  constructor() { socks.add(this); setTimeout(() => { this.readyState = 1; this.onopen?.(); }); }
  send(x) { post({ up: JSON.parse(x) }); }
  close() { this.readyState = 3; socks.delete(this); }
};

/* ---------- calls ---------- */

window.PretendPeer = class {
  connectionState = 'new';
  constructor() { setTimeout(() => { if (this.connectionState === 'closed') return; this.connectionState = 'connected'; this.onconnectionstatechange?.(); }, 600); }
  localDescription = { type: 'offer', sdp: '' };
  addTrack() {}
  async setLocalDescription() {}
  async setRemoteDescription() {}
  async addIceCandidate() {}
  async getStats() { return new Map(); }
  close() { this.connectionState = 'closed'; }
};

/* ---------- sound ---------- */

// A browser lets a page make sound only after somebody has touched it. Until then
// the phones stay silent, and nothing is saved up for later.
function demoMicrophone() {
  const Sound = window.AudioContext || window.webkitAudioContext;
  // Some embedded viewers have no Web Audio. Simulated calls still
  // exchange signals, and the demo never requests a real microphone.
  if (!Sound) {
    const style = document.createElement('style');
    style.textContent = '.over .toys { display: none }';
    document.head.append(style);
    return async () => ({ getAudioTracks: () => [], getTracks: () => [] });
  }
  const all = [], real = c => state.get.call(c) === 'running';
  const state = Object.getOwnPropertyDescriptor(window.BaseAudioContext?.prototype || {}, 'state') || Object.getOwnPropertyDescriptor(Sound.prototype, 'state');
  class Speaker extends Sound { constructor(...a) { super(...a); all.push(this); } get state() { return 'running'; } }
  window.AudioContext = Speaker;
  const wake = () => { for (const c of all) if (!real(c)) c.resume().catch(() => {}); };
  for (const e of ['pointerdown', 'pointerup', 'click', 'keydown']) addEventListener(e, wake, true);
  for (const Node of [window.OscillatorNode, window.AudioBufferSourceNode].filter(Boolean)) {
    const start = Node.prototype.start, stop = Node.prototype.stop;
    Node.prototype.start = function (...a) { if (this.context instanceof Speaker && !real(this.context)) { this.silent = true; return; } start.apply(this, a); };
    Node.prototype.stop = function (...a) { if (!this.silent) stop.apply(this, a); };
  }

  // The microphone hums, so that a message has something in it.
  return async () => {
    const c = all[0] || new Speaker(), out = c.createMediaStreamDestination(), vol = c.createGain(), voice = c.createOscillator();
    await c.resume().catch(() => {});
    vol.gain.value = 0;
    voice.connect(vol).connect(out);
    [392, 440, 523, 440, 392, 330, 392, 523, 587, 523, 440, 392].concat([330, 294, 330, 392, 440, 392, 330, 294, 262, 294, 330, 262]).forEach((f, i) => {
      const t = c.currentTime + i * .4;
      voice.frequency.setValueAtTime(f / 1.5, t);
      vol.gain.setValueAtTime(0, t); vol.gain.linearRampToValueAtTime(.4, t + .06); vol.gain.linearRampToValueAtTime(0, t + .36);
    });
    voice.start();
    return out.stream;
  };
}
Object.defineProperty(navigator, 'mediaDevices', { configurable: true, value: { getUserMedia: demoMicrophone() } });

// Messages come from the page around, not from the net.
const Real = window.Audio;
window.Audio = function (src) {
  if (!src?.startsWith('api/v1/')) return new Real(src);
  const a = new Real(), ready = request('GET', src.slice(7)).then(r => { if (r.blob) a.src = URL.createObjectURL(r.blob); else throw new Error('gone'); });
  a.play = async () => { await ready; return Real.prototype.play ? Real.prototype.play.call(a) : HTMLMediaElement.prototype.play.call(a); };
  return a;
};

/* ---------- small things ---------- */

// Each phone remembers its own things, as long as the page is open.
const kept = {};
Object.defineProperty(window, 'localStorage', { configurable: true, value: { getItem: k => kept[k] ?? null, setItem: (k, v) => { kept[k] = String(v); }, removeItem: k => { delete kept[k]; } } });
Object.defineProperty(navigator, 'share', { configurable: true, value: undefined });
Object.defineProperty(navigator, 'vibrate', { configurable: true, value: undefined });
Object.defineProperty(navigator, 'serviceWorker', { configurable: true, value: { register: async () => ({}), addEventListener() {} } });
if (window.name === 'dad') location.hash = 'helm';
}
