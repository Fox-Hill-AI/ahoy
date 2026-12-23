// How a phone looks and works. A family can change all of it, for each phone.
// The server only keeps these words; their meaning is here.
import { COLORS } from './art.js';
import { api, act, state } from './link.js';
import { h, icon, pick, toggle } from './ui.js';
import * as sound from './sound.js';

// The ground behind everything. Dark ones come first.
export const GROUNDS = {
  night: ['Night', '#1C0810', true],
  lagoon: ['Lagoon', '#0A4F52', true],
  berry: ['Berry', '#5E1C3C', true],
  dusk: ['Dusk', COLORS.dusk],
  doubloon: ['Doubloon', COLORS.doubloon],
  shallows: ['Shallows', COLORS.shallows],
  sail: ['Sail', COLORS.sail],
};

const DEFAULT = { ground: 'night', layout: 'dial', ring: 'old', tap: 'two', names: 'no', help: 'yes', messages: 'yes', keypad: '' };
export const look = l => ({ ...DEFAULT, ...(l || {}) });
export const ground = l => { const [name, color, dark] = GROUNDS[look(l).ground] || GROUNDS.night; return { name, color, dark: !!dark }; };

// lookForm shows every choice and calls change(look) after each one.
export function lookForm(now, change, { helm } = {}) {
  const l = look(now), set = (k, v) => { l[k] = v; change({ ...l }); };
  return h('div.lookform',
    group('Background', cards('Background', Object.entries(GROUNDS).map(([k, g]) => [k, g[0], h('span.dot', { style: { background: g[1] } })]), GROUNDS[l.ground] ? l.ground : 'night', v => set('ground', v))),
    group('Ring', cards('Ring', Object.entries(sound.RINGS).map(([k, r]) => [k, r.name, h('span.dot.note', icon('music-notes'))]), l.ring, v => { set('ring', v); sound.quiet(); sound.RINGS[v].play(); })),
    group('Your crew', pick('How the crew is shown', [['dial', 'On a dial'], ['keys', 'As a grid'], ['list', 'As a list']], l.layout, v => set('layout', v))),
    group('Calling', pick('How to call', [['two', 'Pick, then call'], ['one', 'One tap calls']], l.tap, v => set('tap', v))),
    h('div.opts',
      toggle('Number keys', l.keypad === 'yes', v => set('keypad', v ? 'yes' : ''), 'To dial a number yourself'),
      toggle('Say names out loud', l.names === 'yes', v => set('names', v ? 'yes' : 'no'), 'When you pick somebody, and when somebody calls'),
      helm && toggle('Calls and messages page', l.messages === 'yes', v => set('messages', v ? 'yes' : 'no')),
      helm && toggle('Help button', l.help === 'yes', v => set('help', v ? 'yes' : 'no'), 'Rings every captain at once, at any hour'),
      helm && toggle('Lock the look and the flag', !!l.lock, v => { if (v) set('lock', 'yes'); else { delete l.lock; change({ ...l }); } }, 'Then only the Helm can change them')));
}

const group = (name, ...inside) => h('div.group', h('h3', name), inside);

function cards(label, list, value, change) {
  const box = h('div.cards', { role: 'radiogroup', 'aria-label': label });
  for (const [v, name, picture] of list) {
    box.append(h('button', {
      role: 'radio', 'aria-checked': String(v === value), onclick: e => {
        for (const b of box.children) b.setAttribute('aria-checked', String(b === e.currentTarget));
        change(v);
      },
    }, picture, h('span', name)));
  }
  return box;
}

let timer;
// saveMine stores this phone's own look, a moment after the last change.
export function saveMine(l) {
  if (state.phone) state.phone.look = l;
  clearTimeout(timer);
  timer = setTimeout(() => act(api('PUT', 'me/look', l)), 400);
}
