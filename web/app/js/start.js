// Before a phone belongs to a home: setting up, joining with a link, pairing
// with a code. And the switch that lets a browser ring.
import { act, api } from './link.js';
import { busy, emblem, field, flag, flagMaker, freeFlag, h, icon, mark, pick } from './ui.js';

const zone = () => { try { return Intl.DateTimeFormat().resolvedOptions().timeZone; } catch { return ''; } };
const page = (title, ...inside) => h('main.scr.start', h('header.top', mark()), h('h1', title), ...inside);
const text = (o = {}) => h('input', { type: 'text', maxlength: 30, required: true, autocomplete: 'off', ...o });
const home = (to = '') => { history.replaceState(null, '', './' + to); location.reload(); };

// form sends what was typed, and starts over as a signed-in phone when it worked:
// a captain at the Helm, everybody else at the phone.
const form = (send, to, ...inside) => h('form.sheetless', { onsubmit: async e => { e.preventDefault(); if (await busy(e.submitter, () => act(send()))) home(to); } }, ...inside);

// ownFlag is the flag maker with the name field of the same page.
function ownFlag(name, screen, taken = []) {
  const f = freeFlag(taken), maker = flagMaker(f, v => Object.assign(f, v), { name: () => name.value.trim(), taken, screen });
  name.addEventListener('input', () => maker.rename());
  return { f, maker };
}

export function setup(token) {
  const name = text(), house = text({ placeholder: 'Fox Hill' }), { f, maker } = ownFlag(name, 'Your kid’s screen');
  return page('Pick your flag',
    h('p.sub', 'You’re the first captain here. You decide who can call, and when.'),
    form(() => api('POST', 'setup', { token, name: name.value, home: house.value, tz: zone(), flag: f }), '#helm',
      maker, field('Your first name', name, 'The way your kids know you'), field('What do you call your home?', house),
      h('button.btn.wide', { type: 'submit' }, 'Take the helm')));
}

export const needsSetup = () => page('A new ship', h('p.sub', 'This Ahoy server has no captain yet.'), h('section.card', h('h3', 'Are you the one who started it?'), h('p', 'The server printed a link when it started. Open that link here, and you become the first captain. If it’s gone, run this on the server:'), h('pre', 'ahoy link')));

export function welcome(onPair) {
  const link = h('input', { type: 'url', placeholder: 'https://…#join=…', autocomplete: 'off', 'aria-label': 'The link you got' });
  return page('Ahoy',
    h('p.sub', 'Your own phone line. It only rings for the people in your crew.'),
    h('section.card', h('h3', 'Set up this phone'), h('p', 'It shows six numbers. A captain types them in at the Helm, and you’re on.'), h('button.btn.wide', { onclick: onPair }, 'This is a new phone')),
    h('section.card', h('h3', 'You got a link'), h('p', 'Open it on this phone, or paste it here.'), h('form.line', { onsubmit: e => { e.preventDefault(); const t = link.value.split('#')[1]; if (/^(join|setup)=/.test(t || '')) location.hash = t; } }, link, h('button.btn.q', { type: 'submit' }, 'Open'))));
}

export function pair(back) {
  const digits = h('div.sixnum', { 'aria-live': 'polite' }, [...'      '].map(() => h('b', ' '))), said = h('p.sub', 'A captain types these at the Helm: open your page there, then Add a phone.');
  let stop = false;
  (async () => {
    while (!stop) {
      let p;
      try { p = await api('POST', 'pair', {}); } catch (e) { said.textContent = e.message; await new Promise(r => setTimeout(r, 8000)); continue; }
      digits.replaceChildren(...[...p.code].map(c => h('b', c)));
      digits.setAttribute('aria-label', p.code.split('').join(' '));
      while (!stop) {
        try { if ((await api('POST', `pair/${p.id}/wait`, { secret: p.secret })).state === 'paired') { home(); return; } } catch (e) {
          if (e.why === 'declined') { said.textContent = e.message; stop = true; digits.replaceChildren(); return; }
          if (e.status === 0) { await new Promise(r => setTimeout(r, 3000)); continue; }
          break; // the code ran out: ask for a new one
        }
      }
    }
  })();
  return page('Six numbers', said, digits, h('p.fine.center', 'They change after ten minutes.'), h('button.link', { onclick: () => { stop = true; back(); } }, icon('arrow-left'), 'Back'));
}

export async function join(token) {
  let i;
  try { i = await api('POST', 'invite/look', { token }); } catch (e) {
    const later = !e.status || e.status === 429 || e.status > 499;
    return page(later ? 'Not right now' : 'That link is used up', h('p.sub', e.message), h('button.btn', { onclick: () => later ? location.reload() : home() }, later ? 'Try again' : 'Start over'));
  }
  const use = x => api('POST', 'invite/use', { token, tz: zone(), ...x }), name = text({ value: i.name || '' });
  const who = i.for?.name, badge = i.for && h('div.badge', flag(i.for.flag));
  if (i.kind === 'device') return page(`${i.name}’s new phone`, h('p.sub', `This phone becomes ${i.name}’s, in the home ${i.home}.`), badge, form(() => use({}), '', h('button.btn.wide', { type: 'submit' }, 'Yes, set it up')), h('p.fine', 'Not on this phone? Then open the link on the right one. It works once.'));
  const taken = i.for ? [i.for.flag.p] : [];
  if (i.kind === 'captain') { const { f, maker } = ownFlag(name, 'Your kid’s screen'); return page('Pick your flag', h('p.sub', `You’re invited to steer ${i.home}: who can call the kids, and when.`), form(() => use({ name: name.value, flag: f }), '#helm', maker, field('Your first name', name), h('button.btn.wide', { type: 'submit' }, 'Take the helm'))); }
  if (i.kind === 'guest') { const { f, maker } = ownFlag(name, `${who}’s screen`, taken); return page(`Call ${who}`, h('p.sub', `The family ${i.home} wants you in ${who}’s crew. You can call each other here, for free. Pick the flag ${who} sees when you call.`), form(() => use({ name: name.value, flag: f }), '', maker, field(`What does ${who} call you?`, name), h('button.btn.wide', { type: 'submit' }, 'Join the crew'))); }

  // A friend from another family.
  if (i.sameHome) return page('This link isn’t for you', h('p.sub', `It’s for a parent of ${i.name}. Send it to them.`), h('button.btn', { onclick: () => home() }, 'Back'));
  const child = text({ value: i.name || '' }), you = text(), house = text();
  if (i.children?.length) {
    let person = i.children.find(c => c.name === i.name)?.id || i.children[0].id;
    return page(`${who} would like to call`, h('p.sub', `Say yes, and ${who} of ${i.home} and your kid can call each other. Your hours still count, and you can take it back any time.`), badge,
      form(() => use({ person }), '#helm', h('h3', 'Which of your kids?'), pick('Kid', i.children.map(c => [c.id, c.name]), person, v => { person = v; }), h('button.btn.wide', { type: 'submit' }, 'Yes, they can call')));
  }
  const f = freeFlag(taken);
  return page(`${who} would like to call`, h('p.sub', `Say yes, and ${who} of ${i.home} and your kid can call each other. You get a home of your own here: your kid, your crew, your hours. ${i.home} can’t see into it.`), badge,
    form(() => use({ name: you.value, home: house.value, child: child.value, flag: f }), '#helm', field('Your kid’s first name', child), field('Your first name', you), field('What do you call your home?', house), h('button.btn.wide', { type: 'submit' }, 'Yes, they can call')));
}

// The first thing somebody does on their own phone. Pressing the button also
// lets the browser ring from now on.
export function firstFlag(me, press) {
  let f = me.you.flag;
  return h('main.scr.start', h('header.top', mark(), h('b', me.you.name)), h('h1', 'Pick your flag'), h('p.sub', 'It’s how your crew knows it’s you.'),
    flagMaker(f, v => { f = v; }, { name: () => me.you.name, taken: me.crew.map(m => m.flag.p) }),
    h('button.btn.wide.last', { onclick: e => busy(e.currentTarget, () => press(f)) }, 'That’s my flag'));
}

// Browsers stay silent until somebody has touched the page once.
export const switchOn = (me, press) => h('main.scr.switch', h('div.who', emblem(me.you.flag), h('h1', me.you.name), h('p', 'This phone is off. Nobody can call it yet.')), h('button.go', { onclick: press }, icon('phone-fill'), 'Switch on'));
export const gone = say => page('Goodbye', h('p.sub', say || 'This phone isn’t part of an Ahoy home any more.'), h('button.btn', { onclick: () => home() }, 'Start over'));
