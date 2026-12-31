// One person at the Helm: their crew, their hours, their phones.
import { act, api, state } from './link.js';
import { ask, busy, clock, dateNow, day, field, flag, flagPicker, freeFlag, h, icon, minutesNow, names, pick, sheet, spell, toast, toggle, until, weekdayNow } from './ui.js';
import { MINUTES, always, bar, captains, card, chooser, closed, disc, find, frame, go, goodbye, isMe, kids, legend, long, notYet, redraw, sentence, talking } from './helm-parts.js';
import { addPhone, device, invite } from './helm-links.js';
import { asks, homePhones, live } from './helm-cards.js';
import { lookForm } from './looks.js';
import { strip } from './phone.js';
import { canRoute, chooseBackup, routeButton, routeName } from './helm-routing.js';

const DAYS = ['Sunday', 'Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday'];
const MODES = { open: 'Open hours', school: 'School hours', quiet: 'Quiet time', bed: 'Night' };
const setRules = (p, x, done) => act(api('PUT', `people/${p.id}/rules`, { ...find(p.id).rules, ...x }), done);

/* ---------- for now: open, hushed, days off ---------- */

const inMinutes = m => `${m === 30 ? 'Half an hour' : long(m)[0].toUpperCase() + long(m).slice(1)}`;
const till = m => clock(Date.now() + m * 6e4);

// openFor opens a phone for a while. When a kid would like to call a brother or a
// sister whose own phone is closed, that one opens too.
export function openFor(p, sib) {
  sheet(`Let ${p.name} talk now`, close => [
    h('p', `The whole crew can call ${p.name}, and ${p.name} can call them, whatever the hours and the friend time say.${sib ? ` ${sib.name}’s phone opens too.` : ''}`),
    h('div.choices', [15, 30, 60].map(m => h('button.choice', { onclick: async e => { if (await busy(e.currentTarget, () => act((async () => { if (sib) await api('POST', `people/${sib.id}/open`, { minutes: m }); return api('POST', `people/${p.id}/open`, { minutes: m }); })(), `Open until ${till(m)}`))) close(); } }, h('b', `Until ${till(m)}`), h('small', inMinutes(m))))),
    h('p.fine', 'Then the usual hours count again. You can close it earlier.'),
  ]);
}
// usual says whether the crew could call anyway, by the hours of the day.
const usual = p => p.now.who === 'crew' && p.now.friendMinutes !== 0;
const closeAgain = p => act(async () => { const c = !usual(p) && talking(p), how = c && await goodbye(p, c); return !c || how ? api('POST', `people/${p.id}/open`, { minutes: 0, call: how || undefined }) : {}; });

export function hush(p) {
  const a = always(p), all = a.length ? `Everybody but ${names(a.slice(0, 2))}${a.length > 2 ? ' …' : ''}` : 'Everybody';
  const note = h('p.fine'), morning = (() => { const m = minutesNow(); return (m < 420 ? 420 : 1860) - m; })();
  let friends = false;
  const say = () => { note.textContent = friends ? `Grown-ups in ${p.name}’s crew still get through.` : a.length ? `${names(a)} still ${a.length > 1 ? 'get' : 'gets'} through, because you let them call any time.` : 'Nobody gets through. You can let somebody call “any time” in the crew.'; };
  say();
  sheet(`Hush ${p.name}’s phone`, close => [
    pick('Who is hushed', [[false, all], [true, 'Friends']], false, v => { friends = v; say(); }), note,
    h('div.choices', [[30, 'For half an hour'], [60, 'For an hour'], [180, 'For three hours'], [morning, 'Until 7 am']].map(([m, name]) => h('button.choice', { onclick: async () => {
      const c = talking(p), mate = c && p.crew.find(x => x.id === c.peer.contact), hit = mate && !mate.always && !(friends && mate.grown), how = hit ? await goodbye(p, c) : '';
      if (hit && !how) return;
      if (await act(api('POST', `people/${p.id}/hush`, { minutes: m, friends, call: how }), `Hushed until ${till(m)}`)) close();
    } }, h('b', name), m < 200 && h('small', `Until ${till(m)}`)))),
    h('p.fine', p.devices.length && p.devices.every(d => d.noKeys) ? `${p.name}’s phone has no keypad, so it has no Help.` : `${p.name} can still press Help. It rings the captains on Ahoy at any hour. Help never dials a backup number.${p.devices.some(d => d.noKeys) ? ' The phone without a keypad has no Help.' : ''}`),
  ]);
}

// nowButton is the one thing a parent most likely wants from this phone right now.
export function nowButton(p) {
  if (p.now.open) return h('button.btn', { onclick: () => closeAgain(p) }, icon(usual(p) ? 'clock' : 'moon-stars'), usual(p) ? 'Usual hours' : 'Close again');
  if (p.now.hushed) return h('button.btn', { onclick: () => act(api('POST', `people/${p.id}/hush`, { minutes: 0 }), `${p.name}’s phone rings again`) }, icon('bell'), 'Let it ring');
  if (closed(p)) return h('button.btn.q', { onclick: () => openFor(p) }, icon('sun'), 'Open for now');
  return h('button.btn.q', { onclick: () => hush(p) }, icon('bell-slash'), 'Hush');
}

const date = (s, o = { weekday: 'long', month: 'long', day: 'numeric' }) => new Intl.DateTimeFormat('en-US', { timeZone: 'UTC', ...o }).format(new Date(s + 'T00:00Z'));
export const range = d => d.from === dateNow() && d.to === d.from ? 'Today' : d.from === dateNow(1) && d.to === d.from ? 'Tomorrow' : d.from === d.to ? date(d.from) : `${date(d.from, { month: 'short', day: 'numeric' })} to ${date(d.to, { month: 'short', day: 'numeric' })}`;

function daysOff(p) {
  const list = h('div.items'), from = h('input', { type: 'date', min: dateNow(), value: dateNow(1) }), to = h('input', { type: 'date', min: dateNow(), value: dateNow(1) });
  let who = [];
  const put = (d, no) => act(api('POST', 'off', { ...d, no, people: no ? [p.id] : who }), no ? `${range(d)}: the usual hours count` : `${range(d)} off`);
  const paint = () => {
    const off = (find(p.id)?.rules.off || []);
    list.replaceChildren(...off.map(d => h('div.item', disc('sun', true), h('span', h('b', range(d)), h('small', 'Hours like on a weekend')), h('button.round', { 'aria-label': `Take back ${range(d)}`, onclick: async () => { if (await put(d, true)) later(); } }, icon('x')))));
  };
  const later = () => setTimeout(paint, 250); // the Helm hears of the change a moment later
  from.onchange = () => { if (to.value < from.value) to.value = from.value; };
  sheet('Days off', () => {
    paint();
    who = kids().length > 1 ? [] : [p.id];
    return [h('p', 'For holidays and snow days. The hours and the friend time of weekends count, and the night before gets later too.'),
      list,
      kids().length > 1 && pick('For whom', [['all', 'All kids'], ['one', `Just ${p.name}`]], 'all', v => { who = v === 'one' ? [p.id] : []; }),
      h('div.pair', [0, 1].map(n => h('button.btn.q', { onclick: async () => { if (await put({ from: dateNow(n), to: dateNow(n) })) later(); } }, n ? 'Tomorrow' : 'Today'))),
      h('form', { onsubmit: async e => { e.preventDefault(); if (!from.value) return; if (await busy(e.submitter, () => put({ from: from.value, to: to.value || from.value }))) later(); } },
        h('div.two', field('First day', from), field('Last day', to)), h('button.btn.wide', { type: 'submit' }, 'Give these days off'))];
  });
}

/* ---------- setting it up together ---------- */

const store = { get: k => localStorage.getItem(k), set: k => localStorage.setItem(k, '1') };
const hoursSeen = id => `hours ${id}`;

// steps are what is left to do before a kid's first call, and who does it.
export function steps(p) {
  if (p.grown || store.get(`done ${p.id}`)) return [];
  const noScreen = p.devices.length > 0 && p.devices.every(d => d.kind === 'bridge'), others = p.crew.some(c => !c.family && !captains().some(q => q.id === c.person));
  const first = p.crew.findIndex(c => c.person === state.phone.you.id);
  const tip = !noScreen ? `Take ${p.name}’s phone, pick your flag and press Call`
    : first < 0 || first >= 9 ? 'Put yourself in the first nine places in the crew.'
    : p.devices.every(d => d.noKeys) ? `Press the button ${first + 1} ${first ? 'times' : 'time'}, then wait.` : `Dial ${first + 1} on the home phone.`;
  const list = [
    ['Together', 'Go through the hours', 'When may friends call? Talk it over, then set it.', !!store.get(hoursSeen(p.id)), () => go(`helm/p/${p.id}/hours`), 'clock'],
    ['Parent', 'Add the first friend or grandparent', 'You send a link. They say yes.', others || state.helm.invites.some(i => i.for === p.id && i.kind !== 'device'), () => addToCrew(p), 'user-plus'],
    ['Together', 'Set up a phone', 'A phone you built, a tablet, or an old cell phone.', p.devices.length > 0, () => addPhone(p), 'phone'],
    ['Kid', 'Pick a flag', noScreen ? 'A home phone has no screen, so pick it here.' : `The first thing on ${p.name}’s phone. It fills a friend’s screen.`, !!p.chose, () => editPerson(p), 'flag'],
    ['Together', 'Make the first call', `${noScreen ? tip : `${p.name} calls you from the next room.`} Pick up on “My phone”.`, state.helm.log.some(e => e.person === p.id && e.seconds > 0), () => toast(tip), 'phone-call'],
  ].map(([who, title, sub, done, on, i]) => ({ who, title, sub, done, on, icon: i }));
  if (list.every(s => s.done) || list.at(-1).done) return [];
  return list;
}

const stepList = p => {
  const list = steps(p);
  return list.length > 0 && h('section.card.together', h('h3', 'Set it up together'), h('p', `Five steps to ${p.name}’s first call.`),
    h('ol.items', list.map((s, i) => h('li', h('button.item', { class: s.done ? 'done' : '', onclick: s.on }, s.done ? disc('check', true) : h('span.disc', i + 1), h('span', h('i.who-does', s.who), h('b', s.title), !s.done && h('small', s.sub)), !s.done && icon('caret-right'))))),
    h('button.link', { onclick: () => { store.set(`done ${p.id}`); redraw(); } }, 'Put this list away'));
};

/* ---------- the page of a person ---------- */

export function person(id) {
  const p = find(id);
  if (!p) return notYet();
  const patch = (x, done) => act(api('PATCH', 'people/' + p.id, x), done), mine = !p.grown;
  return frame('', p.name, h('div.grid',
    state.helm.live.filter(c => c.person === p.id).map(live),
    asks([p]),
    h('section.card', h('div.item', flag(p.flag), h('span', h('b', p.grown && !p.crew.length ? 'Nobody in the crew yet' : sentence(p)), h('small', phoneLine(p))), !p.above && h('button.round', { 'aria-label': 'Change name and flag', onclick: () => editPerson(p) }, icon('pencil-simple'))),
      mine && p.now.rest && h('p', `${p.name} asked for quiet until ${until(p.now.rest)}. Any-time people still get through.`)),
    mine && !p.devices.length && homePhones(),
    stepList(p),
    crewCard(p),
    mine && hoursCard(p),
    mine && friendTime(p),
    card('Phones', h('p', p.devices.length ? '' : 'A phone you built, a tablet, a laptop, or an old cell phone.'),
      h('div.items', p.devices.map(device)),
      !p.above && h('button.btn.wide', { class: p.devices.length ? 'q' : '', onclick: () => addPhone(p) }, icon('plus'), p.devices.length ? 'Add another phone' : 'Set up a phone')),
    card('How it works',
      mine && toggle('Ring my phone too', p.alsoRing, v => patch({ alsoRing: v }), `When somebody calls ${p.name}, the grown-ups’ phones ring along`),
      toggle('Take messages', p.takesMessages, v => patch({ takesMessages: v }), 'Up to a minute, when a call is missed'),
      mine && p.takesMessages && toggle('Grown-ups can play them', !p.privateMessages, v => patch({ privateMessages: !v }), p.privateMessages ? `Only ${p.name} can play them now` : `${p.name} sees when you listened`),
      h('button.btn.q.wide', { onclick: () => dress(p) }, icon('paint-brush'), 'How this phone looks and works')),
    p.messages.length > 0 && card('Messages', h('p', p.grown ? '' : `${p.name} sees that you listened. It stays new for ${p.name}.`), h('div.stack', [...p.messages].reverse().slice(0, 12).map(m => strip(m, { mark: false })))),
  ), p.grown ? 'helm/home' : 'helm');
}

export function phoneLine(p) {
  if (!p.devices.length) return 'No phone yet';
  if (p.devices.some(d => d.online)) return 'Phone is switched on';
  return p.devices.some(d => d.push) ? 'Ahoy can send a notification' : 'No phone connected to Ahoy';
}

/* ---------- the crew ---------- */

const crewCard = p => h('section.card.crewcard', h('h3', 'The crew'), h('p', `Choose who ${p.name} can call and who can call back. Tap a flag to edit it.`),
  h('div.items', p.crew.map((c, i) => h('div.item', h('button.pickme', { 'aria-label': `Change ${c.name}`, onclick: () => contact(p, c.id) }, flag(c.flag), h('span', h('b', c.name), h('small', contactLine(p, c)))),
    i < 9 && p.devices.some(d => d.kind === 'bridge') && h('kbd', { title: `Key ${i + 1} calls ${c.name}` }, i + 1),
    c.waiting ? null : h('button.sw', { role: 'switch', 'aria-checked': String(c.in && c.out), 'aria-label': `${c.name} and ${p.name} can call each other`, onclick: () => both(p, c, !(c.in && c.out)) })))),
  h('button.btn.wide', { class: p.crew.length > 2 ? 'q' : '', onclick: () => addToCrew(p) }, icon('user-plus'), 'Add somebody'),
  p.crew.length > 1 && h('button.link', { onclick: () => sortCrew(p) }, 'Change the order'));

// save changes one person of a crew. When that closes a call that is going on,
// the captain says how.
async function save(p, c, x, done) {
  const call = (x.in === false || x.out === false) && talking(p, c.id), how = call ? await goodbye(p, call) : '';
  if (call && !how) return false;
  return act(api('PATCH', 'crew/' + c.id, { ...x, ...(how && { call: how }) }), done);
}
const both = (p, c, on) => save(p, c, { in: on, out: on }, on ? `${c.name} and ${p.name} can call each other` : `${c.name} is paused`);

const contactLine = (p, c) => c.waiting ? (c.digits ? 'Their family still has to confirm' : 'Their family took their yes back')
  : [!c.in && !c.out ? 'Paused' : !c.in ? `Only ${p.name} can call` : !c.out ? `Can only call ${p.name}` : c.always ? 'Any time, day and night' : '', c.break && `${p.name} is taking a break`,
    c.grown ? !c.always && 'Grown-up' : c.family ? 'Family' : c.home ? `Friend, ${c.home}` : 'Friend', c.via === 'number' && c.number, c.fallback && routeName(c), c.max && `${long(c.max)} a call`].filter(Boolean).join(', ');

const takenFlags = p => p.crew.map(c => c.flag.p);

export function contact(p, id) {
  const c = p.crew.find(c => c.id === id), name = h('input', { type: 'text', maxlength: 30, value: c.name }), tel = c.via === 'number' && h('input', { type: 'tel', maxlength: 24, value: c.number });
  let f = c.flag;
  sheet(c.name, close => [
    c.waiting && h('p.warnbox', c.digits ? `${c.name}’s family still has to confirm that it was you. If they ask for the numbers, say ${[...c.digits].join(' ')}.` : `${c.name}’s family took their yes back, so neither can call the other.`),
    c.break && h('p.warnbox', `${p.name} is taking a break from ${c.name}. Only ${p.name} can end it.`),
    routeButton(p, c, close),
    toggle(`${c.name} can call ${p.name}`, c.in, v => save(p, c, { in: v })),
    toggle(`${p.name} can call ${c.name}`, c.out, v => save(p, c, { out: v })),
    (c.grown || c.family) && toggle('Any time', c.always, v => save(p, c, { always: v }), 'At night, in quiet time and when the phone is hushed too'),
    field('Longest call', chooser([[0, 'No limit'], ...[10, 20, 30, 60].map(m => [m, long(m)])], c.max, v => save(p, c, { max: v }, 'Saved'))),
    h('details', h('summary', `What ${p.name}’s phone shows`), field('Name', name, `Only on ${p.name}’s phone`), tel && field('Number', tel), flagPicker(f, v => { f = v; }, takenFlags(p).filter(x => x !== c.flag.p)),
      h('button.btn.wide.q', { onclick: () => save(p, c, { name: name.value, flag: f, ...(tel && tel.value !== c.number && { number: tel.value }) }, 'Saved') }, 'Save')),
    c.via === 'number' && [toggle('A grown-up', c.grown, v => save(p, c, { grown: v }), 'Can call in school hours, and never uses up friend time'), h('p.fine', 'An ordinary number. Calls go over your phone line.')],
    h('button.link.bad', { onclick: async () => { if (await ask(`Take ${c.name} out of the crew?`, `${c.name} and ${p.name} can’t call each other any more.`, 'Take out', { danger: true }) && await act(api('DELETE', 'crew/' + c.id), `${c.name} is out of the crew`)) close(); } }, `Take ${c.name} out of the crew`),
  ]);
}

export function sortCrew(p) {
  let list = [...p.crew];
  sheet('The order of the crew', close => {
    const box = h('div.items');
    const paint = () => box.replaceChildren(...list.map((c, i) => h('div.item', h('kbd', i + 1), flag(c.flag), h('span', h('b', c.name)),
      h('button.round', { 'aria-label': `Move ${c.name} up`, disabled: i === 0, onclick: () => { list.splice(i - 1, 0, list.splice(i, 1)[0]); paint(); } }, icon('caret-up')),
      h('button.round', { 'aria-label': `Move ${c.name} down`, disabled: i === list.length - 1, onclick: () => { list.splice(i + 1, 0, list.splice(i, 1)[0]); paint(); } }, icon('caret-down')))));
    paint();
    return [h('p.fine', 'The first nine places are speed dials on the home phone. Changing the order changes who answers each key.'), box, h('button.btn.wide', { onclick: async () => { if (await act(api('PUT', `people/${p.id}/crew/order`, list.map(c => c.id)), 'Saved')) close(); } }, 'Save this order')];
  });
}

export function addToCrew(p) {
  const inside = state.helm.people.filter(q => q.id !== p.id && !p.crew.some(c => c.person === q.id)), lines = state.helm.lines.length, owner = state.helm.server.owner;
  sheet(`Who can call ${p.name}?`, close => {
    const then = f => () => { close(); f(); };
    const way = (i, title, sub, f) => h('button.item', { onclick: then(f) }, disc(i), h('span', h('b', title), h('small', sub)), icon('caret-right'));
    return h('div.items',
      inside.map(q => h('button.item', { onclick: async () => { if (await act(api('POST', `people/${p.id}/crew`, { person: q.id }), `${q.name} is in the crew`)) close(); } }, flag(q.flag), h('span', h('b', q.name), h('small', 'Has a phone in this home')), icon('plus'))),
      way('users', 'A friend', 'Their parent gets a link, and says yes for their family.', () => invite('friend', p)),
      way('user-plus', 'A grandparent or grown-up', 'They get a link and call from their own phone.', () => invite('guest', p)),
      p.crew.some(canRoute) && way('phone-call', 'A backup number', 'Try a grown-up’s cell if they miss the call on Ahoy. Keep one flag.', () => chooseBackup(p)),
      way('numpad', 'A phone number', lines ? 'Any ordinary phone, over your phone line.' : owner ? 'Any ordinary phone. You need a real phone number for that, and Ahoy shows you how to get one.' : 'Needs a phone line, and only the family that runs this Ahoy can connect one.', () => addNumber(p)));
  });
}

// addNumber puts an ordinary number in a crew. The home may have several lines: l is the one for the calls, if it matters.
export function addNumber(p, l) {
  if (!state.helm.lines.length) { if (state.helm.server.owner) go('helm/number'); return; }
  const name = h('input', { type: 'text', maxlength: 30, required: true, autocomplete: 'off' }), tel = h('input', { type: 'tel', maxlength: 24, required: true });
  let f = freeFlag(takenFlags(p)), grown = true;
  sheet('Add a phone number', close => h('form', { onsubmit: async e => { e.preventDefault(); if (await busy(e.submitter, () => act(api('POST', `people/${p.id}/crew`, { name: name.value, number: tel.value, flag: f, grown, line: l?.id }), `${name.value} is in the crew`))) close(); } },
    field('Name', name), field('Number', tel), pick('Who is it', [[true, 'A grown-up'], [false, 'A friend']], true, v => { grown = v; }), h('h3', 'Their flag'), flagPicker(f, v => { f = v; }, takenFlags(p)), h('button.btn.wide', { type: 'submit' }, 'Add to the crew')));
}

/* ---------- hours and friend time ---------- */

const hoursCard = p => {
  const off = (p.rules.off || []).filter(d => d.to >= dateNow());
  return card('Hours', h('p', p.school ? 'Today is a school day.' : off.some(d => d.from <= dateNow()) ? 'Today is a day off.' : 'No school today.'),
    bar(p.today, true), legend(p.today),
    h('div.pair', h('button.btn.q', { onclick: () => go(`helm/p/${p.id}/hours`) }, icon('clock'), 'Change hours'), nowButton(p)),
    h('button.item.off', { onclick: () => daysOff(p) }, disc('calendar-blank'), h('span', h('b', 'Days off'), h('small', off.length ? names(off.slice(0, 3).map(range)) : 'Holidays and snow days')), icon('caret-right')));
};

function friendTime(p) {
  const list = p.friends || [], most = Math.max(...list, 1), sum = list.reduce((a, b) => a + b, 0), note = h('p', { 'aria-live': 'polite' }), today = weekdayNow();
  const name = i => i === 6 ? 'Today' : DAYS[(today + i + 1) % 7], say = i => { note.textContent = `${name(i)}: ${list[i] ? long(list[i]) : 'no calls with friends'}.`; };
  const left = p.now.friendMinutes >= 0 ? `${p.now.friendMinutes} of ${p.now.ofMinutes} minutes left today.` : 'No limit today.';
  note.textContent = `${left}${sum ? ` ${long(sum)} in the last seven days.` : ''}`;
  return card('Time with friends', note,
    sum > 0 && h('div.week7', { role: 'group', 'aria-label': 'Minutes with friends on the last seven days' }, list.map((m, i) => h('button', { 'aria-label': `${name(i)}: ${m} minutes`, onclick: () => say(i), onmouseenter: () => say(i) },
      h('em', m === most || i === 6 ? m : ''), h('i', { class: i === 6 ? 'now' : '', style: { height: `${Math.round(64 * m / most)}px` } }), h('span', i === 6 ? 'Today' : name(i).slice(0, 2))))),
    h('div.two', field('On school days', chooser(MINUTES, p.rules.weekMinutes, v => setRules(p, { weekMinutes: v }, 'Saved'))), field('On other days', chooser(MINUTES, p.rules.endMinutes, v => setRules(p, { endMinutes: v }, 'Saved')))),
    h('p.fine', 'Calls with grown-ups and family never use it up. When it’s gone, a call gets a warning first.'));
}

let draft = null;
export function hours(id) {
  const p = find(id);
  if (!p) return notYet();
  if (draft?.id !== id) draft = { id, day: p.school ? 'week' : 'end', r: structuredClone(p.rules), was: JSON.stringify(p.rules) };
  store.set(hoursSeen(id));
  const { r } = draft, root = h('div.grid.narrow');
  const paint = () => {
    const blocks = r[draft.day], tidy = () => { blocks.sort((a, b) => a.start - b.start); blocks[0].start = 0; for (let i = 1; i < blocks.length; i++) if (blocks[i].start <= blocks[i - 1].start) blocks[i].start = Math.min(1435, blocks[i - 1].start + 5); paint(); };
    const night = d => { const b = r[d].at(-1); return b.mode === 'bed' && b.start >= 720 ? spell(b.start) : ''; };
    root.replaceChildren(
      h('section.card',
        pick('Which day', [['week', 'School days'], ['end', 'Other days']], draft.day, v => { draft.day = v; paint(); }),
        bar(blocks.map(b => ({ ...b, who: r.who[b.mode] }))),
        h('div.blocks', blocks.map((b, i) => h('div.block',
          i ? h('input', { type: 'time', step: 300, 'aria-label': 'From', value: `${String(Math.floor(b.start / 60)).padStart(2, '0')}:${String(b.start % 60).padStart(2, '0')}`, onchange: e => { const [x, y] = e.target.value.split(':').map(Number); if (!Number.isNaN(y)) { b.start = x * 60 + y; tidy(); } } }) : h('span.t', 'Midnight'),
          h('select', { 'aria-label': `What starts at ${spell(b.start)}`, onchange: e => { b.mode = Object.keys(MODES)[e.target.selectedIndex]; paint(); } }, Object.entries(MODES).map(([k, t]) => h('option', { selected: k === b.mode }, t))),
          i > 0 && h('button.round', { 'aria-label': `Remove the change at ${spell(b.start)}`, onclick: () => { blocks.splice(i, 1); paint(); } }, icon('minus'))))),
        blocks.length < 20 && h('button.link', { onclick: () => {
          let best = 0, gap = 0; // split the longest stretch
          blocks.forEach((b, i) => { const g = (blocks[i + 1]?.start ?? 1440) - b.start; if (g > gap) { gap = g; best = i; } });
          blocks.splice(best + 1, 0, { start: Math.round((blocks[best].start + gap / 2) / 15) * 15, mode: blocks[best].mode === 'quiet' ? 'open' : 'quiet' });
          paint();
        } }, icon('plus'), 'Add a change'),
        night('week') && night('end') && night('week') !== night('end') && h('p.fine', `Before a school day the night starts at ${night('week')}, before a free day at ${night('end')}. So a Friday is long and a Sunday is not.`)),
      h('section.card', h('h3', 'Who can call'),
        Object.entries(MODES).filter(([m]) => r.week.concat(r.end).some(b => b.mode === m)).map(([m, t]) => field(t, chooser([['crew', 'The whole crew'], ['grown', 'Grown-ups only'], ['none', 'Only “any time” people']], r.who[m], v => { r.who[m] = v; paint(); }))),
        h('p.fine', always(p).length ? `“Any time” people: ${names(always(p))}. Tap somebody in the crew to change that.` : 'Nobody is an “any time” person yet. Tap somebody in the crew to change that.')),
      h('section.card', h('h3', 'School days'), h('div.week', DAYS.map((d, i) => h('button', { 'aria-pressed': String(r.schoolDays[i]), 'aria-label': d, onclick: () => { r.schoolDays[i] = !r.schoolDays[i]; paint(); } }, d.slice(0, 2))))),
      h('section.card', h('h3', 'New friends start with'), field('Longest call', chooser([[0, 'No limit'], ...[10, 20, 30, 60].map(m => [m, long(m)])], r.longest || 0, v => { r.longest = v; }), 'You can change it for each friend')),
      h('button.btn.wide.save', { onclick: async e => { if (await busy(e.currentTarget, () => act(api('PUT', `people/${id}/rules`, { ...find(id).rules, week: r.week, end: r.end, who: r.who, schoolDays: r.schoolDays, longest: r.longest }), 'Hours saved'))) { draft = null; go('helm/p/' + id); } } }, 'Save the hours'));
  };
  paint();
  return frame('', `${p.name}’s hours`, root, 'helm/p/' + id);
}
export const leaveHours = () => { draft = null; };

/* ---------- who they are ---------- */

const STARTS = [['first', 'A first phone', 'Night from 8 pm. Half an hour with friends on school days.'], ['bigger', 'More time', 'Night from 9 pm. An hour with friends on school days.'], ['nearly', 'A lot of freedom', 'Night from 10 pm. Two hours with friends on school days. Their messages stay private, and your phone doesn’t ring along.']];

// startPicker chooses the hours a kid begins with.
export function startPicker(change) {
  const box = h('div.choices', { role: 'radiogroup', 'aria-label': 'What to start with' });
  for (const [k, t, sub] of STARTS) box.append(h('button.choice', { role: 'radio', 'aria-checked': String(k === 'bigger'), onclick: e => { for (const b of box.children) b.setAttribute('aria-checked', String(b === e.currentTarget)); change(k); } }, h('b', t), h('small', sub)));
  return box;
}

export function addKid() {
  const name = h('input', { type: 'text', maxlength: 30, required: true, autocomplete: 'off' });
  let start = 'bigger';
  sheet('Add a kid', close => h('form', { onsubmit: async e => {
    e.preventDefault();
    const r = await busy(e.submitter, () => act(api('POST', 'people', { name: name.value, start })));
    if (r) { close(); go('helm/p/' + r.id); }
  } }, field('First name', name), h('h3', 'Hours to start with'), startPicker(v => { start = v; }), h('p.fine', 'Only a start. You two can change all of it next.'), h('button.btn.wide', { type: 'submit' }, 'Add to this home')));
}

function editPerson(p) {
  const name = h('input', { type: 'text', maxlength: 30, value: p.name });
  let f = p.flag;
  sheet(p.name, close => [
    field('Name', name), h('h3', 'Flag'), flagPicker(f, v => { f = v; }, state.helm.people.filter(q => q.id !== p.id).map(q => q.flag.p)),
    h('button.btn.wide', { onclick: async e => { if (await busy(e.currentTarget, () => act(api('PATCH', 'people/' + p.id, { name: name.value, flag: f }), 'Saved'))) close(); } }, 'Save'),
    p.grown && !isMe(p) && toggle('Can use the Helm', p.captain, v => act(api('PATCH', 'people/' + p.id, { captain: v })), 'A captain. They can change everything here, like you'),
    !isMe(p) && h('button.link.bad', { onclick: async () => {
      if (!await ask(`Remove ${p.name}?`, `${p.name}’s phones stop working, and their crew, messages and calls are deleted. This can’t be undone.`, `Remove ${p.name}`, { danger: true })) return;
      if (await act(api('DELETE', 'people/' + p.id), `${p.name} was removed`)) { close(); go('helm'); }
    } }, `Remove ${p.name} from this home`),
  ]);
}

function dress(p) {
  let timer;
  const later = l => { clearTimeout(timer); timer = setTimeout(() => act(api('PATCH', 'people/' + p.id, { look: l })), 400); };
  sheet(`${p.name}’s phone`, () => lookForm(p.look, later, { helm: true }));
}
