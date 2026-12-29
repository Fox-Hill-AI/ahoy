// One call at a time: ringing, talking and hanging up. The sound goes straight
// from phone to phone, encrypted; the server only introduces them.
import { on, send, state, tell } from './link.js';
import * as sound from './sound.js';

// The call this phone is in, or null. phase: trying, ringing, joining, live, over.
// More calls can ring while it goes on. They wait, and only Help shows itself.
let call = null, waits = [], pc = null, stream = null, asking = null;
export const current = () => call;
export const helps = () => waits.filter(c => c.peer.help);
export const help = () => helps()[0];
const comes = c => !!c && !c.out && c.phase === 'ringing'; // it rings here, and nobody has answered yet
export const ringsHere = () => comes(call);
// stays is a call that nobody should hang up on for another one: 911, or a
// number that the server hasn't looked at yet, because that may be 911.
export const stays = c => c.peer?.help ? c.peer.via === 'number' : !!c.to?.digits && !c.id && c.phase === 'trying';

// left are the last calls that this phone hung up on. A word that was lost with
// the connection is said again when the server is back.
let left = [];
const bye = id => { if (id) { left = [id, ...left].slice(0, 9); send({ type: 'hangup', call: id }); } };

const audio = document.createElement('audio');
audio.autoplay = true;
audio.setAttribute('playsinline', '');

const changed = () => { knock(); tell('call', call); };
const set = x => { if (call) { Object.assign(call, x); changed(); } };

// knock keeps a sound going while somebody waits for help behind another call.
// Once is enough when this call is for help too, or may be.
let knocks = '';
function knock() {
  const c = !comes(call) && help(), times = !c ? 0 : call.peer?.help || stays(call) ? 1 : Infinity, now = c ? c.id + times : '';
  if (now === knocks) return;
  knocks = now;
  sound.knock(times);
}

/* ---------- the microphone ---------- */

export async function openMic() {
  if (stream?.getAudioTracks().some(t => t.readyState === 'live')) return stream;
  if (!navigator.mediaDevices?.getUserMedia) throw new Error('insecure');
  asking ||= navigator.mediaDevices.getUserMedia({ audio: { echoCancellation: true, noiseSuppression: true, autoGainControl: true, channelCount: 1 } }).finally(() => { asking = null; });
  return stream = await asking;
}
export function closeMic() { stream?.getTracks().forEach(t => t.stop()); stream = null; }
// spareMic closes a microphone that opened too late, unless the next call needs it by now.
export const spareMic = () => { if (!call || call.phase === 'over' || comes(call)) closeMic(); };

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
  if (call !== mine || mine.phase === 'over') { spareMic(); return; }
  mine.sent = send({ type: 'dial', ref: mine.ref, to });
  if (!mine.sent) finish({ why: 'offline', say: 'This phone can’t reach its server. Check the Wi-Fi.' });
}

export async function answer() {
  const mine = call;
  if (mine?.phase !== 'ringing' || mine.out) return;
  sound.quiet(); sound.hush();
  set({ phase: 'joining' });
  try { await openMic(); } catch (e) {
    if (call !== mine) return;
    bye(mine.id);
    finish({ why: 'no-mic', say: noMic(e) });
    return;
  }
  if (call === mine && mine.phase === 'joining') send({ type: 'answer', call: mine.id }); else spareMic();
}

export function hangUp() {
  if (!call) return;
  if (call.phase === 'over') { clear(); return; }
  bye(call.id); // without an id yet, 'calling' does it
  if (call.phase === 'live') finish({ why: 'mine' }); else clear();
}

export function clear() { shut(); call = null; if (!next()) changed(); }

// takeHelp leaves this call for the Help call that waits. A call that only rings
// here is not turned away: it goes on waiting.
export function takeHelp() {
  const c = help();
  if (!c) return;
  waits = waits.filter(w => w !== c);
  if (comes(call)) waits.push(call); else bye(call.id);
  part();
  call = c;
  answer();
}

export function notNow() {
  const c = help();
  if (!c) return;
  bye(c.id);
  waits = waits.filter(w => w !== c);
  changed();
}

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
  // Hung up before the server had an id for it, or while the server was away.
  if (!call?.out || call.phase === 'over' || left.includes(m.call) || (m.ref ? m.ref !== call.ref : m.call !== call.id)) { bye(m.call); return; }
  if (m.state === 'ringing') sound.ringback();
  const switching = m.state === 'trying' && call.phase === 'ringing';
  if (switching) sound.quiet();
  set({ id: m.call, peer: m.peer || call.peer, phase: m.state === 'ringing' || switching ? m.state : call.phase, rings: m.state === 'ringing' });
});

on('refused', m => { if (call?.ref === m.ref) finish({ why: m.why, say: m.say, message: m.message, peer: m.peer || call.peer }); });
on('error', m => { if (m.ref && call?.ref === m.ref) finish({ why: 'error', say: m.say }); });

// Whoever rings first has the whole screen. Only Help goes in front of another
// call that rings, and shows itself while this person talks to somebody else.
on('ring', m => {
  const here = [call, ...waits].find(c => c?.id === m.call);
  if (here && here.phase !== 'over') { here.old = false; return; }
  if (left.includes(m.call)) return;
  const c = { id: m.call, out: false, phase: 'ringing', peer: m.peer, over: m.for };
  setTimeout(() => { if (comes(c)) stopped(c.id); }, 60000); // the server says stop after 45 seconds, if it is still there
  if (!call || call.phase === 'over') ring(c);
  else if (comes(call) && c.peer.help && !call.peer.help) { waits.push(call); ring(c); }
  else {
    waits.push(c);
    if (c.peer.help) { send({ type: 'media', call: c.id, state: 'ringing' }); changed(); }
  }
});

function ring(c) {
  call = c;
  sound.ring(state.phone?.look?.ring);
  send({ type: 'media', call: c.id, state: 'ringing' });
  changed();
}

// next rings for somebody who has waited until this call was over. After a break
// the server names those who still wait before it says that this call is over.
function next(only) {
  waits = waits.filter(w => !w.old);
  const c = help() || (!only && waits[0]);
  if (!c) return false;
  waits = waits.filter(w => w !== c);
  ring(c);
  return true;
}

// After a break the server rings again for every call that still wants this
// phone, and joins the call it was in. What this phone said meanwhile is lost.
on('online', up => {
  if (!up) return;
  for (const id of left) send({ type: 'hangup', call: id });
  const c = call, rang = [c, ...waits].filter(comes);
  for (const r of rang) r.old = true;
  if (rang.length) setTimeout(() => { for (const r of rang) if (r.old && [call, ...waits].includes(r)) stopped(r.id); }, 2000);
  if (!c || comes(c)) return;
  if (!c.id) { if (c.sent) setTimeout(() => { if (call === c && !c.id && c.phase === 'trying') finish({ why: 'lost', say: 'The connection broke. Try again.' }); }, 2000); }
  else if (!c.out && c.phase === 'joining' && stream) send({ type: 'answer', call: c.id });
  else if (c.phase !== 'over') send({ type: 'media', call: c.id, state: 'ringing' }); // it says stop if there is no such call any more
});
on('unpaired', () => { waits = []; });

// stopped takes away a call that rang and does not any more: nothing to read.
function stopped(id) {
  if (comes(call) && call.id === id) clear();
  else if (waits.some(c => c.id === id)) { waits = waits.filter(c => c.id !== id); changed(); }
}

on('join', m => {
  if (call?.out && !call.id && call.phase !== 'over' && m.ref && m.ref === call.ref) call.id = m.call; // somebody answered before this phone knew that it rang
  if (call?.id !== m.call || call.phase === 'over') { bye(m.call); return; }
  if (call.out) sound.quiet();
  set({ phase: 'joining', peer: m.peer || call.peer, limit: m.limit || 0, again: !!call.since });
  join(m);
});

on('signal', m => {
  const s = m.signal || {}, mine = pc;
  if (call?.id !== m.call || !mine || mine.round !== (s.round || 0)) return;
  mine.line = mine.line.then(async () => {
    if (mine !== pc) return;
    if (s.sdp) {
      await mine.setRemoteDescription({ type: s.kind, sdp: s.sdp });
      if (s.kind === 'offer') { await mine.setLocalDescription(); if (mine === pc) signal({ kind: 'answer', sdp: mine.localDescription.sdp }); }
      for (const c of mine.early.splice(0)) await mine.addIceCandidate(c).catch(() => {});
    } else if (s.ice) {
      const c = s.ice.candidate ? s.ice : undefined;
      if (mine.remoteDescription) await mine.addIceCandidate(c).catch(() => {}); else if (c) mine.early.push(c);
    }
  }).catch(e => { if (mine === pc) console.warn('signal', e); });
});

on('live', m => {
  if (call?.id !== m.call) return;
  set({ phase: 'live', since: call.since || Date.now(), ends: m.limit ? Date.now() + m.limit * 1000 : 0, warned: false, warning: '' });
});
on('warn', m => { if (call?.id === m.call) { sound.chime(); set({ warned: true, warning: m.say || '', ends: Date.now() + m.limit * 1000 }); } });
on('sound', m => { if (call?.id === m.call && Object.hasOwn(sound.FUN, m.sound)) sound.FUN[m.sound].play(); });
on('stop', m => {
  if (call?.id !== m.call || comes(call)) stopped(m.call);
  else if (call.phase !== 'over') finish({ why: m.why, say: m.say, message: m.message });
});

function finish(x) {
  shut();
  // Who asked for help reads first that nobody is coming, and then a friend may ring.
  if (!call || next(call.out && call.peer?.help && x.why !== 'mine')) return;
  if (x.why !== 'mine') sound.over();
  set({ phase: 'over', ...x });
}

const shut = () => { part(); closeMic(); };
function part() {
  sound.quiet();
  if (pc) { pc.onconnectionstatechange = pc.onicecandidate = pc.ontrack = null; pc.close(); pc = null; }
  audio.srcObject = null;
}

/* ---------- finding each other ---------- */

const signal = x => { if (call && pc) send({ type: 'signal', call: call.id, signal: { ...x, round: pc.round } }); };

function join(m) {
  if (pc) { pc.onconnectionstatechange = pc.onicecandidate = pc.ontrack = null; pc.close(); }
  const mine = pc = new RTCPeerConnection({ iceServers: m.ice || [], bundlePolicy: 'max-bundle' });
  mine.round = m.round || 0;
  mine.early = [];
  mine.line = Promise.resolve(); // one step after the other. A step that never ends, because the connection was closed, holds up nobody else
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
  mine.line = mine.line.then(async () => {
    const mic = await openMic();
    if (mine !== pc) { spareMic(); return; }
    for (const t of mic.getAudioTracks()) { t.enabled = !call.muted; mine.addTrack(t, mic); }
    if (m.offer) { await mine.setLocalDescription(); signal({ kind: 'offer', sdp: mine.localDescription.sdp }); }
  }).catch(e => { if (mine !== pc) return; console.warn('join', e); bye(call.id); finish({ why: 'failed', say: 'The sound couldn’t connect. Try again.' }); });
}

// path tells whether the sound goes directly or through the family's own relay.
export async function path() {
  if (!pc) return '';
  const all = [...(await pc.getStats()).values()], t = all.find(s => s.type === 'transport' && s.selectedCandidatePairId), pair = all.find(s => s.id === t?.selectedCandidatePairId) || all.find(s => s.type === 'candidate-pair' && s.nominated && s.state === 'succeeded');
  const mine = all.find(s => s.id === pair?.localCandidateId), theirs = all.find(s => s.id === pair?.remoteCandidateId);
  return pair ? (mine?.candidateType === 'relay' || theirs?.candidateType === 'relay' ? 'relay' : 'direct') : '';
}
