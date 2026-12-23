// How a phone looks and works. A family can change all of it, for each phone.
// The server only keeps these words; their meaning is here.
import { COLORS } from './art.js';
import { api, act, state } from './link.js';
import { $, h, icon, pick, svg, toggle } from './ui.js';
import * as sound from './sound.js';

export const SKIES = {
  dusk: ['Dusk', '', ''], // follows light and dark by itself
  shallows: ['Shallows', COLORS.shallows, COLORS.rum],
  doubloon: ['Doubloon', COLORS.doubloon, COLORS.rum],
  sail: ['Sail', COLORS.sail, COLORS.rum],
  lagoon: ['Lagoon', COLORS.lagoon, COLORS.sail],
  berry: ['Berry', COLORS.berry, COLORS.sail],
  rum: ['Rum', COLORS.rum, COLORS.sail],
};

const DEFAULT = { shell: 'captain', sky: 'dusk', layout: 'dial', ring: 'old', tap: 'two', names: 'yes', help: 'yes', messages: 'yes', keypad: '' };
export const look = l => ({ ...DEFAULT, ...(l || {}) });

/* ---------- shells: who the dial is today ---------- */

const flip = d => svg('g', { transform: 'translate(400 0) scale(-1 1)' }, d());
const both = d => [d(), flip(d)];
const P = (d, fill, x) => svg('path', { d, fill, ...x });
const O = (cx, cy, r, fill) => svg('circle', { cx, cy, r, fill });
const L = (d, stroke, w) => svg('path', { d, fill: 'none', stroke, 'stroke-width': w, 'stroke-linecap': 'round', 'stroke-linejoin': 'round' });

// Each shell sits behind the dial, which covers a circle at 200,260 with a
// radius of 195. rim is the color of the ring around the dial.
export const SHELLS = {
  captain: { name: 'Captain', rim: COLORS.doubloon, up: 40, draw: () => svg('g', { class: 'hat' },
    P('M62 104C46 100 34 86 38 68C41 50 54 40 70 38C120 14 280 14 330 38C346 40 359 50 362 68C366 86 354 100 338 104L300 112C286 114 276 106 274 94L272 84C230 76 170 76 128 84L126 94C124 106 114 114 100 112Z', COLORS.flare)) },
  cat: { name: 'Cat', rim: COLORS.doubloon, up: 34, draw: () => both(() => [
    P('M44 176C36 122 38 74 50 44C54 34 64 32 72 40C98 62 126 82 160 96L110 190Z', COLORS.doubloon), P('M70 150C64 116 66 90 70 74C84 90 100 100 118 110Z', COLORS.dusk)]) },
  unicorn: { name: 'Unicorn', rim: '#FFFFFF', up: 84, draw: () => [
    both(() => [P('M58 170C42 132 44 100 60 72C64 64 74 64 80 72C98 92 116 104 138 112Z', '#FFFFFF'), P('M72 142C66 122 68 106 72 96C82 106 92 114 104 120Z', COLORS.dusk)]),
    P('M168 96L194 -26C196 -34 204 -34 206 -26L232 96Z', COLORS.doubloon), L('M177 62Q202 62 220 44M184 28Q202 28 213 12', COLORS.flare, 7),
    P('M238 78C262 58 300 62 318 88C330 106 350 108 362 100C366 128 344 146 322 142C300 138 270 116 238 112Z', COLORS.shallows), P('M250 74C272 40 316 44 332 76C344 98 366 96 376 86C378 104 370 118 354 122C330 126 300 92 250 92Z', COLORS.berry)] },
  monster: { name: 'Monster', rim: '#14A9A4', up: 58, draw: () => [
    both(() => [P('M66 176C20 150 4 104 12 58C14 48 24 46 32 52C78 78 112 112 122 158Z', '#14A9A4'), P('M76 158C48 134 32 104 30 76C62 98 88 124 98 152Z', '#FFF1DC'), L('M84 152C66 132 50 108 42 90M66 130L52 128M56 114L58 100', '#14A9A4', 4)]),
    both(() => P('M112 106C108 74 116 52 128 40C134 34 142 38 144 46C148 66 158 80 170 90Z', '#FF7657')), P('M168 92C166 50 180 20 194 6C198 2 202 2 206 6C220 20 234 50 232 92Z', '#FF7657')] },
  poop: { name: 'Poop', rim: '#87491F', up: 86, draw: () => [
    P('M84 150C62 120 82 90 116 90C104 58 134 40 160 44C160 14 196 10 204 -28C232 -14 246 14 236 42C268 38 294 60 282 90C318 90 338 120 316 150Z', '#87491F'),
    L('M122 116C160 128 224 122 262 104M156 72C182 80 210 76 232 64', '#A8622F', 11)] },
  frog: { name: 'Frog', rim: '#49A25C', up: 40, draw: () => both(() => [O(104, 78, 54, '#49A25C'), O(104, 74, 32, COLORS.sail), O(110, 78, 17, COLORS.rum)]) },
  robot: { name: 'Robot', rim: '#8FB2C6', up: 70, draw: () => [L('M200 84L200 14', '#5E8199', 10), O(200, 6, 18, COLORS.flare), both(() => [P('M-8 220H26V304H-8C-20 304 -26 296 -26 286V238C-26 228 -20 220 -8 220Z', '#5E8199'), P('M96 96L112 54H146L150 84Z', '#8FB2C6')])] },
  plain: { name: 'Plain', rim: COLORS.doubloon, up: 0, draw: () => null },
};

export const shell = l => SHELLS[look(l).shell] || SHELLS.captain;
// figure draws a shell with a face-sized hole for the dial.
export const figure = s => svg('svg', { class: 'figure', viewBox: '0 0 400 460', 'aria-hidden': 'true' }, s.draw(), O(200, 260, 195, s.rim));

/* ---------- the dressing room ---------- */

// dressUp shows every choice and calls change(look) after each one.
export function dressUp(now, change, { grown } = {}) {
  const l = look(now);
  const root = h('div.dress');
  const set = (k, v) => { l[k] = v; change({ ...l }); paint(); };
  const paint = () => {
    const face = $('.peek', root), s = shell(l);
    face.replaceChildren(figure(s), h('div.plate', [...Array(9)].map((_, i) => h('i', { style: { '--n': i } }))));
    const [, bg] = SKIES[l.sky] || SKIES.dusk;
    face.style.setProperty('background', bg || 'var(--ground-loud)');
  };
  const chips = (label, k, list, draw, after) => h('div.group', h('h3', label), pickCards(label, list, l[k], v => { set(k, v); after?.(v); }, draw));
  root.append(
    h('div.peek'),
    chips('Shell', 'shell', Object.entries(SHELLS).map(([k, s]) => [k, s.name]), k => h('span.mini', figure(SHELLS[k]))),
    chips('Sky', 'sky', Object.entries(SKIES).map(([k, s]) => [k, s[0]]), k => h('span.dot', { style: { background: SKIES[k][1] || 'var(--ground-loud)' } })),
    chips('Ring', 'ring', Object.entries(sound.RINGS).map(([k, r]) => [k, r.name]), () => h('span.dot.note', icon('music-notes')), v => { sound.quiet(); sound.RINGS[v].play(); }),
    h('div.group', h('h3', 'Crew'), pick('How the crew is shown', [['dial', 'On a dial'], ['keys', 'Big keys'], ['list', 'With names']], l.layout, v => set('layout', v))),
    h('div.group', h('h3', 'Calling'), pick('How to call', [['two', 'Choose, then Call'], ['one', 'One tap calls']], l.tap, v => set('tap', v))),
    h('div.group.opts',
      toggle('Say names out loud', l.names === 'yes', v => set('names', v ? 'yes' : 'no'), 'For someone who can’t read yet'),
      toggle('Number keys', l.keypad === 'yes', v => set('keypad', v ? 'yes' : ''), 'To dial Grandma’s number by heart'),
      grown && toggle('Messages button', l.messages === 'yes', v => set('messages', v ? 'yes' : 'no')),
      grown && toggle('Help button', l.help === 'yes', v => set('help', v ? 'yes' : 'no'), 'Rings every captain at once'),
      grown && toggle('Lock this look', !!l.lock, v => { if (v) set('lock', 'yes'); else { delete l.lock; change({ ...l }); } }, 'Then only the Helm can change it')),
  );
  paint();
  return root;
}

function pickCards(label, list, value, change, draw) {
  const box = h('div.cards', { role: 'radiogroup', 'aria-label': label });
  for (const [v, name] of list) {
    box.append(h('button', {
      role: 'radio', 'aria-checked': String(v === value), onclick: e => {
        for (const b of box.children) b.setAttribute('aria-checked', String(b === e.currentTarget));
        change(v);
      },
    }, draw(v), h('span', name)));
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
