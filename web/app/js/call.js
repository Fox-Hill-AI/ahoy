// One call: ringing, talking and hanging up. The sound goes straight from phone
// to phone, encrypted; the server only introduces them.
import { on, send, state, tell } from './link.js';
import * as sound from './sound.js';

// The call this phone is in, or null. phase: trying, ringing, joining, live, over.
let call = null, pc = null, stream = null, line = Promise.resolve();
export const current = () => call;

const audio = document.createElement('audio');
audio.autoplay = true;
audio.setAttribute('playsinline', '');

const changed = () => tell('call', call);
const set = x => { if (call) { Object.assign(call, x); changed(); } };

/* ---------- the microphone ---------- */

export async function openMic() {
  if (stream?.getAudioTracks().some(t => t.readyState === 'live')) return stream;
  if (!navigator.mediaDevices?.getUserMedia) throw new Error('insecure');
  stream = await navigator.mediaDevices.getUserMedia({ audio: { echoCancellation: true, noiseSuppression: true, autoGainControl: true, channelCount: 1 } });
  return stream;
}
export function closeMic() { stream?.getTracks().forEach(t => t.stop()); stream = null; }

const noMic = e => e?.message === 'insecure'
  ? 'The microphone works only when Ahoy is opened with https. Ask a grown-up.'
  : 'Ahoy can’t hear you. Ask a grown-up to turn the microphone on for this page.';

/* ---------- what a person does ---------- */

export async function dial(to, peer) {
  if (call && call.phase !== 'over') return;
  const mine = call = { out: true, phase: 'trying', peer, to, ref: Math.random().toString(36).slice(2) };
  changed();
  sound.quiet();
  try { await openMic(); } catch (e) { if (call === mine) finish({ why: 'no-mic', say: noMic(e) }); return; }
  if (call !== mine || mine.phase === 'over') { closeMic(); return; }
  if (!send({ type: 'dial', ref: mine.ref, to })) finish({ why: 'offline', say: 'This phone can’t reach its server. Check the Wi-Fi.' });
}

export async function answer() {
  const mine = call;
  if (mine?.phase !== 'ringing' || mine.out) return;
  sound.quiet(); sound.hush();
  set({ phase: 'joining' });
  try { await openMic(); } catch (e) {
    if (call !== mine) return;
    send({ type: 'hangup', call: mine.id });
    finish({ why: 'no-mic', say: noMic(e) });
    return;
  }
  if (call === mine && mine.phase === 'joining') send({ type: 'answer', call: mine.id }); else if (call !== mine) closeMic();
}

export function hangUp() {
  if (!call) return;
  if (call.phase === 'over') { clear(); return; }
  if (call.id) send({ type: 'hangup', call: call.id });
  const talked = call.phase === 'live';
  finish({ why: 'mine' });
  if (!talked) clear();
}

export function clear() { shut(); call = null; changed(); }

export function mute(on) {
  stream?.getAudioTracks().forEach(t => { t.enabled = !on; });
  set({ muted: on });
}

export function play(name) {
  if (!sound.FUN[name] || !call) return;
  sound.FUN[name].play();
  send({ type: 'sound', call: call.id, sound: name });
}

/* ---------- what the server says ---------- */

on('calling', m => {
  if (!call?.out || (m.ref && m.ref !== call.ref) || call.phase === 'over') {
    if (m.ref && m.call) send({ type: 'hangup', call: m.call }); // hung up before the server had an id for it
    return;
  }
  if (m.state === 'ringing') sound.ringback();
  set({ id: m.call, peer: m.peer || call.peer, phase: m.state === 'ringing' ? 'ringing' : call.phase, rings: m.state === 'ringing' });
});

on('refused', m => { if (call?.ref === m.ref) finish({ why: m.why, say: m.say, message: m.message, peer: m.peer || call.peer }); });
on('error', m => { if (m.ref && call?.ref === m.ref) finish({ why: 'error', say: m.say }); });

on('ring', m => {
  if (call && call.phase !== 'over') return; // the server does not ring a person who is talking
  call = { id: m.call, out: false, phase: 'ringing', peer: m.peer, over: m.for };
  sound.ring(state.phone?.look?.ring);
  send({ type: 'media', call: m.call, state: 'ringing' });
  changed();
});

on('join', m => {
  if (call?.id !== m.call) return;
  sound.quiet();
  set({ phase: 'joining', peer: m.peer || call.peer, limit: m.limit || 0, again: !!call.since });
  join(m);
});

on('signal', m => {
  if (call?.id !== m.call) return;
  const s = m.signal || {};
  line = line.then(async () => {
    if (!pc || pc.round !== (s.round || 0)) return;
    if (s.sdp) {
      await pc.setRemoteDescription({ type: s.kind, sdp: s.sdp });
      if (s.kind === 'offer') { await pc.setLocalDescription(); signal({ kind: 'answer', sdp: pc.localDescription.sdp }); }
      for (const c of pc.early.splice(0)) await pc.addIceCandidate(c).catch(() => {});
    } else if (s.ice) {
      const c = s.ice.candidate ? s.ice : undefined;
      if (pc.remoteDescription) await pc.addIceCandidate(c).catch(() => {}); else if (c) pc.early.push(c);
    }
  }).catch(e => console.warn('signal', e));
});

on('live', m => {
  if (call?.id !== m.call) return;
  set({ phase: 'live', since: call.since || Date.now(), ends: m.limit ? Date.now() + m.limit * 1000 : 0, warned: false, warning: '' });
});
on('warn', m => { if (call?.id === m.call) { sound.chime(); set({ warned: true, warning: m.say || '', ends: Date.now() + m.limit * 1000 }); } });
on('sound', m => { if (call?.id === m.call && Object.hasOwn(sound.FUN, m.sound)) sound.FUN[m.sound].play(); });
on('stop', m => {
  if (call?.id !== m.call || call.phase === 'over') return;
  const quietly = !call.out && !call.since && call.phase === 'ringing';
  if (quietly) { clear(); return; } // it stopped ringing: nothing to read
  finish({ why: m.why, say: m.say, message: m.message });
});

function finish(x) {
  shut();
  if (!call) return;
  if (x.why !== 'mine') sound.over();
  set({ phase: 'over', ...x });
}

function shut() {
  sound.quiet();
  if (pc) { pc.onconnectionstatechange = pc.onicecandidate = pc.ontrack = null; pc.close(); pc = null; }
  audio.srcObject = null;
  closeMic();
}

/* ---------- finding each other ---------- */

const signal = x => { if (call && pc) send({ type: 'signal', call: call.id, signal: { ...x, round: pc.round } }); };

function join(m) {
  if (pc) { pc.onconnectionstatechange = pc.onicecandidate = pc.ontrack = null; pc.close(); }
  const mine = pc = new RTCPeerConnection({ iceServers: m.ice || [], bundlePolicy: 'max-bundle' });
  mine.round = m.round || 0;
  mine.early = [];
  mine.onicecandidate = e => signal({ ice: e.candidate ? e.candidate.toJSON() : {} });
  mine.ontrack = e => {
    audio.srcObject = e.streams[0] || new MediaStream([e.track]);
    audio.play().catch(() => {});
  };
  mine.onconnectionstatechange = () => {
    if (mine !== pc || !call) return;
    if (mine.connectionState === 'connected') {
      send({ type: 'media', call: call.id, state: 'connected' });
      if (call.since) set({ phase: 'live', again: false }); // back after a break: the server says no second "live"
    }
    if (mine.connectionState === 'failed') send({ type: 'media', call: call.id, state: 'failed', round: mine.round });
  };
  line = line.then(async () => {
    const mic = await openMic();
    if (mine !== pc) return;
    for (const t of mic.getAudioTracks()) { t.enabled = !call.muted; mine.addTrack(t, mic); }
    if (m.offer) { await mine.setLocalDescription(); signal({ kind: 'offer', sdp: mine.localDescription.sdp }); }
  }).catch(e => { console.warn('join', e); if (mine === pc) { send({ type: 'hangup', call: call.id }); finish({ why: 'failed', say: 'The sound couldn’t connect. Try again.' }); } });
}

// path tells whether the sound goes directly or through the family's own relay.
export async function path() {
  if (!pc) return '';
  const all = [...(await pc.getStats()).values()], t = all.find(s => s.type === 'transport' && s.selectedCandidatePairId), pair = all.find(s => s.id === t?.selectedCandidatePairId) || all.find(s => s.type === 'candidate-pair' && s.nominated && s.state === 'succeeded');
  const mine = all.find(s => s.id === pair?.localCandidateId), theirs = all.find(s => s.id === pair?.remoteCandidateId);
  return pair ? (mine?.candidateType === 'relay' || theirs?.candidateType === 'relay' ? 'relay' : 'direct') : '';
}
