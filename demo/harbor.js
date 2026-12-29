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
const day = (wake, night, school) => [b(0, 'bed'), b(wake, 'open'), ...(school ? [b(495, 'school'), b(900, 'open')] : []), b(1050, 'quiet'), b(1110, 'open'), b(night, 'bed')];
const STARTS = { first: [420, 1200, 480, 1230, 30, 60, 20], bigger: [420, 1260, 480, 1320, 60, 90, 30], nearly: [390, 1320, 480, 1380, 120, 0, 0] };
// Today has school, whatever day it is, so that there are school hours to look at.
const schoolDays = tz => [0, 1, 2, 3, 4, 5, 6].map(d => (d > 0 && d < 6) || d === when(Date.now(), tz).day);
function begin(at, tz) {
  const [wake, night, late, later, weekMinutes, endMinutes, longest] = STARTS[at] || STARTS.bigger;
  return { week: day(wake, night, true), end: day(late, later), schoolDays: schoolDays(tz), who: { open: 'crew', school: 'grown', quiet: 'none', bed: 'none' }, weekMinutes, endMinutes, longest };
}
const free = () => ({ week: [b(0, 'open')], end: [b(0, 'open')], schoolDays: Array(7).fill(false), who: { open: 'crew', school: 'crew', quiet: 'crew', bed: 'crew' }, weekMinutes: 0, endMinutes: 0 });

const dayAt = (t, tz, d = 0) => when(moment(t, tz, d, 720), tz);
const school = (r, w) => r.schoolDays[w.day] && !(r.off || []).some(o => o.from <= w.date && w.date <= o.to);
// plan is one day. When its night starts depends on the next one: early before school, late on a Friday.
function plan(r, t, tz, d = 0) {
  const list = school(r, dayAt(t, tz, d)) ? r.week : r.end, night = x => x.at(-1).mode === 'bed' && x.at(-1).start >= 720 ? x.at(-1).start : 0;
  const mine = night(list), theirs = night(school(r, dayAt(t, tz, d + 1)) ? r.week : r.end);
  if (!mine || !theirs) return list;
  return [...list.slice(0, -1).filter((x, i) => !i || x.start < theirs), b(theirs, 'bed')];
}
const mode = (r, t, tz) => plan(r, t, tz).findLast(x => x.start <= when(t, tz).min).mode;
function* changes(r, t, tz) { for (let d = 0; d < 9; d++) for (const x of plan(r, t, tz, d)) { const at = moment(t, tz, d, x.start); if (at > t) yield [at, x.mode]; } }
const minutes = (r, t, tz) => school(r, dayAt(t, tz)) ? r.weekMinutes : r.endMinutes;
const later = at => at && +new Date(at) > Date.now() ? +new Date(at) : 0;
const hushed = (r, friend) => (friend || !r.hushFriends) && later(r.hushUntil);

const mate = (p, k) => p.crew.find(c => c.person === k);
const sister = (p, c) => !c.grown && !!c.person && people[c.person].home === p.home;
const asked = (p, c) => !!c.person && !mate(people[c.person], p.id); // their family's yes is missing

function decide(p, c, way) {
  const r = p.rules, t = Date.now(), tz = p.home.tz, m = mode(r, t, tz), no = (why, until) => ({ why, until, mode: m });
  if (!c) return no('not-in-crew');
  if (asked(p, c)) return no('waiting');
  if (!c[way]) return no(way + '-off');
  if (c.break) return no('break');
  let limit = c.max ? c.max * MIN : 0;
  const cap = x => { if (!limit || x < limit) limit = x; }, friend = !c.grown && !sister(p, c);
  if (c.always) return { ok: true, limit };
  if (way === 'in' && later(r.restUntil)) return no('rest', later(r.restUntil));
  const now = later(r.openUntil), from = now || t;
  if (!now && hushed(r, friend)) return no('hushed', hushed(r, friend));
  const lets = m => r.who[m] === 'crew' || (r.who[m] === 'grown' && c.grown), open = lets(mode(r, from, tz));
  let turn = 0;
  for (const [at, to] of changes(r, from, tz)) if (lets(to) !== open) { turn = at; break; }
  if (!open && now) cap(now - t);
  else if (!open) return no('hours', turn);
  else if (turn) cap(turn - t);
  const all = minutes(r, t, tz);
  if (all > 0 && friend) { const left = Math.max(all * MIN - p.used, from - t); if (left <= 0) return no('minutes', moment(t, tz, 1, 0)); cap(left); }
  return { ok: true, limit };
}

/* ---------- what it says, as in internal/server/say.go ---------- */

function clock(at, tz) {
  const w = when(at, tz), now = when(Date.now(), tz), h = Math.floor(w.min / 60), m = w.min % 60;
  const s = `${h % 12 || 12}${m ? ':' + String(m).padStart(2, '0') : ''} ${h < 12 ? 'am' : 'pm'}`;
  return at - Date.now() > 20 * 60 * MIN ? `${['Sunday', 'Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday'][w.day]} at ${s}` : w.date === now.date ? s : 'tomorrow at ' + s;
}
const at = s => /^\d/.test(s) ? 'at ' + s : s;
const sayMine = (d, name, tz) => ({
  'not-in-crew': 'That one isn’t in your crew yet. Ask a grown-up.', waiting: `${name}’s family hasn’t said yes yet.`, 'out-off': `This phone can’t call ${name}. Ask a grown-up.`, break: `You’re taking a break from ${name}.`,
  hushed: d.until && `This phone is hushed. Try again ${at(clock(d.until, tz))}.`, minutes: 'That’s all the friend time for today. You can ask for more.',
  hours: `${{ school: 'It’s school hours', quiet: 'It’s quiet time', bed: 'It’s night' }[d.mode] || 'It’s not calling time'}.${d.until ? ` You can call ${name} ${at(clock(d.until, tz))}.` : ''}`,
}[d.why]);
const sayStop = (why, name) => ({ declined: `${name} can’t talk right now.`, 'no-answer': 'Nobody answered. Try again later.', busy: `${name} is on another call.`, offline: `${name}’s phone isn’t switched on.`, 'time-up': 'Time’s up. Good talk!', 'ended-by-captain': 'A grown-up ended the call.', removed: 'This call can’t go on. Ask a grown-up.' }[why] || '');
const NOBODY = 'Nobody could answer. Go to a grown-up near you, or try again. They’ll see that you pressed Help.';
const sayNotNow = (who, a) => ({ time: `${who} says not now. Ask again later.`, other: `${who} says not now: “${a.name}”.`, help: `${who} saw that you pressed Help.`, met: '' }[a.kind] ?? `${who} said not now to ${a.name}.`);
const list = x => x.length < 2 ? x.join('') : `${x.slice(0, -1).join(', ')} and ${x.at(-1)}`;
const minuteWords = m => !m ? 'no limit' : m === 60 ? '1 hour' : m % 60 ? `${m} minutes` : `${m / 60} hours`;
const dayWords = d => [...new Set([d.from, d.to])].map(s => new Intl.DateTimeFormat('en-US', { timeZone: 'UTC', weekday: 'long', month: 'long', day: 'numeric' }).format(new Date(s + 'T00:00Z'))).join(' to ');

/* ---------- who lives here ---------- */

const homes = {}, people = {}, calls = {}, sounds = {};
let log = [], news = [], invites = [], lines = [], reach = () => {}, tellStage = () => {}, soon;

const house = (k, name) => (homes[k] = { id: k, name, tz: zoneFor(900, 960), keepLog: 30, keepMessages: 30 });
const person = (k, home, name, flag, x = {}) => (people[k] = { id: k, home: homes[home], name, flag: F(flag), grown: false, captain: false, chose: true, rules: x.grown ? free() : begin('bigger', homes[home].tz), alsoRing: false, takesMessages: true, privateMessages: false, look: {}, crew: [], devices: [], messages: [], asks: [], used: 0, week: [0, 0, 0, 0, 0, 0], here: true, ...x });
const knows = (a, k, x = {}) => mate(people[a], k) || people[a].crew.push({ id: id('c'), person: k, in: true, out: true, always: false, max: 0, grown: people[k].grown, ...x });
const both = (a, k, x, y = x) => { knows(a, k, x); knows(k, a, y); };
const phone = (name, x = {}) => ({ id: id('d'), name, kind: 'app', app: 'web', online: true, push: false, lastSeen: new Date(), ...x });

house('harbor', 'Harbor Street'); house('mill', 'Mill Lane'); house('hill', 'Hill Road'); house('old', 'Old Mill');
person('dad', 'harbor', 'Dad', 'anchor', { grown: true, captain: true, devices: [phone('Dad’s phone', { push: true })] });
person('juniper', 'harbor', 'Juniper', 'bolt', { devices: [phone('Old tablet'), phone('Kitchen phone', { kind: 'bridge', app: 'Ahoy Bridge' })], used: 22 * MIN, week: [41, 78, 35, 52, 18, 47] });
person('grandma', 'harbor', 'Grandma', 'teacup', { grown: true, devices: [phone('Grandma’s iPad')] });
person('mia', 'mill', 'Mia', 'cat', { used: 9 * MIN });
person('kim', 'mill', 'Kim', 'crown', { grown: true, captain: true });
person('theo', 'hill', 'Theo', 'octopus', { rules: free() });
person('zoe', 'old', 'Zoe', 'ghost', { rules: free() });
both('juniper', 'dad', { always: true });
mate(people.juniper, 'dad').fallback = { number: '15055550142', line: 'l1', incoming: false };
both('juniper', 'mia', { max: 30 });
both('juniper', 'theo', { max: 30 });
both('juniper', 'zoe', { max: 30 });
both('juniper', 'grandma', { always: true });
people.juniper.crew.push({ id: id('c'), number: '15055550138', line: 'l1', name: 'Uncle Mo', flag: F('whale'), grown: true, in: true, out: true, always: true, max: 0 });
both('mia', 'kim', { always: true }); both('mia', 'theo', { max: 30 }); both('mia', 'zoe', { max: 30 });
lines.push({ id: 'l1', name: 'Home number', server: '192.168.1.20', transport: 'udp', user: 'ahoy', country: '1', prefix: '', register: true, rings: ['juniper'], emergency: false, state: 'ready' });

// The people without a phone here are played: who picks up, how fast, and what they do then.
const PLAYED = { theo: { in: 2600, says: 'boing' }, grandma: { in: 3400, says: 'clap' }, kim: { in: 3000 }, number: { in: 3800 } };

const peerOf = c => c.person ? { contact: c.id, name: c.name || people[c.person].name, flag: c.flag || people[c.person].flag, grown: c.grown, via: 'ahoy' } : { contact: c.id, name: c.name, flag: c.flag, grown: c.grown, number: c.number, via: 'number' };
const asPeer = p => ({ name: p.name, flag: p.flag, grown: p.grown, via: 'ahoy' });
const captains = p => Object.values(people).filter(q => q.home === p.home && q.captain);
const takes = p => p.takesMessages && p.home.keepMessages > 0;

function may(p, c) {
  const d = decide(p, c, 'out'), name = c ? peerOf(c).name : '';
  if (!d.ok) return { why: d.why, until: d.until, say: sayMine(d, name, p.home.tz) };
  if (!c.person) return { ok: true, mine: d.limit };
  const them = people[c.person], t = decide(them, mate(them, p.id), 'in'), home = them.home === p.home, away = ['hushed', 'hours', 'minutes'].includes(t.why), quiet = away || ['rest', 'break'].includes(t.why);
  if (!t.ok) return { why: home ? t.why : away ? 'their-hours' : 'waiting', until: home ? t.until : 0, message: away && takes(them), say: quiet ? `${name}’s phone is resting. Try again ${home && t.until ? at(clock(t.until, p.home.tz)) : 'later'}.` : `${name} can’t be called from this phone. Ask a grown-up.` };
  return { ok: true, mine: d.limit, theirs: t.limit };
}

/* ---------- what a phone and the Helm see ---------- */

const iso = t => t ? new Date(t).toISOString() : undefined;
function nowOf(p) {
  const r = p.rules, t = Date.now(), tz = p.home.tz, m = mode(r, t, tz), all = minutes(r, t, tz);
  let until;
  for (const [at, to] of changes(r, t, tz)) if (to !== m) { until = at; break; }
  return { mode: m, label: LABEL[m], who: r.who[m], until: iso(until), open: iso(later(r.openUntil)), hushed: iso(later(r.hushUntil)), friends: !!later(r.hushUntil) && r.hushFriends, rest: iso(later(r.restUntil)), friendMinutes: all ? Math.max(0, Math.ceil((all * MIN - p.used) / MIN)) : -1, ofMinutes: all };
}
const today = p => plan(p.rules, Date.now(), p.home.tz).map(x => ({ ...x, who: p.rules.who[x.mode] }));
const inHouse = l => l.server.startsWith('192.168.'); // a phone system at home, not a calling service
const linesOf = p => p.home === people.dad.home ? lines.filter(l => l.state === 'ready') : [];
const backupReady = (p, c) => !!c?.fallback && linesOf(p).some(l => l.id === c.fallback.line);
const locked = p => p.captain && !!p.home.code && Date.now() - p.home.opened > 15 * MIN;
const own = a => a.kind !== 'help' && a.kind !== 'met'; // what a kid has asked for themselves
function phoneView(p) {
  return {
    v: 1, server: 'demo', device: p.devices[0]?.id || '', home: p.home.name, tz: p.home.tz, look: p.look, now: nowOf(p), emergency: linesOf(p).some(l => l.emergency), number: linesOf(p).find(l => l.number && l.rings.includes(p.id))?.number,
    captains: p.grown ? undefined : captains(p).map(c => c.name),
    you: { id: p.id, name: p.name, flag: p.flag, grown: p.grown, captain: p.captain, chose: p.chose, locked: locked(p), private: p.privateMessages },
    crew: p.crew.map((c, i) => { const m = may(p, c), them = people[c.person]; return { ...peerOf(c), id: c.id, key: i < 9 ? i + 1 : 0, can: !!m.ok, backup: !!m.ok && backupReady(p, c), why: m.why, say: m.say, until: iso(m.until), break: c.break, boss: them?.captain && them.home === p.home, here: !!them?.here }; }),
    messages: p.messages, asks: p.asks.filter(own), today: today(p),
    calls: log.filter(l => l.from === p.id || l.to === p.id).map(l => { const out = l.from === p.id, c = mate(p, out ? l.to : l.from) || p.crew.find(c => c.number && c.number === l.number); return { id: l.id, peer: c ? { ...peerOf(c), via: l.toPeer.via } : { ...(out ? l.toPeer : l.fromPeer), contact: '' }, out, at: iso(l.at), seconds: l.seconds, why: l.why }; }).slice(0, 30),
  };
}
function helmView(me) {
  const all = Object.values(people).filter(p => p.home === me.home), in24 = p => school(p.rules, dayAt(Date.now(), p.home.tz, 1));
  return {
    home: { ...me.home, code: !!me.home.code }, lines, invites,
    people: all.map(p => ({ ...p, home: undefined, now: nowOf(p), messages: p !== me && (p.grown || p.privateMessages) ? [] : p.messages, devices: p.devices.map((d, i) => ({ ...d, this: p === me && !i })),
      today: today(p), school: school(p.rules, dayAt(Date.now(), p.home.tz)), tomorrow: in24(p), friends: [...p.week, Math.ceil(p.used / MIN)],
      crew: p.crew.map(c => {
        const d = decide(p, c, 'in'), them = people[c.person];
        return { ...peerOf(c), id: c.id, in: c.in, out: c.out, always: c.always, max: c.max, break: c.break, family: sister(p, c), waiting: asked(p, c), can: !!d.ok, why: d.why,
          person: them?.home === p.home ? c.person : undefined, home: them?.home !== p.home ? them?.home.name : undefined,
          line: c.line, fallback: c.fallback && { ...c.fallback, ready: backupReady(p, c) } };
      }) })),
    live: Object.values(calls).flatMap(c => [[c.from, c.toPeer, true], [c.to, c.fromPeer, false]].filter(([k]) => people[k]?.home === me.home).map(([k, peer, out]) => ({ id: c.id, person: k, peer, out, state: c.live ? 'live' : 'ringing', started: iso(c.live || c.at), ends: iso(c.ends) }))),
    log: log.flatMap(l => [people[l.from]?.home === me.home && { ...l, person: l.from, peer: l.toPeer, out: true }, people[l.to]?.home === me.home && { ...l, person: l.to, peer: l.fromPeer, out: false }].filter(Boolean)).map(l => ({ ...l, at: iso(l.at) })),
    server: { version: 'demo', url: 'https://ahoy.example.com', secure: true, relay: true, owner: true, box: true, others: Object.values(homes).filter(h => h !== me.home).map(h => ({ id: h.id, name: h.name, people: Object.values(people).filter(p => p.home === h).length })) },
  };
}

const watching = new Set(), here = new Set();
function refresh() { clearTimeout(soon); soon = setTimeout(() => { for (const k of here) { reach(k, { type: 'phone', phone: phoneView(people[k]) }); if (watching.has(k)) reach(k, { type: 'helm', helm: helmView(people[k]) }); } }, 15); }
setInterval(refresh, 15000);
const word = (k, why, say) => { if (say && here.has(k)) reach(k, { type: 'bell', why, say }); };
const shout = (p, say, why = 'alert') => { for (const c of captains(p)) word(c.id, why, say); };

/* ---------- calls ---------- */

const talking = k => Object.values(calls).find(c => c.from === k || c.to === k);
const may60 = {}; // who may leave whom a message
const write = (p, peer, to, why) => { if (p.home.keepLog) log.unshift({ id: id('call'), from: p.id, to: to || '', number: peer.number, toPeer: { ...peer, contact: '' }, fromPeer: asPeer(p), at: Date.now(), seconds: 0, why }); refresh(); };

function dial(k, m) {
  const p = people[k], ref = m.ref, digits = m.to.digits || '', help = !!m.to.help;
  const no = x => reach(k, { type: 'refused', ref, ...x });
  if (digits === '911' && linesOf(p).some(l => l.emergency)) return no({ why: 'no-emergency', say: 'This page only pretends. Your own Ahoy would call 911 now.' });
  if (/^(911|112|999)$/.test(digits)) { write(p, { name: digits, number: digits, via: 'number' }, '', 'no-emergency'); shout(p, `${p.name} tried to call ${digits}. This phone can’t.`); return no({ why: 'no-emergency', say: `This phone can’t call ${digits}. Find a grown-up or another phone.` }); }
  if (talking(k)) return no({ why: 'busy', say: 'This phone is already on a call.' });
  const test = digits === '933' && linesOf(p).find(l => m.to.line ? l.id === m.to.line : !inHouse(l));
  const c = help ? null : test ? { id: '', number: '933', name: '911 test line', grown: true } : digits ? (digits.length === 1 ? p.crew[digits - 1] : p.crew.find(c => c.number?.endsWith(digits))) : p.crew.find(c => c.id === m.to.contact);
  const v = help || test ? { ok: true } : may(p, c), peer = help ? { name: 'A grown-up', grown: true, help: true, via: 'ahoy' } : c && peerOf(c);
  if (!v.ok) {
    write(p, peer || { name: digits || 'Somebody', number: digits, via: 'number' }, c?.person, v.why);
    if (v.message) may60[k] = c.person;
    return no({ why: v.why, say: v.say, until: iso(v.until), peer, message: v.message ? LONG : undefined });
  }
  const to = help ? captains(p).find(c => c.id !== k)?.id : c.person;
  if (to && !help && talking(to)) return no({ why: 'busy', say: sayStop('busy', peer.name), peer });
  const theirs = to && !help && mate(people[to], k), them = people[to], kid = help && them;
  const call = calls[id('call')] = { id: 'call' + n, from: k, to, number: c?.number, at: Date.now(), toPeer: kid ? asPeer(kid) : peer, fromPeer: { ...(theirs ? peerOf(theirs) : asPeer(p)), help: help || undefined }, mine: v.mine || 0, theirs: v.theirs || 0, friend: !peer.grown && !(them && them.home === p.home), help, test, up: new Set() };
  reach(k, { type: 'calling', ref, call: call.id, peer, state: 'trying' });
  refresh();
  setTimeout(() => {
    if (!calls[call.id]) return;
    reach(k, { type: 'calling', ref, call: call.id, peer, state: 'ringing' });
    call.rings = [to, ...(!help && them?.alsoRing ? captains(them).map(c => c.id).filter(x => x !== k && !talking(x)) : [])].filter(x => here.has(x));
    for (const x of call.rings) { reach(x, { type: 'ring', call: call.id, peer: call.fromPeer, for: x === to ? undefined : { name: them.name, flag: them.flag } }); tellStage('ring', { who: x, from: p.name }); }
    const played = !here.has(to) && PLAYED[to || 'number'];
    if (played) call.timer = setTimeout(() => join(call), played.in);
    else if (!help && backupReady(p, c)) {
      const saved = c.fallback;
      call.timer = setTimeout(() => {
        if (c.fallback !== saved || !backupReady(p, c) || !may(p, c).ok) { end(call, 'no-answer'); return; }
        quiet(call);
        for (const x of call.rings) reach(x, { type: 'stop', call: call.id, why: 'no-answer' });
        call.rings = [];
        // A played phone takes over, just like the demo's ordinary numbers.
        call.backupFor = to;
        call.to = undefined;
        call.toPeer = { ...peer, via: 'number' };
        if (to === 'dad') tellStage('backup');
        reach(k, { type: 'calling', call: call.id, peer: call.toPeer, state: 'ringing' });
        refresh();
        call.timer = setTimeout(() => join(call), PLAYED.number.in);
      }, Math.max(0, call.at + 15000 - Date.now()));
    }
    else call.timer = setTimeout(() => end(call, 'no-answer'), here.has(to) ? 45000 : 9000);
  }, 700);
}

const quiet = c => { for (const x of c.rings || []) if (!Object.values(calls).some(o => o !== c && !o.joined && o.rings?.includes(x))) tellStage('quiet', { who: x }); };

function join(c, k = c.to) {
  clearTimeout(c.timer);
  c.joined = true;
  quiet(c);
  for (const x of c.rings || []) if (x !== k) reach(x, { type: 'stop', call: c.id, why: 'answered-elsewhere', say: '' });
  if (k !== c.to) { c.to = k; c.toPeer = asPeer(people[k]); }
  ends(c);
  reach(c.from, { type: 'join', call: c.id, peer: c.toPeer, offer: true, ice: [], round: 1, limit: left(c) });
  if (here.has(c.to)) reach(c.to, { type: 'join', call: c.id, peer: c.fromPeer, ice: [], round: 1, limit: left(c) }); else c.up.add(c.to);
}

function live(c, k) {
  c.up.add(k);
  if (c.live || c.up.size < 2) return;
  c.live = Date.now();
  if (c.test) c.test.tested = iso(c.live);
  timing(c);
  for (const x of [c.from, c.to]) if (here.has(x)) reach(x, { type: 'live', call: c.id, limit: left(c) });
  const played = !here.has(c.to) && PLAYED[c.to];
  if (played?.says) setTimeout(() => calls[c.id] && reach(c.from, { type: 'sound', call: c.id, sound: played.says }), 2500);
  tellStage('live', { a: c.from, b: c.to });
  refresh();
}
// A call ends at the first of both families' limits.
const ends = c => { const l = Math.min(c.mine || Infinity, c.theirs || Infinity); c.ends = c.help || l === Infinity ? 0 : (c.live || Date.now()) + l; };
const left = c => c.ends ? Math.max(1, Math.round((c.ends - Date.now()) / 1000)) : 0;
function timing(c, say) {
  clearTimeout(c.warn); clearTimeout(c.stop);
  ends(c);
  if (!c.ends) return;
  const ms = c.ends - Date.now(), warn = () => { for (const x of [c.from, c.to]) if (here.has(x)) reach(x, { type: 'warn', call: c.id, limit: left(c), say }); };
  if (say) warn(); else if (ms > MIN) c.warn = setTimeout(warn, Math.min(ms - MIN, 2 ** 31 - 1));
  c.stop = setTimeout(() => end(c, 'time-up'), Math.min(ms, 2 ** 31 - 1));
}
function retime(c, say) {
  const was = c.ends;
  timing(c, say);
  if (c.ends !== was) for (const x of [c.from, c.to]) if (here.has(x)) reach(x, { type: 'live', call: c.id, limit: left(c) });
}

// recheck puts changed rules to work in a call that is going on. Where they say no now, how decides: goodbye, end or finish.
function recheck(k, how = 'goodbye') {
  for (const c of Object.values(calls)) {
    const side = c.from === k ? 'mine' : 'theirs', other = c.from === k ? c.to : c.from, p = people[k], x = c.number ? p.crew.find(x => x.number === c.number) : mate(p, other);
    if (c.help || ![c.from, c.to].includes(k) || !x) continue;
    const talked = c.live ? Date.now() - c.live : 0, longest = (x.max || 0) * MIN, d = decide(p, { ...x, max: 0 }, side === 'mine' ? 'out' : 'in');
    if (d.ok) c[side] = Math.min(longest || Infinity, d.limit ? talked + d.limit : Infinity);
    else if (!c.live || how === 'end') { end(c, 'ended-by-captain'); continue; } else if (how === 'finish') continue;
    else if (!c[side] || talked + 2 * MIN < c[side]) { c[side] = talked + 2 * MIN; retime(c, 'Time to say goodbye. Two more minutes.'); continue; }
    if (c[side] === Infinity) c[side] = 0;
    if (c.live) retime(c);
  }
}

function end(c, why, by) {
  if (!calls[c.id]) return;
  delete calls[c.id];
  for (const t of [c.timer, c.warn, c.stop]) clearTimeout(t);
  quiet(c);
  const seconds = c.live ? Math.max(1, Math.round((Date.now() - c.live) / 1000)) : 0, missed = !seconds && ['no-answer', 'declined', 'offline'].includes(why);
  if (seconds && c.friend) for (const k of [c.from, c.to]) if (people[k]) people[k].used += seconds * 1000;
  const note = missed && !c.help && c.to && takes(people[c.to]);
  if (note) may60[c.from] = c.to;
  for (const k of new Set([c.from, c.to, ...(c.joined ? [] : c.rings || [])])) if (here.has(k) && k !== by) reach(k, { type: 'stop', call: c.id, why, say: c.help && missed && k === c.from ? NOBODY : sayStop(why, k === c.from ? c.toPeer.name : c.fromPeer.name), message: k === c.from && note ? LONG : undefined });
  if (c.help && !c.live) { const p = people[c.from]; p.asks = [...p.asks.filter(a => a.kind !== 'help'), { id: id('a'), kind: 'help', at: iso(Date.now()) }]; }
  if (homes.harbor.keepLog) log.unshift({ id: c.id, from: c.from, to: c.to || c.backupFor || '', number: c.number, toPeer: { ...c.toPeer, help: c.help || undefined }, fromPeer: c.fromPeer, at: c.at, seconds, why });
  refresh();
}

function up(k, m) {
  const c = calls[m.call];
  if (c?.backupFor === k) return;
  switch (m.type) {
    case 'hello': here.add(k); reach(k, { type: 'phone', phone: phoneView(people[k]) }); break;
    case 'watch': watching.add(k); reach(k, { type: 'helm', helm: helmView(people[k]) }); break;
    case 'ping': reach(k, { type: 'pong' }); break;
    case 'dial': dial(k, m); break;
    case 'answer': if (c && !c.joined) join(c, k); else if (!c) reach(k, { type: 'stop', call: m.call, why: 'hung-up', say: '' }); break;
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

const no = (say, status = 409, why = '') => { throw { status, say, why }; };
const DEMO = 'That needs a real server. This page only pretends.', GONE = 'It isn’t there any more.', NEEDED = 'This page needs that phone. On your own server this works.';
const contact = k => { for (const p of Object.values(people)) for (const c of p.crew) if (c.id === k) return [p, c, peerOf(c).name]; no(GONE, 404); };
const kid = k => people[k] || no(GONE, 404);
const drop = (a, k) => { if (people[a]) people[a].crew = people[a].crew.filter(c => c.person !== k); };
const apart = k => { for (const c of Object.values(calls)) if (c.from === k || c.to === k) end(c, 'removed'); };
// note writes down what a captain did.
const note = (k, say) => { news.unshift({ home: people[k].home, who: people[k].name, say, at: iso(Date.now()) }); };
const byAsk = a => { for (const p of Object.values(people)) { const x = p.asks.find(x => x.id === a); if (x) return [p, x]; } no(GONE, 404); };
const settle = (p, a, why, say) => { p.asks = p.asks.filter(x => x !== a); word(p.id, why, say); };
const freeFlag = () => { const used = Object.values(people).flatMap(p => [p.flag.p, ...p.crew.map(c => c.flag?.p)]); return Object.keys(COLORS).find(c => !used.includes(c)) || 'heart'; };
const inMinutes = m => m > 0 ? iso(Date.now() + m * MIN) : undefined;

function openNow(k, p, m, how) {
  const who = people[k].name, r = p.rules;
  r.openUntil = inMinutes(m);
  if (m > 0) { r.hushUntil = undefined; r.hushFriends = false; }
  const until = m > 0 && clock(later(r.openUntil), p.home.tz);
  note(k, m > 0 ? `opened ${p.name}’s phone until ${until}` : `set ${p.name}’s phone back to the usual hours`);
  recheck(p.id, how);
  p.asks = p.asks.filter(a => !(m > 0 && a.kind === 'time'));
  word(p.id, m > 0 ? 'yes' : 'news', m > 0 ? `${who} says yes: your whole crew can call until ${until}.` : `${who} set your phone back to the usual hours.`);
}

// Mia's family has no Helm here, so the page answers for Kim.
function kim(p, a) {
  if (!p.asks.includes(a)) return;
  if (a.kind === 'time') openNow('kim', p, 30);
  else settle(p, a, a.kind === 'other' ? 'yes' : 'no', a.kind === 'other' ? `Kim said yes: “${a.name}”.` : sayNotNow('Kim', a));
  refresh();
}

// opened is the other side of a link: in real life somebody has to open it.
function opened(i, k) {
  if (!invites.includes(i)) return;
  invites = invites.filter(y => y !== i);
  const p = people[i.for], home = people[k].home;
  if (i.kind === 'device') { p.devices.push(phone('New tablet')); p.chose = p.here = true; PLAYED[p.id] ||= { in: 3000, says: 'horn' }; tellStage('say', { say: 'The page played the new phone and scanned the code. In real life you do that with an old phone or a tablet.' }); return refresh(); }
  const old = i.kind === 'friend' && Object.values(people).find(q => q.name === i.name && !q.grown && q.home !== home);
  const q = old || person(id('p'), i.kind === 'friend' ? house(id('h'), ['Lantern Lane', 'Willow Court', 'Bell Street'][n % 3]).id : home.id, i.name, freeFlag(), { grown: i.kind !== 'friend', captain: i.kind === 'captain', rules: free(), devices: [phone(`${i.name}’s phone`)] });
  PLAYED[q.id] ||= { in: 3000, says: 'horn' };
  if (i.kind === 'friend') {
    if (mate(p, q.id)) knows(q.id, p.id, { max: 30 });
    else {
      knows(q.id, p.id, { max: 30 });
      p.asks.push({ id: id('a'), kind: 'met', name: i.name, friend: q.id, home: q.home.name, digits: String(1000 + Math.floor(Math.random() * 9000)), at: iso(Date.now()) });
      shout(p, `${i.name}’s family said yes. The last yes is yours, at the Helm.`, 'ask');
    }
    tellStage('say', { say: `The page played ${i.name}’s family and said yes for them. The last yes is Dad’s, on Dad’s phone.` });
  } else {
    if (i.kind === 'captain') for (const o of Object.values(people)) { if (o.home === home && o !== q && (o.captain || !o.grown)) both(o.id, q.id, { always: true }); }
    else both(p.id, q.id, { always: i.always });
    if (i.kind === 'captain') shout(people[k], `${i.name} can use the Helm now and change everything.`);
    tellStage('say', { say: `The page played ${i.name} and opened the link. In real life, ${i.name} does that.` });
  }
  refresh();
}

const FREE = /^(GET info|POST me\/|PUT me\/|PATCH me\/|DELETE me\/|POST messages|DELETE messages|GET messages|POST helm\/open)/; // what works while the Helm is locked
const routes = [
  ['GET info', () => ({ signedIn: true, needsSetup: false })],
  ['POST me/renew', () => ({})],
  ['PUT me/look', (k, _, x) => { people[k].look = x; }],
  ['PUT me/flag', (k, _, x) => {
    const p = people[k], o = Object.values(people).find(o => o !== p && o.home === p.home && o.flag.p === x.p);
    if (o) no(`${o.name} already flies that one. Pick another.`);
    p.flag = x; p.chose = true; tellStage('flag', { who: k });
  }],
  ['PUT me/push', () => no(DEMO)],
  ['POST me/rest', (k, _, x) => { people[k].rules.restUntil = inMinutes(x.minutes); }],
  ['PATCH me/crew/:', (k, [c], x) => { const [p, y] = contact(c); if (p.id === k) { y.break = x.break; recheck(k, 'end'); } }],
  ['POST me/asks', (k, _, x) => {
    const p = people[k], name = (x.name || '').trim(), a = { id: id('a'), kind: x.kind, name, at: iso(Date.now()) };
    if (p.asks.some(o => o.kind === x.kind && (x.kind === 'time' || o.name.toLowerCase() === name.toLowerCase()))) no('You already asked. A captain sees it at the Helm.');
    p.asks.push(a);
    if (p.home === homes.harbor) shout(p, x.kind === 'other' ? `${p.name} asks: “${name}”` : x.kind !== 'time' ? `${p.name} would like to call ${name}.` : name ? `${p.name} would like to call ${name} now.` : `${p.name} asks for more time.`, 'ask');
    else setTimeout(kim, 5000, p, a);
    tellStage('ask', { who: k, kind: x.kind });
    return { id: a.id };
  }],
  ['DELETE me/asks/:', (k, [a]) => { people[k].asks = people[k].asks.filter(x => x.id !== a); }],
  ['POST messages', async (k, _, wav) => {
    const to = may60[k];
    if (!to) no('There is nobody to leave it for.');
    delete may60[k];
    if (here.has(to)) await keep(to, k, wav); else if (to === 'zoe') setTimeout(async () => { await keep(k, 'zoe', tune(3.4, 1)); tellStage('say', { say: 'Zoe left a message back.' }); refresh(); }, 6000);
    tellStage('message', {});
  }],
  ['GET messages/:/sound', (k, [m]) => sounds[m] || no(GONE, 404)],
  ['POST messages/:/heard', (k, [m]) => { for (const p of Object.values(people)) for (const x of p.messages) if (x.id === m) { if (p.id === k) x.heard = true; else x.listened = people[k].name; } }],
  ['DELETE messages/:', (k, [m]) => { for (const p of Object.values(people)) p.messages = p.messages.filter(x => x.id !== m); }],

  ['POST helm/open', (k, _, x) => { const h = people[k].home; if (x.code !== h.code) no('Those aren’t the right digits.', 403); h.opened = Date.now(); }],
  ['PUT helm/code', (k, _, x) => { const h = people[k].home; h.code = x.code; h.opened = Date.now(); note(k, x.code ? 'set a code for the Helm' : 'took the code off the Helm'); }],
  ['PATCH home', (k, _, x) => { Object.assign(people[k].home, x); note(k, 'changed the settings of this home'); }],
  ['GET log', () => ({ log: [], more: false })],
  ['GET changes', k => news.filter(x => x.home === people[k].home)],
  ['POST bell', (k, _, x) => { const to = Object.values(people).filter(p => p.home === people[k].home && here.has(p.id)); for (const p of to) reach(p.id, { type: 'bell', say: x.say || 'Supper’s ready!' }); return { phones: to.length }; }],
  ['POST off', (k, _, x) => {
    const kids = Object.values(people).filter(p => p.home === people[k].home && !p.grown && (!x.people?.length || x.people.includes(p.id))), d = { from: x.from, to: x.to };
    const step = (s, n) => new Date(+new Date(s + 'T00:00Z') + n * 864e5).toISOString().slice(0, 10);
    for (const p of kids) {
      const off = (p.rules.off || []).flatMap(o => o.to < d.from || o.from > d.to ? [o] : [o.from < d.from && { from: o.from, to: step(d.from, -1) }, o.to > d.to && { from: step(d.to, 1), to: o.to }].filter(Boolean));
      p.rules.off = (x.no ? off : [...off, d]).sort((a, b) => a.from < b.from ? -1 : 1).reduce((l, o) => { if (l.length && o.from <= step(l.at(-1).to, 1)) l.at(-1).to = o.to; else l.push({ ...o }); return l; }, []);
      recheck(p.id);
      if (!x.no) word(p.id, 'news', `${people[k].name} gave you ${dayWords(d)} off.`);
    }
    note(k, x.no ? `took ${dayWords(d)} off back for ${list(kids.map(p => p.name))}` : `gave ${list(kids.map(p => p.name))} ${dayWords(d)} off`);
  }],
  ['POST people', (k, _, x) => {
    const p = person(id('p'), people[k].home.id, x.name, freeFlag(), { chose: false, here: false, rules: begin(x.start, people[k].home.tz), alsoRing: x.start !== 'nearly', privateMessages: x.start === 'nearly' });
    for (const o of Object.values(people)) if (o !== p && o.home === p.home && (o.captain || !o.grown)) both(o.id, p.id, { always: o.captain });
    for (const l of linesOf(p)) l.rings = l.rings.concat(p.id);
    note(k, `added ${p.name}`);
    return { id: p.id };
  }],
  ['PATCH people/:', (k, [p], x) => {
    const q = kid(p), on = (v, a, b) => v ? a : b, was = { ...q };
    if (x.flag && x.flag.p !== q.flag.p) q.chose = true;
    Object.assign(q, x);
    for (const [key, say] of Object.entries({
      name: () => `changed the name ${was.name} to ${q.name}`, captain: v => on(v, `made ${q.name} a captain`, `took ${q.name} off the Helm`),
      alsoRing: v => on(v, `let the captains’ phones ring along with ${q.name}’s`, `stopped the captains’ phones from ringing along with ${q.name}’s`), takesMessages: v => on(v, `let ${q.name}’s phone take messages`, `stopped messages on ${q.name}’s phone`),
      privateMessages: v => on(v, `made ${q.name}’s messages private`, `let captains play ${q.name}’s messages`), look: () => `changed how ${q.name}’s phone looks`,
    })) if (key in x && was[key] !== q[key]) note(k, say(q[key]));
  }],
  ['DELETE people/:', (k, [p]) => { if (here.has(p)) no(NEEDED); note(k, `removed ${kid(p).name} from this home`); apart(p); for (const q of Object.keys(people)) drop(q, p); delete people[p]; }],
  ['PUT people/:/rules', (k, [p], x) => {
    const q = kid(p), was = q.rules, { openUntil, hushUntil, hushFriends, restUntil } = was, same = f => JSON.stringify(f(was)) === JSON.stringify(f(x)), words = [];
    if (!same(r => [r.week, r.end, r.schoolDays, r.who])) words.push(`changed ${q.name}’s hours`);
    if (!same(r => [r.weekMinutes, r.endMinutes])) words.push(`set ${q.name}’s time with friends: ${minuteWords(x.weekMinutes)} on school days, ${minuteWords(x.endMinutes)} on other days`);
    q.rules = { ...x, openUntil, hushUntil, hushFriends, restUntil };
    for (const say of words) note(k, say);
    if (words.length) { recheck(p); word(p, 'news', `${people[k].name} changed your hours.`); }
    tellStage('hours', {});
  }],
  ['POST people/:/open', (k, [p], x) => { openNow(k, kid(p), x.minutes, x.call); tellStage('open', { who: p }); }],
  ['POST people/:/hush', (k, [p], x) => {
    const q = kid(p), r = q.rules, who = people[k].name, on = x.minutes > 0;
    r.hushUntil = inMinutes(x.minutes); r.hushFriends = on && !!x.friends;
    if (on) r.openUntil = undefined;
    const until = on && clock(later(r.hushUntil), q.home.tz);
    note(k, on ? `hushed ${q.name}’s phone until ${until}` : `let ${q.name}’s phone ring again`);
    recheck(p, x.call);
    word(p, 'news', on ? `${who} hushed your phone until ${until}.` : `${who} says your phone can ring again.`);
    if (on) tellStage('hush', {});
  }],
  ['PUT people/:/crew/order', (k, [p], x) => { kid(p).crew.sort((a, b) => x.indexOf(a.id) - x.indexOf(b.id)); }],
  ['POST people/:/crew', (k, [p], x) => {
    const q = kid(p);
    if (x.person) { both(p, x.person, { always: people[x.person].captain }); note(k, `put ${people[x.person].name} in ${q.name}’s crew`); word(p, 'news', `${people[x.person].name} is in your crew now.`); return; }
    const d = x.number.replace(/\D/g, ''), full = d.length === 10 ? '1' + d : d;
    if (!x.name || d.length < 2) no('Fill in a name and a phone number.', 400);
    if (/^(911|112|999)$/.test(d)) no('That number can’t be in a crew.', 400);
    if (!lines.length) no('Connect a phone line first. Then you can add phone numbers.', 400);
    if (q.crew.some(c => c.number === full || c.fallback?.number === full)) no('That number is in the crew already.');
    q.crew.push({ id: id('c'), number: full, line: x.line || lines[0].id, name: x.name, flag: x.flag || F(freeFlag()), grown: x.grown, in: true, out: true, always: false, max: 0 });
    note(k, `put ${x.name} in ${q.name}’s crew`);
    word(p, 'news', `${x.name} is in your crew now.`);
  }],
  ['PATCH crew/:', (k, [c], { call, ...x }) => {
    const [p, y, name] = contact(c), was = { ...y }, me = people[k].name, o = p.name;
    if (x.fallback) {
      const { number, line, incoming, replace } = x.fallback;
      if (number) {
        const d = number.replace(/\D/g, ''), full = d.length === 10 && !number.startsWith('+') ? '1' + d : d;
        if (!/^[1-9]\d{6,14}$/.test(full) || !lines.some(l => l.id === line)) no('Choose a line and enter a full phone number.');
        const other = p.crew.find(m => m !== y && (m.number === full || m.fallback?.number === full));
        if (other || replace) {
          if (!other || other.id !== replace || other.number !== full || other.line !== line) no('That number is in the crew already.');
          const slot = Math.min(p.crew.indexOf(y), p.crew.indexOf(other));
          p.crew = p.crew.filter(m => m !== other && m !== y);
          p.crew.splice(slot, 0, y);
        }
        x.fallback = { number: full, line, incoming };
      } else x.fallback = undefined;
      note(k, number ? `set a backup number for ${o} to reach ${name}` : `removed the backup number for ${o} to reach ${name}`);
    }
    Object.assign(y, x);
    for (const [key, say] of Object.entries({ in: v => v ? `let ${name} call ${o}` : `stopped ${name} from calling ${o}`, out: v => v ? `let ${o} call ${name}` : `stopped ${o} from calling ${name}`, always: v => v ? `let ${name} reach ${o} at any hour` : `ended “any time” for ${name} and ${o}`, max: v => `set the longest call of ${o} and ${name}: ${minuteWords(v)}` })) if (key in x && was[key] !== y[key]) note(k, say(y[key]));
    if (['in', 'out', 'always', 'max'].some(f => was[f] !== y[f])) recheck(p.id, call);
    const on = y.in && y.out;
    if (on !== (was.in && was.out)) word(p.id, 'news', on ? `You and ${name} can call each other again.` : `${me} changed what you and ${name} can do.`);
  }],
  ['DELETE crew/:', (k, [c]) => {
    const [p, x, name] = contact(c);
    if (x.person) { if (people[x.person].home === p.home) drop(x.person, p.id); for (const y of Object.values(calls)) if ([y.from, y.to].sort().join() === [p.id, x.person].sort().join()) end(y, 'removed'); }
    p.crew = p.crew.filter(y => y !== x);
    note(k, `took ${name} out of ${p.name}’s crew`);
    word(p.id, 'news', `${name} isn’t in your crew any more.`);
  }],
  ['DELETE asks/:', (k, [a]) => { const [p, x] = byAsk(a); if (x.kind === 'met') drop(x.friend, p.id); settle(p, x, 'no', sayNotNow(people[k].name, x)); }],
  ['POST asks/:/yes', (k, [a]) => {
    const [p, x] = byAsk(a);
    if (x.kind === 'met') { knows(p.id, x.friend, { name: x.name, max: p.rules.longest || 0 }); note(k, `put ${x.name} in ${p.name}’s crew`); tellStage('friend', {}); }
    settle(p, x, 'yes', x.kind === 'met' ? `${x.name} is in your crew now. You can call each other.` : `${people[k].name} said yes: “${x.name}”.`);
  }],
  ['POST invites', (k, _, x) => {
    const p = people[x.person], me = people[k].name, name = x.kind === 'device' ? p.name : (x.name || '').trim(), i = { id: id('i'), kind: x.kind, for: x.person || undefined, name, always: x.kind === 'guest' && x.always, expires: iso(Date.now() + { device: 1 / 24, captain: 3 }[x.kind] * 864e5 || Date.now() + 7 * 864e5) };
    if (!name) no('Say who the link is for.', 400);
    invites.push(i);
    const say = { captain: `made a link that lets ${name} use the Helm`, guest: `made a link for ${name} to call ${p?.name}`, friend: `made a link for the family of ${name}, for ${p?.name}` }[x.kind];
    if (say) note(k, say);
    const a = x.ask && p.asks.find(a => a.id === x.ask);
    if (a) settle(p, a, 'yes', `${me} said yes to ${name}. Now ${x.kind === 'guest' ? 'they get' : `${name}’s family gets`} a link.`);
    setTimeout(opened, x.kind === 'device' ? 7000 : 9000, i, k);
    return { id: i.id, path: '/#join=demo', expires: i.expires };
  }],
  ['DELETE invites/:', (k, [i]) => { invites = invites.filter(x => x.id !== i); }],
  ['POST copy', () => no('On your own box, this makes a file to keep. There is nothing to save in this page.', 404)],
  ['POST pair/look', () => no('There is no new phone in this page to add. On your own server, it shows these numbers.', 404)],
  ['PATCH devices/:', (k, [d], x) => { for (const p of Object.values(people)) for (const y of p.devices) if (y.id === d) y.name = x.name; }],
  ['DELETE devices/:', (k, [d]) => { for (const p of Object.values(people)) { if (here.has(p.id) && p.devices[0]?.id === d) no(NEEDED); p.devices = p.devices.filter(x => x.id !== d); } }],
  ['POST calls/:/more', (k, [c], x) => {
    const y = calls[c], was = y?.ends;
    if (!y?.live) no('The call is over.', 404);
    if (y.mine && people[y.from]?.home === people[k].home) y.mine += x.minutes * MIN;
    if (y.theirs && people[y.to]?.home === people[k].home) y.theirs += x.minutes * MIN;
    retime(y);
    return { seconds: was ? Math.round((y.ends - was) / 1000) : 0 };
  }],
  ['POST calls/:/end', (k, [c]) => { if (calls[c]) end(calls[c], 'ended-by-captain'); }],
  ['DELETE homes/:', (k, [h]) => { const gone = Object.values(people).filter(p => p.home.id === h); if (gone.some(p => here.has(p.id))) no('This page needs Mia’s phone. On your own server this works.'); for (const p of gone) { apart(p.id); for (const q of Object.keys(people)) drop(q, p.id); delete people[p.id]; } delete homes[h]; }],
  // The guide for a real phone number can be walked through to its end: here, every calling service says yes to everything.
  ['POST lines', (k, _, x) => {
    const l = { id: id('l'), ...x, password: undefined, state: 'connecting' };
    lines.push(l);
    setTimeout(() => { Object.assign(l, !inHouse(l) ? { state: 'ready' } : { state: 'error', problem: DEMO }); refresh(); }, 1500);
    return { id: l.id };
  }],
  ['PATCH lines/:', (k, [l], { ring, wrong, ...x }) => {
    const y = lines.find(y => y.id === l), d = x.number?.replace(/\D/g, ''), other = ['user', 'server'].some(k => x[k] !== undefined && x[k] !== y[k]);
    if (d && (d.length < 7 || d.length > 15)) no('That doesn’t look like a whole phone number.', 400);
    if (x.testNumber !== undefined) {
      const t = x.testNumber.replace(/\D/g, '');
      if (/^(\d{0,3}911|112|999|000)$/.test(t)) no('Never call 911 to try it. Your calling service has another number for tests.', 400);
      if (t && (t.length < 3 || t.length > 15)) no('The test line has three digits or a whole phone number.', 400);
      x.testNumber = t === '933' ? '' : t.length === 10 ? '1' + t : t;
    } else if (x.server !== undefined && x.server !== y.server) x.testNumber = '';
    if (x.testNumber !== undefined && x.testNumber !== (y.testNumber || '')) y.tested = undefined;
    if (y.number && d !== undefined && (d.length === 10 ? '1' + d : d) !== y.number) y.tested = y.confirmed = undefined;
    if (other || wrong || (x.address !== undefined && x.address !== y.address)) y.tested = y.confirmed = undefined;
    if (other) y.emergency = false;
    Object.assign(y, x, { password: undefined }, d !== undefined && { number: d.length === 10 ? '1' + d : d });
    for (const [p, on] of Object.entries(ring || {})) y.rings = y.rings.filter(i => i !== p).concat(on ? p : []);
    if (x.emergency !== undefined) y.confirmed = x.emergency ? iso(Date.now()) : undefined;
    if (x.emergency === false) y.tested = undefined;
    if (x.emergency) tellStage('number', {});
  }],
  ['DELETE lines/:', (k, [l]) => { lines = lines.filter(x => x.id !== l); }],
].map(([at, f]) => [new RegExp('^' + at.replaceAll(':', '([^/]+)') + '$'), f]);

async function request(k, method, path, body) {
  const what = `${method} ${path.split('?')[0]}`;
  if (locked(people[k]) && !FREE.test(what)) return { status: 423, json: { why: 'locked', say: 'Open the Helm with its four digits first.' } };
  for (const [at, f] of routes) {
    const m = what.match(at);
    if (!m) continue;
    try {
      if (!FREE.test(what)) people[k].home.opened = Date.now();
      const x = await f(k, m.slice(1), body);
      if (x instanceof Blob) return { status: 200, blob: x };
      if (method !== 'GET') refresh();
      return { status: 200, json: x ?? { ok: true } };
    } catch (e) {
      if (!e.status) { console.error(e); e = { status: 500, say: 'That didn’t work. Please try again.' }; }
      return { status: e.status, json: { say: e.say, why: e.why } };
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
    const [from, to] = { open: [900, 960], school: [600, 660], quiet: [1050, 1110], bed: [1330, 1390] }[name];
    for (const h of Object.values(homes)) h.tz = zoneFor(from, to);
    for (const p of Object.values(people)) if (!p.grown && p.rules.week.length > 1) p.rules.schoolDays = schoolDays(p.home.tz);
    for (const c of Object.values(calls)) if (c.live && c.friend && name !== 'open') end(c, 'time-up');
    refresh();
  },
};
}
