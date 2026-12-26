// Before a phone belongs to a home: setting up, joining with a link, pairing
// with a code. And the switch that lets a browser ring.
import { act, api } from './link.js';
import { busy, emblem, field, flag, flagMaker, freeFlag, h, icon, mark, pick, toast } from './ui.js';
import { startPicker } from './helm-kid.js';

const zone = () => { try { return Intl.DateTimeFormat().resolvedOptions().timeZone; } catch { return ''; } };
const page = (title, ...inside) => h('main.scr.start', h('header.top', mark()), h('h1', title), ...inside);
const text = (o = {}) => h('input', { type: 'text', maxlength: 30, required: true, autocomplete: 'off', ...o });
const home = (to = '') => { history.replaceState(null, '', './' + to); location.reload(); };

// form sends what was typed, and starts over as a signed-in phone when it worked:
// a captain at the Helm, everybody else at the phone.
const form = (send, to, ...inside) => h('form.sheetless', { onsubmit: async e => { e.preventDefault(); if (await busy(e.submitter, () => act(send()))) home(to); } }, ...inside);
const go = label => h('button.btn.wide', { type: 'submit' }, label);

// ownFlag is the flag maker for the name that is typed on the same page.
function ownFlag(name, screen, taken = []) {
  const f = freeFlag(taken), maker = flagMaker(f, v => Object.assign(f, v), { name: () => name.value.trim(), taken, screen });
  name.addEventListener('input', () => maker.rename());
  return { f, maker: h('div.field', h('b', 'Your flag'), h('small', 'A picture and two colors. It fills their screen when you call.'), maker) };
}

export function lost(say, again) {
  const t = setTimeout(again, 4000);
  return page('Can’t connect', h('p.sub', { role: 'status' }, say), h('p.fine', 'Trying again by itself.'), h('button.btn', { onclick: () => { clearTimeout(t); again(); } }, 'Try now'));
}

/* ---------- the first grown-up ---------- */

export function setup(token) {
  const name = text({ placeholder: 'Dad' }), house = text({ placeholder: 'The Rivers' }), { f, maker } = ownFlag(name, 'Your kid’s screen');
  return page('You’re the captain',
    h('p.sub', 'Captains are the grown-ups who decide who can call, and when. You do it on a page called the Helm. This phone becomes yours.'),
    form(() => api('POST', 'setup', { token, name: name.value, home: house.value, tz: zone(), flag: f }), '#helm',
      field('Your first name', name, 'The way your kids know you'), field('What do you call your home?', house), maker, go('Go to the Helm')));
}

export const needsSetup = () => page('Almost ready', h('p.sub', 'This Ahoy runs, but it has no grown-up in charge yet.'), h('section.card', h('h3', 'Are you setting it up?'), h('p', 'Go back to the page where you started, or to the link that Ahoy showed when it started. It makes you the first captain. If it’s gone, type this on the computer that runs Ahoy:'), h('pre', 'ahoy link')));

/* ---------- a phone that belongs to nobody yet ---------- */

export function welcome(onPair) {
  const link = h('input', { type: 'url', placeholder: 'https://…', autocomplete: 'off', 'aria-label': 'The link you got' });
  return page('Ahoy!',
    h('p.sub', 'A phone just for you and your people. It rings only for the ones your family said yes to. No feed, no strangers.'),
    h('section.card', h('h3', 'Set up this phone'), h('p', 'It shows six numbers. A grown-up types them into their Ahoy.'), h('button.btn.wide', { onclick: onPair }, 'Show the numbers')),
    h('section.card', h('h3', 'Somebody sent you a link?'), h('p', 'Tap it in the message, or paste it here.'), h('form.line', { onsubmit: e => { e.preventDefault(); const t = link.value.match(/#((?:join|setup)=[A-Za-z0-9_-]+)/)?.[1]; if (t) location.hash = t; else toast('That isn’t an Ahoy link', { bad: true }); } }, link, h('button.btn.q', { type: 'submit' }, 'Open'))),
    h('p.fine', 'Ahoy runs on a computer in a family’s home, not at a big company.'));
}

export function pair(back) {
  const digits = h('div.sixnum', { 'aria-live': 'polite' }, [...'      '].map(() => h('b', ' '))), said = h('p.sub', 'A grown-up types these into their Ahoy.');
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
  return page('Six numbers', said, digits, h('p.fine.center', 'New ones come every ten minutes.'),
    h('section.card', h('h3', 'Where do they go?'), h('ol.steps', h('li', 'On the grown-up’s phone, open the Helm.'), h('li', 'Tap the kid, then ', h('b', 'Set up a phone'), '.'), h('li', 'Choose ', h('b', 'Six numbers'), ' and type them in.'))),
    h('button.link', { onclick: () => { stop = true; back(); } }, icon('arrow-left'), 'Back'));
}

/* ---------- a link ---------- */

export async function join(token) {
  let i;
  try { i = await api('POST', 'invite/look', { token }); } catch (e) {
    const later = !e.status || e.status === 429 || e.status > 499;
    return page(later ? 'Not right now' : 'That link is used up', h('p.sub', e.message), h('button.btn', { onclick: () => later ? location.reload() : home() }, later ? 'Try again' : 'Start over'));
  }
  const use = x => api('POST', 'invite/use', { token, tz: zone(), ...x });
  if (i.kind === 'friend') return friendsParent(i, use);
  if (i.you) return wrongPhone(i, () => { i.you = ''; i.replace = true; document.querySelector('#app').replaceChildren(own(i, use)); scrollTo(0, 0); });
  return own(i, use);
}

// wrongPhone is for a link that was opened on a phone which is somebody's
// already: mostly by the parent who has just made it for somebody else.
function wrongPhone(i, anyway) {
  const what = { device: `a new phone for ${i.name}`, guest: i.name, captain: i.name }[i.kind];
  return page(`This is ${i.you}’s phone`, h('p.sub', `The link is for ${what}. Open it on that phone.`),
    h('button.btn.wide', { onclick: async () => { try { await navigator.clipboard.writeText(location.href); toast('Link copied'); } catch { toast('Copy it from the address bar', { bad: true }); } } }, icon('copy'), 'Copy the link'),
    h('button.btn.q.wide', { onclick: () => home() }, 'Back to my phone'),
    h('button.link.bad', { onclick: anyway }, 'Use it on this phone anyway'),
    h('p.fine.center', `Then this phone stops being ${i.you}’s.`));
}

function own(i, use) {
  const who = i.for?.name, badge = i.for && h('div.badge', flag(i.for.flag)), name = text({ value: i.name || '' }), replace = !!i.replace;
  if (i.kind === 'device') return page(`${i.name}’s new phone`, h('p.sub', `This phone becomes ${i.name}’s, in the home “${i.home}”.`), badge, form(() => use({ replace }), '', go('Yes, set it up')), h('p.fine', 'Not the right phone? Then don’t press it. Open the link on the right one: it works once.'));
  if (i.kind === 'captain') {
    const { f, maker } = ownFlag(name, 'Your kid’s screen');
    return page('Welcome aboard', h('p.sub', `“${i.home}” wants you as a captain: one of the grown-ups who decide who can call the kids, and when. You do it on a page called the Helm.`), form(() => use({ name: name.value, flag: f, replace }), '#helm', field('Your first name', name, 'The way the kids know you'), maker, go('Go to the Helm')));
  }
  const { f, maker } = ownFlag(name, `${who}’s screen`, i.taken || []);
  return page(`Call ${who}`, h('p.sub', `${who} has a phone that rings only for people the family says yes to, and “${i.home}” said yes to you. Your phone becomes one that can call ${who}. It’s free, and there is nothing to install.`),
    form(() => use({ name: name.value, flag: f, replace }), '', field(`What does ${who} call you?`, name), maker, go(`I’m in`)));
}

// friendsParent is the page for the parent of a friend. They may never have
// heard of Ahoy, so it says what it is before it asks for anything.
function friendsParent(i, use) {
  const who = i.for?.name, badge = i.for && h('div.badge', flag(i.for.flag)), kid = i.name || 'your kid';
  if (i.sameHome) return page('This link isn’t for you', h('p.sub', `It’s for a parent of ${i.name}. Send it to them.`), h('button.btn', { onclick: () => home() }, 'Back'));
  if (i.you && !i.captain) return page('This link is for a parent', h('p.sub', `Ask a grown-up to open it on their own phone. Then you and ${who} can call each other.`), h('button.btn', { onclick: () => home() }, 'Back'));
  const not = h('button.link', { onclick: () => document.querySelector('#app').replaceChildren(page('That’s fine', h('p.sub', `Nothing was set up, and nobody was told. The link works for a week, if you change your mind.`), h('button.btn.q', { onclick: () => location.reload() }, 'Look again'))) }, 'Not now');
  const yes = `Say yes, and ${who} and ${i.children?.length ? 'your kid' : kid} can call each other. Nobody else can call.`;
  if (i.you) {
    if (!i.children?.length) return page(`${who} would like to call ${kid}`, h('p.sub', 'Add your kid at the Helm first. Then open this link again.'), badge, h('button.btn.wide', { onclick: () => home('#helm') }, 'To the Helm'));
    let person = i.children.find(c => c.name === i.name)?.id || i.children[0].id;
    return page(`${who} would like to call`, h('p.sub', `${yes} Your hours still count, and you can take it back any time.`), badge,
      form(() => use({ person }), '#helm', h('h3', 'Which of your kids?'), pick('Kid', i.children.map(c => [c.id, c.name]), person, v => { person = v; }), go('Yes, they can call')), not);
  }
  const f = freeFlag(i.for ? [i.for.flag.p] : []), child = text({ value: i.name || '' }), you = text({ placeholder: 'Mom' }), house = text({ placeholder: 'The Parks' });
  let start = 'bigger';
  return page(`${who} would like to call ${kid}`, h('p.sub', `On Ahoy, a phone just for kids and the people both families said yes to. ${yes}`), badge,
    h('section.card', h('h3', 'Before you say yes'), h('ul.facts',
      h('li', icon('steering-wheel'), h('span', 'You get the controls for your own kid: who can call, at what hours, and for how long.')),
      h('li', icon('phone'), h('span', 'An old phone, a tablet or a laptop is enough. It opens in the browser, and it’s free.')),
      h('li', icon('house'), h('span', `It runs on a computer of “${i.home}”. The app keeps your settings and calls from them, but whoever runs that computer could look them up there. Ahoy doesn’t listen in, and it doesn’t record calls. A phone made from the kit, or one that somebody programmed, talks through that computer.`)),
      h('li', icon('warning-circle'), h('span', 'It can’t call 911.')))),
    form(() => use({ name: you.value, home: house.value, child: child.value, flag: f, start }), '#helm', field('Your kid’s first name', child), field('Your first name', you, 'The way your kid knows you'), field('What do you call your home?', house),
      h('h3', 'Hours to start with'), startPicker(v => { start = v; }), h('p.fine', 'Only a start. You can change all of it.'), go('Yes, they can call')), not);
}

/* ---------- switching on ---------- */

// The first thing a kid does on their own phone. Pressing the button also lets
// the browser ring from now on.
export function firstFlag(me, press) {
  let f = me.you.flag;
  return h('main.scr.start', h('header.top', mark(), h('b', me.you.name)), h('h1', 'Pick your flag'), h('p.sub', 'It’s how your crew knows it’s you.'),
    flagMaker(f, v => { f = v; }, { name: () => me.you.name, taken: me.crew.map(m => m.flag.p) }),
    h('p.fine', 'Your browser asks for the microphone next. Say yes, or nobody can hear you.'),
    h('button.btn.wide.last', { onclick: e => busy(e.currentTarget, () => press(f)) }, 'That’s my flag'));
}

// Browsers stay silent until somebody has touched the page once.
export const switchOn = (me, press) => h('main.scr.switch', h('div.who', emblem(me.you.flag), h('h1', me.you.name), h('p', 'This phone is off. Nobody can call it yet.')), h('button.go', { onclick: press }, icon('phone-fill'), 'Switch on'),
  h('p.fine', 'If your browser asks for the microphone, say yes. It’s only used in a call.'));
export const gone = say => page('Goodbye', h('p.sub', say || 'This phone isn’t part of an Ahoy home any more.'), h('button.btn', { onclick: () => home() }, 'Start over'));
