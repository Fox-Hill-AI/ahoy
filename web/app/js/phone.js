// The phone itself: the crew on a dial, calls and messages, your own page, and
// the screen that a call fills.
import { act, api, on, sos, state } from './link.js';
import { $, ask, busy, callColors, clock, clockFull, count, day, emblem, field, flag, flagMaker, freeSheets, h, holdSheets, icon, long, minutesNow, names, pick, screenOf, sheet, spell, svg, telephone, toast, toggle, until, waveOf } from './ui.js';
import * as calls from './call.js';
import * as sound from './sound.js';
import { ground, look, lookForm, saveMine } from './looks.js';
import { awake, notificationSetting, setAwake } from './wake.js';

let chosen = null, page = 0, typed = '', turning = false;
const go = where => { made = null; making = false; location.hash = where; };
const still = matchMedia('(prefers-reduced-motion: reduce)');

/* ---------- the frame ---------- */

// calls911 says whether 911 works from this phone at this moment.
const calls911 = me => me.emergency && !me.emergencyDown;

const unheard = me => me.messages.filter(m => !m.heard);
const missed = me => me.calls.filter(c => !c.out && !c.seconds && c.peer.contact && c.why !== 'declined' && +new Date(c.at) > +(localStorage.getItem('seen') || 0));

function scene(me, at, cls, ...inside) {
  const g = ground(me.look), l = look(me.look), news = unheard(me).length + missed(me).length;
  const tabs = [['', 'users', 'Crew'], l.messages === 'yes' && ['calls', 'clock', 'Calls'], (l.keypad === 'yes' || me.emergency) && ['keypad', 'numpad', 'Keys'], ['you', 'flag', 'You']].filter(Boolean);
  return h('main.scr.kid', { class: `${cls} ${g.dark ? 'deep' : 'day'} ${look(me.look).ground}`, style: { '--sky': g.color } },
    h('header.top',
      h('button.me', { 'data-focus': 'you', onclick: () => go('you') }, flag(me.you.flag), h('span', h('b', me.you.name), h('small', hours(me))), h('span.unseen', 'Your flag and settings')),
      h('time', { 'data-clock': '' }, clockFull(Date.now())),
      me.you.captain && h('button.round', { 'aria-label': 'Open the Helm', onclick: () => go('helm') }, icon('steering-wheel'))),
    inside,
    h('nav.tabs', { 'aria-label': 'Phone' }, tabs.map(([to, i, name]) => h('button', { 'aria-current': to === at ? 'page' : null, onclick: () => go(to) }, icon(to === at ? i + '-fill' : i), name, to === 'calls' && news > 0 && h('span.n', { 'aria-label': `${news} new` }, news)))));
}

// hours says in a few words what the house rules are doing right now.
function hours(me) {
  const n = me.now, to = n.until ? ` until ${until(n.until)}` : '';
  if (n.open) return `Open until ${until(n.open)}`;
  if (n.hushed) return `${n.friends ? 'Friends hushed' : 'Hushed'} until ${until(n.hushed)}`;
  if (n.rest) return `Quiet until ${until(n.rest)}`;
  if (n.mode === 'open') return n.until ? 'Open' + to : me.home;
  return ({ bed: 'Night', school: 'School hours', quiet: 'Quiet time' }[n.mode] || '') + to;
}

/* ---------- the crew ---------- */

const AROUND = 'Who’s around?';
function headline(me) {
  const n = me.now, can = me.crew.filter(m => m.can), here = can.filter(m => m.here).map(m => m.name), kid = !me.you.grown;
  const through = can.length ? `You can still call ${names(can.slice(0, 3).map(m => m.name))}.` : 'Help still works.';
  if (!me.crew.length) return ['No crew yet', kid ? 'Ask for somebody you’d like to call. A captain has to say yes.' : me.you.captain ? 'Add somebody at the Helm.' : ''];
  if (n.hushed && !n.open) return ['Hushed', through];
  if (n.rest) return ['Quiet, please', `Your phone doesn’t ring until ${until(n.rest)}. You can still call.`];
  if (n.open) return [AROUND, `Your whole crew can call until ${until(n.open)}.`];
  if (n.mode === 'bed') return ['Good night', through];
  if (n.mode === 'school') return ['School hours', through];
  if (n.mode === 'quiet') return ['Quiet time', through];
  if (n.friendMinutes === 0) return ['Time’s up today', `That was all your time with friends. ${through}`];
  const left = n.friendMinutes > 0 && n.friendMinutes <= 15 ? ` You have ${n.friendMinutes} friend minutes left.` : '';
  const byPhone = can.filter(m => m.backup || m.via === 'number');
  if (!here.length && byPhone.length) return [AROUND, `You can try ${names(byPhone.slice(0, 3).map(m => m.name))} by phone.` + left];
  if (!here.length) return [AROUND, 'Nobody else is here yet. You can still try calling.' + left];
  return [AROUND, (here.length > 3 ? `${names([...here.slice(0, 3), `${here.length - 3} more`])} are.` : `${names(here)} ${here.length > 1 ? 'are' : 'is'}.`) + left];
}

const status = m => m.break ? 'you’re taking a break' : m.why === 'waiting' ? 'their family has to say yes' : m.can ? (m.via === 'number' ? 'phone number' : m.here ? 'around now' : m.backup ? 'can try by phone' : 'away from Ahoy') : m.until ? `from ${until(m.until)}` : 'not right now';

export function home() {
  const me = state.phone, l = look(me.look), [title, sub] = headline(me);
  if (!me.crew.some(m => m.id === chosen)) chosen = null;
  const now = me.crew.find(m => m.id === chosen), aid = l.help === 'yes' && !me.you.grown; // grown-ups don't need to call a grown-up
  return scene(me, '', 'home',
    h('h1', title), sub && h('p.sub', { class: title === AROUND ? 'names' : '' }, sub),
    me.crew.length > 0 && (l.layout === 'list' ? list(me) : l.layout === 'keys' ? keys(me) : dial(me)),
    !me.crew.length && !me.you.grown && h('div.askrow', askButton(me)),
    deaf && micCard(), phoneless(me), l.messages === 'yes' && news(me),
    h('div.rest'),
    h('div.actions',
      h('div.act',
        me.crew.length > 0 && (now && mayAsk(me, now.why, now.can)
          ? h('button.go.wish', { onclick: e => busy(e.currentTarget, () => askNow(now.name)) }, icon('hand-waving'), h('span', `Ask to call ${now.name}`))
          : h('button.go', { 'aria-disabled': String(!now), onclick: ringChosen }, icon('phone-call-fill'), h('span', now ? `Call ${now.name}` : l.tap === 'one' ? 'Tap a flag' : 'Call'))),
        aid && h('button.go.help', { onclick: help }, icon('lifebuoy'), 'Help')),
      !calls911(me) && h('p.note', me.you.grown ? `Ahoy can’t call ${sos()}. Use your phone’s own dialer.` : `This phone can’t call ${sos()}.`)));
}

// A closed phone is no dead end: a kid can ask the captains to open it.
const mayAsk = (me, why, can) => !me.you.grown && !can && ['hours', 'hushed', 'minutes'].includes(why);
const asked = me => me.asks.some(a => a.kind === 'time');
const askNow = name => asked(state.phone) ? toast('You already asked. A grown-up sees it') : act(api('POST', 'me/asks', { kind: 'time', name }), 'You asked. A grown-up sees it now');

// phoneless reminds a captain that somebody can't be reached at all yet.
function phoneless(me) {
  const p = me.you.captain && state.helm?.people.find(p => !p.grown && !p.devices.length);
  return p && h('button.missed', { onclick: () => go('helm/p/' + p.id) }, flag(p.flag), h('span', h('b', `${p.name} has no phone yet`), h('small', 'Set one up at the Helm')), icon('caret-right'));
}

/* ---------- the microphone ---------- */

let deaf = '';
// tryMic asks for the microphone before the first call, when there is time.
export async function tryMic() {
  try { await calls.openMic(); if (!calls.current()) calls.closeMic(); deaf = ''; } catch (e) { deaf = e?.message === 'insecure' ? 'insecure' : 'no'; }
  redraw();
}
const micCard = () => h('section.card.ask.mic', h('h3', 'Nobody can hear you yet'), h('p', deaf === 'insecure' ? 'The microphone works only when Ahoy is opened with https. A grown-up can fix that.' : 'This browser keeps the microphone off for Ahoy. Turn it on, or allow it in the browser’s settings for this page.'),
  deaf !== 'insecure' && h('button.btn', { onclick: e => busy(e.currentTarget, tryMic) }, icon('microphone'), 'Turn it on'));

// news shows what is new right under the dial: a message, or a call you missed.
function news(me) {
  const m = unheard(me)[0], c = missed(me)[0];
  if (m && !(c && new Date(c.at) > new Date(m.at))) return strip(m);
  const mate = c && me.crew.find(m => m.id === c.peer.contact);
  return mate && h('div.missed', flag(mate.flag), h('span', h('b', `You missed ${mate.name}`), h('small', when(c.at))), h('button.round.call', { 'aria-label': `Call ${mate.name} back`, onclick: () => call(mate) }, icon('phone-call-fill')));
}

const help = () => { const me = state.phone; calls.dial({ help: true }, { name: 'A grown-up', help: true, flag: me.crew.find(m => m.grown)?.flag }); };
const call = m => { sound.clunk(); calls.dial({ contact: m.id }, { name: m.name, flag: m.flag, grown: m.grown, contact: m.id, via: m.via }); };

function choose(m) {
  const l = look(state.phone.look), again = chosen === m.id;
  sound.tick();
  chosen = m.id;
  redraw();
  if (l.tap === 'one' || again) { ringChosen(); return; }
  if (l.names === 'yes') sound.say(m.can ? m.name : m.say || m.name);
}

async function ringChosen() {
  const m = state.phone.crew.find(m => m.id === chosen);
  if (turning) return;
  if (!m) { const d = $('.dial,.keys,.list'); d?.classList.remove('nudge'); void d?.offsetWidth; d?.classList.add('nudge'); return; }
  const wheel = $('.wheel');
  if (wheel && !still.matches) {
    turning = true;
    const far = AT(+wheel.dataset.at) - STOP, out = 160 + far * .9, back = 160 + far * 1.1;
    sound.whir(out, back, +wheel.dataset.at + 1);
    wheel.animate([{ rotate: '0deg', easing: 'ease-out' }, { rotate: `${far}deg`, offset: out / (out + back), easing: 'linear' }, { rotate: '0deg' }], out + back);
    await new Promise(ok => setTimeout(ok, out + back));
    turning = false;
  }
  call(m);
}

// Only the dial needs a label. In a grid or list, read the visible name and status.
const mate = (m, inside) => h('button', {
  'data-focus': m.id, 'aria-pressed': String(m.id === chosen),
  'aria-label': inside ? null : m.name + (m.can ? '' : ', not now'),
  class: (m.can ? '' : 'asleep') + (m.can && m.here ? ' here' : ''), onclick: () => choose(m),
}, inside || flag(m.flag));

// The dial is an old rotary one. The flags lie still under a wheel with nine
// holes. They run around from the upper right, the way the numbers did, and stop
// short of the finger stop.
const AT = i => 58 + i * 33.5, STOP = -14; // degrees, counted like on a compass turned left
const spot = (i, r) => [50 + r * Math.cos(AT(i) * Math.PI / 180), 50 - r * Math.sin(AT(i) * Math.PI / 180)];
const ring = (x, y, r) => `M${x - r} ${y}a${r} ${r} 0 1 0 ${2 * r} 0a${r} ${r} 0 1 0 ${-2 * r} 0Z`;

function dial(me) {
  const many = me.crew.length > 9, size = many ? 8 : 9, pages = Math.ceil(me.crew.length / size);
  page = Math.min(page, pages - 1);
  const crew = me.crew.slice(page * size, page * size + size), at = crew.findIndex(m => m.id === chosen), now = me.crew.find(m => m.id === chosen);
  const put = (i, el) => { const [x, y] = spot(i, 37.4); el.style.left = x + '%'; el.style.top = y + '%'; return el; };
  const wheel = svg('svg', { class: 'wheel', viewBox: '0 0 100 100', 'aria-hidden': 'true', 'data-at': at },
    svg('path', { class: 'plate', 'fill-rule': 'evenodd', d: ring(50, 50, 50) + [...Array(9)].map((_, i) => ring(...spot(i, 37.4), 9.7)).join('') }),
    at >= 0 && svg('circle', { class: 'picked', cx: spot(at, 37.4)[0], cy: spot(at, 37.4)[1], r: 10.6 }));
  return h('div.dial',
    h('div.under', [...Array(9)].map((_, i) => crew[i] ? put(i, mate(crew[i]))
      : many && i === 8 ? put(i, h('button.more', { 'aria-label': 'More of the crew', onclick: () => { sound.tick(); page = (page + 1) % pages; redraw(); } }, icon('dots-three'))) : null)),
    wheel,
    h('div.tags', { 'aria-hidden': 'true' }, crew.map((m, i) => put(i, h('span', { class: m.can ? '' : 'off' }, m.name)))),
    crew.map((m, i) => m.can && m.here && h('i.on', { style: { left: spot(i, 46.6)[0] + '%', top: spot(i, 46.6)[1] + '%' } })),
    h('i.stop'),
    h('div.hub', { 'aria-live': 'polite' }, now ? [h('b', { class: now.name.length > 9 ? 'long' : '' }, now.name), h('span', status(now))] : h('span', 'Pick a flag')));
}

const keys = me => h('div.keys', me.crew.map(m => mate(m, [flag(m.flag), h('span', m.name), h('small', status(m))])));
const list = me => h('div.list', me.crew.map(m => mate(m, [flag(m.flag), h('span', h('b', m.name), h('small', status(m)))])));

/* ---------- number keys ---------- */

export function keypad() {
  const me = state.phone, screen = h('output.digits', { 'aria-live': 'polite' });
  const show = () => { screen.textContent = typed || 'Dial a number'; screen.classList.toggle('empty', !typed); };
  const press = d => { sound.key(d); typed = (typed + d).slice(0, 24); show(); };
  show();
  return scene(me, 'keypad', 'pad', screen,
    h('div.twelve', [...'123456789*0#'].map((d, i) => h('button', { onclick: () => press(d) }, h('b', d), h('small', ['', 'ABC', 'DEF', 'GHI', 'JKL', 'MNO', 'PQRS', 'TUV', 'WXYZ', '', '', ''][i])))),
    h('div.act',
      h('button.go', { onclick: () => { if (!typed) return; const d = typed; typed = ''; calls.dial({ digits: d }, me.crew[d.length === 1 ? d - 1 : -1] || { name: d, via: 'number' }); } }, icon('phone-call-fill'), 'Call'),
      h('button.go.quiet', { 'aria-label': 'Delete', onclick: () => { typed = typed.slice(0, -1); show(); } }, icon('backspace'))),
    h('p.note', calls911(me) ? `This phone can call ${sos()}.` : `This phone can’t call ${sos()}${me.emergency ? ' right now. Find a grown-up or another phone' : ''}.`));
}

/* ---------- calls and messages ---------- */

const when = d => day(d) === 'Today' ? clock(d) : `${day(d)}, ${clock(d)}`;
const LOST = { break: 'Taking a break', 'no-answer': 'No answer', busy: 'Was on another call', offline: 'Their phone was off', declined: 'Couldn’t talk', 'their-hours': 'Their phone was resting', hours: 'Outside the hours', hushed: 'Hushed', minutes: 'No friend time left', 'hung-up': 'You hung up' };
const CAME = { rest: 'Called while you wanted quiet', break: 'Called during your break from them', hours: 'Called while your phone was resting', hushed: 'Called while your phone was hushed', minutes: 'Called after your friend time was used up', declined: 'You couldn’t talk', 'answered-elsewhere': 'Answered on another phone' };
const what = c => c.seconds ? `${c.out ? 'You called' : 'Called you'}, ${long(c.seconds)}` : c.out ? LOST[c.why] || 'Didn’t go through' : CAME[c.why] || 'Missed call';

let tape = null;
export function callsPage() {
  const me = state.phone, from = +(localStorage.getItem('seen') || 0);
  localStorage.setItem('seen', Date.now());
  return scene(me, 'calls', 'tapes',
    h('h1', 'Calls'),
    !me.messages.length && !me.calls.length && h('p.sub', 'Nothing yet. Calls and messages show up here.'),
    me.messages.length > 0 && [h('h2.small', 'Messages'), h('div.stack', me.messages.map(m => strip(m, { bin: true })))],
    me.calls.length > 0 && [h('h2.small', 'Recent'), h('div.recent', me.calls.map(c => {
      const mate = me.crew.find(m => m.id === c.peer.contact), lost = !c.out && !c.seconds && !CAME[c.why];
      return h('div.call', { class: lost ? 'lost' + (+new Date(c.at) > from ? ' new' : '') : '' }, flag(c.peer.flag), h('span', h('b', c.peer.name), h('small', h('em', what(c)), c.peer.via === 'number' && ' · by phone', ` · ${when(c.at)}`)),
        mate && h('button.round.call', { 'aria-label': `Call ${mate.name}`, onclick: () => call(mate) }, icon('phone-call')));
    }))]);
}

// strip is a message, like a piece of tape: play, the picture of its sound, who.
// At the Helm nobody marks it as heard.
export function strip(m, { bin, mark = true } = {}) {
  const on = tape?.id === m.id;
  return h('div.msg', { class: m.heard ? 'old' : '' },
    h('button.play', { 'aria-label': `Play the message from ${m.from.name}`, onclick: () => play(m, mark) }, icon(on ? 'pause-fill' : 'play-fill')),
    h('div.tape', h('span', h('b', m.from.name), h('small', `${when(m.at)}`)), h('div', { 'data-wave': m.id }, waveOf(m.wave, on ? tape.audio.currentTime / m.seconds : 0)), h('small', m.listened && mark ? `${m.listened} listened` : count(m.seconds))),
    bin && h('button.round.bin', { 'aria-label': 'Delete this message', onclick: async () => { if (await ask('Delete it?', `The message from ${m.from.name} will be gone for good.`, 'Delete', { danger: true })) { stopTape(); act(api('DELETE', 'messages/' + m.id)); } } }, icon('trash')));
}

function stopTape() { tape?.audio.pause(); tape = null; }
function play(m, mark) {
  if (tape?.id === m.id) { stopTape(); redraw(); return; }
  stopTape();
  const audio = new Audio(`api/v1/messages/${m.id}/sound`);
  tape = { id: m.id, audio };
  audio.ontimeupdate = () => { if (tape?.audio === audio) $(`[data-wave="${m.id}"]`)?.replaceChildren(waveOf(m.wave, audio.currentTime / (audio.duration || m.seconds))); };
  audio.onended = () => { tape = null; if (mark && !m.heard) act(api('POST', `messages/${m.id}/heard`)); redraw(); };
  audio.onerror = () => { tape = null; redraw(); };
  audio.play().catch(() => { tape = null; redraw(); });
  redraw();
}

/* ---------- you ---------- */

let made = null; // a flag that is not saved yet
let making = false;
const WHO = { crew: 'Your whole crew can call', grown: 'Only grown-ups can call', none: 'Only the people who can always call' };

export function you() {
  const me = state.phone, locked = !!me.look?.lock, n = me.now;
  const done = () => { made = null; making = false; redraw(); };
  const save = async e => { if (!made || await busy(e.currentTarget, () => act(api('PUT', 'me/flag', made), 'You fly a new flag'))) done(); };
  if (making && !locked) return scene(me, 'you', 'mine',
    h('h1', 'Your flag'),
    flagMaker(made || me.you.flag, f => { made = f; }, { name: () => me.you.name, taken: me.crew.map(m => m.flag.p) }),
    h('div.pair', h('button.btn', { onclick: save }, 'Fly this flag'), h('button.btn.q', { onclick: done }, 'Leave it')));
  const card = (title, ...x) => h('section.card', h('h3', title), x);
  return scene(me, 'you', 'mine',
    h('h1', 'Your phone'),
    h('section.card.flagcard', flag(me.you.flag), h('span', h('h3', 'Your flag'), h('p', locked ? 'A grown-up has locked the flag and the look.' : 'It fills your friend’s screen when you call.')),
      !locked && h('button.btn.q', { onclick: () => { making = true; redraw(); scrollTo(0, 0); } }, 'Change')),
    me.number && card('Your phone number', h('p.number', telephone(me.number)), h('p', me.you.grown ? 'Check incoming numbers in the Helm. Emergency callbacks can ring from an unknown number.' : 'Ask a grown-up who can call you at this number.')),
    !me.you.grown && card('Today',
      h('p', n.hushed && !n.open ? `${hours(me)}. Then the usual hours count.` : `${hours(me) === me.home ? '' : hours(me) + '. '}${n.open ? 'Your whole crew can call' : WHO[n.who] || ''}.`),
      plan(me.today),
      n.friendMinutes >= 0 && [h('div.fuel', { 'aria-hidden': 'true' }, h('i', { style: { width: `${100 * n.friendMinutes / (n.ofMinutes || 1)}%` } })), h('p', h('b', `${n.friendMinutes} of ${n.ofMinutes} minutes`), ' with friends left. Family and grown-ups never use them up.')]),
    !me.you.grown && card('Ask a grown-up',
      h('p', `${me.captains?.length ? names(me.captains) : 'A grown-up'} ${me.captains?.length > 1 ? 'see' : 'sees'} it at the Helm. That’s where they steer your phone.`),
      h('div.pair', askButton(me, 'Somebody new'), h('button.btn.q', { onclick: () => wish(me) }, icon('hand-waving'), 'Something else')),
      me.asks.length > 0 && h('div.items', me.asks.map(a => h('div.item', h('span', h('b', a.kind === 'time' ? (a.name ? `To call ${a.name} now` : 'More time today') : a.name), h('small', 'Waiting for an answer')), h('button.round', { 'aria-label': 'Take it back', onclick: () => act(api('DELETE', 'me/asks/' + a.id)) }, icon('x')))))),
    !me.you.grown && card('Quiet for you', h('p', 'Your phone, your peace. You decide this yourself.'),
      toggle('Don’t ring me for an hour', !!n.rest, v => act(api('POST', 'me/rest', { minutes: v ? 60 : 0 })), n.rest ? `Quiet until ${until(n.rest)}` : me.captains?.length ? `${names(me.captains)} can still ring you` : ''),
      me.crew.some(m => !m.boss) && h('button.btn.q.wide', { onclick: () => breaks(me) }, icon('bell-slash'), 'Take a break from somebody')),
    !locked && lookForm(me.look, l => { saveMine(l); redraw(); }),
    device(me),
    h('section.card.how', h('h3', 'How it works'), h('ul.facts',
      h('li', icon('phone-call'), 'Ahoy scrambles your voice between two Ahoy phones. When the screen says “by phone,” a phone company carries part of the call. When your friend has a phone that somebody made, your voice goes through the computer Ahoy runs on.'),
      !me.you.grown && h('li', icon('eye'), `The grown-ups at the Helm can see who you call, when, and for how long. They can’t listen in from the Helm.${me.you.private ? ' Only you can play your messages.' : ' They can play messages people leave you, and you see when they did.'}`),
      h('li', icon('house'), 'Ahoy isn’t at some big company. It’s one small program on a computer in a family’s home, and anybody can read how it’s made.'),
      h('li', icon('info'), `Ahoy ${me.server}`))));
}

// device is about this browser: what wakes it, and what keeps it open.
function device(me) {
  return h('section.card', h('h3', 'This device'),
    notificationSetting('Tell me when Ahoy is closed', 'A notification for calls and messages. It doesn’t ring like a phone.'),
    toggle('Keep the screen on', awake(), v => setAwake(v), 'While Ahoy is open'),
    !me.you.grown && h('p', 'It rings best when Ahoy stays open and the device stays plugged in. To keep it on Ahoy: on Android, use “Pin app”. On an iPad or iPhone, use “Guided Access”.'));
}

function breaks(me) {
  sheet('Take a break', () => [h('p', 'They can’t call you, and you can’t call them, until you switch it back. They aren’t told. Your phone just seems to be resting.'),
    h('div', me.crew.filter(m => !m.boss).map(m => toggle(m.name, !!m.break, v => act(api('PATCH', 'me/crew/' + m.id, { break: v }), v ? `You’re taking a break from ${m.name}` : `You and ${m.name} can call again`)))),
    h('p.fine', 'Did somebody say something that felt wrong? Tell a grown-up you trust. You did nothing wrong.')]);
}

function wish(me) {
  const text = h('input', { type: 'text', maxlength: 120, required: true, autocomplete: 'off' });
  const send = (x, close, b) => busy(b, () => act(api('POST', 'me/asks', x), 'You asked. A grown-up sees it now')).then(r => r && close());
  sheet('Ask for something', close => [
    !asked(me) && h('button.btn.q.wide', { onclick: e => send({ kind: 'time' }, close, e.currentTarget) }, icon('clock-countdown'), 'More time today'),
    h('form', { onsubmit: e => { e.preventDefault(); send({ kind: 'other', name: text.value }, close, e.submitter); } }, field('Or in your own words', text, 'Like: can I stay up later on Friday?'), h('button.btn.wide', { type: 'submit' }, 'Ask'))]);
}

const askButton = (me, label = 'Ask for somebody') => h('button.btn', { class: me.crew.length ? 'q' : '', onclick: () => {
  const name = h('input', { type: 'text', maxlength: 30, required: true, autocomplete: 'off' });
  let kind = 'friend';
  sheet('Somebody new', close => h('form', { onsubmit: async e => { e.preventDefault(); if (await busy(e.submitter, () => act(api('POST', 'me/asks', { kind, name: name.value }), 'You asked. A grown-up sees it now'))) close(); } },
    pick('Who is it', [['friend', 'A friend'], ['grown', 'A grown-up']], kind, v => { kind = v; }), field('Who would you like to call?', name),
    h('p.fine', 'If your grown-ups say yes, they send a link. A friend’s family has to say yes too.'), h('button.btn.wide', { type: 'submit' }, 'Ask')));
} }, icon('user-plus'), label);

// plan draws the hours of today, with a line for now.
function plan(slots) {
  const left = m => `${m / 14.4}%`;
  return [h('div.daybar', { 'aria-hidden': 'true' }, slots.map((s, i) => h('i', { class: s.who, style: { left: left(s.start), width: left((slots[i + 1]?.start ?? 1440) - s.start) } })), h('u', { style: { left: left(minutesNow()) } })),
    h('div.hrs', { 'aria-hidden': 'true' }, h('span', 'midnight'), h('span', 'noon'), h('span', 'midnight')),
    h('p.unseen', slots.map(s => `From ${spell(s.start)}: ${WHO[s.who]}.`).join(' '))];
}

/* ---------- a call ---------- */

const SETTLE = 600; // how long a new call's buttons do nothing, in milliseconds
const HELP = { p: 'heart', a: 'doubloon', b: 'rum' };
let box, shown = '', drawn, settling = false, settled, banner = {}, said;

// callView covers everything while there is a call. It is drawn again only when
// the call reaches a new phase, so nothing jumps under a finger.
export function callView(c) {
  if (!c) {
    if (box) { chosen = null; box.remove(); $('#app').inert = false; freeSheets(); }
    box = null; shown = ''; banner = {}; return;
  }
  const wants = calls.help(), phase = [c.phase, c.id, c.peer?.via, c.message ? 'm' : '', c.rings, c.muted, c.again, c.warning, calls.helps().map(w => w.id)].join();
  if (!box) {
    // A keyboard or screen reader should reach the call, never the keys behind it.
    box = h('div.over', { role: 'dialog', 'aria-modal': 'true', 'aria-label': 'Call', tabindex: -1 });
    box.addEventListener('click', tooSoon, true);
    document.body.append(box);
    $('#app').inert = true;
    holdSheets();
    drawn = c;
  }
  if (phase === shown) return;
  shown = phase;
  // Another call takes the screen: the end of a double tap must not answer it, or turn it away.
  const same = c === drawn;
  if (!same) { settling = true; clearTimeout(settled); settled = setTimeout(() => { settling = false; box?.classList.remove('settling'); }, SETTLE); }
  drawn = c;
  const p = c.peer || { name: '' }, f = p.help ? HELP : p.flag?.p ? p.flag : { p: 'key', a: 'rum', b: 'dusk' }, me = state.phone?.you;
  for (const [key, color] of Object.entries(callColors(f))) box.style.setProperty(key, color);
  box.className = 'over ' + c.phase + (c.out ? ' out' : ' in') + (wants ? ' wanted' : '') + (settling ? ' settling' : '');
  const round = (cls, name, label, onclick, x) => h('button.' + cls, { onclick, ...x }, h('i', icon(name)), label);
  const who = (cls, ...under) => h('div.who' + cls, emblem(f), h('h1', { class: p.name.length > 9 ? 'long' : '' }, p.name), under);
  let body;
  if (c.phase === 'over') body = overView(c, p);
  else if (!c.out && c.phase === 'ringing') {
    body = [who('', h('p', wanting(c))),
      h('div.ans', round('h', 'phone-disconnect-fill', 'Not now', calls.hangUp), round('a', 'phone-call-fill', 'Answer', calls.answer))];
  } else if (c.phase === 'live') {
    body = [who('.talk', h('p', h('span', { 'data-count': '' }, count((Date.now() - c.since) / 1000))), h('p.left', { 'data-left': '' }), c.warning && h('p.warning', c.warning)),
      h('div.toys', { role: 'group', 'aria-label': 'Sounds you both hear' }, Object.entries(sound.FUN).map(([k, s]) => h('button', { onclick: () => calls.play(k) }, emblem({ p: s.flag }), h('span', s.name)))),
      h('div.ans', round('m', c.muted ? 'microphone-slash-fill' : 'microphone', c.muted ? 'Muted' : 'Mute', () => calls.mute(!c.muted), { 'aria-pressed': String(!!c.muted) }), round('h', 'phone-disconnect-fill', 'Hang up', calls.hangUp))];
  } else {
    const byPhone = p.via === 'number' && p.contact && !p.number;
    const what = c.phase === 'joining' ? (c.again ? 'Looking for a better connection' : 'Connecting')
      : byPhone ? (c.rings ? 'Ringing by phone' : 'Trying the phone number') : c.rings ? 'It’s ringing' : 'Calling';
    body = [who(c.rings ? '.small' : '', h('p', what)),
      c.rings && !p.help && p.via !== 'number' && me && h('div.sees', screenOf(me.flag, me.name), h('span', `${p.name}’s screen right now`)),
      h('div.ans.one', round('h', 'phone-disconnect-fill', 'Hang up', calls.hangUp))];
  }
  // What asks for help stays where it is, or a screen reader would read it out again with every change.
  const focus = box.contains(document.activeElement) && document.activeElement, asked = focus && focus.closest('.wants') && banner.first, top = helpView(c);
  for (const x of [...box.children]) if (x !== top) x.remove();
  if (top && !top.isConnected) box.prepend(top);
  box.append(...[body].flat().filter(Boolean));
  // The focus stays on a button only while that is still about the same call.
  if (focus && (asked ? asked === banner.first : same)) [...box.querySelectorAll('button')].find(b => b.textContent === focus.textContent && !!b.closest('.wants') === !!asked)?.focus({ preventScroll: true });
  if (wants && wants !== said) holdSheets();
  const details = $('.who', box);
  if (details) {
    details.id = 'call-details';
    box.setAttribute('aria-describedby', details.id);
  }
  if (!box.contains(document.activeElement)) box.focus({ preventScroll: true });
  const loud = look(state.phone?.look).names === 'yes';
  if (loud && wants && wants !== said) sound.say(`${wants.peer.name} ${wanting(wants)}`);
  said = wants;
  if (loud && c.phase === 'ringing' && !c.out) setTimeout(() => { if (calls.current() === c && c.phase === 'ringing') sound.say(`${p.name} ${wanting(c)}`); }, 1500);
  if (loud && c.phase === 'over' && c.say) sound.say(c.say);
}

// tooSoon stops a press that was meant for the call before, also one on a keyboard.
const tooSoon = e => { if (e.target.closest('.settling .ans, .wants.settling')) e.stopPropagation(); };

// wanting says what somebody who rings wants. 911 can call back, and that is no kid who needs help.
const wanting = c => c.peer.help && c.peer.via !== 'number' ? 'needs you' : `is calling ${c.over?.name || 'you'}${c.peer.via === 'number' ? ' by phone' : ''}`;

// helpView is somebody who asks for help while this person is in another call.
// Nobody hangs up on 911 with it: the other call rings as soon as that one is over.
function helpView(c) {
  const [first, ...more] = calls.helps(), stays = calls.stays(c), key = first && [first.id, more.map(m => m.id), stays, calls.ringsHere()].join();
  if (key === banner.key) return banner.el;
  const next = first && banner.first && first !== banner.first;
  const el = first && h('div.wants', { class: next ? 'settling' : '', style: callColors(HELP) },
    h('div', emblem(HELP), h('div', { role: 'alert' }, h('h2', `${first.peer.name} ${wanting(first)}`), more.length > 0 && h('p', `${names(more.map(m => m.peer.name))} too`))),
    h('div.pair', h('button.btn.q', { onclick: calls.notNow }, 'Not now'), !stays && h('button.btn', { onclick: calls.takeHelp }, icon('phone-call-fill'), calls.ringsHere() ? 'Answer' : 'Hang up and answer')));
  if (next) setTimeout(() => el.classList.remove('settling'), SETTLE);
  banner = { key, first, el };
  return el;
}

function overView(c, p) {
  const talked = c.since ? Math.round((Date.now() - c.since) / 1000) : 0;
  if (c.why === 'mine' || c.why === 'hung-up') {
    const t = setTimeout(() => { if (calls.current() === c) calls.clear(); }, 2600);
    return [h('div.who.done', h('h1', 'Bye!'), h('p', talked ? `You talked for ${long(Math.max(1, talked))}.` : `${p.name} hung up.`)), h('div.ans.one', h('button.btn.wide', { onclick: () => { clearTimeout(t); calls.clear(); } }, 'Done'))];
  }
  const again = c.out && c.to && !['not-in-crew', 'no-emergency', 'no-mic', 'waiting', 'out-off'].includes(c.why);
  return [
    h('div.who.done', h('h1', c.why === 'time-up' ? 'Time’s up' : c.why === 'no-emergency' || (c.out && p.help) ? 'Find a grown-up' : 'No luck'), h('p', c.say || 'That call didn’t go through.')),
    h('div.after',
      c.message > 0 && h('button.btn.wide', { onclick: () => leave(c) }, icon('cassette-tape'), 'Leave a message'),
      c.out && c.to?.contact && mayAsk(state.phone, c.why) && !asked(state.phone) && h('button.btn.wide', { onclick: async e => { if (await busy(e.currentTarget, () => askNow(p.name)) && calls.current() === c) calls.clear(); } }, icon('hand-waving'), `Ask to call ${p.name} now`),
      again && !mayAsk(state.phone, c.why) && h('button.btn.wide.q', { onclick: () => calls.dial(c.to, c.peer) }, icon('phone-call'), 'Try again'),
      h('button.btn.wide.q', { onclick: calls.clear }, 'Done')),
  ];
}

// leave records a message for somebody who could not come to the phone.
let tapes = 0, taping = 0;
async function leave(c) {
  let tape, left = c.message || 60, timer, loud = '', over = false;
  const turn = taping = ++tapes, off = () => over || calls.current() !== c; // deleted or sent already, or somebody calls: the screen and the microphone are theirs now
  const free = () => { tape?.stop(); if (taping === turn) taping = 0; if (!taping) calls.spareMic(); };
  const p = c.peer, meter = h('div.meter'), time = h('b', count(0));
  const done = async keep => {
    over = true;
    if (taping === turn) taping = 0;
    clearInterval(timer);
    const wav = await tape?.stop();
    if (calls.current() === c) calls.closeMic();
    if (keep && wav) await act(api('POST', 'messages', wav), 'Message left');
    if (calls.current() !== c) return; // somebody calls by now
    if (keep) calls.clear(); else { shown = ''; callView(c); }
  };
  box.replaceChildren(h('div.who.talk', { id: 'call-details' }, emblem(p.flag), h('h1', { class: p.name.length > 9 ? 'long' : '' }, p.name), h('p', time), meter),
    h('div.ans', h('button.h', { onclick: () => done(false) }, h('i', icon('x')), 'Delete'), h('button.a', { onclick: () => done(true) }, h('i', icon('check')), 'Send')));
  try {
    sound.beep();
    await new Promise(r => setTimeout(r, 450));
    if (off()) { free(); return; }
    const mic = await calls.openMic();
    if (!off()) tape = await sound.record(mic);
    if (off()) { free(); return; }
  } catch { free(); if (off()) return; act(Promise.reject(new Error('Ahoy can’t hear you. Allow the microphone for this page.'))); shown = ''; callView(c); return; }
  const from = Date.now();
  timer = setInterval(() => {
    if (off()) { clearInterval(timer); free(); return; }
    const s = (Date.now() - from) / 1000;
    time.textContent = count(s);
    loud = (loud + Math.min(9, Math.round(tape.level() * 14))).slice(-48);
    meter.replaceChildren(waveOf(loud.padStart(48, '0'), 1));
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

/* ---------- a word from the captains, or to them ---------- */

on('bell', m => word(m));
function word(m) {
  if (m.why === 'alert' && calls.current()) { setTimeout(() => word(m), 2000); return; } // never in front of a call
  if (m.why === 'alert') { sound.chime(); sheet('Look here', close => [h('p.say', m.say), h('button.btn.wide', { onclick: close }, 'Got it'), state.phone?.you.captain && h('button.link', { onclick: () => { close(); go('helm'); } }, 'Open the Helm')]); return; }
  if (m.why) { if (!calls.current()) sound.chime(); if (m.why === 'ask' && location.hash === '#helm' && scrollY < 200) return; toast(m.say, m.why === 'ask' ? { onclick: () => go('helm') } : { slow: true }); return; }
  sound.supper();
  navigator.vibrate?.([200, 100, 200]);
  const c = sheet('Ahoy!', close => [h('div.bellview', h('span.swing', icon('bell-fill')), h('p.say', m.say)), h('button.btn.wide', { onclick: close }, 'Coming!')]);
  setTimeout(c, 60000);
  if (calls.help() || calls.ringsHere()) holdSheets(); // never in front of somebody who calls
  if (look(state.phone?.look).names === 'yes') setTimeout(() => sound.say(m.say), 1700);
}

let redraw = () => {};
export const onRedraw = f => { redraw = f; };
