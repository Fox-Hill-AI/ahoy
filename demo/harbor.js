// A pretend server for the try-out page. It does what the real one in
// internal/server does, for three phones that live in frames of one page, and
// it plays the people who have no phone here. Nothing leaves the page.
{
const MIN = 60000, LONG = 60; // LONG: seconds a message may last
const COLORS = { bolt: ['lagoon', 'doubloon'], cat: ['doubloon', 'rum'], octopus: ['flare', 'sail'], ghost: ['berry', 'sail'], anchor: ['lagoon', 'sail'], teacup: ['berry', 'dusk'], whale: ['shallows', 'rum'], crown: ['rum', 'dusk'], key: ['doubloon', 'berry'], fishbone: ['dusk', 'rum'], heart: ['sail', 'berry'], parrot: ['shallows', 'berry'], ship: ['dusk', 'lagoon'] };
const F = p => ({ p, a: COLORS[p][0], b: COLORS[p][1] });
let n = 0;
const id = k => k + ++n, wait = ms => new Promise(ok => setTimeout(ok, ms));

/* ---------- time ---------- */

const formats = {};
// when reads a moment the way a clock in that place shows it.
function when(t, tz) {
  const f = formats[tz] ||= new Intl.DateTimeFormat('en-US', { timeZone: tz, hourCycle: 'h23', year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', second: '2-digit', weekday: 'short' });
  const p = Object.fromEntries(f.formatToParts(t).map(x => [x.type, x.value]));
  return { date: `${p.year}-${p.month}-${p.day}`, y: +p.year, mo: +p.month - 1, d: +p.day, min: +p.hour * 60 + +p.minute, day: ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat'].indexOf(p.weekday), wall: Date.UTC(+p.year, +p.month - 1, +p.day, +p.hour, +p.minute, +p.second) };
}
// moment is the other way around: minutes after midnight, some days from now.
function moment(t, tz, days, minutes) {
  const w = when(t, tz), wall = Date.UTC(w.y, w.mo, w.d + days, 0, minutes), guess = wall - (w.wall - Math.floor(t / 1000) * 1000);
  return guess + wall - when(guess, tz).wall;
}
// zoneFor finds a place on earth where the clock stands inside these minutes.
function zoneFor(from, to) {
  const now = new Date(), m = now.getUTCHours() * 60 + now.getUTCMinutes();
  for (let h = -12; h <= 14; h++) { const at = (m + h * 60 + 1440) % 1440; if (at >= from && at < to) return h === 0 ? 'Etc/GMT' : `Etc/GMT${h > 0 ? '-' : '+'}${Math.abs(h)}`; }
}

/* ---------- the rules, as in rules/rules.go ---------- */

const LABEL = { open: 'Open hours', school: 'School hours', quiet: 'Quiet time', bed: 'Night' };
const b = (start, mode) => ({ start, mode });
const usual = tz => ({
  week: [b(0, 'bed'), b(420, 'open'), b(495, 'school'), b(900, 'open'), b(1050, 'quiet'), b(1110, 'open'), b(1260, 'bed')],
  end: [b(0, 'bed'), b(480, 'open'), b(1050, 'quiet'), b(1110, 'open'), b(1320, 'bed')],
  schoolDays: [0, 1, 2, 3, 4, 5, 6].map(d => (d > 0 && d < 6) || d === when(Date.now(), tz).day),
  who: { open: 'crew', school: 'grown', quiet: 'none', bed: 'none' }, dailyMinutes: 60,
});
const free = () => ({ week: [b(0, 'open')], end: [b(0, 'open')], schoolDays: [false, true, true, true, true, true, false], who: { open: 'crew', school: 'crew', quiet: 'crew', bed: 'crew' }, dailyMinutes: 0 });
const plan = (r, t, tz) => { const w = when(t, tz); return !r.schoolDays[w.day] || r.dayOff === w.date ? r.end : r.week; };
const mode = (r, t, tz) => plan(r, t, tz).findLast(x => x.start <= when(t, tz).min).mode;
function* changes(r, t, tz) { for (let d = 0; d < 9; d++) for (const x of plan(r, moment(t, tz, d, 720), tz)) { const at = moment(t, tz, d, x.start); if (at > t) yield [at, x.mode]; } }
const minutes = (r, t, tz) => r.dailyMinutes > 0 && r.extraDay === when(t, tz).date ? r.dailyMinutes + r.extra : r.dailyMinutes;
const hushed = (r, grown) => new Date(r.hushUntil || 0) > Date.now() && !(r.hushFriends && grown);

function decide(p, c, way) {
  const r = p.rules, t = Date.now(), tz = p.home.tz, m = mode(r, t, tz), no = (why, until) => ({ why, until, mode: m });
  if (!c) return no('not-in-crew');
  if (c.waiting) return no('waiting');
  if (!c[way]) return no(way + '-off');
  let limit = c.max ? c.max * MIN : 0;
  const cap = x => { if (!limit || x < limit) limit = x; };
  if (c.always) return { ok: true, limit };
  if (hushed(r, c.grown)) return no('hushed', +new Date(r.hushUntil));
  const lets = m => r.who[m] === 'crew' || (r.who[m] === 'grown' && c.grown), open = lets(m);
  let turn = 0;
  for (const [at, to] of changes(r, t, tz)) if (lets(to) !== open) { turn = at; break; }
  if (!open) return no('hours', turn);
  if (turn) cap(turn - t);
  const all = minutes(r, t, tz);
  if (all > 0 && !c.grown) { const left = all * MIN - p.used; if (left <= 0) return no('minutes', moment(t, tz, 1, 0)); cap(left); }
  return { ok: true, limit };
}

/* ---------- what it says, as in internal/server/say.go ---------- */

function clock(at, tz) {
  const w = when(at, tz), now = when(Date.now(), tz), h = Math.floor(w.min / 60), m = w.min % 60;
  const s = `${h % 12 || 12}${m ? ':' + String(m).padStart(2, '0') : ''} ${h < 12 ? 'am' : 'pm'}`;
  return at - Date.now() > 20 * 60 * MIN ? `on ${['Sunday', 'Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday'][w.day]} at ${s}` : w.date === now.date ? 'at ' + s : 'tomorrow at ' + s;
}
const sayMine = (d, name, tz) => ({
  'not-in-crew': 'That one isn’t in your crew yet. Ask a grown-up.', waiting: `${name}’s family hasn’t said yes yet.`, 'out-off': `This phone can’t call ${name}. Ask a grown-up.`,
  hushed: d.until && `This phone is hushed. Try again ${clock(d.until, tz)}.`, minutes: 'That’s all the friend time for today. You can ask a captain for more.',
  hours: `${{ school: 'It’s school hours', quiet: 'It’s quiet time', bed: 'It’s night' }[d.mode] || 'It’s not calling time'}.${d.until ? ` You can call ${name} ${clock(d.until, tz)}.` : ''}`,
}[d.why]);
const sayStop = (why, name) => ({ declined: `${name} can’t talk right now.`, 'no-answer': 'Nobody answered. Try again later.', busy: `${name} is on another call.`, offline: `${name}’s phone isn’t switched on.`, 'time-up': 'Time’s up. Good talk!', 'ended-by-captain': 'A grown-up ended the call.', removed: 'This call can’t go on. Ask a grown-up.' }[why] || '');

/* ---------- who lives here ---------- */

const homes = {}, people = {}, calls = {}, sounds = {};
let log = [], invites = [], lines = [], reach = () => {}, tellStage = () => {}, soon;

const house = (k, name) => (homes[k] = { id: k, name, tz: zoneFor(900, 960), keepLog: 30, keepMessages: 30 });
const person = (k, home, name, flag, x = {}) => (people[k] = { id: k, home: homes[home], name, flag: F(flag), grown: false, captain: false, chose: true, rules: x.grown ? free() : usual(homes[home].tz), alsoRing: false, takesMessages: true, look: {}, crew: [], devices: [], messages: [], asks: [], used: 0, here: true, ...x });
const knows = (a, k, x = {}) => people[a].crew.push({ id: id('c'), person: k, in: true, out: true, always: false, max: 0, grown: people[k].grown, ...x });
const both = (a, k, x, y = x) => { knows(a, k, x); knows(k, a, y); };
const phone = (name, x = {}) => ({ id: id('d'), name, kind: 'app', app: 'web', online: true, push: false, lastSeen: new Date(), ...x });

house('harbor', 'Harbor Street'); house('mill', 'Mill Lane'); house('hill', 'Hill Road'); house('old', 'Old Mill');
person('dad', 'harbor', 'Dad', 'anchor', { grown: true, captain: true, devices: [phone('Dad’s phone')] });
person('juniper', 'harbor', 'Juniper', 'bolt', { devices: [phone('Old tablet'), phone('Kitchen phone', { kind: 'bridge', app: 'Ahoy Bridge' })], used: 22 * MIN });
person('grandma', 'harbor', 'Grandma', 'teacup', { grown: true, devices: [phone('Grandma’s iPad')] });
person('mia', 'mill', 'Mia', 'cat', { used: 9 * MIN });
person('kim', 'mill', 'Kim', 'crown', { grown: true, captain: true });
person('theo', 'hill', 'Theo', 'octopus', { rules: free() });
person('zoe', 'old', 'Zoe', 'ghost', { rules: free() });
both('juniper', 'dad', { always: true });
both('juniper', 'mia', { max: 30 });
both('juniper', 'theo', { max: 30 });
both('juniper', 'zoe', { max: 30 });
both('juniper', 'grandma', { always: true });
people.juniper.crew.push({ id: id('c'), number: '15550100142', name: 'Uncle Mo', flag: F('whale'), grown: true, in: true, out: true, always: true, max: 0 });
both('mia', 'kim', { always: true }); both('mia', 'theo', { max: 30 }); both('mia', 'zoe', { max: 30 });
lines.push({ id: 'l1', name: 'Home number', server: '192.168.1.20', transport: 'udp', user: 'ahoy', country: '1', prefix: '', register: true, rings: ['juniper'], emergency: false, state: 'ready' });

// The people without a phone here are played: who picks up, how fast, and what they do then.
const PLAYED = { theo: { in: 2600, says: 'boing' }, grandma: { in: 3400, says: 'clap' }, kim: { in: 3000 }, number: { in: 3800 } };

const mate = (p, k) => p.crew.find(c => c.person === k);
const peerOf = c => c.person ? { contact: c.id, name: people[c.person].name, flag: people[c.person].flag, grown: c.grown, via: 'ahoy' } : { contact: c.id, name: c.name, flag: c.flag, grown: c.grown, number: c.number, via: 'number' };
const asPeer = p => ({ name: p.name, flag: p.flag, grown: p.grown, via: 'ahoy' });

function may(p, c) {
  const d = decide(p, c, 'out'), name = c ? peerOf(c).name : '';
  if (!d.ok) return { why: d.why, until: d.until, say: sayMine(d, name, p.home.tz) };
  if (!c.person) return { ok: true, limit: d.limit };
  const them = people[c.person], t = decide(them, mate(them, p.id), 'in'), resting = ['hushed', 'hours', 'minutes'].includes(t.why);
  if (!t.ok) return { why: resting ? (them.home === p.home ? t.why : 'their-hours') : 'waiting', until: them.home === p.home ? t.until : 0, message: resting && them.takesMessages, say: resting ? `${name}’s phone is resting. Try again later.` : `${name} can’t be called from this phone. Ask a grown-up.` };
  return { ok: true, limit: Math.min(d.limit || Infinity, t.limit || Infinity) };
}

/* ---------- what a phone and the Helm see ---------- */

const iso = t => t ? new Date(t).toISOString() : undefined;
function nowOf(p) {
  const t = Date.now(), tz = p.home.tz, m = mode(p.rules, t, tz), all = minutes(p.rules, t, tz);
  let until;
  for (const [at, to] of changes(p.rules, t, tz)) if (to !== m) { until = at; break; }
  return { mode: m, label: LABEL[m], who: p.rules.who[m], until: iso(until), hushed: hushed(p.rules) ? p.rules.hushUntil : undefined, friendMinutes: all ? Math.max(0, Math.ceil((all * MIN - p.used) / MIN)) : -1, ofMinutes: all };
}
const asks = p => p.asks.map(a => ({ ...a }));
function phoneView(p) {
  return {
    v: 1, server: 'demo', device: p.devices[0]?.id || '', home: p.home.name, tz: p.home.tz, look: p.look, now: nowOf(p), emergency: false,
    you: { id: p.id, name: p.name, flag: p.flag, grown: p.grown, captain: p.captain, chose: p.chose },
    crew: p.crew.map((c, i) => { const m = may(p, c); return { ...peerOf(c), id: c.id, key: i < 9 ? i + 1 : 0, can: !!m.ok, why: m.why, say: m.say, until: iso(m.until), here: c.person ? people[c.person].here : false }; }),
    messages: p.messages, asks: asks(p),
    calls: log.filter(l => l.from === p.id || l.to === p.id).map(l => { const out = l.from === p.id, c = mate(p, out ? l.to : l.from) || p.crew.find(c => c.number && c.number === l.number); return { id: l.id, peer: c ? peerOf(c) : { ...(out ? l.toPeer : l.fromPeer), contact: '' }, out, at: iso(l.at), seconds: l.seconds, why: l.why }; }).slice(0, 30),
    today: plan(p.rules, Date.now(), p.home.tz).map(x => ({ ...x, who: p.rules.who[x.mode] })),
  };
}
function helmView(me) {
  const all = Object.values(people).filter(p => p.home === me.home);
  return {
    home: me.home, lines, invites,
    people: all.map(p => ({ ...p, home: undefined, now: nowOf(p), asks: asks(p), messages: p.grown && p !== me ? [] : p.messages, devices: p.devices.map((d, i) => ({ ...d, this: p === me && !i })),
      crew: p.crew.map(c => { const d = decide(p, c, 'in'); return { ...peerOf(c), id: c.id, in: c.in, out: c.out, always: c.always, max: c.max, waiting: c.waiting, can: !!d.ok, why: d.why, home: c.person && people[c.person].home !== p.home ? people[c.person].home.name : undefined }; }) })),
    live: Object.values(calls).flatMap(c => [[c.from, c.toPeer, true], [c.to, c.fromPeer, false]].filter(([k]) => people[k]?.home === me.home).map(([k, peer, out]) => ({ id: c.id, person: k, peer, out, state: c.live ? 'live' : 'ringing', started: iso(c.live || c.at), ends: iso(c.ends) }))),
    log: log.flatMap(l => [people[l.from]?.home === me.home && { ...l, person: l.from, peer: l.toPeer, out: true }, people[l.to]?.home === me.home && { ...l, person: l.to, peer: l.fromPeer, out: false }].filter(Boolean)).map(l => ({ ...l, at: iso(l.at) })),
    server: { version: 'demo', url: 'https://ahoy.example.com', secure: true, relay: true, owner: true, others: Object.values(homes).filter(h => h !== me.home).map(h => ({ id: h.id, name: h.name, people: Object.values(people).filter(p => p.home === h).length })) },
  };
}

const watching = new Set(), here = new Set();
function refresh() { clearTimeout(soon); soon = setTimeout(() => { for (const k of here) { reach(k, { type: 'phone', phone: phoneView(people[k]) }); if (watching.has(k)) reach(k, { type: 'helm', helm: helmView(people[k]) }); } }, 15); }
setInterval(refresh, 15000);
const word = (k, why, say) => { if (here.has(k)) reach(k, { type: 'bell', why, say }); };

/* ---------- calls ---------- */

const talking = k => Object.values(calls).find(c => c.from === k || c.to === k || c.also === k);
const may60 = {}; // who may leave whom a message

function dial(k, m) {
  const p = people[k], ref = m.ref;
  const no = x => reach(k, { type: 'refused', ref, ...x });
  if (/^(911|112|999)$/.test(m.to.digits || '')) { word('dad', 'alert', `${p.name} tried to call ${m.to.digits}. This phone can’t.`); return no({ why: 'no-emergency', say: `This phone can’t call ${m.to.digits}. Find a grown-up or another phone.` }); }
  if (talking(k)) return no({ why: 'busy', say: 'This phone is already on a call.' });
  const digits = m.to.digits || '';
  const c = m.to.help ? null : digits ? (digits.length === 1 ? p.crew[digits - 1] : p.crew.find(c => c.number?.endsWith(digits))) : p.crew.find(c => c.id === m.to.contact);
  const v = m.to.help ? { ok: true } : may(p, c), peer = m.to.help ? { name: 'A grown-up', grown: true, help: true, via: 'ahoy' } : c && peerOf(c);
  if (!v.ok) {
    if (v.message) may60[k] = c.person;
    return no({ why: v.why, say: v.say, until: iso(v.until), peer, message: v.message ? LONG : undefined });
  }
  const to = m.to.help ? (k === 'mia' ? 'kim' : 'dad') : c.person;
  if (to && talking(to)) return no({ why: 'busy', say: sayStop('busy', peer.name), peer });
  const theirs = to && mate(people[to], k), call = calls[id('call')] = { id: 'call' + n, from: k, to, number: c?.number, at: Date.now(), toPeer: peer, fromPeer: { ...(theirs ? peerOf(theirs) : asPeer(p)), help: m.to.help }, limit: v.limit && v.limit < Infinity ? v.limit : 0, friend: !peer.grown, help: m.to.help, up: new Set() };
  reach(k, { type: 'calling', ref, call: call.id, peer, state: 'trying' });
  refresh();
  setTimeout(() => {
    if (!calls[call.id]) return;
    reach(k, { type: 'calling', ref, call: call.id, peer, state: 'ringing' });
    if (here.has(to)) { reach(to, { type: 'ring', call: call.id, peer: call.fromPeer }); tellStage('ring', { who: to, from: p.name }); }
    const played = !here.has(to) && PLAYED[to || 'number'];
    if (played) call.timer = setTimeout(() => join(call), played.in);
    else call.timer = setTimeout(() => end(call, 'no-answer'), here.has(to) ? 45000 : 9000);
  }, 700);
}

function join(c) {
  clearTimeout(c.timer);
  c.joined = true;
  if (here.has(c.to)) tellStage('quiet', { who: c.to });
  reach(c.from, { type: 'join', call: c.id, peer: c.toPeer, offer: true, ice: [], round: 1, limit: Math.round(c.limit / 1000) });
  if (here.has(c.to)) reach(c.to, { type: 'join', call: c.id, peer: c.fromPeer, ice: [], round: 1, limit: Math.round(c.limit / 1000) }); else c.up.add(c.to);
}

function live(c, k) {
  c.up.add(k);
  if (c.live || c.up.size < 2) return;
  c.live = Date.now();
  clock2(c);
  for (const x of [c.from, c.to]) if (here.has(x)) reach(x, { type: 'live', call: c.id, limit: Math.round(c.limit / 1000) });
  const played = !here.has(c.to) && PLAYED[c.to];
  if (played?.says) setTimeout(() => calls[c.id] && reach(c.from, { type: 'sound', call: c.id, sound: played.says }), 2500);
  tellStage('live', { a: c.from, b: c.to });
  refresh();
}
function clock2(c) { // the clock of a call with a limit
  clearTimeout(c.warn); clearTimeout(c.stop);
  if (!c.limit) return;
  c.ends = c.live + c.limit;
  const left = c.ends - Date.now();
  if (left > MIN) c.warn = setTimeout(() => { for (const x of [c.from, c.to]) if (here.has(x)) reach(x, { type: 'warn', call: c.id, limit: 60 }); }, Math.min(left - MIN, 2 ** 31 - 1));
  c.stop = setTimeout(() => end(c, 'time-up'), Math.min(left, 2 ** 31 - 1));
}

function end(c, why, by) {
  if (!calls[c.id]) return;
  delete calls[c.id];
  for (const t of [c.timer, c.warn, c.stop]) clearTimeout(t);
  tellStage('quiet', { who: c.to });
  const seconds = c.live ? Math.max(1, Math.round((Date.now() - c.live) / 1000)) : 0;
  if (seconds && c.friend) for (const k of [c.from, c.to]) if (people[k]) people[k].used += seconds * 1000;
  const note = !c.help && !seconds && c.to && ['no-answer', 'declined', 'offline'].includes(why) && people[c.to].takesMessages;
  if (note) may60[c.from] = c.to;
  for (const k of [c.from, c.to]) if (here.has(k) && k !== by) reach(k, { type: 'stop', call: c.id, why, say: sayStop(why, k === c.from ? c.toPeer.name : c.fromPeer.name), message: k === c.from && note ? LONG : undefined });
  if (homes.harbor.keepLog) log.unshift({ id: c.id, from: c.from, to: c.to || '', number: c.number, toPeer: c.toPeer, fromPeer: c.fromPeer, at: c.at, seconds, why });
  refresh();
}

function up(k, m) {
  const c = calls[m.call];
  switch (m.type) {
    case 'hello': here.add(k); reach(k, { type: 'phone', phone: phoneView(people[k]) }); break;
    case 'watch': watching.add(k); reach(k, { type: 'helm', helm: helmView(people[k]) }); break;
    case 'ping': reach(k, { type: 'pong' }); break;
    case 'dial': dial(k, m); break;
    case 'answer': if (c && !c.joined) join(c); else if (!c) reach(k, { type: 'stop', call: m.call, why: 'hung-up', say: '' }); break;
    case 'hangup': if (c) end(c, c.live ? 'hung-up' : k === c.from ? 'hung-up' : 'declined', k); break;
    case 'media': if (c?.joined && m.state === 'connected') live(c, k); break;
    case 'sound':
      if (!c?.live) break;
      for (const x of [c.from, c.to]) if (x !== k && here.has(x)) reach(x, { type: 'sound', call: c.id, sound: m.sound });
      if (!here.has(c.to) && PLAYED[c.to]) setTimeout(() => calls[c.id] && reach(k, { type: 'sound', call: c.id, sound: ['quack', 'toot', 'meow', 'drum'][n++ % 4] }), 1300);
      tellStage('sound', {});
  }
}

/* ---------- requests ---------- */

const no = (say, status = 409) => { throw { status, say }; };
const DEMO = 'That needs a real server. This page only pretends.';
const contact = k => { for (const p of Object.values(people)) for (const c of p.crew) if (c.id === k) return [p, c]; no('It isn’t there any more.', 404); };
const kid = k => people[k] || no('It isn’t there any more.', 404);
const drop = (a, k) => { if (people[a]) people[a].crew = people[a].crew.filter(c => c.person !== k); };
const apart = k => { for (const c of Object.values(calls)) if (c.from === k || c.to === k) end(c, 'removed'); };

const routes = [
  ['GET info', () => ({ signedIn: true, needsSetup: false })],
  ['POST me/renew', () => ({})],
  ['PUT me/look', (k, _, x) => { people[k].look = x; }],
  ['PUT me/flag', (k, _, x) => { people[k].flag = x; people[k].chose = true; tellStage('flag', { who: k }); }],
  ['PUT me/push', () => no(DEMO)],
  ['POST me/asks', (k, _, x) => {
    const p = people[k];
    if (p.asks.some(a => a.kind === x.kind && (a.name || '').toLowerCase() === (x.name || '').toLowerCase())) no('You already asked. A captain sees it at the Helm.');
    p.asks.push({ id: id('a'), kind: x.kind, name: x.name || '', at: iso(Date.now()) });
    const say = x.kind === 'time' ? `${p.name} asks for more friend time today.` : `${p.name} would like to call ${x.name}.`;
    if (p.home === homes.harbor) word('dad', 'ask', say); else setTimeout(() => { p.asks = []; if (x.kind === 'time') { const d = when(Date.now(), p.home.tz).date; p.rules.extra = (p.rules.extraDay === d ? p.rules.extra : 0) + 15; p.rules.extraDay = d; word(k, 'yes', 'Kim gave you 15 more minutes with friends today.'); } else word(k, 'no', `Kim said not now to ${x.name}.`); refresh(); }, 5000);
    tellStage('ask', { who: k });
  }],
  ['DELETE me/asks/:', (k, [a]) => { people[k].asks = people[k].asks.filter(x => x.id !== a); }],
  ['POST messages', async (k, _, wav) => {
    const to = may60[k];
    if (!to) no('There is nobody to leave it for.');
    delete may60[k];
    if (here.has(to)) await keep(to, k, wav); else if (to === 'zoe') setTimeout(async () => { await keep(k, 'zoe', tune(3.4, 1)); tellStage('say', { say: 'Zoe left a message back.' }); refresh(); }, 6000);
    tellStage('message', {});
  }],
  ['GET messages/:/sound', (k, [m]) => sounds[m] || no('It isn’t there any more.', 404)],
  ['POST messages/:/heard', (k, [m]) => { const x = people[k].messages.find(x => x.id === m); if (x) x.heard = true; }],
  ['DELETE messages/:', (k, [m]) => { for (const p of Object.values(people)) p.messages = p.messages.filter(x => x.id !== m); }],

  ['PATCH home', (k, _, x) => { Object.assign(people[k].home, x); }],
  ['POST bell', (k, _, x) => { for (const p of Object.values(people)) if (p.home === people[k].home && here.has(p.id)) reach(p.id, { type: 'bell', say: x.say || 'Supper’s ready!' }); return { phones: 2 }; }],
  ['POST people', (k, _, x) => { const p = person(id('p'), people[k].home.id, x.name, Object.keys(COLORS)[7 + n % 6], { chose: false, here: false, alsoRing: true }); return { id: p.id }; }],
  ['PATCH people/:', (k, [p], x) => { if (p === k && x.captain === false) no('A home needs a captain.'); Object.assign(kid(p), x); }],
  ['DELETE people/:', (k, [p]) => { if (here.has(p)) no('This page needs that phone. On your own server this works.'); apart(p); for (const q of Object.keys(people)) drop(q, p); delete people[p]; }],
  ['PUT people/:/rules', (k, [p], x) => { kid(p).rules = x; tellStage('hours', {}); }],
  ['POST people/:/minutes', (k, [p], x) => {
    const q = kid(p), r = q.rules, d = when(Date.now(), q.home.tz).date;
    r.extra = (r.extraDay === d ? r.extra : 0) + x.minutes; r.extraDay = d;
    q.asks = q.asks.filter(a => a.kind !== 'time');
    word(p, 'yes', `${people[k].name} gave you ${x.minutes} more minutes with friends today.`);
    tellStage('more', {});
  }],
  ['POST people/:/hush', (k, [p], x) => { const r = kid(p).rules; r.hushUntil = x.minutes > 0 ? iso(Date.now() + x.minutes * MIN) : undefined; r.hushFriends = x.minutes > 0 && !!x.friends; if (x.minutes > 0) tellStage('hush', {}); }],
  ['PUT people/:/crew/order', (k, [p], x) => { kid(p).crew.sort((a, b) => x.indexOf(a.id) - x.indexOf(b.id)); }],
  ['POST people/:/crew', (k, [p], x) => {
    if (x.person) { both(p, x.person, { always: people[x.person].grown || kid(p).grown }); return; }
    const d = x.number.replace(/\D/g, ''), full = d.length === 10 ? '1' + d : d;
    if (d.length < 2) no('That doesn’t look like a phone number.', 400);
    kid(p).crew.push({ id: id('c'), number: full, name: x.name, flag: x.flag, grown: x.grown, in: true, out: true, always: x.grown, max: x.grown ? 0 : 30 });
  }],
  ['PATCH crew/:', (k, [c], x) => { Object.assign(contact(c)[1], x); }],
  ['DELETE crew/:', (k, [c]) => { const [p, x] = contact(c); if (x.person) { drop(x.person, p.id); for (const y of Object.values(calls)) if ([y.from, y.to].sort().join() === [p.id, x.person].sort().join()) end(y, 'removed'); } p.crew = p.crew.filter(y => y !== x); }],
  ['DELETE asks/:', (k, [a]) => { for (const p of Object.values(people)) { const x = p.asks.find(x => x.id === a); if (!x) continue; p.asks = p.asks.filter(y => y !== x); word(p.id, 'no', x.kind === 'time' ? `${people[k].name} said no more friend time today.` : `${people[k].name} said not now to ${x.name}.`); } }],
  ['POST invites', (k, _, x) => {
    const i = { id: id('i'), kind: x.kind, for: x.person, name: x.name, expires: iso(Date.now() + 7 * 864e5) };
    if (x.kind === 'device') return { path: '/#join=demo', expires: i.expires };
    invites.push(i);
    if (x.ask) { const p = people[x.person]; p.asks = p.asks.filter(a => a.id !== x.ask); word(p.id, 'yes', `${people[k].name} said yes to ${x.name}. Now their family has to.`); }
    setTimeout(() => { // the other side opens the link
      if (!invites.includes(i)) return;
      invites = invites.filter(y => y !== i);
      const old = Object.values(people).find(p => p.name === x.name), used = Object.values(people).flatMap(p => [p.flag.p, ...p.crew.map(c => c.flag?.p)]), f = Object.keys(COLORS).find(c => !used.includes(c)) || 'heart';
      const q = old || person(id('p'), x.kind === 'friend' ? (homes[x.name] || house(id('h'), `${x.name}’s home`)).id : people[k].home.id, x.name, f, { grown: x.kind !== 'friend', captain: x.kind === 'captain', rules: free(), devices: [phone(`${x.name}’s phone`)] });
      if (x.person && !mate(people[x.person], q.id)) both(x.person, q.id, x.kind === 'friend' ? { max: 30 } : { always: true });
      PLAYED[q.id] ||= { in: 3000, says: 'horn' };
      tellStage('say', { say: x.kind === 'friend' ? `Here ${x.name}’s family has said yes already. In real life they open your link first.` : `Here ${x.name} has joined already. In real life they open your link first.` });
      refresh();
    }, 9000);
    return { path: '/#join=demo', expires: i.expires };
  }],
  ['DELETE invites/:', (k, [i]) => { invites = invites.filter(x => x.id !== i); }],
  ['POST pair/look', () => no('There is no new phone in this page to add. On your own server, it shows these numbers.', 404)],
  ['PATCH devices/:', (k, [d], x) => { for (const p of Object.values(people)) for (const y of p.devices) if (y.id === d) y.name = x.name; }],
  ['DELETE devices/:', (k, [d]) => { for (const p of Object.values(people)) { if (here.has(p.id) && p.devices[0]?.id === d) no('This page needs that phone. On your own server this works.'); p.devices = p.devices.filter(x => x.id !== d); } }],
  ['POST calls/:/more', (k, [c], x) => { const y = calls[c]; if (!y?.live) no('The call is over.', 404); y.limit += x.minutes * MIN; clock2(y); for (const z of [y.from, y.to]) if (here.has(z)) reach(z, { type: 'live', call: c, limit: Math.round((y.ends - Date.now()) / 1000) }); }],
  ['POST calls/:/end', (k, [c]) => { if (calls[c]) end(calls[c], 'ended-by-captain'); }],
  ['DELETE homes/:', (k, [h]) => { for (const p of Object.values(people)) if (p.home.id === h) { if (here.has(p.id)) no('This page needs Mia’s phone. On your own server this works.'); } for (const p of Object.values(people)) if (p.home.id === h) { apart(p.id); for (const q of Object.keys(people)) drop(q, p.id); delete people[p.id]; } delete homes[h]; }],
  ['POST lines', (k, _, x) => { lines.push({ id: id('l'), ...x, password: undefined, state: 'error', problem: DEMO }); }],
  ['PATCH lines/:', (k, [l], x) => { Object.assign(lines.find(y => y.id === l), x, { password: undefined }); }],
  ['DELETE lines/:', (k, [l]) => { lines = lines.filter(x => x.id !== l); }],
].map(([at, f]) => [new RegExp('^' + at.replaceAll(':', '([^/]+)') + '$'), f]);

async function request(k, method, path, body) {
  for (const [at, f] of routes) {
    const m = `${method} ${path}`.match(at);
    if (!m) continue;
    try {
      const x = await f(k, m.slice(1), body);
      if (x instanceof Blob) return { status: 200, blob: x };
      if (method !== 'GET') refresh();
      return { status: 200, json: x ?? { ok: true } };
    } catch (e) {
      if (!e.status) { console.error(e); e = { status: 500, say: 'That didn’t work. Please try again.' }; }
      return { status: e.status, json: { say: e.say } };
    }
  }
  return { status: 404, json: { say: DEMO } };
}

/* ---------- messages ---------- */

// tune hums a little melody, because this page has no microphone.
function tune(seconds, from = 0) {
  const rate = 16000, x = new Float32Array(seconds * rate), notes = [392, 440, 523, 440, 392, 330, 392, 523, 587, 523, 440, 392];
  for (let i = 0; i < x.length; i++) {
    const t = i / rate, k = Math.floor(t / .42), at = t % .42, f = notes[(k + from * 5) % notes.length] * (from ? 1 : .5), w = Math.min(1, at / .05) * Math.min(1, (.42 - at) / .12) * (.7 + .3 * Math.sin(k * 2.1));
    x[i] = w * (.28 * Math.sin(2 * Math.PI * f * t + .25 * Math.sin(2 * Math.PI * 5.5 * t)) + .09 * Math.sin(4 * Math.PI * f * t) + .04 * Math.sin(6 * Math.PI * f * t));
  }
  const d = new DataView(new ArrayBuffer(44 + x.length * 2)), s = (at, t) => [...t].forEach((c, i) => d.setUint8(at + i, c.charCodeAt(0)));
  s(0, 'RIFF'); d.setUint32(4, 36 + x.length * 2, true); s(8, 'WAVEfmt '); d.setUint32(16, 16, true); d.setUint16(20, 1, true); d.setUint16(22, 1, true); d.setUint32(24, rate, true); d.setUint32(28, rate * 2, true); d.setUint16(32, 2, true); d.setUint16(34, 16, true); s(36, 'data'); d.setUint32(40, x.length * 2, true);
  x.forEach((v, i) => d.setInt16(44 + i * 2, v * 32767, true));
  return new Blob([d.buffer], { type: 'audio/wav' });
}
async function keep(to, from, wav, at = Date.now(), heard = false) {
  const x = new Int16Array(await wav.arrayBuffer().then(b => b.slice(44, b.byteLength - b.byteLength % 2))), p = Array(48).fill(0), m = id('m');
  x.forEach((v, i) => { p[Math.floor(i * 48 / x.length)] += v * v; });
  const top = Math.max(1, ...p.map(Math.sqrt));
  sounds[m] = wav;
  const c = mate(people[to], from);
  people[to].messages.unshift({ id: m, from: c ? peerOf(c) : asPeer(people[from]), at: iso(at), seconds: Math.max(1, Math.round(x.length / 16000)), wave: p.map(v => Math.round(9 * Math.sqrt(v) / top)).join(''), heard });
}

/* ---------- a day that has already begun ---------- */

const past = (ago, from, to, seconds, why = 'hung-up') => { const c = mate(people[from], to), d = to && mate(people[to], from); log.push({ id: id('call'), from, to, toPeer: peerOf(c), fromPeer: peerOf(d), at: Date.now() - ago * MIN, seconds, why }); };
past(12, 'juniper', 'theo', 540);
past(31, 'grandma', 'juniper', 380);
past(47, 'juniper', 'mia', 780);
past(1190, 'mia', 'juniper', 0, 'no-answer');

window.Harbor = {
  request, up,
  // begin connects the pretend server to the page: send(who, message) and news(what, details).
  async begin(send, news) { reach = send; tellStage = news; await keep('juniper', 'zoe', tune(4.2, 1), Date.now() - 6 * MIN); refresh(); },
  // hour moves everybody to a place where it is that time of day right now.
  hour(name) {
    const [from, to] = { open: [900, 960], school: [600, 660], quiet: [1050, 1110], bed: [1290, 1350] }[name];
    for (const h of Object.values(homes)) h.tz = zoneFor(from, to);
    for (const p of Object.values(people)) if (!p.grown) p.rules.schoolDays = [0, 1, 2, 3, 4, 5, 6].map(d => (d > 0 && d < 6) || d === when(Date.now(), p.home.tz).day);
    for (const c of Object.values(calls)) if (c.live && c.friend && name !== 'open') end(c, 'time-up');
    refresh();
  },
};
}
