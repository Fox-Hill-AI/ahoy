// Turns the drawings in this folder into web/app/js/art.js, so that the app
// needs one file for all of them. Run it after changing a drawing:
//   node brand/make-art.mjs
import { readFileSync as read, readdirSync, writeFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const paths = file => [...read(join(here, file), 'utf8').matchAll(/ d="([^"]+)"/g)].map(m => m[1]);

const { colors, flags } = JSON.parse(read(join(here, 'flags/flags.json'), 'utf8'));
const icons = Object.fromEntries(readdirSync(join(here, 'icons')).filter(f => f.endsWith('.svg')).sort().map(f => [f.slice(0, -4), paths('icons/' + f).join('')]));
const [skull, ...hat] = paths('logo/mark.svg');

writeFileSync(join(here, '../web/app/js/art.js'), `// Made by brand/make-art.mjs. Change the drawings there, not here.
// Icons: Phosphor, MIT license, see img/icons-LICENSE.txt.
export const COLORS = ${JSON.stringify(colors)};
export const FLAGS = ${JSON.stringify(Object.fromEntries(flags.map(f => [f.id, { a: f.ground, b: f.emblem, d: f.d }])))};
export const MARK = ${JSON.stringify({ skull, hat })};
export const ICONS = ${JSON.stringify(icons)};
`);
