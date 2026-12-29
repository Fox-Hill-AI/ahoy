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
export const clock = d => parts(new Date(d), { hour: 'numeric', minute: '2-digit' }).replace(':00', '').replace(/\s?([AP])M/, (_, x) => `\u00a0${x.toLowerCase()}m`);
export const clockFull = d => parts(new Date(d), { hour: 'numeric', minute: '2-digit' }).replace(/\s?([AP])M/, (_, x) => `\u00a0${x.toLowerCase()}m`);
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
export const spell = min => `${(Math.floor(min / 60) + 11) % 12 + 1}${min % 60 ? ':' + String(min % 60).padStart(2, '0') : ''}\u00a0${min % 1440 < 720 ? 'am' : 'pm'}`;
export const long = s => s < 60 ? `${s} ${s === 1 ? 'second' : 'seconds'}` : s < 120 ? '1 minute' : `${Math.round(s / 60)} minutes`;
export const count = s => `${Math.floor(s / 60)}:${String(Math.floor(s % 60)).padStart(2, '0')}`;
// telephone writes a number the way people do: (646) 555-0123. One of another country keeps its +, so that it can be typed again.
export const telephone = n => /^[2-9]\d{7,}$/.test(n || '') ? '+' + n : (n || '').replace(/^1(\d{3})(\d{3})(\d{4})$/, '($1) $2-$3');
export const names = list => list.length < 2 ? list.join('') : list.slice(0, -1).join(', ') + ' and ' + list.at(-1);

/* ---------- things that float ---------- */

// sheet slides a panel up from the bottom, or shows it in the middle of a wide screen.
export function sheet(title, build, { onclose } = {}) {
  const gone = () => { box.remove(); onclose?.(); };
  const close = () => { if (box.open) box.close(); else if (box.dataset.held) { delete box.dataset.held; gone(); } };
  const box = h('dialog.sheet', { 'aria-label': title },
    h('header', h('h2', title), h('button.round', { 'aria-label': 'Close', onclick: close }, icon('x'))));
  const body = h('div.in');
  add(body, [build(close, box)]);
  box.append(body);
  box.addEventListener('click', e => { if (e.target === box) close(); });
  box.addEventListener('close', () => { if (!box.open && !box.dataset.held) gone(); });
  document.body.append(box);
  box.showModal();
  return close;
}

// A call covers everything. What was open waits behind it and comes back after.
export const holdSheets = () => document.querySelectorAll('dialog.sheet[open]').forEach(d => { d.dataset.held = 'yes'; d.close(); });
export const freeSheets = () => document.querySelectorAll('dialog.sheet[data-held]').forEach(d => { delete d.dataset.held; d.showModal(); });

export const closeSheets = () => document.querySelectorAll('dialog.sheet').forEach(d => {
  if (d.open) d.close();
  else if (d.dataset.held) { delete d.dataset.held; d.dispatchEvent(new Event('close')); }
});

// ask puts a yes-or-no question and gives the answer.
export const ask = (title, body, yes, { danger } = {}) => new Promise(done => {
  let said = false;
  sheet(title, close => [
    h('p', body),
    h('div.pair', h('button.btn.q', { onclick: close }, 'Never mind'), h('button.btn', { class: danger ? 'bad' : '', onclick: () => { said = true; close(); } }, yes)),
  ], { onclose: () => done(said) });
});

let toasts;
export function toast(text, { bad, onclick, slow } = {}) {
  if (!text) return;
  if (!toasts) toasts = h('div.toasts', { role: 'status', 'aria-live': 'polite', popover: 'manual' });
  document.body.append(toasts);
  // One word at a time: the same one isn't said twice, and two are enough.
  const old = [...toasts.children];
  for (const o of old) if (o.textContent === text || old.indexOf(o) < old.length - 1) o.remove();
  const t = h(onclick ? 'button.toast' : 'div.toast', { class: bad ? 'bad' : '', onclick: onclick && (() => { t.remove(); onclick(); }) }, icon(bad ? 'warning-circle-fill' : onclick ? 'hand-waving' : 'check'), h('span', text));
  toasts.append(t);
  try { toasts.hidePopover(); toasts.showPopover(); } catch { /* an old browser shows it in the page */ }
  const stay = slow ? 9000 : bad || onclick ? 6000 : 3200;
  setTimeout(() => t.classList.add('gone'), stay);
  setTimeout(() => t.remove(), stay + 400);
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

// flagPicker lets a captain choose an emblem for somebody. taken are flags nobody
// else should repeat.
export function flagPicker(value, change, taken = []) {
  let now = value;
  return emblems(now?.p, p => { now = { p, a: FLAGS[p].a, b: FLAGS[p].b }; change(now); }, taken, p => flag(p === value?.p ? value : { p, a: FLAGS[p].a, b: FLAGS[p].b }));
}

function emblems(value, change, taken, draw) {
  const box = h('div.flags', { role: 'radiogroup', 'aria-label': 'Emblem' });
  for (const p of ORDER) {
    box.append(h('button', {
      role: 'radio', 'aria-checked': String(p === value), 'aria-label': p, disabled: taken.includes(p) && p !== value, onclick: e => {
        for (const b of box.children) b.setAttribute('aria-checked', String(b === e.currentTarget));
        change(p);
      },
    }, draw(p)));
  }
  return box;
}

const ORDER = ['bolt', 'octopus', 'ghost', 'crown', 'key', 'fishbone', ...Object.keys(FLAGS).filter(p => !['bolt', 'octopus', 'ghost', 'crown', 'key', 'fishbone'].includes(p))];
// It leaves the first six for the kids, because grown-ups set up their phones first.
export const freeFlag = (taken = []) => { const p = [...ORDER.slice(7), ...ORDER].find(p => !taken.includes(p)); return { p, a: FLAGS[p].a, b: FLAGS[p].b }; };

// Two colors go together when somebody can still make out the emblem.
function light(hex) {
  const [r, g, b] = [1, 3, 5].map(i => parseInt(hex.slice(i, i + 2), 16) / 255)
    .map(x => x <= .04045 ? x / 12.92 : ((x + .055) / 1.055) ** 2.4);
  return .2126 * r + .7152 * g + .0722 * b;
}
function contrast(a, b) {
  const x = light(a), y = light(b);
  return (Math.max(x, y) + .05) / (Math.min(x, y) + .05);
}
const together = (a, b) => contrast(COLORS[a], COLORS[b]) > 2.2;

// Keep the caller's flag. Small words like “Answer” need more contrast than the emblem.
export function callColors(f) {
  const { ground, emblem } = flagColors(f);
  const ink = [emblem, COLORS.sail, '#1C0810'].find(c => contrast(ground, c) >= 4.5);
  return { '--fg0': ground, '--fg1': ink, '--emblem': emblem };
}

// screenOf is a small phone on which this flag is calling.
export function screenOf(f, name) {
  return h('div.small-phone', { 'aria-hidden': 'true', style: callColors(f) }, emblem(f), h('b', name || 'You'), h('span', h('i'), h('i')));
}

// flagMaker is where somebody makes their own flag: an emblem and two colors. It
// shows how it looks on the phone of the person they call.
export function flagMaker(value, change, { name = () => '', taken = [], screen = 'Your friend’s screen' } = {}) {
  let f = { ...value };
  const root = h('div.maker'), stage = h('div.stage'), grid = h('div'), colors = h('div.dyes');
  const set = x => { f = { ...f, ...x }; change({ ...f }); paint(); };
  // fit keeps the chosen color and moves the other one only if it has to.
  const fit = (k, c) => { const o = k === 'a' ? 'b' : 'a'; set({ [k]: c, ...(together(c, f[o]) ? {} : { [o]: Object.keys(COLORS).find(x => together(c, x)) }) }); };
  const dyes = (label, k) => h('div.dye', h('span', label), h('div', { role: 'radiogroup', 'aria-label': label }, Object.keys(COLORS).map(c => h('button', { role: 'radio', 'aria-checked': String(f[k] === c), 'aria-label': c, style: { '--c': COLORS[c] }, onclick: () => fit(k, c) }))));
  const paint = () => {
    stage.replaceChildren(screenOf(f, name()), h('p', h('b', screen), 'This fills it when you call.'));
    const at = document.activeElement?.closest('.maker') === root && document.activeElement.getAttribute('aria-label'), row = document.activeElement?.closest('[role=radiogroup]')?.getAttribute('aria-label');
    grid.replaceChildren(emblems(f.p, p => set({ p }), taken, p => flag({ ...f, p })));
    colors.replaceChildren(dyes('Background', 'a'), dyes('Emblem', 'b'));
    if (at) root.querySelector(`[role=radiogroup][aria-label="${row}"] [aria-label="${at}"]`)?.focus({ preventScroll: true });
  };
  paint();
  root.append(stage, grid, colors);
  root.rename = paint;
  return root;
}

// waveOf draws a message: one bar for each digit the server measured. at, from
// 0 to 1, is how much of it was played.
export function waveOf(digits, at = 0) {
  const d = digits || '3'.repeat(48);
  return svg('svg', { class: 'wave', viewBox: `0 0 ${d.length * 5 - 2} 30`, preserveAspectRatio: 'none', 'aria-hidden': 'true' },
    [...d].map((n, i) => { const t = 3 + n * 3; return svg('rect', { x: i * 5, y: 15 - t / 2, width: 3, height: t, rx: 1.5, class: i / d.length < at ? 'past' : '' }); }));
}

// busy keeps a button from being pressed twice while its work runs.
export async function busy(button, work) {
  button.disabled = true;
  button.setAttribute('aria-busy', 'true');
  try { return await work(); } finally { button.disabled = false; button.removeAttribute('aria-busy'); }
}
