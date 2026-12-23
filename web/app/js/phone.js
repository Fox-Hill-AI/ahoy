// The phone itself: the dial, the ringing screen, the call and the messages.
import { act, api, on, state } from './link.js';
import { $, clock, clockFull, count, day, emblem, flag, flagColors, h, icon, long, mark, names, sheet, until, ask } from './ui.js';
import * as calls from './call.js';
import * as sound from './sound.js';
import { dressUp, figure, look, saveMine, shell, SKIES } from './looks.js';

let chosen = null, page = 0, typed = '';
const go = where => { location.hash = where; };

/* ---------- the sky ---------- */

function sky(me) {
  const l = look(me.look), [, bg, ink] = SKIES[l.sky] || SKIES.dusk;
  if (me.now.mode === 'bed') return { style: {}, class: 'night' };
  return bg ? { style: { '--sky': bg, '--sky-ink': ink }, class: (ink === '#2A0C18' ? 'day ' : 'deep ') + l.sky } : { style: {}, class: '' };
}

const scene = (me, cls, ...inside) => { const s = sky(me); return h('main.scr.kid', { class: `${cls} ${s.class}`, style: s.style }, ...inside); };

function top(me, back) {
  return h('header.top',
    back ? h('button.round', { 'aria-label': 'Back', onclick: () => go('') }, icon('arrow-left')) : mark(),
    h('b', back || me.you.name),
    h('time', { 'data-clock': '' }, clockFull(Date.now())),
    !back && me.you.captain && h('button.round', { 'aria-label': 'Open the Helm', onclick: () => go('helm') }, icon('steering-wheel')));
}

/* ---------- home ---------- */

function headline(me) {
  const n = me.now, can = me.crew.filter(m => m.can).map(m => m.name);
  const still = can.length ? ` ${names(can.slice(0, 3))} can still ring.` : '';
  if (n.hushed) return ['Hushed', `Until ${until(n.hushed)}.${still}`];
  if (!me.crew.length) return ['No crew yet', me.you.captain ? 'Add somebody at the helm.' : 'A grown-up can add people at the helm.'];
  if (n.mode === 'bed') return ['Good night', `This phone rests until ${n.until ? until(n.until) : 'morning'}.${still}`];
  if (n.mode === 'school') return ['School hours', `Until ${n.until ? until(n.until) : 'later'}.${still}`];
  if (n.mode === 'quiet') return ['Quiet time', `Until ${n.until ? until(n.until) : 'later'}.${still}`];
  if (n.friendMinutes === 0) return ['Who shall we ring?', `That’s all the friend time for today.${still}`];
  if (n.friendMinutes > 0 && n.friendMinutes <= 15) return ['Who shall we ring?', `${n.friendMinutes} friend minutes left today.`];
  return ['Who shall we ring?', ''];
}

const status = m => m.can ? (m.via === 'number' ? 'a phone number' : m.here ? 'ready to ring' : 'phone may be off') : m.until ? `at ${until(m.until)}` : 'not now';

export function home() {
  const me = state.phone, l = look(me.look), [title, sub] = headline(me);
  if (!me.crew.some(m => m.id === chosen)) chosen = null;
  const unheard = me.messages.filter(m => !m.heard);
  const aid = l.help === 'yes' && !me.you.grown; // grown-ups don't need to ring a grown-up
  const words = l.keypad === 'yes' || me.emergency;
  return scene(me, 'home',
    top(me),
    h('h1', title),
    sub && h('p.sub', sub),
    me.crew.length > 0 && (l.layout === 'list' ? list(me) : l.layout === 'keys' ? keys(me) : dial(me)),
    l.messages === 'yes' && news(unheard),
    h('div.rest'),
    h('div.side',
      words && h('button.pill', { onclick: () => go('keypad') }, icon('numpad'), 'Number keys'),
      !me.look?.lock && h('button.pill', { onclick: () => go('look') }, icon('paint-brush'), 'Dress up')),
    h('div.row', { class: 'n' + (1 + (l.messages === 'yes') + aid) },
      l.messages === 'yes' && h('button.big', { onclick: () => go('messages') }, icon('cassette-tape'), 'Messages', unheard.length > 0 && h('span.n', { 'aria-label': `${unheard.length} new` }, unheard.length)),
      h('button.big.call', { 'aria-disabled': String(!chosen), onclick: () => ringChosen() }, icon('phone-call-fill'), 'Call'),
      aid && h('button.big.help', { onclick: help }, icon('lifebuoy'), 'Help')),
    !me.emergency && h('p.note', 'This phone can’t call 911.'));
}

// news shows the newest message right on the front page.
function news(unheard) {
  const m = unheard.at(-1);
  return m && h('div.msg.news', h('button.play', { 'aria-label': `Play the message from ${m.from.name}`, onclick: () => play(m) }, icon(tape?.id === m.id ? 'pause-fill' : 'play-fill')),
    h('span', h('b', `${m.from.name} left you a message`), h('small', `${day(m.at)} at ${clock(m.at)}, ${long(m.seconds)}`)));
}

function help() {
  const me = state.phone;
  calls.dial({ help: true }, { name: 'A grown-up', help: true, flag: me.crew.find(m => m.grown)?.flag });
}

function choose(m) {
  const l = look(state.phone.look), again = chosen === m.id;
  sound.tick();
  chosen = m.id;
  if (l.tap === 'one' || again) { ringChosen(); return; }
  if (l.names === 'yes') sound.say(m.can ? m.name : m.say || m.name);
  redraw();
}

function ringChosen() {
  const m = state.phone.crew.find(m => m.id === chosen);
  if (!m) { const d = $('.dial,.keys,.list'); d?.classList.remove('nudge'); void d?.offsetWidth; d?.classList.add('nudge'); return; }
  sound.clunk();
  calls.dial({ contact: m.id }, { name: m.name, flag: m.flag, grown: m.grown, contact: m.id });
}

const mate = (m, inside) => h('button', {
  'aria-pressed': String(m.id === chosen), 'aria-label': m.name + (m.can ? '' : ', not now'), class: m.can ? '' : 'asleep', onclick: () => choose(m),
}, inside);

// dial puts the crew in the finger holes of an old telephone dial, from the
// upper right and around, the way the numbers ran.
function dial(me) {
  const s = shell(me.look), many = me.crew.length > 9, size = many ? 8 : 9, pages = Math.ceil(me.crew.length / size);
  page = Math.min(page, pages - 1);
  const crew = me.crew.slice(page * size, page * size + size), now = me.crew.find(m => m.id === chosen);
  const place = i => { const a = (62 + i * 40) * Math.PI / 180; return { left: `${50 + 35.6 * Math.cos(a)}%`, top: `${50 - 35.6 * Math.sin(a)}%` }; };
  const wheel = h('div.plate');
  for (let i = 0; i < 9; i++) {
    const m = crew[i];
    const b = m ? mate(m, flag(m.flag)) : many && i === 8 ? h('button.more', { 'aria-label': 'More of the crew', onclick: () => { sound.tick(); page = (page + 1) % pages; redraw(); } }, icon('dots-three')) : h('i');
    b.style.left = place(i).left; b.style.top = place(i).top;
    wheel.append(b);
  }
  wheel.append(h('div.hub', { 'aria-live': 'polite' }, now
    ? [h('b', { class: now.name.length > 9 ? 'long' : '' }, now.name), h('span', now.can ? status(now) : now.say)]
    : [h('span', 'Choose a flag')]));
  return h('div.dial', { style: { '--up': s.up / 400 } }, figure(s), wheel);
}

const keys = me => h('div.keys', me.crew.map(m => mate(m, [flag(m.flag), h('span', m.name)])));
const list = me => h('div.list', me.crew.map(m => mate(m, [flag(m.flag), h('span', h('b', m.name), h('small', m.can ? status(m) : m.say))])));

/* ---------- number keys ---------- */

export function keypad() {
  const me = state.phone, screen = h('output.digits', { 'aria-live': 'polite' }, typed || 'Dial a number');
  const show = () => { screen.textContent = typed || 'Dial a number'; screen.classList.toggle('empty', !typed); };
  screen.classList.toggle('empty', !typed);
  const press = d => { sound.key(d); typed = (typed + d).slice(0, 24); show(); };
  return scene(me, 'pad', top(me, 'Number keys'), screen,
    h('div.twelve', [...'123456789*0#'].map((d, i) => h('button', { onclick: () => press(d) }, h('b', d), h('small', ['', 'ABC', 'DEF', 'GHI', 'JKL', 'MNO', 'PQRS', 'TUV', 'WXYZ', '', '', ''][i])))),
    h('div.rest'),
    h('div.row.n3',
      h('span'),
      h('button.big.call', { onclick: () => { if (!typed) return; const d = typed; typed = ''; calls.dial({ digits: d }, me.crew[d.length === 1 ? d - 1 : -1] || { name: d, via: 'number' }); } }, icon('phone-call-fill'), 'Call'),
      h('button.big', { 'aria-label': 'Delete', onclick: () => { typed = typed.slice(0, -1); show(); } }, icon('backspace'))),
    h('p.note', me.emergency ? 'This phone can call 911.' : 'This phone can’t call 911.'));
}

/* ---------- messages ---------- */

let tape = null;
export function messages() {
  const me = state.phone, all = [...me.messages].reverse();
  return scene(me, 'tapes', top(me, 'Messages'),
    h('h1', all.length ? 'Messages' : 'No messages'),
    !all.length && h('p.sub', 'When you miss a call, somebody can leave one here.'),
    h('div.stack', all.map(m => h('div.msg', { class: m.heard ? 'old' : '' },
      h('button.play', { 'aria-label': `Play the message from ${m.from.name}`, onclick: e => play(m, e.currentTarget) }, icon(tape?.id === m.id ? 'pause-fill' : 'play-fill')),
      flag(m.from.flag),
      h('span', h('b', m.from.name), h('small', `${day(m.at)}, ${clock(m.at)}, ${long(m.seconds)}`)),
      h('button.round.bin', { 'aria-label': 'Throw this message away', onclick: async () => { if (await ask('Throw it away?', `The message from ${m.from.name} will be gone for good.`, 'Throw away', { danger: true })) { stopTape(); act(api('DELETE', 'messages/' + m.id)); } } }, icon('trash'))))));
}

function stopTape() { tape?.audio.pause(); tape = null; }
function play(m) {
  if (tape?.id === m.id) { stopTape(); redraw(); return; }
  stopTape();
  const audio = new Audio(`api/v1/messages/${m.id}/sound`);
  tape = { id: m.id, audio };
  audio.onended = () => { tape = null; if (!m.heard) act(api('POST', `messages/${m.id}/heard`)); redraw(); };
  audio.onerror = () => { tape = null; redraw(); };
  audio.play().catch(() => { tape = null; redraw(); });
  redraw();
}

/* ---------- dress up ---------- */

export function dress() {
  const me = state.phone;
  return scene(me, 'room', top(me, 'Dress up'), dressUp(me.look, saveMine, { grown: me.you.grown }));
}

/* ---------- a call ---------- */

let box, shown = '';

// callView covers everything while there is a call. It is drawn again only when
// the call reaches a new phase, so nothing jumps under a finger.
export function callView(c) {
  if (!c) { if (box) chosen = null; box?.remove(); box = null; shown = ''; return; }
  const phase = [c.phase, c.id, c.message ? 'm' : '', c.rings, c.muted, c.again].join();
  if (!box) { box = h('div.over', { role: 'dialog', 'aria-modal': 'true', 'aria-label': 'Call' }); document.body.append(box); }
  if (phase === shown) return;
  shown = phase;
  const p = c.peer || { name: '' }, f = p.help ? { p: 'heart', a: 'doubloon', b: 'rum' } : p.flag?.p ? p.flag : { p: 'key', a: 'rum', b: 'dusk' }, col = flagColors(f);
  box.style.setProperty('--fg0', col.ground);
  box.style.setProperty('--fg1', col.emblem);
  box.className = 'over ' + c.phase + (c.out ? ' out' : ' in');
  const round = (cls, name, label, onclick, x) => h('button.' + cls, { onclick, ...x }, h('i', icon(name)), label);
  let body;
  if (c.phase === 'over') body = overView(c, p);
  else if (!c.out && c.phase === 'ringing') {
    body = [h('div.who', emblem(f), h('h1', { class: p.name.length > 9 ? 'long' : '' }, p.name), h('p', p.help ? 'needs you' : c.over ? `is ringing ${c.over.name}` : 'is on the line')),
      h('div.ans', round('h', 'phone-disconnect-fill', 'Not now', calls.hangUp), round('a', 'phone-call-fill', 'Answer', calls.answer))];
  } else if (c.phase === 'live') {
    body = [h('div.who.talk', emblem(f), h('h1', { class: p.name.length > 9 ? 'long' : '' }, p.name), h('p', h('span', { 'data-count': '' }, count((Date.now() - c.since) / 1000))), h('p.left', { 'data-left': '' })),
      h('div.toys', { 'aria-label': 'Sounds you both hear' }, Object.entries(sound.FUN).map(([k, s]) => h('button', { 'aria-label': s.name, onclick: () => calls.play(k) }, emblem({ p: s.flag })))),
      h('div.ans', round('m', c.muted ? 'microphone-slash-fill' : 'microphone', c.muted ? 'They can’t hear' : 'They hear you', () => calls.mute(!c.muted), { 'aria-pressed': String(!!c.muted) }), round('h', 'phone-disconnect-fill', 'Hang up', calls.hangUp))];
  } else {
    const what = c.phase === 'joining' ? (c.again ? 'Looking for a better connection' : 'Connecting') : c.rings ? 'It’s ringing' : 'Calling';
    body = [h('div.who', emblem(f), h('h1', { class: p.name.length > 9 ? 'long' : '' }, p.name), h('p', what)),
      h('div.ans.one', round('h', 'phone-disconnect-fill', 'Hang up', calls.hangUp))];
  }
  box.replaceChildren(...[body].flat().filter(Boolean));
  if (c.phase === 'ringing' && !c.out && look(state.phone?.look).names === 'yes') setTimeout(() => { if (calls.current() === c && c.phase === 'ringing') sound.say(`${p.name} ${p.help ? 'needs you' : c.over ? 'is ringing ' + c.over.name : 'is on the line'}`); }, 1500);
  if (c.phase === 'over' && c.say) sound.say(c.say);
}

function overView(c, p) {
  const talked = c.since ? Math.round((Date.now() - c.since) / 1000) : 0;
  if (c.why === 'mine' || c.why === 'hung-up') {
    const t = setTimeout(() => { if (calls.current() === c) calls.clear(); }, 2600);
    return [h('div.who.done', h('h1', 'Bye!'), h('p', talked ? `You talked for ${long(Math.max(1, talked))}.` : `${p.name} hung up.`)), h('div.ans.one', h('button.btn.wide', { onclick: () => { clearTimeout(t); calls.clear(); } }, 'Done'))];
  }
  const again = c.out && c.to && !['not-in-crew', 'no-emergency', 'no-mic', 'waiting', 'out-off'].includes(c.why);
  return [
    h('div.who.done', h('h1', c.why === 'time-up' ? 'Time’s up' : c.why === 'no-emergency' ? 'Find a grown-up' : 'No luck'), h('p', c.say || 'That call didn’t go through.')),
    h('div.after',
      c.message > 0 && h('button.btn.wide', { onclick: () => leave(c) }, icon('cassette-tape'), 'Leave a message'),
      again && h('button.btn.wide.q', { onclick: () => { const to = c.to, peer = c.peer; calls.clear(); calls.dial(to, peer); } }, icon('phone-call'), 'Try again'),
      h('button.btn.wide.q', { onclick: calls.clear }, 'Done')),
  ];
}

// leave records a message for somebody who could not come to the phone.
async function leave(c) {
  let tape, left = c.message || 60, timer;
  const p = c.peer, meter = h('div.meter', h('i')), time = h('b', count(0));
  const done = async keep => {
    clearInterval(timer);
    const wav = await tape?.stop();
    calls.closeMic();
    if (keep && wav && await act(api('POST', 'messages', wav), 'Message left')) calls.clear();
    else if (keep) calls.clear();
    else { shown = ''; callView(c); }
  };
  box.replaceChildren(h('div.who.talk', emblem(p.flag), h('h1', { class: p.name.length > 9 ? 'long' : '' }, p.name), h('p', time), meter),
    h('div.ans', h('button.h', { onclick: () => done(false) }, h('i', icon('x')), 'Throw away'), h('button.a', { onclick: () => done(true) }, h('i', icon('check')), 'Send')));
  try {
    sound.beep();
    await new Promise(r => setTimeout(r, 450));
    tape = await sound.record(await calls.openMic());
  } catch { act(Promise.reject(new Error('Ahoy can’t hear you. Ask a grown-up to turn the microphone on.'))); shown = ''; callView(c); return; }
  const from = Date.now();
  timer = setInterval(() => {
    const s = (Date.now() - from) / 1000;
    time.textContent = count(s);
    meter.firstChild.style.width = `${Math.min(100, tape.level() * 160)}%`;
    if (s >= left) { left = Infinity; done(true); }
  }, 120);
}

setInterval(() => {
  const c = calls.current();
  for (const t of document.querySelectorAll('[data-clock]')) t.textContent = clockFull(Date.now());
  if (c?.phase !== 'live' || !box) return;
  const n = $('[data-count]', box), left = $('[data-left]', box);
  if (n) n.textContent = count((Date.now() - c.since) / 1000);
  if (left) {
    const s = c.ends ? Math.max(0, Math.round((c.ends - Date.now()) / 1000)) : 0;
    left.textContent = !c.ends || s > 300 ? '' : s > 60 ? `${Math.ceil(s / 60)} minutes left` : `${s} seconds left`;
    left.classList.toggle('soon', c.ends > 0 && s <= 60);
  }
}, 500);

/* ---------- the supper bell ---------- */

on('bell', m => {
  if (m.why === 'alert') { tellAlert(m.say); return; }
  sound.supper();
  navigator.vibrate?.([200, 100, 200]);
  const c = sheet('Ahoy!', close => [h('div.bellview', h('span.swing', icon('bell-fill')), h('p.say', m.say)), h('button.btn.wide', { onclick: close }, 'Coming!')]);
  setTimeout(c, 60000);
  if (look(state.phone?.look).names === 'yes') setTimeout(() => sound.say(m.say), 1700);
});

function tellAlert(text) {
  sound.chime();
  sheet('Look here', close => [h('p.say', text), h('button.btn.wide', { onclick: close }, 'Got it')]);
}

let redraw = () => {};
export const onRedraw = f => { redraw = f; };
