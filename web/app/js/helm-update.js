// A newer Ahoy for the box: a captain reads what is new, presses once, and the box does the rest.
import { act, api, state } from './link.js';
import { ask, busy, h, icon, sheet } from './ui.js';
import { card, redraw } from './helm-parts.js';

const LATER = 'later'; // the version that somebody on this phone doesn't want to hear about on the first page
const name = v => v === 'test' ? 'your test build' : `Ahoy ${v}`, big = s => s[0].toUpperCase() + s.slice(1);

// says is what goes on with the box right now, or nothing.
function says(u) {
  const it = name(u.new);
  switch (u.state) {
    case 'coming': return { title: `${big(it)} is on its way`, text: 'Calls work as usual. You can close this page.', bar: u.percent || 0 };
    case 'waiting': return { title: `${big(it)} is on your box`, text: 'It starts as soon as nobody is on the phone.' };
    case 'returning': return { title: 'The version from before is coming back', text: 'It starts as soon as nobody is on the phone.' };
    case 'starting': return { title: 'Your box is starting again', text: 'This takes about a minute. Until then no calls get through, not even to 911.' };
    case 'trying': return { title: `Your box is trying out ${it}`, text: 'Calls work. If something is wrong in the next few minutes, the version from before comes back by itself, and everything you changed since the update is gone. So give it five minutes before you change anything.',
      more: h('button.link', { onclick: back }, 'Go back to the version from before') };
  }
  if (u.back) return { title: `${big(name(u.back))} didn’t run well`, text: 'Your box went back to the version from before by itself. Your phones work, and your family’s data is as it was before the update.', ask: true,
    more: h('button.btn.wide', { onclick: e => busy(e.currentTarget, () => act(api('DELETE', 'update/back'))) }, icon('check'), 'I’ve seen it') };
  return null;
}

const show = x => h('section.card', { class: x.ask ? 'ask' : '' }, h('h3', x.title), h('p', x.text), x.bar !== undefined && h('progress', { max: 100, value: x.bar, 'aria-label': 'How much of it is there' }), x.more);

const install = u => h('button.btn.wide', { disabled: u.state === 'looking', onclick: e => busy(e.currentTarget, () => act(api('POST', 'update', { version: u.new }))) }, icon('arrow-right'), 'Update now');
const restart = () => h('p.fine', 'Save a copy first. After the last call, your box restarts. For about a minute, calls won’t work, including 911.');

async function back() {
  if (await ask('Go back?', 'The box starts again with the version from before. What you changed since the update is gone, and your box doesn’t offer you this version again.', 'Go back')) await act(api('DELETE', 'update/trial'));
}

// An open tab can show the new hub version with the old controls. Let the
// captain finish any edits before reloading, even after an automatic rollback.
export function reloadNotice() {
  if (!state.phone.build || state.phone.build === state.build) return null;
  return show({ title: 'Load this page again', text: 'Your hub and this page are running different versions of Ahoy. Save any edits, then reload to see the current controls.',
    ask: true, more: h('button.btn.wide', { onclick: () => location.reload() }, icon('arrow-right'), 'Load it') });
}

// updateNews is for the first page: only what a captain should know or do now.
export function updateNews() {
  return [reloadNotice(), news(state.helm.server.update)];
}

function news(u) {
  if (!u) return null;
  const now = says(u);
  if (now) return show(now);
  if (!u.new || localStorage.getItem(LATER) === u.new) return null;
  return h('section.card.ask', h('h3', `Ahoy ${u.new} is here`), h('p', u.notes || 'A newer version for your box.'), u.problem && h('p.warnbox', u.problem), restart(),
    h('div.pair', install(u), h('button.btn.q', { onclick: () => { localStorage.setItem(LATER, u.new); redraw(); } }, 'Not now')));
}

function status(u, version) {
  if (u.new) return u.notes || 'A newer version for your box.';
  if (u.off) return `Ahoy ${version} is running. This box can’t check for releases. Check the installed version and update settings on the box.`;
  if (u.state === 'looking') return `Checking for a newer release than Ahoy ${version}…`;
  if (u.problem) return `Ahoy ${version} is running. The last check didn’t finish.`;
  if (u.test) return `This box runs a test build (${version}). A newer signed release can replace it. Your family and settings stay on the box.`;
  if (u.passed) return `Your box went back from Ahoy ${u.passed}, so it stays with Ahoy ${version} until there’s a newer one.`;
  if (u.looked) return `You have the newest one, Ahoy ${version}.`;
  return `Ahoy ${version} is running. You can check for a signed release and install it from this phone.`;
}

// Settings and Manage home phone use the same controls and live progress.
export function updates() {
  const s = state.helm.server, u = s.update;
  if (!u) return null;
  const now = says(u);
  if (now) return show(now);
  const looked = u.looked && `Last looked on ${new Date(u.looked).toLocaleDateString('en-US', { month: 'long', day: 'numeric' })}.`, looking = u.state === 'looking';
  return card(u.new ? `Ahoy ${u.new} is here` : 'New versions',
    h('p', status(u, s.version)),
    u.problem && h('p.warnbox', u.problem),
    u.new && restart(),
    u.new && h('p.fine', 'If the new version fails its checks, the box restores the previous version and data.'),
    u.new && install(u),
    !u.off && h('button.btn.q.wide', { disabled: looking, onclick: e => busy(e.currentTarget, () => act(api('POST', 'update/look', {}))) }, icon('eye'), looking ? 'Looking…' : u.new ? 'Look again' : 'Look now'),
    !u.new && looked && h('p.fine', looked),
    u.files && h('button.btn.q.wide', { onclick: send }, icon('upload-simple'), 'Send a test build'));
}

// send is for people who build Ahoy themselves. The box only has it where they have switched it on there.
function send() {
  const file = h('input', { type: 'file', required: true, 'aria-label': 'The file with your build' });
  sheet('Send a test build', close => h('form', { onsubmit: async e => {
    e.preventDefault();
    if (await busy(e.submitter, () => act(api('PUT', 'update/file', new Blob([file.files[0]], { type: 'application/octet-stream' })), 'It’s on your box'))) close();
  } },
    h('p', 'A program that you have built yourself: ahoy-hat-card.zip, a .tar.gz from a release, or the program alone. Nobody has checked it, so only send files that you trust.'),
    file, h('p.fine', 'It starts when nobody is on the phone. If it doesn’t run well, the version from before comes back.'),
    h('button.btn.wide', { type: 'submit' }, 'Send it to the box')));
}
