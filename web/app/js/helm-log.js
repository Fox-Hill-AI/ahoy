// What happened: every call, and every change somebody made at the Helm.
import { act, api, state } from './link.js';
import { busy, clock, day, flag, h, icon, long, pick } from './ui.js';
import { card, disc, find, frame, redraw } from './helm-parts.js';

const REASONS = {
  'hung-up': '', declined: 'Not now', 'no-answer': 'Nobody answered', busy: 'Busy', offline: 'Phone was off', 'answered-elsewhere': 'Answered on another phone', 'time-up': 'Time was up', lost: 'Connection broke', failed: 'Sound didn’t connect',
  'no-line': 'No phone line', 'no-such-number': 'The number doesn’t work', 'no-emergency': 'This phone can’t call for emergency help', 'ended-by-captain': 'Ended from the Helm', removed: 'Taken out of the crew', 'their-hours': 'Their phone was resting', 'not-in-crew': 'Not in the crew', waiting: 'Their family hasn’t said yes', 'in-off': 'Not allowed to call', 'out-off': 'Not allowed to call out', hushed: 'Hushed', hours: 'Outside the hours', minutes: 'Friend time was used up', break: 'Taking a break', rest: 'Wanted quiet',
};

let filter = 'all', older = [], more = null; // more is null until the first older page came
export function log() {
  const s = state.helm, last = older.at(-1) || s.log.at(-1), fresh = new Set(s.log.map(e => e.id + e.person));
  const all = [...s.log, ...older.filter(e => !fresh.has(e.id + e.person))], outs = new Set(all.filter(e => e.out).map(e => e.id));
  const list = fold(all.filter(e => e.out || !outs.has(e.id)).filter(e => filter === 'all' || (filter === 'talked' ? e.seconds > 0 : !e.seconds))), days = new Map();
  for (const e of list) { const d = day(e.at); if (!days.has(d)) days.set(d, []); days.get(d).push(e); }
  const keep = s.home.keepLog;
  return frame('helm/log', 'Calls', h('div.grid.narrow',
    pick('Show', [['all', 'All'], ['talked', 'Talked'], ['missed', 'Didn’t happen']], filter, v => { filter = v; redraw(); }),
    !list.length && card(filter === 'all' ? 'Nothing here yet' : 'None', h('p', 'Every call shows up here: who, when and how long. Ahoy never records what was said.')),
    [...days].map(([d, list]) => card(d, h('div.items', list.map(entry)))),
    (more ?? s.more) && last && h('button.btn.q.wide', { onclick: async e => { const r = await busy(e.currentTarget, () => act(api('GET', 'log?before=' + +new Date(last.at)))); if (r) { older.push(...r.log); more = r.more; redraw(); } } }, 'Show older calls'),
    h('p.fine.center', keep ? `Kept for ${keep} days, then deleted. You choose that in Settings.` : 'The log is switched off. You can change that in Settings.')));
}
export const leaveLog = () => { older = []; more = null; };

// fold makes one line of the same try over and over.
function fold(list) {
  const out = [];
  for (const e of list) {
    const o = out.at(-1);
    if (o && !e.seconds && !o.seconds && o.person === e.person && o.out === e.out && o.peer.name === e.peer.name && o.peer.via === e.peer.via && o.why === e.why && day(o.at) === day(e.at)) { o.times++; o.from = e.at; } else out.push({ ...e, times: 1 });
  }
  return out;
}

function entry(e) {
  const who = find(e.person)?.name || '', time = e.times > 1 ? `${e.times} times, ${clock(e.from)} to ${clock(e.at)}` : clock(e.at);
  return h('div.item', e.peer.flag?.p ? flag(e.peer.flag) : disc('question'),
    h('span', h('b', e.out ? `${who} to ${e.peer.name}` : `${e.peer.name} to ${who}`), h('small', [time, e.peer.via === 'number' && 'by phone', e.seconds ? long(e.seconds) : REASONS[e.why] || 'Hung up before the answer', e.seconds && REASONS[e.why]].filter(Boolean).join(', '))),
    h('span.dir', { class: e.seconds ? '' : 'no' }, icon(e.seconds ? (e.out ? 'phone-outgoing' : 'phone-incoming') : 'phone-x')));
}

/* ---------- what changed ---------- */

let list = null;
export function changes() {
  if (!list) { list = []; act(api('GET', 'changes')).then(r => { if (r) { list = r; redraw(); } }); }
  const days = new Map();
  for (const c of list) { const d = day(c.at); if (!days.has(d)) days.set(d, []); days.get(d).push(c); }
  return frame('', 'What changed', h('div.grid.narrow',
    h('p.sub', 'Everything the grown-ups did at the Helm, so that nobody has to wonder.'),
    !list.length && card('Nothing yet'),
    [...days].map(([d, l]) => card(d, h('div.items', l.map(c => h('div.item', h('span', h('b', `${c.who} ${c.say}`), h('small', clock(c.at))))))))), 'helm/home');
}
export const leaveChanges = () => { list = null; };
