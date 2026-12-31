// The cards that ask a parent for something, or say what is going on right now.
import { act, api, sos, state } from './link.js';
import { busy, clock, count, day, flag, h, icon, sheet, toast } from './ui.js';
import { captains, closed, find, go, keyless, kids, sentence, talking } from './helm-parts.js';
import { invite, shareLink, whose } from './helm-links.js';
import { openFor } from './helm-kid.js';
import { ringing, turnOnRinging } from './wake.js';
import * as calls from './call.js';

const when = d => day(d) === 'Today' ? `at ${clock(d)}` : `${day(d) === 'Yesterday' ? 'yesterday' : `on ${day(d)}`} at ${clock(d)}`;
const drop = a => act(api('DELETE', 'asks/' + a.id));

// Signing in and placing a call are two different checks. Show the latest
// failure until another ordinary call goes out, or the entry expires.
export function lineWarning() {
  const last = state.helm.log.find(e => e.out && e.peer.via === 'number' && !e.peer.help);
  if (!state.helm.lines.length || last?.why !== 'no-line') return;
  return [
    h('p.warnbox', `The call to ${last.peer.name} ${when(last.at)} failed. A line can be connected even when the service can’t place a call.`),
    h('button.link', { onclick: () => go('helm/log') }, 'See the call details'),
  ];
}

/* ---------- a call ---------- */

export function live(c) {
  const p = find(c.person), on = c.state === 'live', name = p?.name || '';
  return h('section.card.live',
    h('div.item', flag(c.peer.flag), h('span', h('b', on ? `${name} is talking with ${c.peer.name}` : c.out ? `${name} is calling ${c.peer.name}` : `${c.peer.name} is calling ${name}`),
      h('small', c.peer.via === 'number' && 'Phone line · ', on ? [h('span', { 'data-since': +new Date(c.started) }, count((Date.now() - new Date(c.started)) / 1000)), c.ends && `, ends at ${clock(c.ends)}`] : c.state === 'trying' ? 'Trying the phone number' : 'Ringing now'))),
    h('div.pair', on && c.ends && h('button.btn.q', { onclick: e => busy(e.currentTarget, async () => {
      const r = await act(api('POST', `calls/${c.id}/more`, { minutes: 10 }));
      if (r) toast(r.seconds > 570 ? '10 minutes more' : r.seconds >= 60 ? `${Math.round(r.seconds / 60)} more. The other family’s time ends then` : 'No longer: the other family’s time ends then');
    }) }, icon('plus'), '10 minutes'),
    h('button.btn.bad', { onclick: () => act(api('POST', `calls/${c.id}/end`, {})) }, icon('phone-disconnect'), 'End call')));
}

/* ---------- what a kid would like ---------- */

const yes = (a, done) => act(api('POST', `asks/${a.id}/yes`, {}), done);

const ASK = {
  help: (p, a) => {
    const me = state.phone.crew.find(m => m.name === p.name && m.via !== 'number');
    return { cls: 'alarm', title: `${p.name} pressed Help, and nobody answered`, text: `It was ${when(a.at)}.`, buttons: [
      me && h('button.btn', { onclick: () => { calls.dial({ contact: me.id }, { name: me.name, flag: me.flag, contact: me.id, via: me.via }); } }, icon('phone-call'), `Call ${p.name}`),
      h('button.btn.q', { onclick: () => drop(a) }, 'I’ve seen it')] };
  },
  met: (p, a) => ({ title: `Was it really ${a.name}’s family?`, text: `Somebody opened the link for ${a.name}${a.home ? ` and named their home “${a.home}”` : ''}. If you’re not sure who it was, ask ${a.name}’s parents for the four numbers on their screen. These have to be the same:`, digits: a.digits, buttons: [
    h('button.btn', { onclick: async e => { if (await busy(e.currentTarget, () => yes(a, `${a.name} is in ${p.name}’s crew`)) && closed(p)) first(p, a.name); } }, 'Yes, that’s them'),
    h('button.btn.q', { onclick: () => drop(a) }, 'Not them')] }),
  time: (p, a) => { const sib = kids().find(k => k.id !== p.id && k.name === a.name && closed(k)); return { title: a.name ? `${p.name} would like to call ${a.name} now` : `${p.name} would like more time`, text: sib && !closed(p) ? `${sib.name}’s phone is closed. ${sentence(sib)}` : sentence(p), buttons: [
    h('button.btn', { onclick: () => openFor(p, sib) }, 'Yes, open it'), h('button.btn.q', { onclick: () => drop(a) }, 'Not now')] }; },
  friend: (p, a) => ({ title: `${p.name} would like to call ${a.name}`, text: `A new friend. If you say yes, you get a link for ${a.name}’s parents. They have to say yes too.`, buttons: [
    h('button.btn', { onclick: async e => { const r = await busy(e.currentTarget, () => act(api('POST', 'invites', { kind: 'friend', person: p.id, name: a.name, ask: a.id }))); if (r) shareLink('friend', a.name, r, p); } }, 'Say yes'), h('button.btn.q', { onclick: () => drop(a) }, 'Not now')] }),
  grown: (p, a) => ({ title: `${p.name} would like to call ${a.name}`, text: 'A grown-up. If you say yes, you get a link to send them.', buttons: [
    h('button.btn', { onclick: () => invite('guest', p, a.name, a.id) }, 'Say yes'), h('button.btn.q', { onclick: () => drop(a) }, 'Not now')] }),
  other: (p, a) => ({ title: `${p.name} asks`, quote: a.name, buttons: [h('button.btn', { onclick: () => yes(a, `${p.name} hears your yes`) }, 'Yes'), h('button.btn.q', { onclick: () => drop(a) }, 'Not now')] }),
};

export const asks = list => list.flatMap(p => p.asks.map(a => [p, a])).sort((a, b) => (b[1].kind === 'help') - (a[1].kind === 'help')).map(([p, a]) => {
  const x = (ASK[a.kind] || ASK.other)(p, a);
  return h('section.card.ask', { class: x.cls || '' }, h('h3', x.title), x.text && h('p', x.text), x.quote && h('p.quote', `“${x.quote}”`), x.digits && h('div.four', { 'aria-label': `The numbers ${[...x.digits].join(' ')}` }, [...x.digits].map(d => h('b', d))), h('div.pair', x.buttons));
});

// first is for a friend who arrives at an hour when the phone is closed: nobody
// should have to wait for the first call until tomorrow.
function first(p, name) {
  if (talking(p)) return;
  sheet('Let them talk now?', close => [h('p', `${name} is in the crew. But right now, ${p.name}’s phone is closed for friends.`),
    h('button.btn.wide', { onclick: async () => { if (await act(api('POST', `people/${p.id}/open`, { minutes: 30 }), `Open until ${clock(Date.now() + 18e5)}`)) close(); } }, 'Yes, for half an hour'),
    h('button.link', { onclick: close }, 'No, the usual hours count')]);
}

/* ---------- what waits ---------- */

export const homePhones = () => (state.helm.waiting || []).map(w => h('section.card.ask', h('h3', 'A new home phone is here'), h('p', state.helm.people.length > 1 || kids().length ? 'It works. Whose is it?' : 'It works. Add a kid, and you can give it to them.'),
  h('button.btn.wide', { onclick: () => whose(w) }, icon('plugs-connected'), 'Choose whose phone it is')));

export function waiting() {
  const list = [];
  for (const p of kids()) {
    for (const c of p.crew) {
      if (!c.waiting) continue;
      if (c.digits) list.push(h('section.card.ask', h('h3', `Almost there: ${p.name} and ${c.name}`), h('p', `${c.name}’s family still has to confirm that it was you who said yes. If they ask for four numbers, tell them these:`), h('div.four', { 'aria-label': `The numbers ${[...c.digits].join(' ')}` }, [...c.digits].map(d => h('b', d)))));
      else list.push(h('section.card.ask', h('h3', `${c.name}’s family took their yes back`), h('p', `${p.name} and ${c.name} can’t call each other until they say yes again.`), h('div.pair', h('button.btn', { onclick: () => invite('friend', p, c.name) }, 'Send a new link'), h('button.btn.q', { onclick: () => act(api('DELETE', 'crew/' + c.id)) }, 'Take out'))));
    }
  }
  return list;
}

/* ---------- what doesn't work yet ---------- */

export const noMicrophone = () => !state.helm.server.secure && location.protocol !== 'https:' && !['localhost', '127.0.0.1'].includes(location.hostname) &&
  h('section.card.ask', h('h3', 'Phones can’t talk yet'), h('p', state.helm.server.box ? 'A browser gives the microphone only to a secure address. Open http://ahoy.local at home and finish step 2, “An address”.' : 'A browser gives the microphone only to a secure address (https). The install guide shows how to get one.'));

// deaf warns when Help would ring no grown-up's phone.
export function deaf() {
  if (!kids().some(p => p.devices.length) || captains().some(p => p.devices.some(d => d.push || (d.kind === 'bridge' && d.online)))) return null;
  const r = ringing();
  return h('section.card.ask', h('h3', 'Help can’t reach you while Ahoy is closed'), h('p', `Help rings the captains on Ahoy. It never calls backup numbers. No captain has notifications on yet, so keep Ahoy open on at least one phone.`),
    r.why ? h('p', h('b', r.why)) : h('button.btn.wide', { onclick: e => busy(e.currentTarget, async () => { const t = await turnOnRinging(true); if (t.say) toast(t.say, { bad: !t.ok }); }) }, icon('bell'), 'Turn on notifications here'));
}

// restored is for after a copy has been brought back: what has changed since then is as it was before.
export function restored() {
  const at = state.helm.server.restored;
  return at && h('section.card.ask', h('h3', `Your Ahoy is back on ${new Date(at).toLocaleDateString('en-US', { month: 'long', day: 'numeric' })}`),
    h('p', 'That’s when the copy was made. What you changed after that day is gone. And if you took out a phone or a person since then, they are in again. Open everybody’s page once, look at their phones and their crew, and take out who doesn’t belong.'),
    h('button.btn.wide', { onclick: e => busy(e.currentTarget, () => act(api('DELETE', 'restored'))) }, icon('check'), 'I’ve looked at everybody'));
}

// A line that is down can't call for help, whatever is switched on.
export function warn911() {
  const on = state.helm.lines.filter(l => l.emergency);
  if (on.some(l => l.state === 'ready')) return h('p.note', icon('info'), h('span', `These phones call ${sos()} over your own phone line. That fails when the power or the internet is out.${keyless() ? ` The phone without a keypad can’t call ${sos()} at all.` : ''}`));
  return h('p.note', icon('warning-circle'), h('span', `${on.length ? `Your phone line doesn’t work right now, so these phones can’t call ${sos()}` : `Ahoy can’t call ${sos()}`}. On a cell phone, use its own dialer. Make sure your kid knows which phone in the house can.`));
}

