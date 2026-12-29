// The Ahoy Helm: where grown-ups decide who, when and how. This is the first page.
import { act, api, state } from './link.js';
import { busy, count, flag, h, icon, mark, sheet, toast } from './ui.js';
import { bar, frame, go, kids, row, sentence } from './helm-parts.js';
import { asks, deaf, homePhones, live, noMicrophone, restored, waiting, warn911 } from './helm-cards.js';
import { addKid, nowButton, steps } from './helm-kid.js';
import { updateNews } from './helm-update.js';

export { hours, leaveHours, person } from './helm-kid.js';
export { changes, leaveChanges, leaveLog, log } from './helm-log.js';
export { leaveNumber, number } from './helm-number.js';
export { settings } from './helm-settings.js';
export { homePhone } from './helm-box.js';

// once keeps one entry of a call between two people of this home.
const once = list => list.filter(e => e.out || !list.some(o => o.out && o.id === e.id));

export function helm() {
  const s = state.helm, list = kids();
  return frame('helm', 'At the helm', [
    !list.length && h('p.sub', 'The Helm is where you steer: who your kids can call, when, and for how long.'),
    h('div.grid',
      asks(list), once(s.live).map(live), homePhones(), waiting(), noMicrophone(), restored(), deaf(), updateNews(),
      list.map(kidCard),
      h('section.card', { class: list.length ? '' : 'ask' },
        h('h3', list.length ? 'Another kid?' : 'Who gets the first phone?'),
        h('p', list.length ? 'Each has their own crew, hours and flag.' : 'Add a kid. Then you set it up together.'),
        h('button.btn', { class: list.length ? 'q' : '', onclick: addKid }, icon('user-plus'), 'Add a kid')),
      list.length > 0 && h('section.card.bell', h('h3', 'Supper bell'), h('p', 'Rings once on every phone in this home, with a word from you.'), h('button.btn.q', { onclick: bell }, icon('bell'), 'Ring the bell')),
      warn911())]);
}

function kidCard(p) {
  const list = steps(p), next = list.find(s => !s.done), here = () => go('helm/p/' + p.id);
  return h('section.card.kidcard',
    row(flag(p.flag), p.name, sentence(p), null, here),
    next ? h('div.next', h('small', `${list.filter(s => s.done).length} of ${list.length} steps to the first call`), h('button.btn.wide', { onclick: () => { here(); next.on(); } }, icon(next.icon), next.title))
      : [bar(p.today, true),
        p.now.friendMinutes >= 0 && h('p.min', `${p.now.friendMinutes} of ${p.now.ofMinutes} minutes with friends left today`),
        h('div.pair', nowButton(p), h('button.btn.q', { onclick: here }, 'Crew and hours'))]);
}

function bell() {
  const text = h('input', { type: 'text', maxlength: 60, placeholder: 'Or write your own', 'aria-label': 'Your own words' });
  sheet('Ring the supper bell', close => {
    const send = async say => { const r = await act(api('POST', 'bell', { say })); if (r) { close(); toast(r.phones ? `Rang on ${r.phones} ${r.phones === 1 ? 'phone' : 'phones'}` : 'No phone is switched on'); } };
    return [h('div.choices', ['Supper’s ready!', 'Time to come home', 'Shoes on, we’re leaving', 'Come to the kitchen, please'].map(s => h('button.btn.q.wide', { onclick: () => send(s) }, s))),
      h('form.line', { onsubmit: e => { e.preventDefault(); if (text.value.trim()) send(text.value); } }, text, h('button.btn', { type: 'submit' }, 'Ring'))];
  });
}

// locked is what a phone shows when the Helm wants its four digits.
export function locked() {
  const code = h('input.code', { inputmode: 'numeric', autocomplete: 'off', type: 'password', maxlength: 4, 'aria-label': 'The four digits of the Helm' });
  const open = async e => { e?.preventDefault(); if (code.value.length === 4 && !await busy(code, () => act(api('POST', 'helm/open', { code: code.value })))) { code.value = ''; code.focus(); } };
  code.addEventListener('input', () => { if (code.value.length === 4) open(); });
  setTimeout(() => code.focus());
  return h('main.scr.helm', h('header.top', mark(), h('button.pill', { onclick: () => go('') }, icon('phone'), 'My phone')), h('h1', 'Four digits'), h('p.sub', 'The Helm is locked on this phone.'),
    h('form.sheetless', { onsubmit: open }, code, h('button.btn.wide', { type: 'submit' }, 'Open the Helm')),
    h('p.fine', 'Forgot them? Another grown-up can set new ones in Settings. If you’re the only one, the page at ahoy.local lets you in, or the server itself.'));
}

setInterval(() => { for (const t of document.querySelectorAll('[data-since]')) t.textContent = count((Date.now() - t.dataset.since) / 1000); }, 1000);
