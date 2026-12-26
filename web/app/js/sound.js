// Every sound is made here, live. There are no sound files.
let ctx, out, hiss, loop;

export function unlock() {
  if (!ctx) {
    const C = window.AudioContext || window.webkitAudioContext;
    if (!C) return null;
    ctx = new C();
    out = ctx.createDynamicsCompressor();
    out.connect(ctx.destination);
    hiss = ctx.createBuffer(1, ctx.sampleRate, ctx.sampleRate);
    const d = hiss.getChannelData(0);
    for (let i = 0; i < d.length; i++) d[i] = Math.random() * 2 - 1;
  }
  if (ctx.state !== 'running') ctx.resume().catch(() => {});
  return ctx;
}
export const unlocked = () => ctx?.state === 'running';

function tone(f, at, dur, { type = 'sine', to, vib, g = .2, a = .008, hold = .1, lp } = {}) {
  const c = unlock();
  if (!c) return;
  const t = c.currentTime + at, vol = c.createGain(), q = c.createOscillator();
  q.type = type;
  q.frequency.setValueAtTime(f, t);
  if (to) q.frequency.exponentialRampToValueAtTime(to, t + dur);
  if (vib) { const v = c.createOscillator(), w = c.createGain(); v.frequency.value = vib[0]; w.gain.value = vib[1]; v.connect(w).connect(q.frequency); v.start(t); v.stop(t + dur); }
  vol.gain.setValueAtTime(0, t);
  vol.gain.linearRampToValueAtTime(g, t + a);
  vol.gain.setValueAtTime(g, t + Math.max(a + .002, dur * hold));
  vol.gain.exponentialRampToValueAtTime(.0008, t + dur);
  let n = q;
  if (lp) { n = c.createBiquadFilter(); n.type = 'lowpass'; n.frequency.value = lp; q.connect(n); }
  n.connect(vol).connect(out);
  q.start(t);
  q.stop(t + dur + .03);
}

function noise(at, dur, f, { type = 'bandpass', q = 1, g = .2 } = {}) {
  const c = unlock();
  if (!c) return;
  const t = c.currentTime + at, s = c.createBufferSource(), b = c.createBiquadFilter(), vol = c.createGain();
  s.buffer = hiss; s.loop = true;
  b.type = type; b.frequency.value = f; b.Q.value = q;
  vol.gain.setValueAtTime(g, t);
  vol.gain.exponentialRampToValueAtTime(.0008, t + dur);
  s.connect(b).connect(vol).connect(out);
  s.start(t);
  s.stop(t + dur + .02);
}

const chord = (list, dur, o) => list.forEach(f => tone(f, 0, dur, o));

// The rings a family can choose from.
export const RINGS = {
  bell: { name: 'Ship’s bell', every: 2300, play() { for (const t of [0, .24, 1, 1.24]) { tone(1174, t, .9, { g: .3 }); tone(2790, t, .4, { g: .09 }); tone(587, t, 1, { g: .13 }); } } },
  old: { name: 'Old telephone', every: 3000, play() { for (let i = 0; i < 24; i++) { tone(i % 2 ? 1320 : 1060, i * .045, .09, { type: 'triangle', g: .28 }); tone(i % 2 ? 2640 : 2120, i * .045, .05, { g: .07 }); } } },
  fog: { name: 'Foghorn', every: 2900, play() { tone(98, 0, .8, { type: 'sawtooth', g: .5, lp: 520, hold: .8, a: .06 }); tone(82, .95, 1.1, { type: 'sawtooth', g: .5, lp: 480, hold: .8, a: .06 }); } },
  box: { name: 'Music box', every: 2900, play() { [659, 784, 988, 1319, 988, 784, 880, 1175].forEach((f, i) => tone(f, i * .19, .7, { type: 'triangle', g: .24 })); } },
  jig: { name: 'Tin whistle', every: 3000, play() { [784, 880, 988, 784, 988, 1175, 988, 880, 784].forEach((f, i) => tone(f, i * .15, .17, { type: 'triangle', g: .26, hold: .7, vib: [6, 8] })); } },
  kazoo: { name: 'Kazoo parade', every: 2600, play() { [392, 392, 523, 659, 523, 659, 784].forEach((f, i) => tone(f, i * .2, .19, { type: 'sawtooth', g: .18, lp: 2100, hold: .75, vib: [28, 9] })); } },
};

// Sounds to send each other during a call. The names travel, not the sound.
export const FUN = {
  horn: { name: 'Boat horn', flag: 'ship', play() { tone(165, 0, .85, { type: 'sawtooth', g: .3, lp: 800, hold: .8, a: .04 }); tone(208, 0, .85, { type: 'sawtooth', g: .22, lp: 800, hold: .8, a: .04 }); } },
  boing: { name: 'Boing', flag: 'bolt', play() { tone(120, 0, .75, { type: 'triangle', g: .5, to: 420, vib: [17, 60] }); } },
  drum: { name: 'Drum roll', flag: 'spoons', play() { for (let i = 0; i < 20; i++) noise(i * .045, .06, 900, { q: .6, g: .12 + i * .014 }); noise(.95, .9, 6200, { type: 'highpass', g: .3 }); tone(82, .95, .3, { g: .6, to: 48 }); } },
  toot: { name: 'Toot', flag: 'ghost', play() { let t = 0; for (let i = 0; i < 17; i++) { tone(96 - i * 2 + Math.random() * 16, t, .05, { type: 'sawtooth', g: .4, lp: 640 }); t += .03 + i * .0016; } tone(66, t, .13, { type: 'sawtooth', g: .3, lp: 420, to: 130 }); } },
  quack: { name: 'Squawk', flag: 'parrot', play() { for (const t of [0, .2]) tone(520, t, .14, { type: 'sawtooth', g: .25, lp: 1500, to: 290, hold: .6 }); } },
  meow: { name: 'Meow', flag: 'cat', play() { tone(480, 0, .28, { type: 'sawtooth', g: .15, lp: 1500, to: 900, hold: .9, a: .06 }); tone(900, .26, .45, { type: 'sawtooth', g: .15, lp: 1300, to: 420, hold: .6 }); } },
  ding: { name: 'Ta-da', flag: 'crown', play() { [523, 659, 784, 1047].forEach((f, i) => tone(f, i * .09, i === 3 ? .9 : .2, { type: 'triangle', g: .22 })); } },
  clap: { name: 'Applause', flag: 'heart', play() { for (let i = 0; i < 46; i++) noise(Math.random() * 1.3, .04, 1300 + Math.random() * 900, { q: 1.4, g: .3 }); } },
};

const KEYS = { 1: [697, 1209], 2: [697, 1336], 3: [697, 1477], 4: [770, 1209], 5: [770, 1336], 6: [770, 1477], 7: [852, 1209], 8: [852, 1336], 9: [852, 1477], '*': [941, 1209], 0: [941, 1336], '#': [941, 1477] };
export const key = d => KEYS[d] && chord(KEYS[d], .16, { g: .1, hold: .8 });
export const tick = () => { noise(0, .035, 2600, { q: 3, g: .5 }); tone(190, 0, .04, { type: 'square', g: .06 }); };
export const clunk = () => { noise(0, .07, 420, { q: 1.5, g: .7 }); tone(120, 0, .09, { type: 'triangle', g: .25 }); };
// whir is a rotary dial: it turns to the finger stop, and ticks on its way back.
export const whir = (out, back, ticks) => { noise(0, out / 1000, 900, { q: .7, g: .1 }); for (let i = 0; i < ticks; i++) noise((out + back * (i + .5) / ticks) / 1000, .03, 2100, { q: 3, g: .35 }); };
export const over = () => [0, .28, .56].forEach(t => tone(480, t, .16, { g: .1, hold: .8 }));
export const chime = () => [784, 988, 1175].forEach((f, i) => tone(f, i * .14, .7, { type: 'triangle', g: .16 }));
export const beep = () => tone(880, 0, .35, { g: .2, hold: .8 });
export const supper = () => { for (let i = 0; i < 14; i++) tone(i % 2 ? 1568 : 1318, i * .11, .3, { type: 'triangle', g: .3 }); };

function repeat(f, every) { quiet(); f(); loop = setInterval(f, every); }
export const ring = name => { const r = RINGS[name] || RINGS.old; repeat(() => { r.play(); navigator.vibrate?.([400, 200, 400]); }, r.every); };
export const ringback = () => repeat(() => chord([440, 480], 1.9, { g: .06, hold: .95 }), 5000);
export function quiet() { clearInterval(loop); loop = null; navigator.vibrate?.(0); if (ctx && loop === null) hushOut(); }
// knock says during a call that somebody else needs help. It is separate from
// the rings, which end when a call begins.
let knocks;
export function knock(times) {
  clearInterval(knocks);
  if (!times) return;
  const play = () => { if (times-- > 0) { chime(); navigator.vibrate?.([200, 100, 200]); } else clearInterval(knocks); };
  play();
  knocks = setInterval(play, 4000);
}
function hushOut() { // stops what is already in the air: the next sound gets a fresh way out
  const old = out;
  out = ctx.createDynamicsCompressor();
  out.connect(ctx.destination);
  setTimeout(() => old.disconnect(), 60);
}

/* ---------- a voice ---------- */

// Only voices that live on this device are used, so a name never goes to a
// company that makes voices.
const voice = () => { try { const v = speechSynthesis.getVoices().filter(v => v.localService && v.lang.startsWith('en')); return v.find(v => v.default) || v[0]; } catch { return null; } };
try { speechSynthesis.getVoices(); } catch { /* no voice on this device */ }
export const canSpeak = () => !!voice();
export function say(text) {
  const v = voice();
  if (!v || !text) return;
  try {
    speechSynthesis.cancel();
    const u = new SpeechSynthesisUtterance(text);
    u.voice = v; u.lang = v.lang; u.rate = .95; u.pitch = 1.1;
    speechSynthesis.speak(u);
  } catch { /* no voice on this device */ }
}
export const hush = () => { try { speechSynthesis.cancel(); } catch { /* no voice */ } };

/* ---------- recording a message ---------- */

// record starts a recording. stop() gives it as a small WAV file: 16-bit mono,
// 16 kHz, which every phone, browser and box can play.
export async function record(stream) {
  const c = unlock();
  await c.audioWorklet.addModule('js/tape.js');
  const from = c.createMediaStreamSource(stream), tape = new AudioWorkletNode(c, 'tape', { numberOfOutputs: 1 }), mute = c.createGain(), pieces = [];
  mute.gain.value = 0;
  let level = 0;
  tape.port.onmessage = e => { pieces.push(e.data); let m = 0; for (const x of e.data) m = Math.max(m, Math.abs(x)); level = Math.max(m, level * .8); };
  from.connect(tape).connect(mute).connect(c.destination);
  return {
    level: () => level,
    async stop() {
      from.disconnect(); tape.disconnect(); mute.disconnect();
      const n = pieces.reduce((n, p) => n + p.length, 0);
      if (!n) return null;
      const b = c.createBuffer(1, n, c.sampleRate);
      let at = 0;
      for (const p of pieces) { b.copyToChannel(p, 0, at); at += p.length; }
      const small = new OfflineAudioContext(1, Math.ceil(n / c.sampleRate * 16000), 16000), s = small.createBufferSource();
      s.buffer = b; s.connect(small.destination); s.start();
      return wav((await small.startRendering()).getChannelData(0), 16000);
    },
  };
}

function wav(x, rate) {
  const d = new DataView(new ArrayBuffer(44 + x.length * 2)), text = (at, s) => [...s].forEach((c, i) => d.setUint8(at + i, c.charCodeAt(0)));
  text(0, 'RIFF'); d.setUint32(4, 36 + x.length * 2, true); text(8, 'WAVEfmt '); d.setUint32(16, 16, true); d.setUint16(20, 1, true); d.setUint16(22, 1, true);
  d.setUint32(24, rate, true); d.setUint32(28, rate * 2, true); d.setUint16(32, 2, true); d.setUint16(34, 16, true); text(36, 'data'); d.setUint32(40, x.length * 2, true);
  for (let i = 0; i < x.length; i++) d.setInt16(44 + i * 2, Math.max(-1, Math.min(1, x[i])) * 32767, true);
  return new Blob([d.buffer], { type: 'audio/wav' });
}
