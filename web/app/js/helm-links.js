// Bringing people and phones in: links to send, and codes to scan or type.
import { act, api, on, sos, state } from './link.js';
import { $, ask, busy, clock, day, field, flag, h, icon, pick, sheet, toast, toggle } from './ui.js';
import { captains, find, go, kids } from './helm-parts.js';
import { qr } from './qr.js';

/* ---------- the address of this Ahoy ---------- */

export const address = () => { const u = state.helm.server.url; return u && !/\/\/(localhost|127\.)/.test(u) ? u.replace(/\/$/, '') : location.origin; };
// homeOnly is true when the address opens on the family's own Wi-Fi only.
export const homeOnly = (host = new URL(address()).hostname) => /^(localhost|127\.|10\.|192\.168\.|169\.254\.|172\.(1[6-9]|2\d|3[01])\.|\[)|\.(local|lan|home|internal)$/.test(host) || !host.includes('.');

const nearOnly = () => homeOnly() && h('p.warnbox', 'This Ahoy has no address on the internet yet, so the link opens on your own Wi-Fi only.');

/* ---------- a link for somebody ---------- */

const KIND = {
  guest: p => ['Invite a grown-up', 'What does ' + p.name + ' call them?', `They open a link, and their own phone becomes an Ahoy phone. It can reach ${p.name}, and nobody else in your home.`],
  friend: p => ['Invite a friend', 'The friend’s name', `You get a link for a parent of the friend. They say yes for their family, you confirm it was really them, and then ${p.name} and the friend can call each other. Both families’ hours count.`],
  captain: () => ['Add a grown-up', 'Their name', 'They can use the Helm and change everything, just like you.'],
};

export function invite(kind, p, known = '', askId = '') {
  const [title, label, what] = KIND[kind](p || {}), name = h('input', { type: 'text', maxlength: 30, required: true, autocomplete: 'off', value: known });
  let any = kind === 'guest';
  sheet(title, close => h('form', { onsubmit: async e => {
    e.preventDefault();
    const r = await busy(e.submitter, () => act(api('POST', 'invites', { kind, person: p?.id || '', name: name.value, always: any, ask: askId })));
    if (r) { close(); shareLink(kind, name.value.trim(), r, p); }
  } }, h('p', what), field(label, name),
  kind === 'guest' && toggle('Any time', any, v => { any = v; }, `They get through to ${p.name} at night and in quiet time too. Right for grandparents, not for everybody.`),
  h('button.btn.wide', { type: 'submit' }, 'Make the link')));
}

// message is what goes out with the link, ready to send.
const message = {
  friend: (name, p) => `Hi! ${p.name} would like to call ${name} on Ahoy. It’s a phone just for kids and the people both families say yes to. There is nothing to buy or install. This link is for you, ${name}’s parent. It explains everything, and you decide:`,
  guest: (name, p) => `Hi ${name}! ${p.name} has a phone of their own now, and we’d like you on it. This link turns your phone into one that can call ${p.name}. There is nothing to install:`,
  captain: name => `Hi ${name}! This link gives you the controls for our kids’ phones on Ahoy. Please don’t pass it on:`,
};

export function shareLink(kind, name, r, p) {
  const url = address() + r.path, text = message[kind](name, p), whole = `${text}\n\n${url}`;
  const copy = async (what, said) => {
    try { await navigator.clipboard.writeText(what); toast(said); } catch { getSelection().selectAllChildren($('.linkbox')); toast('Now copy the marked text'); }
  };
  const to = { friend: `Send this to a parent of ${name}, not to ${name}${p ? ` or ${p.name}` : ''}.`, guest: `Send this to ${name} only.`, captain: `Send this to ${name} only. Whoever opens it can change everything here.` }[kind];
  sheet(kind === 'friend' ? `For ${name}’s family` : `For ${name}`, close => [
    h('p', h('b', to), ` The first person who opens it gets in. It works once, for ${kind === 'captain' ? 'three days' : 'a week'}.`),
    nearOnly(),
    h('div.linkbox', { tabindex: 0 }, whole),
    navigator.share && h('button.btn.wide', { onclick: () => navigator.share({ text: whole }).catch(() => {}) }, icon('share-network'), 'Send it'),
    h('div.pair', h('button.btn.q', { onclick: () => copy(whole, 'Message copied') }, icon('copy'), 'Copy message'), h('button.btn.q', { onclick: () => copy(url, 'Link copied') }, icon('link'), 'Copy link')),
    h('details', h('summary', 'They’re standing next to you?'), h('p.fine', 'They can point their phone’s camera here.'), qr(url, `A code that opens the link for ${name}`)),
    kind === 'friend' && h('p.fine', 'When they have said yes, a card shows up at the Helm. It asks you if it was really them.'),
    h('button.link', { onclick: close }, 'Done'),
  ]);
}

/* ---------- a new phone ---------- */

const apple = () => h('p.fine', h('b', 'iPhone or iPad? '), 'Open the address in Safari, tap Share, then “Add to Home Screen”. Open Ahoy from there and use the six numbers. Only then can it tell somebody about calls while it is closed.');

export async function addPhone(p) {
  const had = new Set(p.devices.map(d => d.id));
  let way = 'scan', link = null, used = false, off = () => {};
  const body = h('div'), code = h('input.code', { inputmode: 'numeric', autocomplete: 'off', maxlength: 7, placeholder: '000 000', 'aria-label': 'The six numbers on the new phone' });

  const scan = async () => {
    link ||= await act(api('POST', 'invites', { kind: 'device', person: p.id }));
    if (!link || way !== 'scan') return;
    const url = address() + link.path;
    body.replaceChildren(
      h('ol.steps', h('li', 'Take the phone, tablet or laptop that ', h('b', p.name), ' will use.'), h('li', 'Point its camera at this code, and open the page it finds.'), h('li', 'Tap ', h('b', 'Yes, set it up'), '.')),
      h('div.scan', qr(url, `A code that makes a phone ${p.name}’s`)),
      h('p.fine', `Works once, for an hour, for ${p.name} only. No camera at hand? `, h('button.word', { onclick: async () => { try { await navigator.clipboard.writeText(url); toast('Link copied. Open it on the new phone'); } catch { body.append(h('div.linkbox', url)); } } }, 'Copy the link'), ' and open it on the new phone.'));
    if (homeOnly()) body.append(h('p.fine', 'The new phone has to be on your Wi-Fi.'));
  };
  const type = () => {
    body.replaceChildren(
      h('ol.steps', h('li', 'On the new phone, open ', h('b', address().replace(/^https?:\/\//, ''))), h('li', 'Tap ', h('b', 'Show the numbers')), h('li', 'Type the six numbers it shows:')),
      h('form', { onsubmit: async e => { e.preventDefault(); const r = await busy(e.submitter, () => act(api('POST', 'pair/look', { code: code.value }))); if (r) sure(r); } }, code, h('button.btn.wide', { type: 'submit' }, 'Next')),
      apple(),
      h('p.fine', h('b', 'A phone that somebody built? '), 'Turn it on. If no card for it shows up at the Helm, pick it up, or press its button or any number, and it reads out the six numbers.'));
    code.focus();
  };
  const sure = r => {
    const name = h('input', { type: 'text', maxlength: 30, value: r.name });
    body.replaceChildren(h('p', `Is this the ${r.kind === 'bridge' ? 'home phone' : 'phone'} in front of you?`), field('Name', name, 'So you can tell the phones apart'),
      h('div.pair', h('button.btn.q', { onclick: async () => { await act(api('POST', 'pair/decide', { code: code.value, no: true })); type(); } }, 'No, send it away'),
        h('button.btn', { onclick: e => busy(e.currentTarget, () => act(api('POST', 'pair/decide', { code: code.value, person: p.id, name: name.value }))) }, 'Yes, add it')));
  };

  const close = sheet(`A phone for ${p.name}`, () => [
    pick('How to add it', [['scan', 'Scan a code'], ['type', 'Six numbers']], way, v => { way = v; if (v === 'scan') scan(); else type(); }), body,
  ], { onclose: () => { off(); if (link && !used) api('DELETE', 'invites/' + link.id).catch(() => {}); } });
  off = on('helm', () => {
    const fresh = find(p.id)?.devices.find(d => !had.has(d.id));
    if (!fresh) return;
    used = !!link && !state.helm.invites.some(i => i.id === link.id);
    close();
    toast(`${p.name} has a phone: ${fresh.name}`);
  });
  scan();
}

// whose gives a home phone that waits at the box to somebody.
export function whose(w) {
  const name = h('input', { type: 'text', maxlength: 30, value: w.name });
  const give = async (p, e) => { if (await busy(e.currentTarget, () => act(api('POST', 'pair/decide', { code: w.code, person: p.id, name: name.value }), `It’s ${p.name}’s phone now`))) close(); };
  const close = sheet('Whose phone is it?', () => [
    h('p', 'Its calls follow the crew and the hours of that person.'), field('Name of this phone', name, 'Where it stands, for example'),
    h('div.items', kids().concat(captains()).map(p => h('button.item', { onclick: e => give(p, e) }, flag(p.flag), h('span', h('b', p.name)), icon('caret-right')))),
    h('button.link', { onclick: () => { close(); go('helm'); } }, 'Decide later'),
  ]);
}

/* ---------- phones that are there ---------- */

export const device = d => h('div.item', h('span.disc', { class: d.online ? 'on' : '' }, icon(d.kind === 'bridge' ? 'plugs-connected' : 'phone')), h('span', h('b', d.name), h('small', (d.this ? 'This phone. ' : '') + (d.online ? 'Switched on' : d.push ? 'Closed, but gets a notification' : `Off since ${day(d.lastSeen).toLowerCase()} at ${clock(d.lastSeen)}`) + (d.noKeys ? `. It has no keypad, so it can’t call ${sos()} or Help` : ''))),
  h('button.round', { 'aria-label': `Change ${d.name}`, onclick: () => editDevice(d) }, icon('dots-three')));

function editDevice(d) {
  const name = h('input', { type: 'text', maxlength: 30, value: d.name });
  sheet(d.name, close => [
    field('Name', name), h('button.btn.wide', { onclick: async () => { if (await act(api('PATCH', 'devices/' + d.id, { name: name.value }), 'Saved')) close(); } }, 'Save'),
    h('button.link.bad', { onclick: async () => { if (await ask(d.this ? 'Sign out here?' : `Remove ${d.name}?`, d.this ? 'This phone leaves the home. To get back in, you need another grown-up’s phone, or the page at ahoy.local in your home.' : 'It stops working at once. You can add it again any time.', d.this ? 'Sign out' : 'Remove', { danger: true }) && await act(api('DELETE', 'devices/' + d.id))) { close(); if (d.this) location.replace('./'); } } }, d.this ? 'Sign out on this phone' : 'Remove this phone'),
  ]);
}
