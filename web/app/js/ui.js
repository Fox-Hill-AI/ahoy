// Small tools for building the screen. No framework, no templates.
import { COLORS, FLAGS, ICONS, MARK } from './art.js';

export const $ = (what, from = document) => from.querySelector(what);

// h('button.btn', { onclick }, 'Call') makes an element. Text is always text,
// never markup, so a name can hold anything.
export function h(what, props, ...inside) {
  const [tag, ...classes] = what.split('.');
  const el = document.createElement(tag || 'div');
  if (classes.length) el.className = classes.join(' ');
  if (props && (typeof props !== 'object' || props instanceof Node || Array.isArray(props))) { inside.unshift(props); props = null; }
  for (const [k, v] of Object.entries(props || {})) {
    if (v === undefined || v === null || v === false) continue;
    if (k.startsWith('on')) el.addEventListener(k.slice(2), v);
    else if (k === 'class') el.className += ' ' + v;
    else if (k === 'style') for (const [p, x] of Object.entries(v)) el.style.setProperty(p, x);
    else if (k === 'value' || k === 'checked' || k === 'disabled' || k === 'selected') el[k] = v;
    else el.setAttribute(k, v === true ? '' : v);
  }
  if (tag === 'button' && !el.hasAttribute('type')) el.type = 'button';
  add(el, inside);
  return el;
}

function add(el, inside) {
  for (const x of inside) {
    if (x === undefined || x === null || x === false || x === '') continue;
    if (Array.isArray(x)) add(el, x);
    else el.append(x);
  }
}

const NS = 'http://www.w3.org/2000/svg';
export function svg(tag, props, ...inside) {
  const el = document.createElementNS(NS, tag);
  for (const [k, v] of Object.entries(props || {})) if (v !== undefined && v !== null && v !== false) el.setAttribute(k, v);
  add(el, inside);
  return el;
}

export const icon = name => svg('svg', { class: 'i', viewBox: '0 0 256 256', 'aria-hidden': 'true' }, svg('path', { d: ICONS[name] || ICONS.question }));

export const mark = () => svg('svg', { class: 'mark', viewBox: '-142 -128 284 224', role: 'img', 'aria-label': 'Ahoy' },
  svg('path', { d: MARK.skull, fill: 'currentColor' }), MARK.hat.map(d => svg('path', { d, fill: COLORS.flare })));

const known = f => FLAGS[f?.p] || FLAGS.anchor;
export const flagColors = f => ({ ground: COLORS[f?.a] || COLORS[known(f).a], emblem: COLORS[f?.b] || COLORS[known(f).b] });

// flag draws somebody's flag as a full square; CSS makes it round.
export function flag(f, cls = '') {
  const c = flagColors(f);
  return svg('svg', { class: 'flag ' + cls, viewBox: '-100 -100 200 200', 'aria-hidden': 'true' },
    svg('rect', { x: -100, y: -100, width: 200, height: 200, fill: c.ground }), svg('path', { d: known(f).d, fill: c.emblem, transform: 'scale(.8)' }));
}

export const emblem = f => svg('svg', { class: 'em', viewBox: '-100 -100 200 200', 'aria-hidden': 'true' }, svg('path', { d: known(f).d, fill: 'currentColor' }));

/* ---------- time in words ---------- */

let zone;
export const setZone = tz => { zone = tz || undefined; };
const parts = (d, o) => { try { return new Intl.DateTimeFormat('en-US', { timeZone: zone, ...o }).format(d); } catch { return new Intl.DateTimeFormat('en-US', o).format(d); } };
export const clock = d => parts(new Date(d), { hour: 'numeric', minute: '2-digit' }).replace(':00', '').replace(/\s?([AP])M/, (_, x) => ` ${x.toLowerCase()}m`);
export const clockFull = d => parts(new Date(d), { hour: 'numeric', minute: '2-digit' }).replace(/\s?([AP])M/, (_, x) => ` ${x.toLowerCase()}m`);
export const dayKey = d => parts(new Date(d), { year: 'numeric', month: '2-digit', day: '2-digit' });
export function day(d) {
  const k = dayKey(d);
  if (k === dayKey(Date.now())) return 'Today';
  if (k === dayKey(Date.now() - 864e5)) return 'Yesterday';
  if (k === dayKey(Date.now() + 864e5)) return 'Tomorrow';
  return parts(new Date(d), Date.now() - new Date(d) < 6 * 864e5 && new Date(d) < Date.now() ? { weekday: 'long' } : { weekday: 'short', month: 'short', day: 'numeric' });
}
// until says "7 am", or "Monday at 7 am" when it is more than a night away.
export const until = d => (dayKey(d) === dayKey(Date.now()) || new Date(d) - Date.now() < 15 * 36e5 ? '' : (day(d) === 'Tomorrow' ? 'tomorrow' : day(d)) + ' at ') + clock(d);
export const minutesNow = () => { const [a, b] = parts(new Date(), { hour: '2-digit', minute: '2-digit', hourCycle: 'h23' }).split(':'); return a * 60 + +b; };
export const weekdayNow = () => ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat'].indexOf(parts(new Date(), { weekday: 'short' }));
export const dateNow = (plus = 0) => { const [m, d, y] = dayKey(Date.now() + plus * 864e5).split('/'); return `${y}-${m}-${d}`; };
export const spell = min => `${(Math.floor(min / 60) + 11) % 12 + 1}${min % 60 ? ':' + String(min % 60).padStart(2, '0') : ''} ${min % 1440 < 720 ? 'am' : 'pm'}`;
export const long = s => s < 60 ? `${s} ${s === 1 ? 'second' : 'seconds'}` : s < 120 ? '1 minute' : `${Math.round(s / 60)} minutes`;
export const count = s => `${Math.floor(s / 60)}:${String(Math.floor(s % 60)).padStart(2, '0')}`;
export const names = list => list.length < 2 ? list.join('') : list.slice(0, -1).join(', ') + ' and ' + list.at(-1);

/* ---------- things that float ---------- */

// sheet slides a panel up from the bottom, or shows it in the middle of a wide screen.
export function sheet(title, build, { onclose } = {}) {
  const close = () => { if (box.open) box.close(); };
  const box = h('dialog.sheet', { 'aria-label': title },
    h('header', h('h2', title), h('button.round', { 'aria-label': 'Close', onclick: close }, icon('x'))));
  const body = h('div.in');
  add(body, [build(close, box)]);
  box.append(body);
  box.addEventListener('click', e => { if (e.target === box) close(); });
  box.addEventListener('close', () => { box.remove(); onclose?.(); });
  document.body.append(box);
  box.showModal();
  return close;
}

export const closeSheets = () => document.querySelectorAll('dialog.sheet[open]').forEach(d => d.close());

// ask puts a yes-or-no question and gives the answer.
export const ask = (title, body, yes, { danger } = {}) => new Promise(done => {
  let said = false;
  sheet(title, close => [
    h('p', body),
    h('div.pair', h('button.btn.q', { onclick: close }, 'Never mind'), h('button.btn', { class: danger ? 'bad' : '', onclick: () => { said = true; close(); } }, yes)),
  ], { onclose: () => done(said) });
});

let toasts;
export function toast(text, { bad } = {}) {
  if (!text) return;
  if (!toasts) toasts = h('div.toasts', { role: 'status', 'aria-live': 'polite', popover: 'manual' });
  document.body.append(toasts);
  const t = h('div.toast', { class: bad ? 'bad' : '' }, icon(bad ? 'warning-circle-fill' : 'check'), h('span', text));
  toasts.append(t);
  try { toasts.hidePopover(); toasts.showPopover(); } catch { /* an old browser shows it in the page */ }
  setTimeout(() => t.classList.add('gone'), bad ? 6000 : 3200);
  setTimeout(() => t.remove(), bad ? 6400 : 3600);
}

/* ---------- form pieces ---------- */

let ids = 0;
export function field(label, input, hint) {
  const id = 'f' + ++ids;
  input.id = id;
  if (hint) input.setAttribute('aria-describedby', id + 'h');
  return h('div.field', h('label', { for: id }, label), input, hint && h('small', { id: id + 'h' }, hint));
}

export function toggle(label, on, change, hint) {
  const b = h('button.sw', { role: 'switch', 'aria-checked': String(!!on), 'aria-label': label });
  b.onclick = async () => {
    const now = b.getAttribute('aria-checked') !== 'true';
    b.setAttribute('aria-checked', String(now));
    if (await change(now) === false) b.setAttribute('aria-checked', String(!now));
  };
  return h('div.opt', { onclick: e => { if (e.target !== b) b.click(); } }, h('span', h('b', label), hint && h('small', hint)), b);
}

// pick shows a few choices side by side, one of them chosen.
export function pick(label, choices, value, change) {
  const box = h('div.pick', { role: 'radiogroup', 'aria-label': label });
  for (const [v, text] of choices) {
    box.append(h('button', {
      role: 'radio', 'aria-checked': String(v === value), onclick: e => {
        for (const b of box.children) b.setAttribute('aria-checked', String(b === e.currentTarget));
        change(v);
      },
    }, text));
  }
  return box;
}

// flagPicker lets somebody choose an emblem. taken are flags nobody else should repeat.
export function flagPicker(value, change, taken = []) {
  let now = value;
  const box = h('div.flags', { role: 'radiogroup', 'aria-label': 'Flag' });
  for (const [p, f] of Object.entries(FLAGS)) {
    const v = { p, a: f.a, b: f.b };
    box.append(h('button', {
      role: 'radio', 'aria-checked': String(p === now?.p), 'aria-label': p, disabled: taken.includes(p) && p !== value?.p, onclick: e => {
        now = v;
        for (const b of box.children) b.setAttribute('aria-checked', String(b === e.currentTarget));
        change(v);
      },
    }, flag(v)));
  }
  return box;
}
export const freeFlag = (taken = []) => { const [p, f] = Object.entries(FLAGS).find(([p]) => !taken.includes(p)) || Object.entries(FLAGS)[0]; return { p, a: f.a, b: f.b }; };

// busy keeps a button from being pressed twice while its work runs.
export async function busy(button, work) {
  button.disabled = true;
  button.setAttribute('aria-busy', 'true');
  try { return await work(); } finally { button.disabled = false; button.removeAttribute('aria-busy'); }
}
