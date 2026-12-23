// The Ahoy Helm: where grown-ups decide who, when and how.
import { act, api, state } from './link.js';
import { $, ask, busy, clock, count, dateNow, day, field, flag, flagPicker, freeFlag, h, icon, long, mark, minutesNow, names, pick, sheet, spell, toast, toggle, until, weekdayNow } from './ui.js';
import { lookForm } from './looks.js';
import { strip } from './phone.js';
import { ringing, turnOnRinging } from './wake.js';

const go = where => { location.hash = where; };
const MODES = { open: 'Open hours', school: 'School hours', quiet: 'Quiet time', bed: 'Night' };
const WHO = { crew: 'the whole crew', grown: 'grown-ups only', none: 'only “any time” people' };
const DAYS = ['Sunday', 'Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday'];
const REASONS = {
  'hung-up': '', declined: 'Not now', 'no-answer': 'Nobody answered', busy: 'Busy', offline: 'Phone was off', 'answered-elsewhere': 'Answered on another phone', 'time-up': 'Time was up', lost: 'Connection broke', failed: 'Sound didn’t connect',
  'no-line': 'No phone line', 'no-such-number': 'The number doesn’t work', 'no-emergency': 'This phone can’t call for emergency help', 'ended-by-captain': 'Ended from the Helm', removed: 'Taken out of the crew', 'their-hours': 'Their phone was resting', 'not-in-crew': 'Not in the crew', waiting: 'Their family hasn’t said yes', 'in-off': 'Not allowed to call', 'out-off': 'Not allowed to call out', hushed: 'Hushed', hours: 'Outside the hours', minutes: 'Friend time was used up',
};

const find = id => state.helm.people.find(p => p.id === id);
const kids = () => state.helm.people.filter(p => !p.grown);
const captains = () => state.helm.people.filter(p => p.captain);
const guests = () => state.helm.people.filter(p => p.grown && !p.captain);

/* ---------- the frame ---------- */

const TABS = [['helm', 'steering-wheel', 'Crew'], ['helm/log', 'clock', 'Log'], ['helm/home', 'house', 'Home']];
function frame(at, title, inside, back) {
  return h('main.scr.helm',
    h('header.top',
      back ? h('button.round', { 'aria-label': 'Back', onclick: () => go(back) }, icon('arrow-left')) : mark(),
      h('b', back ? '' : state.helm.home.name),
      h('button.pill', { onclick: () => go('') }, icon('phone'), 'Phone')),
    h('h1', title), inside,
    h('nav.tabs', { 'aria-label': 'Helm' }, TABS.map(([to, i, name]) => h('button', { 'aria-current': to === at ? 'page' : null, onclick: () => go(to) }, icon(to === at ? i + '-fill' : i), name))));
}

const card = (title, ...inside) => h('section.card', title && h('h3', title), ...inside);
const row = (f, title, sub, end, onclick) => h(onclick ? 'button.item' : 'div.item', { onclick }, f, h('span', h('b', title), sub && h('small', sub)), end || (onclick && icon('caret-right')));

/* ---------- the day as a bar ---------- */

const isSchoolDay = (r, plus = 0) => r.schoolDays[(weekdayNow() + plus) % 7] && r.dayOff !== dateNow(plus);
const today = r => isSchoolDay(r) ? r.week : r.end;

function bar(blocks, who, now) {
  const at = m => `${m / 14.4}%`, el = h('div.daybar', { 'aria-hidden': 'true' });
  blocks.forEach((b, i) => {
    const end = blocks[i + 1]?.start ?? 1440;
    el.append(h('i', { class: who[b.mode], style: { left: at(b.start), width: at(end - b.start) } }));
  });
  if (now) el.append(h('u', { style: { left: at(minutesNow()) } }));
  return [el, h('div.hrs', { 'aria-hidden': 'true' }, h('span', 'midnight'), h('span', 'noon'), h('span', 'midnight'))];
}

// once keeps one entry of a call between two people of this home.
const once = list => list.filter(e => e.out || !list.some(o => o.out && o.id === e.id));

const always = p => p.crew.filter(c => c.always && !c.waiting).map(c => c.name);
function sentence(p) {
  const n = p.now, u = n.until ? ` until ${until(n.until)}` : '';
  if (n.hushed) return `Hushed until ${until(n.hushed)}`;
  if (!p.crew.length) return 'Nobody in the crew yet';
  if (n.who === 'crew') return n.friendMinutes === 0 ? `Friend time is used up. Grown-ups can still call${u}` : `The whole crew can call${u}`;
  const a = always(p);
  return `${n.label}${u}. ${n.who === 'grown' ? 'Grown-ups can call.' : a.length ? `Only ${names(a.slice(0, 3))} can call.` : 'Nobody can call.'}`;
}

// Somebody who was just added comes with the next news. Who doesn't, is gone.
function notYet() {
  const at = location.hash;
  setTimeout(() => { if (location.hash === at && !find(at.split('/')[2])) go('helm'); }, 1500);
  return h('main.scr.helm', h('p.sub', 'One moment…'));
}

/* ---------- crew: the first page ---------- */

export function helm() {
  const s = state.helm, list = kids();
  return frame('helm', 'At the helm', h('div.grid',
    once(s.live).map(live),
    asks(list),
    waiting(),
    !s.server.secure && location.protocol !== 'https:' && !['localhost', '127.0.0.1'].includes(location.hostname) && h('section.card.ask', h('h3', 'Phones can’t use their microphone yet'), h('p', 'Browsers only allow it when Ahoy is opened with https. The guide shows how to switch that on.')),
    list.map(p => h('section.card.kidcard',
      row(flag(p.flag), p.name, sentence(p), null, () => go('helm/p/' + p.id)),
      bar(today(p.rules), p.rules.who, true),
      p.now.friendMinutes >= 0 && h('p.min', `${p.now.friendMinutes} of ${p.now.ofMinutes} friend minutes left today`),
      h('div.pair', hushButton(p), h('button.btn.q', { onclick: () => go('helm/p/' + p.id) }, 'Crew and hours')))),
    h('section.card', { class: list.length ? '' : 'ask' },
      h('h3', list.length ? 'Another kid?' : 'Who gets the first phone?'),
      h('p', list.length ? 'Everybody has their own crew, hours and flag.' : 'Add a kid. Then you choose who can call, and when.'),
      h('button.btn', { class: list.length ? 'q' : '', onclick: addChild }, icon('user-plus'), 'Add a kid')),
    list.length > 0 && h('section.card.bell', h('h3', 'Supper bell'), h('p', 'Rings once on every phone in this home.'), h('button.btn.q', { onclick: bell }, icon('bell'), 'Ring the bell')),
    warn911()));
}

const warn911 = () => state.helm.lines.some(l => l.emergency)
  ? h('p.note', icon('info'), h('span', 'These phones call 911 over your own phone line. It fails when the power or the internet is out.'))
  : h('p.note', icon('warning-circle'), h('span', 'These phones can’t call 911. Keep another phone in the house that can.'));

function live(c) {
  const p = find(c.person), talking = c.state === 'live';
  return h('section.card.live',
    h('div.item', flag(c.peer.flag), h('span', h('b', talking ? `${p.name} is talking with ${c.peer.name}` : c.out ? `${p.name} is calling ${c.peer.name}` : `${c.peer.name} is calling ${p.name}`),
      h('small', talking ? [h('span', { 'data-since': +new Date(c.started) }, count((Date.now() - new Date(c.started)) / 1000)), c.ends && `, ends at ${clock(c.ends)}`] : 'Ringing now'))),
    h('div.pair', talking && c.ends && h('button.btn.q', { onclick: e => busy(e.currentTarget, () => act(api('POST', `calls/${c.id}/more`, { minutes: 10 }), '10 minutes more')) }, icon('plus'), '10 minutes'),
      h('button.btn.bad', { onclick: () => act(api('POST', `calls/${c.id}/end`, {})) }, icon('phone-disconnect'), 'End call')));
}

// asks shows what the kids would like. The answer goes to their phones.
const asks = list => list.flatMap(p => p.asks.map(a => h('section.card.ask',
  h('h3', a.kind === 'time' ? `${p.name} asks for more friend time` : `${p.name} would like to call ${a.name}`),
  h('p', a.kind === 'time' ? `${p.now.friendMinutes} of ${p.now.ofMinutes} minutes are left today.` : `If you say yes, you get a link for ${a.name}’s family. They have to say yes too.`),
  h('div.pair',
    a.kind === 'time' ? h('button.btn', { onclick: () => minutes(p) }, 'Give more') : h('button.btn', { onclick: async e => { const r = await busy(e.currentTarget, () => act(api('POST', 'invites', { kind: 'friend', person: p.id, name: a.name, ask: a.id }))); if (r) shareLink(a.name, r, 'friend'); } }, 'Say yes'),
    h('button.btn.q', { onclick: () => act(api('DELETE', 'asks/' + a.id)) }, 'Not now')))));

function minutes(p) {
  sheet(`More time for ${p.name}`, close => [h('p', 'With friends, today only. The usual hours still count.'),
    h('div.choices', [15, 30, 60].map(m => h('button.btn.q.wide', { onclick: async () => { if (await act(api('POST', `people/${p.id}/minutes`, { minutes: m }), `${p.name} has ${m} more minutes`)) close(); } }, `${m} minutes`)))]);
}

function waiting() {
  const list = [];
  for (const p of kids()) for (const c of p.crew) if (c.waiting) list.push(h('section.card.ask', h('h3', `${c.name}’s family took their yes back`), h('p', `${p.name} and ${c.name} can’t call each other until they say yes again.`), h('div.pair', h('button.btn', { onclick: () => invite('friend', p, c.name) }, 'Send a new link'), h('button.btn.q', { onclick: () => act(api('DELETE', 'crew/' + c.id)) }, 'Take out'))));
  return list;
}

function hushButton(p) {
  if (p.now.hushed) return h('button.btn', { onclick: () => act(api('POST', `people/${p.id}/hush`, { minutes: 0 }), `${p.name}’s phone rings again`) }, icon('bell'), 'Let it ring');
  return h('button.btn.q', { onclick: () => hush(p) }, icon('bell-slash'), 'Hush');
}

function hush(p) {
  let friends = false;
  const morning = () => { const m = minutesNow(); return (m < 420 ? 420 : 1860) - m; };
  sheet(`Hush ${p.name}’s phone`, close => [
    pick('Who is hushed', [[false, 'Everybody'], [true, 'Friends only']], false, v => { friends = v; }),
    h('div.choices', [[30, 'For half an hour'], [60, 'For an hour'], [180, 'For three hours'], [morning(), 'Until 7 am']].map(([m, name]) => h('button.btn.q.wide', { onclick: async () => { if (await act(api('POST', `people/${p.id}/hush`, { minutes: m, friends }), `Hushed ${name.toLowerCase()}`)) close(); } }, name))),
    h('p.fine', 'Help still works. It rings every captain, whatever the hour.'),
  ]);
}

function bell() {
  const text = h('input', { type: 'text', maxlength: 60, placeholder: 'Or write your own' });
  sheet('Ring the supper bell', close => {
    const send = async say => { const r = await act(api('POST', 'bell', { say })); if (r) { close(); toast(r.phones ? `Rang on ${r.phones} ${r.phones === 1 ? 'phone' : 'phones'}` : 'No phone is switched on'); } };
    return [h('div.choices', ['Supper’s ready!', 'Time to come home', 'Shoes on, we’re leaving', 'Come to the kitchen, please'].map(s => h('button.btn.q.wide', { onclick: () => send(s) }, s))),
      h('form.line', { onsubmit: e => { e.preventDefault(); if (text.value.trim()) send(text.value); } }, text, h('button.btn', { type: 'submit' }, 'Ring'))];
  });
}

/* ---------- people ---------- */

const takenFlags = p => p.crew.map(c => c.flag.p);

function addChild() {
  const name = h('input', { type: 'text', maxlength: 30, required: true, autocomplete: 'off' });
  sheet('Add a kid', close => h('form', {
    onsubmit: async e => {
      e.preventDefault();
      const r = await busy(e.submitter, () => act(api('POST', 'people', { name: name.value })));
      if (r) { close(); go('helm/p/' + r.id); }
    },
  }, field('First name', name),
  h('p.fine', 'They pick their own flag, first thing on their phone. They start with school-day hours, nights off from 9 pm, and an hour a day with friends. You can change all of it.'), h('button.btn.wide', { type: 'submit' }, 'Add to this home')));
}

function editPerson(p) {
  const name = h('input', { type: 'text', maxlength: 30, value: p.name });
  let f = p.flag;
  sheet(p.name, close => [
    field('Name', name), h('h3', 'Flag'), flagPicker(f, v => { f = v; }, state.helm.people.filter(q => q.id !== p.id).map(q => q.flag.p)),
    h('button.btn.wide', { onclick: async e => { if (await busy(e.currentTarget, () => act(api('PATCH', 'people/' + p.id, { name: name.value, flag: f }), 'Saved'))) close(); } }, 'Save'),
    p.grown && p.id !== state.phone.you.id && toggle('Captain', p.captain, v => act(api('PATCH', 'people/' + p.id, { captain: v })), 'May use this Helm and change everything'),
    p.id !== state.phone.you.id && h('button.link.bad', { onclick: async () => {
      if (!await ask(`Remove ${p.name}?`, `${p.name}’s phones stop working, and their crew, messages and call log are deleted. This can’t be undone.`, `Remove ${p.name}`, { danger: true })) return;
      if (await act(api('DELETE', 'people/' + p.id), `${p.name} was removed`)) { close(); go('helm'); }
    } }, `Remove ${p.name} from this home`),
  ]);
}

export function person(id) {
  const p = find(id);
  if (!p) return notYet();
  const r = p.rules, off = r.dayOff === dateNow(), nextOff = r.dayOff === dateNow(1);
  const patch = x => act(api('PATCH', 'people/' + p.id, x));
  return frame('', p.name, h('div.grid',
    state.helm.live.filter(c => c.person === p.id).map(live),
    h('section.card', h('div.item', flag(p.flag), h('span', h('b', sentence(p)), h('small', p.devices.length ? (p.devices.some(d => d.online) ? 'Phone is switched on' : 'No phone is switched on') : 'No phone yet')), h('button.round', { 'aria-label': 'Change name and flag', onclick: () => editPerson(p) }, icon('pencil-simple'))),
      !p.devices.length && h('button.btn.wide', { onclick: () => addPhone(p) }, icon('plus'), 'Set up a phone')),

    h('section.card.crewcard', h('h3', 'Crew'), h('p', p.grown ? `The only people who can call ${p.name}.` : `Nobody else can call ${p.name}, ever.`),
      h('div.items', p.crew.map((c, i) => h('div.item', h('button.pickme', { 'aria-label': `Change ${c.name}`, onclick: () => contact(p, c.id) }, flag(c.flag), h('span', h('b', c.name), h('small', contactLine(p, c)))),
        i < 9 && h('kbd', { title: `Key ${i + 1} on a phone with buttons` }, i + 1),
        h('button.sw', { role: 'switch', 'aria-checked': String(c.in && c.out), 'aria-label': `${c.name} and ${p.name} can call each other`, onclick: () => act(api('PATCH', 'crew/' + c.id, { in: !(c.in && c.out), out: !(c.in && c.out) })) })))),
      h('button.btn.wide', { class: p.crew.length > 2 ? 'q' : '', onclick: () => addToCrew(p) }, icon('user-plus'), 'Add to the crew'),
      p.crew.length > 1 && h('button.link', { onclick: () => sortCrew(p) }, 'Change the order')),

    !p.grown && h('section.card', h('h3', 'Hours'), h('p', isSchoolDay(r) ? 'Today is a school day.' : off ? 'Today is a day off.' : 'Today is not a school day.'),
      bar(today(r), r.who, true),
      h('ul.legend', [['crew', 'The whole crew can call'], ['grown', 'Grown-ups only'], ['none', 'Only “any time” people']].filter(([w]) => today(r).some(b => r.who[b.mode] === w)).map(([w, t]) => h('li', h('i', { class: w }), t))),
      h('div.pair', h('button.btn.q', { onclick: () => go(`helm/p/${p.id}/hours`) }, icon('clock'), 'Edit hours'), hushButton(p)),
      (isSchoolDay(r) || off) && toggle('Day off today', off, v => act(api('PUT', `people/${p.id}/rules`, { ...r, dayOff: v ? dateNow() : '' })), 'For a snow day: weekend hours, just today'),
      !off && (isSchoolDay(r, 1) || nextOff) && toggle('Day off tomorrow', nextOff, v => act(api('PUT', `people/${p.id}/rules`, { ...r, dayOff: v ? dateNow(1) : '' })))),

    h('section.card', h('h3', 'Phones'), h('p', p.devices.length ? '' : 'An old phone, a tablet, a laptop, or the box an old home phone plugs into.'),
      h('div.items', p.devices.map(device)),
      h('button.btn.q.wide', { onclick: () => addPhone(p) }, icon('plus'), 'Add a phone')),

    h('section.card', h('h3', 'How it works'),
      !p.grown && field('Friend time each day', chooser([[0, 'No limit'], [15, '15 minutes'], [30, '30 minutes'], [60, '1 hour'], [90, '1½ hours'], [120, '2 hours'], [180, '3 hours']], r.dailyMinutes, v => act(api('PUT', `people/${p.id}/rules`, { ...r, dailyMinutes: v }), 'Saved')), 'Calls with grown-ups never use it up.'),
      !p.grown && toggle('Ring my phone too', p.alsoRing, v => patch({ alsoRing: v }), `When somebody calls ${p.name}, the captains’ phones ring along`),
      toggle('Take messages', p.takesMessages, v => patch({ takesMessages: v }), 'Up to a minute, when they miss a call. You can play them too'),
      h('button.btn.q.wide', { onclick: () => dress(p) }, icon('paint-brush'), 'How this phone looks')),

    p.messages.length > 0 && h('section.card', h('h3', 'Messages'), h('p', p.grown ? '' : 'Listening here doesn’t mark them as heard.'), h('div.stack', [...p.messages].reverse().slice(0, 12).map(m => strip(m, { mark: false })))),
  ), 'helm');
}

const contactLine = (p, c) => c.waiting ? 'Waiting for their family' : !c.in && !c.out ? 'Paused' : !c.in ? `${p.name} can call them` : !c.out ? `Can call ${p.name}` : c.always ? 'Any time, day or night' : [c.grown ? 'Grown-up' : c.home || 'Friend', c.via === 'number' && c.number, c.max && `${c.max}-minute calls`].filter(Boolean).join(', ');

function chooser(list, value, change) {
  const s = h('select', { onchange: () => change(list[s.selectedIndex][0]) }, (list.some(([v]) => v === value) ? list : (list = [...list, [value, String(value)]])).map(([v, t]) => h('option', { selected: v === value }, t)));
  return s;
}

/* ---------- one contact ---------- */

function contact(p, id) {
  const c = p.crew.find(c => c.id === id), save = (x, done) => act(api('PATCH', 'crew/' + c.id, x), done);
  const name = h('input', { type: 'text', maxlength: 30, value: c.name });
  let f = c.flag;
  sheet(c.name, close => [
    c.waiting && h('p.warnbox', `${c.name}’s family hasn’t said yes, so neither can call the other.`),
    toggle(`${c.name} can call ${p.name}`, c.in, v => save({ in: v })),
    toggle(`${p.name} can call ${c.name}`, c.out, v => save({ out: v })),
    c.grown && toggle('Any time', c.always, v => save({ always: v }), 'Also in quiet time, at night and when the phone is hushed'),
    field('Longest call', chooser([[0, 'No limit'], [10, '10 minutes'], [20, '20 minutes'], [30, '30 minutes'], [60, '1 hour']], c.max, v => save({ max: v }, 'Saved'))),
    h('details', h('summary', `What ${p.name}’s phone shows`), field('Name', name, `Only on ${p.name}’s phone`), flagPicker(f, v => { f = v; }, takenFlags(p).filter(x => x !== c.flag.p)),
      h('button.btn.wide.q', { onclick: () => save({ name: name.value, flag: f }, 'Saved') }, 'Save name and flag')),
    c.via === 'number' && h('p.fine', `Phone number ${c.number}. Calls go over your phone line.`),
    h('button.link.bad', { onclick: async () => { if (await ask(`Take ${c.name} out of the crew?`, `${c.name} and ${p.name} can’t call each other any more.`, 'Take out', { danger: true }) && await act(api('DELETE', 'crew/' + c.id), `${c.name} is out of the crew`)) close(); } }, `Take ${c.name} out of the crew`),
  ]);
}

function sortCrew(p) {
  let list = [...p.crew];
  sheet('The order of the crew', close => {
    const box = h('div.items');
    const paint = () => box.replaceChildren(...list.map((c, i) => h('div.item', h('kbd', i + 1), flag(c.flag), h('span', h('b', c.name)),
      h('button.round', { 'aria-label': `Move ${c.name} up`, disabled: i === 0, onclick: () => { list.splice(i - 1, 0, list.splice(i, 1)[0]); paint(); } }, icon('caret-up')),
      h('button.round', { 'aria-label': `Move ${c.name} down`, disabled: i === list.length - 1, onclick: () => { list.splice(i + 1, 0, list.splice(i, 1)[0]); paint(); } }, icon('caret-down')))));
    paint();
    return [h('p.fine', 'This is also the number key that calls them on an old phone.'), box, h('button.btn.wide', { onclick: async () => { if (await act(api('PUT', `people/${p.id}/crew/order`, list.map(c => c.id)), 'Saved')) close(); } }, 'Save this order')];
  });
}

function addToCrew(p) {
  const inside = state.helm.people.filter(q => q.id !== p.id && !p.crew.some(c => c.name === q.name && c.flag.p === q.flag.p));
  sheet(`Add to ${p.name}’s crew`, close => {
    const pickOne = f => () => { close(); f(); };
    return h('div.items',
      inside.map(q => h('button.item', { onclick: async () => { if (await act(api('POST', `people/${p.id}/crew`, { person: q.id }), `${q.name} is in the crew`)) close(); } }, flag(q.flag), h('span', h('b', q.name), h('small', 'Has a phone in this home')), icon('plus'))),
      h('button.item', { onclick: pickOne(() => invite('guest', p)) }, h('span.disc', icon('user-plus')), h('span', h('b', 'A grown-up'), h('small', 'Grandparents, an uncle, a neighbor. You send them a link.')), icon('caret-right')),
      h('button.item', { onclick: pickOne(() => invite('friend', p)) }, h('span.disc', icon('users')), h('span', h('b', 'A friend from another family'), h('small', 'Their family gets a link and has to say yes too.')), icon('caret-right')),
      h('button.item', { onclick: pickOne(() => addNumber(p)) }, h('span.disc', icon('numpad')), h('span', h('b', 'A phone number'), h('small', state.helm.lines.length ? 'An ordinary phone, called over your phone line.' : state.helm.server.owner ? 'Needs a phone line. You can connect one under Home.' : 'Needs a phone line, and your home has none.')), icon('caret-right')));
  });
}

function addNumber(p) {
  if (!state.helm.lines.length) { if (state.helm.server.owner) go('helm/home'); toast(state.helm.server.owner ? 'Connect a phone line first' : 'Only the family that runs this server can connect phone lines'); return; }
  const name = h('input', { type: 'text', maxlength: 30, required: true }), tel = h('input', { type: 'tel', maxlength: 24, required: true });
  let f = freeFlag(takenFlags(p)), grown = true;
  sheet('Add a phone number', close => h('form', { onsubmit: async e => { e.preventDefault(); if (await busy(e.submitter, () => act(api('POST', `people/${p.id}/crew`, { name: name.value, number: tel.value, flag: f, grown }), `${name.value} is in the crew`))) close(); } },
    field('Name', name), field('Number', tel), pick('Who is it', [[true, 'A grown-up'], [false, 'A friend']], true, v => { grown = v; }), h('h3', 'Their flag'), flagPicker(f, v => { f = v; }, takenFlags(p)), h('button.btn.wide', { type: 'submit' }, 'Add to the crew')));
}

/* ---------- links ---------- */

export function invite(kind, p, known) {
  const who = { guest: ['Invite a grown-up', 'Their name', `They get the phone app too. It can only reach ${p?.name}.`], friend: ['Invite a friend', 'The friend’s name', `Send the link to a parent of the friend. ${p?.name} and the friend can call each other once they say yes, and both families’ hours count.`], captain: ['Add a captain', 'Their name', 'They can use this Helm and change everything, just like you.'] }[kind];
  const name = h('input', { type: 'text', maxlength: 30, required: true, value: known || '' });
  sheet(who[0], close => h('form', { onsubmit: async e => {
    e.preventDefault();
    const r = await busy(e.submitter, () => act(api('POST', 'invites', { kind, person: p?.id || '', name: name.value })));
    if (r) { close(); shareLink(name.value, r, kind); }
  } }, h('p', who[2]), field(who[1], name), h('button.btn.wide', { type: 'submit' }, 'Make the link')));
}

function shareLink(name, r, kind) {
  const base = state.helm.server.url && !/localhost|127\.0\.0\.1/.test(state.helm.server.url) ? state.helm.server.url.replace(/\/$/, '') : location.origin, url = base + r.path;
  const text = kind === 'friend' ? `Can our kids call each other? This link sets it up on Ahoy, a phone just for the people we say yes to:` : `Here is your link to Ahoy, our family’s own phone:`;
  sheet(`A link for ${name}`, close => [
    h('p', 'It works once', kind === 'device' ? ', for one hour.' : kind === 'captain' ? ', for three days.' : ', for a week.', ' Send it only to them: whoever opens it first gets in.'),
    h('div.linkbox', { tabindex: 0 }, url),
    h('div.pair', h('button.btn', { onclick: async () => { try { await navigator.clipboard.writeText(url); toast('Copied'); } catch { getSelection().selectAllChildren($('.linkbox')); toast('Now copy the marked text'); } } }, icon('copy'), 'Copy'),
      navigator.share && h('button.btn.q', { onclick: () => navigator.share({ text, url }).catch(() => {}) }, icon('share-network'), 'Share')),
    h('button.link', { onclick: close }, 'Done'),
  ]);
}

/* ---------- phones ---------- */

const device = d => h('div.item', h('span.disc', { class: d.online ? 'on' : '' }, icon(d.kind === 'bridge' ? 'plugs-connected' : 'phone')), h('span', h('b', d.name), h('small', d.this ? 'This phone' : d.online ? 'Switched on' : d.push ? 'Closed, gets a notification' : `Last seen ${day(d.lastSeen).toLowerCase()} at ${clock(d.lastSeen)}`)),
  h('button.round', { 'aria-label': `Change ${d.name}`, onclick: () => editDevice(d) }, icon('dots-three')));

function editDevice(d) {
  const name = h('input', { type: 'text', maxlength: 30, value: d.name });
  sheet(d.name, close => [
    field('Name', name), h('button.btn.wide', { onclick: async () => { if (await act(api('PATCH', 'devices/' + d.id, { name: name.value }), 'Saved')) close(); } }, 'Save'),
    h('button.link.bad', { onclick: async () => { if (await ask(d.this ? 'Sign out here?' : `Remove ${d.name}?`, d.this ? 'This phone leaves the home. You need another captain’s phone, or the server itself, to get back in.' : 'It stops working at once. You can add it again with a new code.', d.this ? 'Sign out' : 'Remove', { danger: true }) && await act(api('DELETE', 'devices/' + d.id))) { close(); if (d.this) location.replace('./'); } } }, d.this ? 'Sign out on this phone' : 'Remove this phone'),
  ]);
}

export function addPhone(p) {
  const code = h('input.code', { inputmode: 'numeric', autocomplete: 'off', maxlength: 7, placeholder: '000 000', 'aria-label': 'The six numbers on the new phone' });
  sheet(`A phone for ${p.name}`, close => {
    const box = h('div');
    const first = () => {
      box.replaceChildren(
        h('ol.steps', h('li', 'On the new phone, open ', h('b', (state.helm.server.url || location.origin).replace(/^https?:\/\//, '').replace(/\/$/, ''))), h('li', 'Tap ', h('b', 'This is a new phone')), h('li', 'Type the six numbers it shows')),
        h('form', { onsubmit: async e => {
          e.preventDefault();
          const r = await busy(e.submitter, () => act(api('POST', 'pair/look', { code: code.value })));
          if (r) second(r);
        } }, code, h('button.btn.wide', { type: 'submit' }, 'Next')),
        h('button.link', { onclick: async () => { const r = await act(api('POST', 'invites', { kind: 'device', person: p.id })); if (r) { close(); shareLink(p.name, r, 'device'); } } }, 'Send a link instead'));
      code.focus();
    };
    const second = r => {
      const name = h('input', { type: 'text', maxlength: 30, value: r.name });
      box.replaceChildren(h('p', `Is this the ${r.kind === 'bridge' ? 'Ahoy Bridge' : 'phone'} in front of you?`), field('Name', name),
        h('div.pair', h('button.btn.q', { onclick: async () => { await act(api('POST', 'pair/decide', { code: code.value, no: true })); close(); } }, 'No, send it away'),
          h('button.btn', { onclick: async e => { if (await busy(e.currentTarget, () => act(api('POST', 'pair/decide', { code: code.value, person: p.id, name: name.value }), `${p.name} has a phone`))) close(); } }, 'Yes, add it')));
    };
    first();
    return box;
  });
}

function dress(p) {
  let timer;
  const save = l => { clearTimeout(timer); timer = setTimeout(() => act(api('PATCH', 'people/' + p.id, { look: l })), 400); };
  sheet(`${p.name}’s phone`, () => lookForm(p.look, save, { helm: true }));
}

/* ---------- hours ---------- */

let draft = null;
export function hours(id) {
  const p = find(id);
  if (!p) return notYet();
  if (draft?.id !== id) draft = { id, day: isSchoolDay(p.rules) ? 'week' : 'end', r: structuredClone(p.rules) };
  const { r } = draft, root = h('div.grid.narrow');
  const paint = () => {
    const blocks = r[draft.day], tidy = () => { blocks.sort((a, b) => a.start - b.start); blocks[0].start = 0; for (let i = 1; i < blocks.length; i++) if (blocks[i].start <= blocks[i - 1].start) blocks[i].start = Math.min(1435, blocks[i - 1].start + 5); paint(); };
    root.replaceChildren(
      h('section.card',
        pick('Which day', [['week', 'School days'], ['end', 'Other days']], draft.day, v => { draft.day = v; paint(); }),
        bar(blocks, r.who),
        h('div.blocks', blocks.map((b, i) => h('div.block',
          i ? h('input', { type: 'time', step: 300, 'aria-label': 'From', value: `${String(Math.floor(b.start / 60)).padStart(2, '0')}:${String(b.start % 60).padStart(2, '0')}`, onchange: e => { const [x, y] = e.target.value.split(':').map(Number); if (!Number.isNaN(y)) { b.start = x * 60 + y; tidy(); } } }) : h('span.t', 'Midnight'),
          h('select', { 'aria-label': `What starts at ${spell(b.start)}`, onchange: e => { b.mode = Object.keys(MODES)[e.target.selectedIndex]; paint(); } }, Object.entries(MODES).map(([k, t]) => h('option', { selected: k === b.mode }, t))),
          i > 0 && h('button.round', { 'aria-label': `Remove the change at ${spell(b.start)}`, onclick: () => { blocks.splice(i, 1); paint(); } }, icon('minus'))))),
        blocks.length < 20 && h('button.link', { onclick: () => {
          let best = 0, gap = 0; // split the longest stretch
          blocks.forEach((b, i) => { const g = (blocks[i + 1]?.start ?? 1440) - b.start; if (g > gap) { gap = g; best = i; } });
          blocks.splice(best + 1, 0, { start: Math.round((blocks[best].start + gap / 2) / 15) * 15, mode: blocks[best].mode === 'quiet' ? 'open' : 'quiet' });
          paint();
        } }, icon('plus'), 'Add a change')),
      h('section.card', h('h3', 'Who can call'),
        Object.entries(MODES).filter(([m]) => r.week.concat(r.end).some(b => b.mode === m)).map(([m, t]) => field(t, chooser([['crew', 'The whole crew'], ['grown', 'Grown-ups only'], ['none', 'Only “any time” people']], r.who[m], v => { r.who[m] = v; paint(); }))),
        h('p.fine', always(p).length ? `“Any time” people: ${names(always(p))}. You choose them in the crew.` : 'Nobody is an “any time” person yet. You choose them in the crew.')),
      h('section.card', h('h3', 'School days'), h('div.week', DAYS.map((d, i) => h('button', { 'aria-pressed': String(r.schoolDays[i]), 'aria-label': d, onclick: () => { r.schoolDays[i] = !r.schoolDays[i]; paint(); } }, d.slice(0, 2))))),
      h('button.btn.wide', { onclick: async e => { if (await busy(e.currentTarget, () => act(api('PUT', `people/${id}/rules`, r), 'Hours saved'))) { draft = null; go('helm/p/' + id); } } }, 'Save the hours'));
  };
  paint();
  return frame('', `${p.name}’s hours`, root, 'helm/p/' + id);
}
export const leaveHours = () => { draft = null; };

/* ---------- log ---------- */

let filter = 'all';
export function log() {
  const all = once(state.helm.log).filter(e => filter === 'all' || (filter === 'talked' ? e.seconds > 0 : !e.seconds)), days = new Map();
  for (const e of all) { const d = day(e.at); if (!days.has(d)) days.set(d, []); days.get(d).push(e); }
  const keep = state.helm.home.keepLog;
  return frame('helm/log', 'The log', h('div.grid.narrow',
    pick('Show', [['all', 'All calls'], ['talked', 'Talked'], ['missed', 'Didn’t happen']], filter, v => { filter = v; dispatchEvent(new HashChangeEvent('hashchange')); }),
    !all.length && h('section.card', h('h3', 'Nothing here yet'), h('p', 'Every call shows up here: who, when and how long. Ahoy never records what was said.')),
    [...days].map(([d, list]) => h('section.card', h('h3', d), h('div.items', list.map(e => {
      const who = find(e.person)?.name || '';
      return h('div.item', e.peer.flag?.p ? flag(e.peer.flag) : h('span.disc', icon('question')), h('span', h('b', e.out ? `${who} to ${e.peer.name}` : `${e.peer.name} to ${who}`), h('small', [clock(e.at), e.seconds ? long(e.seconds) : REASONS[e.why] || 'Hung up before the answer', e.seconds && REASONS[e.why]].filter(Boolean).join(', '))), h('span.dir', { class: e.seconds ? '' : 'no' }, icon(e.seconds ? (e.out ? 'phone-outgoing' : 'phone-incoming') : 'phone-x')));
    })))),
    h('p.fine.center', keep ? `Kept for ${keep} days, then deleted.` : 'The log is switched off.')));
}

/* ---------- home ---------- */

export function homePage() {
  const s = state.helm, patch = (x, done) => act(api('PATCH', 'home', x), done), name = h('input', { type: 'text', maxlength: 30, value: s.home.name });
  const zones = typeof Intl.supportedValuesOf === 'function' ? Intl.supportedValuesOf('timeZone') : [s.home.tz], keep = [[0, 'Keep nothing'], [7, '7 days'], [30, '30 days'], [90, '90 days'], [365, 'A year']], ring = ringing();
  return frame('helm/home', 'Home', h('div.grid',
    card('Captains', h('p', 'Grown-ups who can use this Helm.'), h('div.items', captains().map(p => row(flag(p.flag), p.name, p.id === state.phone.you.id ? 'You' : '', null, () => go('helm/p/' + p.id)))), h('button.btn.q.wide', { onclick: () => invite('captain') }, icon('user-plus'), 'Add a captain')),
    guests().length > 0 && card('Guests', h('p', 'Grown-ups you invited for one of the kids.'), h('div.items', guests().map(p => row(flag(p.flag), p.name, `Can reach ${names(p.crew.map(c => c.name)) || 'nobody'}`, null, () => go('helm/p/' + p.id))))),
    s.invites.length > 0 && card('Links you sent', h('div.items', s.invites.map(i => h('div.item', h('span.disc', icon('link')), h('span', h('b', i.name), h('small', `Not opened yet, works until ${until(i.expires)}`)), h('button.round', { 'aria-label': `Cancel the link for ${i.name}`, onclick: () => act(api('DELETE', 'invites/' + i.id), 'That link no longer works') }, icon('trash')))))),
    card('This phone', ring.why ? h('p', ring.why) : toggle('Tell me about calls when Ahoy is closed', ring.on, async v => { const r = await turnOnRinging(v); if (r.say) toast(r.say, { bad: !r.ok }); return r.ok; }, 'A notification, not a ringing phone. Keep Ahoy open on a kid’s phone.'),
      toggle('Light colors', document.documentElement.dataset.theme === 'light', v => { document.documentElement.dataset.theme = v ? 'light' : 'dark'; localStorage.setItem('theme', v ? 'light' : 'dark'); dispatchEvent(new HashChangeEvent('hashchange')); }, 'For the Helm on this phone')),
    (s.server.owner || s.lines.length > 0) && card('Phone lines', h('p', 'Call ordinary numbers, or connect Ahoy to another phone system. Works with anything that speaks SIP.'), h('div.items', s.lines.map(l => row(h('span.disc', { class: l.state === 'ready' ? 'on' : '' }, icon('plugs-connected')), l.name, l.state === 'ready' ? `Ready${l.emergency ? ', calls 911' : ''}` : l.state === 'connecting' ? 'Connecting' : l.problem || 'Not working', null, () => lineForm(l)))), h('button.btn.q.wide', { onclick: () => lineForm() }, icon('plus'), 'Connect a line')),
    s.server.others?.length > 0 && card('Other families', h('p', 'They joined your server through a friend. You can’t see their kids or their settings.'), h('div.items', s.server.others.map(o => row(h('span.disc', icon('users')), o.name, o.people === 1 ? '1 person' : `${o.people} people`, null, () => sendAway(o))))),
    card('House', field('Name', h('div.line', name, h('button.btn.q', { onclick: () => patch({ name: name.value }, 'Saved') }, 'Save'))), field('Time zone', chooser(zones.map(z => [z, z.replaceAll('_', ' ')]), s.home.tz, v => patch({ tz: v }, 'Saved'))), field('Keep the call log', chooser(keep, s.home.keepLog, v => patch({ keepLog: v }, 'Saved'))), field('Keep messages', chooser(keep.slice(0, 4).map(([v, t]) => [v, v ? t : 'Take no messages']), s.home.keepMessages, v => patch({ keepMessages: v }, 'Saved')))),
    card('This server', h('ul.facts', h('li', icon(s.server.secure ? 'lock' : 'lock-open'), s.server.secure ? 'Opened with https' : 'Not opened with https, so other phones can’t use their microphone'), h('li', icon(s.server.relay ? 'check' : 'warning-circle'), s.server.relay ? 'Can carry calls that find no direct way' : 'No relay: some calls away from home won’t connect'), h('li', icon('shield-check'), 'Calls between Ahoy phones are encrypted all the way'), h('li', icon('info'), `Ahoy ${s.server.version}`))),
    warn911()));
}

const sendAway = async o => await ask(`Remove ${o.name}?`, 'Their phones stop working at once, and your kids lose their friends there. This can’t be undone.', 'Remove this family', { danger: true }) && act(api('DELETE', 'homes/' + o.id), 'Removed');

/* ---------- a phone line ---------- */

function lineForm(l) {
  const v = l || { name: '', server: '', transport: 'udp', user: '', authUser: '', callerId: '', country: '1', prefix: '', register: true, rings: kids().map(p => p.id), emergency: false, address: '' }, x = { transport: v.transport, register: v.register, rings: [...v.rings] };
  const f = {}, input = (k, o = {}) => (f[k] = h('input', { type: 'text', value: v[k] || '', autocomplete: 'off', autocapitalize: 'off', spellcheck: 'false', ...o }));
  sheet(l ? l.name : 'Connect a phone line', close => h('form', { onsubmit: async e => {
    e.preventDefault();
    for (const k in f) x[k] = f[k].value.trim();
    if (!x.password) delete x.password;
    if (await busy(e.submitter, () => act(api(l ? 'PATCH' : 'POST', l ? 'lines/' + l.id : 'lines', x), 'Saved'))) close();
  } },
  l?.problem && h('p.warnbox', l.problem),
  h('p.fine', 'Your phone company or phone system gives you these. For a system at home, such as FreePBX, make an extension for Ahoy.'),
  field('Name', input('name', { placeholder: 'Home number', required: true, autocapitalize: 'sentences' })), field('Server', input('server', { placeholder: 'sip.example.com', required: true, inputmode: 'url' })), field('User name', input('user', { required: true })), field('Password', input('password', { type: 'password', autocomplete: 'new-password', placeholder: l ? 'Unchanged' : '' })),
  h('h3', 'Who rings when somebody calls in'), h('p.fine', 'Only numbers in their crew get through.'), kids().concat(captains()).map(p => toggle(p.name, x.rings.includes(p.id), on => { x.rings = on ? [...x.rings, p.id] : x.rings.filter(i => i !== p.id); })),
  h('details', h('summary', 'More settings'), field('Connection', chooser([['udp', 'UDP'], ['tcp', 'TCP'], ['tls', 'TLS (encrypted)']], x.transport, t => { x.transport = t; })), toggle('Sign in', x.register, on => { x.register = on; }, 'Off for providers that know this server’s address'), field('Sign-in name', input('authUser'), 'Only if it differs from the user name'), field('Number shown to others', input('callerId')), field('Country code', input('country', { inputmode: 'numeric', maxlength: 4 })), field('Dial first', input('prefix', { maxlength: 9 }), 'Goes in front of every full number. For example 9, or + for Twilio')),
  h('details', h('summary', '911 on this line'), h('p', 'Only if this line can really reach 911 with the right address. Ask your phone company to set the address, then make their test call.'), field('Address they have for you', input('address')), toggle('911 works on this line', v.emergency, async on => { if (on && !await ask('Are you sure?', 'You asked your phone company to set this address, and a test call showed it. When the power or the internet is out, 911 won’t work from these phones.', 'Yes, it works')) return false; x.emergency = on; })),
  h('button.btn.wide', { type: 'submit' }, l ? 'Save' : 'Connect'),
  l && h('button.link.bad', { onclick: async () => { if (await ask(`Remove ${l.name}?`, 'Phone numbers in the crews stop working.', 'Remove', { danger: true }) && await act(api('DELETE', 'lines/' + l.id), 'Removed')) close(); } }, 'Remove this line')));
}

setInterval(() => { for (const t of document.querySelectorAll('[data-since]')) t.textContent = count((Date.now() - t.dataset.since) / 1000); }, 1000);
