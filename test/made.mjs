// A homemade phone for the tests: what somebody would build around a small chip, with a hum for a voice. It needs nothing
// but a WebSocket, which is the point of it. See docs/make-a-phone.md.
import { randomBytes } from 'node:crypto';

const FRAME = 160;

// mu-law, as in docs/make-a-phone.md
export function encode(s) {
  const sign = s < 0 ? 0x80 : 0;
  s = Math.min(Math.abs(s), 32635) + 132;
  const e = Math.max(0, 31 - Math.clz32(s) - 7);
  return ~(sign | e << 4 | s >> e + 3 & 15) & 255;
}
export function decode(b) {
  b = ~b & 255;
  const s = ((b & 15) << 3) + 132 << (b >> 4 & 7);
  return b & 0x80 ? 132 - s : s - 132;
}

export class Phone {
  constructor(url, { name = 'Science fair phone', kind = 'handset', keys = true, sound = 'ulaw', secret = randomBytes(16).toString('hex') } = {}) {
    Object.assign(this, { url: url.replace(/^http/, 'ws').replace(/\/$/, '') + '/api/v1/line', about: { name, kind, keys, sound }, secret, up: false, hz: 0, n: 0, heard: [], frames: 0, news: [], state: '' });
  }
  async connect() {
    const ws = this.ws = new WebSocket(this.url);
    ws.binaryType = 'arraybuffer';
    ws.onmessage = ({ data }) => {
      if (typeof data === 'string') return this.told(JSON.parse(data));
      this.frames++;
      if (this.about.sound === 'pcm') this.heard.push(...new Int16Array(data));
      else for (const b of new Uint8Array(data)) this.heard.push(decode(b));
      this.heard = this.heard.slice(-16000);
    };
    this.closed = new Promise(ok => { ws.onclose = ok; });
    await new Promise((ok, no) => { ws.onopen = ok; ws.onerror = () => no(new Error('no string')); });
    ws.onerror = null;
    this.say({ type: 'hello', secret: this.secret, ...this.about, up: this.up, app: 'test' });
    clearInterval(this.mouth);
    let sent = 0;
    const began = Date.now();
    this.mouth = setInterval(() => {
      for (; sent < (Date.now() - began) / 20; sent++) if (this.up && ws.readyState === 1) ws.send(this.frame());
    }, 10);
    return this;
  }
  frame() {
    const pcm = Int16Array.from({ length: FRAME }, () => this.hz ? 9000 * Math.sin(2 * Math.PI * this.hz * this.n++ / 8000) : 0);
    return this.about.sound === 'pcm' ? pcm : Uint8Array.from(pcm, encode);
  }
  say(m) { this.ws.send(JSON.stringify(m)); }
  told(m) {
    this.news.push(m);
    if (m.type === 'is') this.state = m.state;
    if (m.type === 'hang') this.up = false;
  }
  lift() { this.up = true; this.say({ type: 'lift' }); }
  hang() { this.up = false; this.heard = []; this.say({ type: 'hang' }); }
  key(k) { for (const key of String(k)) this.say({ type: 'key', key }); }
  // hears waits for a message.
  async hears(want, ms = 8000) {
    for (const end = Date.now() + ms; Date.now() < end; await new Promise(ok => setTimeout(ok, 20))) {
      const i = this.news.findIndex(m => Object.entries(want).every(([k, v]) => m[k] === v));
      if (i >= 0) return this.news.splice(0, i + 1).at(-1);
    }
    throw new Error(`the homemade phone never got ${JSON.stringify(want)}, but ${JSON.stringify(this.news)}`);
  }
  // share is how much of the last half second is this pitch, from 0 to 1.
  share(hz) {
    const x = this.heard.slice(-4000);
    let re = 0, im = 0, all = 0;
    x.forEach((v, i) => { const a = 2 * Math.PI * hz * i / 8000; re += v * Math.cos(a); im += v * Math.sin(a); all += v * v; });
    return all < 1e6 ? 0 : 2 * (re * re + im * im) / (all * x.length);
  }
  async tone(hz, what, ms = 8000) {
    let most = 0;
    for (const end = Date.now() + ms; Date.now() < end; await new Promise(ok => setTimeout(ok, 50))) if ((most = Math.max(most, this.share(hz))) > .35) return;
    throw new Error(`${what}: at most ${most.toFixed(2)} is ${hz} Hz`);
  }
  cut() { clearInterval(this.mouth); this.ws?.close(); }
}
