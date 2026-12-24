// What every page of the Helm is made of.
import { state } from './link.js';
import { clock, h, icon, mark, minutesNow, names, sheet, spell, telephone, until } from './ui.js';

export const go = where => { location.hash = where; };
export const redraw = () => dispatchEvent(new HashChangeEvent('hashchange'));

export const find = id => state.helm.people.find(p => p.id === id);
export const kids = () => state.helm.people.filter(p => !p.grown);
export const captains = () => state.helm.people.filter(p => p.captain);
export const guests = () => state.helm.people.filter(p => p.grown && !p.captain);
export const isMe = p => p.id === state.phone.you.id;

// A family brings its own calling service, whichever it likes. Callcentric is the one that the guide knows button by button,
// for those who have none yet. ours says whether a line goes there.
export const CALLCENTRIC = 'sip.callcentric.net';
export const ours = l => l.server === CALLCENTRIC || /(^|\.)callcentric\.(com|net)(:\d+)?$/i.test(l.server);

// company says whether a line goes to a calling service. The other lines go to a phone system in the house: its address is
// one of the home network, or of the family's own Tailscale.
const HOUSE = /^(127|10|192\.168|172\.(1[6-9]|2\d|3[01])|100\.(6[4-9]|[7-9]\d|1[01]\d|12[0-7]))\.[\d.]+$|(^|\.)fritz\.box$|\.(local|localdomain|lan|home|internal|home\.arpa|ts\.net)$|^[^.]+$/i;
export const company = l => ours(l) || !HOUSE.test(l.server.replace(/:\d+$/, ''));

// sure says that 911 works over a line, and that a captain has said the address is right.
export const sure = l => l.emergency && !!l.confirmed;

// moved says whether x gives a line that calls 911 another number. 911 may know the address of the old one only.
// The one that others see counts letter by letter, because some calling services want it with a + and some without.
const bare = n => (n || '').replace(/[ ().-]/g, ''), plain = n => bare(n).replace('+', '').replace(/^1(?=\d{10}$)/, '');
export const moved = (l, x) => !!l?.emergency && (!!l.number && plain(x.number) !== plain(l.number) || x.callerId !== undefined && bare(x.callerId) !== bare(l.callerId));

// numberOf is the number of a line, so that it can be typed again. On a line of another country, one from the US needs a +, too.
export const numberOf = l => l.number?.length > 7 && l.country !== '1' ? '+' + l.number : telephone(l.number);

// keyless says that the family has a telephone with nothing but a button. Nobody can dial a number on it.
export const keyless = () => state.helm.people.some(p => p.devices.some(d => d.noKeys));

/* ---------- the frame ---------- */

const TABS = [['helm', 'users', 'Kids'], ['helm/log', 'clock', 'Calls'], ['helm/home', 'gear', 'Settings']];
export function frame(at, title, inside, back) {
  return h('main.scr.helm',
    h('header.top',
      back ? h('button.round', { 'aria-label': 'Back', onclick: () => go(back) }, icon('arrow-left')) : mark(),
      h('b', back ? '' : state.helm.home.name),
      h('button.pill', { onclick: () => go('') }, icon('phone'), 'My phone')),
    h('h1', title), inside,
    h('nav.tabs', { 'aria-label': 'The Helm' }, TABS.map(([to, i, name]) => h('button', { 'aria-current': to === at ? 'page' : null, onclick: () => go(to) }, icon(to === at ? i + '-fill' : i), name))));
}

export const card = (title, ...inside) => h('section.card', title && h('h3', title), ...inside);
export const row = (f, title, sub, end, onclick) => h(onclick ? 'button.item' : 'div.item', { onclick }, f, h('span', h('b', title), sub && h('small', sub)), end || (onclick && icon('caret-right')));
export const disc = (name, on) => h('span.disc', { class: on ? 'on' : '' }, icon(name));

export function chooser(list, value, change) {
  if (!list.some(([v]) => v === value)) list = [...list, [value, typeof value === 'number' ? long(value) : String(value)]];
  const s = h('select', { onchange: () => change(list[s.selectedIndex][0]) }, list.map(([v, t]) => h('option', { selected: v === value }, t)));
  return s;
}

// long says a number of minutes: "45 minutes", "1½ hours".
export const long = m => m < 60 || m % 30 ? (m > 60 ? `${Math.floor(m / 60)} h ${m % 60} min` : m === 1 ? '1 minute' : `${m} minutes`) : m === 60 ? '1 hour' : `${Math.floor(m / 60)}${m % 60 ? '½' : ''} hours`;
export const MINUTES = [[0, 'No limit'], ...[15, 30, 45, 60, 90, 120, 180].map(m => [m, long(m)])];

/* ---------- the day as a bar ---------- */

export const WHO = { crew: 'The whole crew can call', grown: 'Grown-ups only', none: 'Only “any time” people' };

export function bar(slots, now) {
  const at = m => `${m / 14.4}%`, end = i => slots[i + 1]?.start ?? 1440;
  return [h('div.daybar', { 'aria-hidden': 'true' }, slots.map((b, i) => h('i', { class: b.who, style: { left: at(b.start), width: at(end(i) - b.start) } })), now && h('u', { style: { left: at(minutesNow()) } })),
    h('div.hrs', { 'aria-hidden': 'true' }, h('span', 'midnight'), h('span', 'noon'), h('span', 'midnight')),
    h('p.unseen', slots.map(s => `From ${spell(s.start)}: ${WHO[s.who]}.`).join(' '))];
}
export const legend = slots => h('ul.legend', { 'aria-hidden': 'true' }, Object.entries(WHO).filter(([w]) => slots.some(s => s.who === w)).map(([w, t]) => h('li', h('i', { class: w }), t)));

/* ---------- what is going on ---------- */

const some = list => names(list.length > 3 ? [...list.slice(0, 3), `${list.length - 3} more`] : list);
// always are the people who get through at any hour.
export const always = p => p.crew.filter(c => c.always && c.in && !c.waiting).map(c => c.name);

export function sentence(p) {
  const n = p.now, u = n.until ? ` until ${until(n.until)}` : '', a = always(p), only = a.length ? `Only ${some(a)} can call` : 'Nobody can call';
  if (!p.crew.length) return 'Nobody in the crew yet';
  if (n.open) return `Open for the whole crew until ${until(n.open)}`;
  if (n.hushed) return n.friends ? `Friends are hushed until ${until(n.hushed)}. Grown-ups can call.` : `Hushed until ${until(n.hushed)}. ${only}.`;
  if (n.who === 'crew') return n.friendMinutes === 0 ? `Friend time is used up for today. Grown-ups can call${u}.` : `The whole crew can call${u}`;
  return `${n.label}${u}. ${n.who === 'grown' ? 'Grown-ups can call' : only}.`;
}

// closed says whether the kid's friends can't get through right now.
export const closed = p => !p.now.open && (!!p.now.hushed || p.now.who !== 'crew' || p.now.friendMinutes === 0);

export const talking = (p, contact) => state.helm.live.find(c => c.person === p.id && c.state === 'live' && (!contact || c.peer.contact === contact));

// goodbye asks what becomes of a call that is going on when its phone closes. It
// gives 'goodbye', 'end' or 'finish', or nothing when somebody changed their mind.
export const goodbye = (p, call) => new Promise(done => {
  let said;
  sheet('A call is going on', close => [
    h('p', `${p.name} is talking with ${call.peer.name} right now.`),
    h('div.choices', [['goodbye', 'Let them say goodbye', 'Two more minutes, and both phones say so'], ['finish', 'Let this call finish', 'The change counts from the next call'], ['end', 'End it now', '']].map(([k, t, sub]) =>
      h('button.choice', { onclick: () => { said = k; close(); } }, h('b', t), sub && h('small', sub)))),
  ], { onclose: () => done(said) });
});

export const when = d => clock(new Date(d));

// The page came too early: somebody who was just added comes with the next news.
// Who doesn't, is gone.
export function notYet() {
  const at = location.hash;
  setTimeout(() => { if (location.hash === at && !find(at.split('/')[2])) go('helm'); }, 1500);
  return h('main.scr.helm', h('p.sub', 'One moment…'));
}
